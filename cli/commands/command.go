package commands

import (
	"strings"

	"drift/cli/output"
	"drift/internal/fileio"
	"drift/orchestrator"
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

// Context carries everything a command needs at dispatch time. Input is the
// validated positional input, parsed by the dispatcher from Meta.Args before
// Run. Flags holds the recognized flags that were present. Dir is the project
// root. Orch is the orchestrator wired to the project's state store, scanner,
// and baseline store. Sess is the fileio.Session begun at the start of the CLI
// invocation; commands must route all orchestrator calls through it.
type Context struct {
	Input  *Parsed
	Flags  []string
	Dir    string
	Orch   *orchestrator.Orchestrator
	Sess   *fileio.Session
	DryRun bool // --dry-run was given; a writer must write nothing and exit 3
	// Verbosity is 1 by default, 2 for -vv, 3 for -vvv, and 4 for -vvvv.
	Verbosity int
	// CompleteWords is the raw command line after `--`, for `drift complete`.
	CompleteWords []string
}

// d~start(+cflagh, :cli.command_flag_helpers)

// HasFlag reports whether a recognized flag was present on the command line.
func (c Context) HasFlag(flag string) bool {
	for _, f := range c.Flags {
		if f == flag {
			return true
		}
	}
	return false
}

// FlagValue returns the value of a value flag (see Meta.ValueFlags), or ""
// when the flag is absent. The dispatcher stores a value flag as name=value.
func (c Context) FlagValue(flag string) string {
	for _, f := range c.Flags {
		if v, ok := strings.CutPrefix(f, flag+"="); ok {
			return v
		}
	}
	return ""
}

// d~end(+cflagh)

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
	// ValueFlags are flags that take a following value, e.g. "--depth". They
	// also belong in Flags, so the unknown-flag check recognizes the name.
	ValueFlags []string
	Lock  LockMode // state-access mode; see LockMode. Zero value is LockNone.
	// Args is the positional-argument contract, enforced by the dispatcher
	// before Run.
	Args InputSpec
	// Hidden keeps the command out of the help table and the short-name list,
	// for a command that exists for a tool rather than a human.
	Hidden bool
}

// Version is the build version string, set by main.go via ldflags before any
// command dispatches. VersionCommand reads this at Run time.
var Version = "dev"

// d~end(+ocmd)
