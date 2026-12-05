package cli

import (
	"fmt"
	"strings"

	"drift/cli/commands"
)

// d~start(+oreg, :output_impl.registry, :cli.short_names)

// Registry is the single source of truth for command metadata. Every command
// registers here with its name, implementation, and Meta. Help text, usage
// strings, and flag validation are all derived from this map — replacing the
// former help.txt + subcommandHelpTexts + recognizedFlags trio.
//
// The Registry is constructed at package load time. Commands that need
// embedded content (help text, skill guide, init template) receive it via
// struct fields set here from the package-level embeds in cli.go.
var Registry = map[string]commands.Command{
	"init":       commands.InitCommand{InitTemplate: initMainDriftMD},
	"status":     commands.StatusCommand{},
	"check":      commands.CheckCommand{},
	"inspect":    commands.InspectCommand{},
	"tree":       commands.TreeCommand{},
	"complete":   commands.CompleteCommand{},
	"completion": commands.CompletionCommand{},
	"coverage":   commands.CoverageCommand{},
	"accept":     commands.AcceptCommand{},
	"mark":       commands.MarkCommand{},
	"rename":     commands.RenameCommand{},
	// Short names (see cli.short_names): one more entry that points at the
	// same command. Prefix matching is deliberately absent.
	"s":       commands.StatusCommand{},
	"c":       commands.CheckCommand{},
	"i":       commands.InspectCommand{},
	"a":       commands.AcceptCommand{},
	"help":    commands.HelpCommand{Text: HelpContent},
	"skill":   commands.SkillCommand{Text: SkillContent},
	"version": commands.VersionCommand{},
	"doctor":  commands.DoctorCommand{},
	"docs":    commands.DocsCommand{},
}

// d~end(+oreg)

// d~start(+chelp, :cli.help, :cli.help_flag)
// subcommandHelp returns the usage text for a known subcommand. Derived from
// Registry — no separate map to maintain.
func subcommandHelp(name string) (string, bool) {
	cmd, ok := Registry[name]
	if !ok {
		return "", false
	}
	return cmd.Meta().Usage, true
}

// d~end(+chelp)

// d~start(+cflag, :cli.unknown_flag_rejection)
// recognizedFlagsFor returns the set of recognized long flags for a subcommand
// (beyond the universal --help/-h). Derived from Registry — no separate map
// to maintain.
func recognizedFlagsFor(cmd string) map[string]bool {
	c, ok := Registry[cmd]
	if !ok {
		return nil
	}
	flags := map[string]bool{}
	for _, f := range c.Meta().Flags {
		flags[f] = true
	}
	return flags
}

// rejectUnknownFlags scans args[1:] for any token starting with - or -- that
// is not a recognized flag for the subcommand args[0]. Returns the error
// message and true when an unknown flag is found, or "" and false otherwise.
func rejectUnknownFlags(args []string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	cmd := args[0]
	allowed := recognizedFlagsFor(cmd)
	if allowed == nil {
		return "", false
	}
	for _, a := range args[1:] {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		if a == "--help" || a == "-h" {
			continue
		}
		if allowed[a] {
			continue
		}
		return fmt.Sprintf("unknown flag: %s", a), true
	}
	return "", false
}

// d~end(+cflag)
