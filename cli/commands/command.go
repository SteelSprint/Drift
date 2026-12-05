package commands

import (
	"drift/cli/output"
	"drift/internal/fileio"
	"drift/orchestrator"
	"os"
)

// d~start(+ocmd, :cli.command_meta, :output_impl.command_interface_impl)
// Command is the interface every subcommand implements. The dispatcher
// (cli.RunWithRender) looks up a Command by name in cli.Registry, constructs a
// Context, calls Run, and renders the returned Result via the active
// Presenter. Commands produce data (Result); they never format strings — that
// is the Presenter's job.
type Command interface {
	Run(ctx Context) (output.Result, int)
	Meta() Meta
}

// Context carries everything a command needs at dispatch time. Args holds the
// full argument list. Dir is the project root. Orch is the orchestrator wired
// to the project's state store, scanner, and baseline store. Sess is the
// fileio.Session begun at the start of the CLI invocation; commands must route
// all orchestrator calls through it.
type Context struct {
	Args []string
	// Input is the validated positional input, parsed by the dispatcher from
	// Meta.Args before Run. It is nil for a command that declares no shape.
	Input  *Parsed
	Dir    string
	Orch   *orchestrator.Orchestrator
	Sess   *fileio.Session
	DryRun bool // --dry-run was given; a writer must write nothing and exit 3
	// Verbosity is 1 by default, 2 for -vv, and 3 for -vvv.
	Verbosity int
}

// LockMode declares a command's state-access needs. The dispatcher reads it
// before Run and decides whether — and how — to open the fileio.Session:
//
//	LockNone     the command never touches .drift/ (help, skill, version).
//	             No session is opened; Context.Sess is nil.
//	LockRequire  the command reads or writes state of an initialized project
//	             (status, check, inspect, coverage, accept,
//	             config). The dispatcher locks via fileio.Begin; an
//	             uninitialized project fails with exit code 2 and a "run
//	             'drift init' first" message. No .drift/ is created.
//	LockInit     only init. The dispatcher locks via fileio.BeginCreate, which
//	             creates .drift/ — init is the single command that may.
//
// Class declares whether a command reads or writes. Dispatch uses it for
// --dry-run: a reader ignores the flag, and a writer must write nothing and
// exit 3.
type Class int

const (
	ClassUnset Class = iota // a command must set ClassReader or ClassWriter
	ClassReader
	ClassWriter
)

type LockMode int

const (
	LockNone LockMode = iota
	LockRequire
	LockInit
)

// Meta describes a command's user-facing metadata. The dispatcher derives
// help text, flag validation, and the command table from Meta — this is the
// single source of truth that replaces the former help.txt,
// subcommandHelpTexts, and recognizedFlags maps.
type Meta struct {
	Name  string   // e.g. "todo"
	Short string   // one-line description for the command table in `drift help`
	Usage string   // multi-line usage text for `drift <cmd> --help`
	Alias string   // the short name, when the command has one (e.g. "s" for status)
	Class Class    // reader or writer; see Class and cli.dry_run
	Flags []string // recognized long flags beyond --help (e.g. "--verbose", "--all")
	Lock  LockMode // state-access mode; see LockMode. Zero value is LockNone.
	// Args is the positional-argument contract, enforced by the dispatcher
	// before Run.
	Args InputSpec
}

// Version is the build version string, set by main.go via ldflags before any
// command dispatches. VersionCommand reads this at Run time.
var Version = "dev"

// d~end(+ocmd)

// d~start(+cflagh, :cli.command_flag_helpers)

// hasFlag reports whether flag appears in args (1..n).
func hasFlag(args []string, flag string) bool {
	for _, a := range args[1:] {
		if a == flag {
			return true
		}
	}
	return false
}

// fileExists reports whether path exists and is a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// d~end(+cflagh)
