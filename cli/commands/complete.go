package commands

import (
	"drift/cli/output"
)

// d~start(+ccomp, :cli.complete_command, :cli.command_meta)

// CompleteCommand implements `drift complete -- <words...>`: the candidate
// helper for shell completion. It prints the tokens that fit the last word, one
// per line. It is hidden, read-only, and never errors on a partial.
type CompleteCommand struct{}

// Run is a stub: the dispatcher serves `drift complete` before dispatch (see
// cli.complete_command), because it needs the Registry and the raw `--` words
// that the normal parse does not carry. The stub keeps the command registered
// and its Meta valid.
func (c CompleteCommand) Run(ctx Context) (output.Result, int) {
	return output.CompleteResult{}, 0
}


func (c CompleteCommand) Meta() Meta {
	return Meta{
		Lock:   LockRequire,
		Class:  ClassReader,
		Name:   "complete",
		Short:  "Print shell-completion candidates (hidden)",
		Usage:  "Usage: drift complete -- <words...>\n\nPrint the tokens that fit the last word, one per line, for shell\ncompletion. The last word is the partial; the words before it name the\ncommand and position. Unknown positions print nothing.",
		Flags:  nil,
		Args:   InputSpec{Args: Tuple{}},
		Hidden: true,
	}
}
// d~end(+ccomp)
