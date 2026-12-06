package commands

import "drift/cli/output"

// d~start(+chelpcmd, :cli.help, :cli.command_meta)

// HelpCommand implements `drift help`. The help text is injected by the
// Registry from the embedded help.txt (or, in a future landing, generated from
// the Registry itself).
type HelpCommand struct {
	Text string // full help text, injected by Registry
}

func (c HelpCommand) Run(ctx Context) (output.Result, int) {
	return output.TextResult{Text: c.Text}, 0
}


func (c HelpCommand) Meta() Meta {
	return Meta{
		Lock:  LockNone,
		Class: ClassReader,
		Name:  "help",
		Short: "Show command reference with examples",
		Usage: "Usage: drift help\n\nShow the drift command reference with examples.",
		Args:  InputSpec{Args: Tuple{}},
	}
}
// d~end(+chelpcmd)
