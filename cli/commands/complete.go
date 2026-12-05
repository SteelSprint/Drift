package commands

import (
	"drift/cli/output"
)

// d~start(+ccomp, :cli.complete_command)

// CompleteCommand implements `drift complete -- <words...>`: the candidate
// helper for shell completion. It prints the tokens that fit the last word, one
// per line. It is hidden, read-only, and never errors on a partial.
type CompleteCommand struct{}

func (c CompleteCommand) Run(ctx Context) (output.Result, int) {
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		// Completion must not noise the shell prompt: an unreadable state
		// yields no candidates (cli.complete_command).
		return output.CompleteResult{}, 0
	}
	return output.CompleteResult{Candidates: output.CompleteCandidates(state, ctx.CompleteWords)}, 0
}

// d~end(+ccomp)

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
