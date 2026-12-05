package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"drift/cli/commands"
	"drift/cli/output"
	"drift/internal/fileio"
	"drift/orchestrator"
	"drift/scanner"
	"drift/statestore"
)

// d~start(+cembed, :cli.embedded_assets)
//
//go:embed skill.md
var SkillContent string

//go:embed help.txt
var HelpContent string

//go:embed init_main.drift.md
var initMainDriftMD string

// d~end(+cembed)

// d~start(+crun, :cli.legacy_run_entries)
// Run is the legacy entry point that preserves the original
// (args, dir) -> (string, int) signature. It delegates to RunWithRender
// with PlainPresenter. ~50 existing test sites call Run directly; keeping
// this signature unchanged means those tests stay green untouched through
// the output-layer refactor.
func Run(args []string, dir string) (string, int) {
	return RunWithRender(args, dir, output.PlainPresenter{})
}

// RunAuto selects the Presenter based on global flags in args (--json),
// then delegates to RunWithRender. Used by main.go.
func RunAuto(args []string, dir string) (string, int) {
	presenter := output.Presenter(output.PlainPresenter{})
	for _, a := range args {
		if a == "--json" {
			presenter = output.JSONPresenter{}
			break
		}
	}
	return RunWithRender(args, dir, presenter)
}

// d~end(+crun)

