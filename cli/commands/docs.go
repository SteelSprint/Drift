package commands

import (
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"drift/cli/output"
	"drift/docs"
)

// d~start(+cdocs, :cli.docs_command, :cli.command_meta)

// DocsCommand implements `drift docs` and `drift docs <section>`.
type DocsCommand struct{}

func (d DocsCommand) Run(ctx Context) (output.Result, int) {
	sections := docSections()
	if ctx.Input.Len() == 0 {
		var b strings.Builder
		b.WriteString("Drift documentation sections:\n")
		for _, s := range sections {
			b.WriteString("  " + s + "\n")
		}
		b.WriteString("\nRun `drift docs <section>` to print one. Run `drift skill` for the agent guide.\n")
		return output.TextResult{Text: b.String()}, 0
	}
	name := ctx.Input.String(0)
	file := sectionFile(name)
	data, err := docs.Files.ReadFile(file)
	if err != nil {
		return output.ErrorResult{Command: "docs", Message: "unknown section: " + name + "\n\nSections:\n  " + strings.Join(sections, "\n  "), Exit: 2}, 2
	}
	return output.TextResult{Text: string(data)}, 0
}

// docSections returns the section names, sorted. A file 01-name.md is the
// section name. See docs.command.
func docSections() []string {
	entries, err := fs.ReadDir(docs.Files, ".")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".drift.md") {
			continue
		}
		out = append(out, sectionName(name))
	}
	sort.Strings(out)
	return out
}

// sectionName turns 01-why-drift-exists.md into why-drift-exists.
func sectionName(file string) string {
	name := strings.TrimSuffix(file, ".md")
	if i := strings.Index(name, "-"); i >= 0 && i < 3 {
		if _, err := strconv.Atoi(name[:i]); err == nil {
			name = name[i+1:]
		}
	}
	return name
}

// sectionFile turns a section name back into its file. A name with a numeric
// prefix is used as given; otherwise the first file whose stripped name
// matches is used.
func sectionFile(name string) string {
	if _, err := docs.Files.ReadFile(name + ".md"); err == nil {
		return name + ".md"
	}
	entries, _ := fs.ReadDir(docs.Files, ".")
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") && !strings.HasSuffix(e.Name(), ".drift.md") && sectionName(e.Name()) == name {
			return e.Name()
		}
	}
	return name + ".md"
}


func (d DocsCommand) Meta() Meta {
	return Meta{
		Lock:  LockNone,
		Class: ClassReader,
		Name:  "docs",
		Short: "Print the user documentation, by section",
		Usage: "Usage:\n  drift docs              List the documentation sections\n  drift docs <section>   Print one section\n\nThe documentation is embedded in the binary, so it always matches the\ninstalled version. The same files are the repository's docs/ folder.\nThe migration guide is `drift docs migrate-from-1.6.x-to-2.0.0`.",
		Flags: nil,
		Args:  InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindSection, Values: docSections(), Optional: true}}}},
	}
}
// d~end(+cdocs)
