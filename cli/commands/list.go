package commands

import "drift/cli/output"

// ListCommand implements `drift list [--verbose]`.
type ListCommand struct{}

// d~start(+clst, :cli.list_format)
func (c ListCommand) Run(ctx Context) (output.Result, int) {
	verbose := len(ctx.Args) >= 2 && ctx.Args[1] == "--verbose"
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "list", Message: err.Error(), Exit: 1}, 1
	}
	result := output.BuildListResult(state, ctx.Dir, verbose)
	return result, 0
}

// d~end(+clst)
func (c ListCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Name:  "list",
		Short: "Show all specs, markers, links, and sync state",
		Usage: "Usage: drift list [--verbose]\n\nShow all specs, markers, links, and sync state.\n--verbose: include spec text and marker content preview.",
		Flags: []string{"--verbose"},
	}
}