// RunWithRender dispatches a command via the Registry, builds a typed Result,
// and renders it via the supplied Presenter. The flow is:
//  1. Top-level help check (no args / help / --help / -h)
//  2. Per-subcommand help check (cmd --help)
//  3. Unknown-flag rejection
//  4. Registry lookup
//  5. Construct orchestrator + CommandContext
//  6. Call command.Run(ctx) → (Result, exitCode)
//  7. presenter.Render(result) → output string
//
// d~start(+cdisp, :cli.dispatch, :cli.dispatch_lock_modes)
func RunWithRender(args []string, dir string, presenter output.Presenter) (string, int) {
	// The words after `--` belong to the shell (for `drift complete`), so the
	// global flag strips must not touch them. See cli.complete_command.
	args, tail := splitCompleteTail(args)
	args = stripGlobalFlags(args)
	args, dryRun := stripDryRun(args)
	args, verbosity := stripVerbosity(args)
	args = append(args, tail...)

	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return presenter.Text(output.TextResult{Text: HelpContent}), 0
	}
	if args[0] == "help" {
		if len(args) == 1 {
			return presenter.Text(output.TextResult{Text: HelpContent}), 0
		}
		if usage, ok := subcommandHelp(args[1]); ok {
			return presenter.Text(output.TextResult{Text: usage}), 0
		}
		return presenter.Error(output.ErrorResult{
			Command: "help",
			Message: fmt.Sprintf("unknown command: %s", args[1]),
			Exit:    2,
		}), 2
	}

	if help, ok := subcommandHelp(args[0]); ok && len(args) >= 2 && (args[1] == "--help" || args[1] == "-h") {
		return presenter.Text(output.TextResult{Text: help}), 0
	}

	// `drift complete -- <words>` passes the shell's words verbatim: skip the
	// flag check and the argument parse, and hand the words to the command. See
	// cli.complete_command.
	if args[0] == "complete" {
		return runComplete(args, dir, presenter)
	}

	if msg, bad := rejectUnknownFlags(args); bad {
		return presenter.Error(output.ErrorResult{Message: msg, Exit: 2}), 2
	}

	cmd, ok := Registry[args[0]]
	if !ok {
		return presenter.Error(output.ErrorResult{
			Message: fmt.Sprintf("unknown command: %s", args[0]),
			Exit:    2,
		}), 2
	}

	stateStore := statestore.NewFileStateStore(dir)
	scn := scanner.NewFileScanner(dir)
	baselines := statestore.NewBaselineStore()
	orch := orchestrator.NewOrchestrator(stateStore, scn, baselines)

	// A dry-run writer creates nothing, including the lock anchor. It takes a
	// shared lock only when the lock file already exists (BeginShared), and
	// init — whose dry-run body returns before any I/O — takes no session at
	// all.
	dryRunWriter := dryRun && cmd.Meta().Class == commands.ClassWriter

	// Lock handling: only LockInit may create .drift/; LockRequire fails loud
	// on an uninitialized project; LockNone never touches the filesystem.
	var sess *fileio.Session
	switch cmd.Meta().Lock {
	case commands.LockNone:
		// No state access; commands in this group never read ctx.Sess.
	case commands.LockInit:
		if dryRunWriter {
			break // init --dry-run writes nothing and needs no lock
		}
		s, err := fileio.BeginCreate(dir)
		if err != nil {
			return presenter.Error(output.ErrorResult{
				Message: fmt.Sprintf("drift: could not acquire session lock on %s: %v", filepath.Join(dir, ".drift"), err),
				Exit:    2,
			}), 2
		}
		sess = s
	default: // commands.LockRequire
		var s *fileio.Session
		var err error
		if dryRunWriter {
			s, err = fileio.BeginShared(dir)
		} else {
			s, err = fileio.Begin(dir)
		}
		if errors.Is(err, fileio.ErrNotInitialized) {
			return presenter.Error(output.ErrorResult{
				Command: args[0],
				Message: fmt.Sprintf("%s: project not initialized here. Run 'drift init' first.", args[0]),
				Exit:    2,
			}), 2
		}
		if err != nil {
			return presenter.Error(output.ErrorResult{
				Message: fmt.Sprintf("drift: could not acquire session lock on %s: %v", filepath.Join(dir, ".drift"), err),
				Exit:    2,
			}), 2
		}
		sess = s
	}
	if sess != nil {
		defer sess.Close()
	}

	// Separate the recognized flags from the positional arguments, then
	// validate the positionals before Run, so a command cannot accept an
	// argument it does not declare.
	positional, flags := splitArgs(cmd.Meta().Flags, cmd.Meta().ValueFlags, args[1:])
	input := &commands.Parsed{}
	if spec := cmd.Meta().Args; spec.Declared() {
		p, err := spec.Parse(positional)
		if err != nil {
			return presenter.Error(output.ErrorResult{
				Command: args[0],
				Message: args[0] + ": " + err.Error(),
				Exit:    2,
			}), 2
		}
		input = p
	}

	// A reader ignores --dry-run and runs as normal, so its normal exit code
	// stands. A writer must write nothing and exit 3.
	ctx := commands.Context{
		Input:     input,
		Flags:     flags,
		Dir:       dir,
		Orch:      orch,
		Sess:      sess,
		DryRun:    dryRunWriter,
		Verbosity: verbosity,
	}

	result, code := cmd.Run(ctx)
	return output.Render(presenter, result), code
}

// context after the word `--`. It is the raw words the shell passed, for
// completion.
func completeWords(args []string) []string {
	for i, a := range args {
		if a == "--" {
			return args[i+1:]
		}
	}
	return nil
}

// splitCompleteTail splits argv at a `drift complete` `--`, returning the head
// (for the global strips) and the tail (the shell's words, left verbatim). For
// every other command the tail is nil and argv is unchanged.
func splitCompleteTail(args []string) (head, tail []string) {
	if len(args) == 0 || args[0] != "complete" {
		return args, nil
	}
	for i, a := range args {
		if a == "--" {
			return args[:i+1], args[i+1:]
		}
	}
	return args, nil
}

