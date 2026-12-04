package commands

import (
	"strings"

	"drift/cli/output"
	"drift/ref"
)

// d~start(+cinspect, :cli.inspect_command)

// InspectCommand implements `drift inspect`, `drift inspect <ref>`, and
// `drift inspect <file>:<line>`.
type InspectCommand struct{}

func (c InspectCommand) Run(ctx Context) (output.Result, int) {
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "inspect", Message: err.Error(), Exit: 2}, 2
	}
	var arg string
	for _, a := range ctx.Args[1:] {
		if a == "-v" || a == "-vv" || a == "-vvv" {
			continue
		}
		arg = a
	}
	if arg == "" {
		return output.InspectResult{State: state, Verbosity: ctx.Verbosity}, 0
	}
	r, err := ref.ParseRef(arg)
	if err != nil {
		return output.ErrorResult{Command: "inspect", Message: err.Error(), Exit: 2}, 2
	}
	if r.Kind == ref.FileLine || r.Kind == ref.FileRange {
		if !fileExistsUnder(ctx.Dir, r.Path) {
			return output.ErrorResult{Command: "inspect", Message: "file not found: " + r.Path, Exit: 2}, 2
		}
		return output.InspectResult{State: state, Ref: r, HasRef: true, Verbosity: ctx.Verbosity}, 0
	}
	res, err := output.BuildInspectResult(state, ctx.Dir, r)
	if err != nil {
		return output.ErrorResult{Command: "inspect", Message: err.Error(), Exit: 2}, 2
	}
	res.HasRef = true
	res.Verbosity = ctx.Verbosity
	if ctx.Verbosity >= 3 {
		res.NeighborContents = output.BuildNeighborContents(state, ctx.Dir, r)
	}
	return res, 0
}

func fileExistsUnder(dir, rel string) bool {
	p := rel
	if !strings.HasPrefix(rel, "/") && len(rel) > 1 && rel[1] != ':' {
		p = dir + "/" + rel
	}
	return fileExists(p)
}

// d~end(+cinspect)

func (c InspectCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassReader,
		Name:  "inspect",
		Alias: "i",
		Short: "List every module, spec, marker, and edge, or inspect one of them",
		Usage: "Usage:\n  drift inspect                  List every module, spec, marker, and edge\n  drift inspect :module          One module and its specs\n  drift inspect :module.spec      One spec: its text, its markers, its citers\n  drift inspect +marker          One marker: its code, its specs\n  drift inspect path:line        The markers that contain the line, and their specs\n  drift inspect path:start-end   The markers that overlap the range\n\nExit 2 for a reference that is not found or not well formed.",
		Flags: []string{"-v", "-vv", "-vvv"},
	}
}
