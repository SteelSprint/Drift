package testutil

import "strings"

// This file builds Drift 2.0 declaration lines for test data. drift.ignore
// excludes it from drift scanning, so its sigil literals are not read as
// declarations.

// MarkerLine returns a start declaration comment line for the given marker.
// It is the same as MarkerStart.
func MarkerLine(marker string, specs ...string) string {
	return MarkerStart(marker, specs...)
}

// MarkerStart returns a one-line start declaration comment for the given
// marker. Each spec ("module.spec") becomes a link parameter.
func MarkerStart(marker string, specs ...string) string {
	params := []string{"+" + marker}
	for _, s := range specs {
		params = append(params, ":"+s)
	}
	return "// d~start(" + strings.Join(params, ", ") + ")"
}

// MarkerEnd returns an end declaration comment line for the given marker.
func MarkerEnd(marker string) string {
	return "// d~end(+" + marker + ")"
}

// IgnoreStart returns the comment line that opens an ignore span.
func IgnoreStart() string { return "// d~ignoreStart()" }

// IgnoreEnd returns the comment line that closes an ignore span.
func IgnoreEnd() string { return "// d~ignoreEnd()" }

// MainSpecFile returns a Markdown entry spec file with one section per spec.
// Each spec is a pair: the local ID and the text.
func MainSpecFile(specs ...[2]string) string {
	var b strings.Builder
	b.WriteString("# main\n")
	for _, s := range specs {
		b.WriteString("\n## " + s[0] + "\n")
		if s[1] != "" {
			b.WriteString("\n" + s[1] + "\n")
		}
	}
	return b.String()
}

// ModuleSpecFiles returns the files of a two-file spec graph: main.drift.md,
// which imports <module>.drift.md, and that module file with one section per
// spec (local ID, text). Write each with WriteSpecFile.
func ModuleSpecFiles(module string, specs ...[2]string) map[string]string {
	var b strings.Builder
	b.WriteString("# " + module + "\n")
	for _, s := range specs {
		b.WriteString("\n## " + s[0] + "\n\n" + s[1] + "\n")
	}
	return map[string]string{
		"main.drift.md":      "# main\n\n## Imports\n\n- [" + module + "](./" + module + ".drift.md)\n",
		module + ".drift.md": b.String(),
	}
}