// runComplete runs `drift complete` directly: it opens the session, reads the
// state, and renders the candidates. It never errors, so the shell shows no
// noise (cli.complete_command).
func runComplete(args []string, dir string, presenter output.Presenter) (string, int) {
	stateStore := statestore.NewFileStateStore(dir)
	scn := scanner.NewFileScanner(dir)
	orch := orchestrator.NewOrchestrator(stateStore, scn, statestore.NewBaselineStore())
	sess, err := fileio.Begin(dir)
	if err != nil {
		return output.Render(presenter, output.CompleteResult{}), 0
	}
	defer sess.Close()
	state, err := orch.Todo(sess)
	if err != nil {
		return output.Render(presenter, output.CompleteResult{}), 0
	}
	cands := output.CompleteCandidates(state, completionsData(), completeWords(args))
	return output.Render(presenter, output.CompleteResult{Candidates: cands}), 0
}

// completionsData builds the completer's static data from the Registry: the
// command names (short names and hidden commands included) and, per command,
// the flags it accepts. The globals are valid on every command.
func completionsData() output.Completions {
	commandsList := make([]string, 0, len(Registry))
	flags := make(map[string][]string, len(Registry))
	for name, cmd := range Registry {
		m := cmd.Meta()
		// A short name is an alias, not a command: offer the full name only,
		// so completion never inserts `s` for `status` (cli.short_names). A
		// hidden command is not offered either.
		if m.Hidden || (m.Alias != "" && name == m.Alias) {
			continue
		}
		commandsList = append(commandsList, name)
		flags[name] = cmd.Meta().Flags
	}
	sort.Strings(commandsList)
	return output.Completions{
		Commands: commandsList,
		Flags:    flags,
		Globals:  []string{"--json", "--dry-run", "--help", "-h", "-v", "-vv", "-vvv", "-vvvv"},
	}
}

var _ = completionsData

// d~end(+cdisp)

// d~start(+cposargs, :cli.argument_validation)
// splitArgs separates the recognized flags of a command from its positional
// arguments. A value flag (Meta.ValueFlags) takes the following token and is
// stored as name=value, so the value never reaches the positional parser.
func splitArgs(recognized, valueFlags []string, raw []string) (positional, flags []string) {
	for i := 0; i < len(raw); i++ {
		a := raw[i]
		if isRecognized(valueFlags, a) && i+1 < len(raw) {
			flags = append(flags, a+"="+raw[i+1])
			i++
			continue
		}
		if isRecognized(recognized, a) {
			flags = append(flags, a)
			continue
		}
		positional = append(positional, a)
	}
	return positional, flags
}

func isRecognized(recognized []string, arg string) bool {
	for _, f := range recognized {
		if f == arg {
			return true
		}
	}
	return false
}

// d~end(+cposargs)

// d~start(+cstrip, :cli.flag_stripping_impl)
// stripVerbosity removes -v, -vv, -vvv, and -vvvv from args and returns the
// level: 1 for -v or no flag (the default), 2 for -vv, 3 for -vvv, and 4 for
// -vvvv. See cli.verbosity.
// d~start(+cglobals, :cli.dry_run, :cli.verbosity)
func stripVerbosity(args []string) ([]string, int) {
	out := make([]string, 0, len(args))
	level := 1
	for _, a := range args {
		switch a {
		case "-v":
		case "-vv":
			level = 2
		case "-vvv":
			level = 3
		case "-vvvv":
			level = 4
		default:
			out = append(out, a)
		}
	}
	return out, level
}

// stripDryRun removes every --dry-run from args and reports whether it was
// present.
func stripDryRun(args []string) ([]string, bool) {
	out := make([]string, 0, len(args))
	found := false
	for _, a := range args {
		if a == "--dry-run" {
			found = true
			continue
		}
		out = append(out, a)
	}
	return out, found
}

// stripGlobalFlags removes the global flag (--json) from args. It is handled
// before dispatch and must not appear in any command's recognized flag list
// or trigger unknown_flag_rejection. The color flags are removed in 2.0; see
// output.color_rules.
// d~end(+cglobals)

func stripGlobalFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" {
			continue
		}
		out = append(out, a)
	}
	return out
}

// d~end(+cstrip)
