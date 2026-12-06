package commands

import (
	"os"
	"path/filepath"
	"strings"

	"drift/cli/output"
	"drift/internal/comment"
)

// d~start(+cmark, :cli.mark_command, :cli.command_meta)

// MarkCommand implements `drift mark path:start-end +marker :module.spec...`.
type MarkCommand struct{}

func (c MarkCommand) Run(ctx Context) (output.Result, int) {
	target := ctx.Input.Ref(0)
	marker := ctx.Input.Ref(1).Marker
	specs := make([]string, 0, ctx.Input.Len()-2)
	for i := 2; i < ctx.Input.Len(); i++ {
		specs = append(specs, ctx.Input.Ref(i).Spec)
	}
	if strings.HasSuffix(strings.ToLower(target.Path), ".drift.md") {
		return output.ErrorResult{Command: "mark", Message: target.Path + " is a spec file; marker lines go in code files.", Exit: 2}, 2
	}
	style, ok := comment.For(target.Path)
	if !ok {
		return output.ErrorResult{Command: "mark", Message: "unknown file type for " + target.Path + ". Write the marker lines by hand:\n  " + target.Path + ":" + itoa(target.Line) + "-" + itoa(target.End), Exit: 2}, 2
	}
	lines, err := ReadRange(ctx.Dir, target.Path, target.Line, target.End)
	if err != nil {
		return output.ErrorResult{Command: "mark", Message: err.Error(), Exit: 2}, 2
	}
	start, end := comment.Declarations(style, marker, specs)
	// Insert the end declaration after the last line, then the start
	// declaration before the first line, so the earlier index stays valid.
	out := append([]string{}, lines[:target.End]...)
	out = append(out, end)
	out = append(out, lines[target.End:]...)
	out = append(out[:target.Line-1], append(strings.Split(start, "\n"), out[target.Line-1:]...)...)
	if ctx.DryRun {
		return output.OkResult{Command: "mark", Message: "Preview — no changes written\nWould write:\n" + start + "\n" + end + "\nin " + target.Path}, 3
	}
	full := target.Path
	if !filepath.IsAbs(full) {
		full = filepath.Join(ctx.Dir, filepath.FromSlash(target.Path))
	}
	if err := writeFileKeepMode(full, strings.Join(out, "\n")); err != nil {
		return output.ErrorResult{Command: "mark", Message: err.Error(), Exit: 2}, 2
	}
	return output.OkResult{Command: "mark", Message: "Marked " + target.Path + ":" + itoa(target.Line) + "-" + itoa(target.End) + " with +" + marker + ".\nNext: drift status"}, 0
}

// writeFileKeepMode writes content to path and keeps the file mode.
func writeFileKeepMode(path, content string) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, []byte(content), mode)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}


func (c MarkCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassWriter,
		Name:  "mark",
		Short: "Write the marker lines, with their links, around a range",
		Usage: "Usage: drift mark path:start-end +marker :module.spec...\n\nThe comment style comes from the file extension. One or two specs go\non the start line; three or more use the multi-line form. A spec file\nis refused. An unknown file type is refused with a note to write the\nlines by hand.\n\nExample:\n  drift mark core/core.go:40-72 +cval :core.validate",
		Flags: nil,
		Args: InputSpec{Args: Tuple{Slots: []Slot{
			{Kind: KindFileRange},
			{Kind: KindMarker},
			{Kind: KindSpec, Variadic: true, Optional: true},
		}}},
	}
}
// d~end(+cmark)
