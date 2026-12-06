package commands

import (
	"errors"
	"fmt"

	"drift/cli/output"
	"drift/orchestrator"
)

// d~start(+cinitcmd, :cli.init_template, :cli.command_meta)

// InitCommand implements `drift init`.
type InitCommand struct {
	InitTemplate string // starter main.drift.md content, injected by Registry
}

func (c InitCommand) Run(ctx Context) (output.Result, int) {
	if ctx.DryRun {
		return output.OkResult{
			Command: "init",
			Message: "Preview — no changes written\nWould create .drift/ with state.xml, a starter main.drift.md, and .drift/.gitignore.",
		}, 3
	}
	if err := ctx.Orch.Init(ctx.Sess); err != nil {
		if errors.Is(err, orchestrator.ErrAlreadyInitialized) {
			return output.OkResult{
				Command: "init",
				Message: "Already initialized. Run `drift status` to check state.",
			}, 0
		}
		return output.ErrorResult{Command: "init", Message: err.Error(), Exit: 2}, 2
	}
	wroteMain, err := writeInitFile(ctx.Dir, c.InitTemplate)
	if err != nil {
		return output.OkResult{
			Command: "init",
			Message: fmt.Sprintf("Initialized .drift/ but failed to write template: %s", err.Error()),
		}, 0
	}
	msg := "Initialized .drift/ and main.drift.md"
	if !wroteMain {
		msg = "Initialized .drift/ (kept the existing entry spec file)"
	}
	return output.OkResult{
		Command: "init",
		Message: msg + "\nEdit main.drift.md to add your specs, then mark your code with " + markerSyntax + " comments.\n" +
			"Split specs across files? Link each file from the ## Imports section of main.drift.md — only imported files are scanned.\n" +
			"Run `drift skill` for a comprehensive guide.",
	}, 0
}


func (c InitCommand) Meta() Meta {
	return Meta{
		Lock:  LockInit,
		Class: ClassWriter,
		Name:  "init",
		Short: "Initialize: create .drift/ + starter main.drift.md",
		Usage: "Usage: drift init\n\nInitialize the .drift/ directory (state.xml) and write a starter\nmain.drift.md template if no entry spec file exists. baselines.bin is\ncreated lazily on the first baseline write (e.g. drift accept).\n\nIdempotent: if .drift/state.xml already exists, prints \"Already initialized\"\nwith exit code 0 and does not modify any files. To forcibly reinitialize,\ndelete .drift/ by hand (drift provides no command for this, by design).\n\nNo arguments.",
		Flags: nil,
		Args:  InputSpec{Args: Tuple{}},
	}
}
// d~end(+cinitcmd)
