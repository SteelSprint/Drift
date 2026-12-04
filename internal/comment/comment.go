package comment

import (
	"path/filepath"
	"strings"
)

// sigil is the Drift sigil, written so a scan of this file finds no
// declaration in the source (see scanner.lines.drift.md).
const sigil = "d" + "~"

// d~start(+icomment, :comment.styles)

// Style is a comment style: the text before the declaration and the text
// after it. A block style has a non-empty End. See comment.styles.
type Style struct {
	Start string
	End   string
}

// line is a line-comment style (no End).
func line(prefix string) Style { return Style{Start: prefix} }

// styles maps a file extension to its comment style. The longest match wins,
// so .blade.php uses the Blade style, not the PHP style.
var styles = map[string]Style{
	".go": line("// "), ".c": line("// "), ".h": line("// "), ".cpp": line("// "),
	".cc": line("// "), ".hpp": line("// "), ".cs": line("// "), ".java": line("// "),
	".kt": line("// "), ".kts": line("// "), ".scala": line("// "), ".swift": line("// "),
	".dart": line("// "), ".rs": line("// "), ".php": line("// "),
	".js": line("// "), ".mjs": line("// "), ".cjs": line("// "), ".jsx": line("// "),
	".ts": line("// "), ".mts": line("// "), ".cts": line("// "), ".tsx": line("// "),
	".scss": line("// "), ".sass": line("// "), ".less": line("// "),
	".css": {Start: "/* ", End: " */"},
	".py":  line("# "), ".pyi": line("# "), ".rb": line("# "), ".sh": line("# "),
	".bash": line("# "), ".zsh": line("# "), ".ps1": line("# "), ".psm1": line("# "),
	".r": line("# "), ".pl": line("# "),
	".yaml": line("# "), ".yml": line("# "), ".toml": line("# "), ".tf": line("# "),
	".ini": line("# "),
	".sql": line("-- "), ".lua": line("-- "), ".hs": line("-- "),
	".md": {Start: "<!-- ", End: " -->"}, ".html": {Start: "<!-- ", End: " -->"},
	".htm": {Start: "<!-- ", End: " -->"}, ".xml": {Start: "<!-- ", End: " -->"},
	".svg": {Start: "<!-- ", End: " -->"}, ".xaml": {Start: "<!-- ", End: " -->"},
	".csproj": {Start: "<!-- ", End: " -->"}, ".fsproj": {Start: "<!-- ", End: " -->"},
	".vbproj": {Start: "<!-- ", End: " -->"}, ".props": {Start: "<!-- ", End: " -->"},
	".targets": {Start: "<!-- ", End: " -->"}, ".config": {Start: "<!-- ", End: " -->"},
	".resx": {Start: "<!-- ", End: " -->"},
	".vue":  {Start: "<!-- ", End: " -->"}, ".svelte": {Start: "<!-- ", End: " -->"},
	".astro":  {Start: "<!-- ", End: " -->"},
	".cshtml": {Start: "@* ", End: " *@"}, ".razor": {Start: "@* ", End: " *@"},
	".mdx":  {Start: "{/* ", End: " */}"},
	".tmpl": {Start: "{{/* ", End: " */}}"}, ".gotmpl": {Start: "{{/* ", End: " */}}"},
	".hbs": {Start: "{{!-- ", End: " --}}"}, ".handlebars": {Start: "{{!-- ", End: " --}}"},
	".mustache": {Start: "{{!-- ", End: " --}}"},
	".jinja":    {Start: "{# ", End: " #}"}, ".jinja2": {Start: "{# ", End: " #}"},
	".j2": {Start: "{# ", End: " #}"}, ".twig": {Start: "{# ", End: " #}"},
	".njk": {Start: "{# ", End: " #}"},
	".erb": {Start: "<%# ", End: " %>"}, ".ejs": {Start: "<%# ", End: " %>"},
	".pug":    line("//- "),
	".liquid": {Start: "{% comment %} ", End: " {% endcomment %}"},
}

// byName maps an exact file name to its style.
var byName = map[string]Style{
	"Makefile":   line("# "),
	"Dockerfile": line("# "),
}

// For returns the comment style for a path. The longest extension match wins.
// The second value is false for an unknown file type. See comment.styles.
func For(path string) (Style, bool) {
	base := filepath.Base(path)
	if s, ok := byName[base]; ok {
		return s, true
	}
	lower := strings.ToLower(base)
	best := ""
	for ext := range styles {
		if strings.HasSuffix(lower, ext) && len(ext) > len(best) {
			best = ext
		}
	}
	if best == "" {
		return Style{}, false
	}
	return styles[best], true
}

// d~end(+icomment)

// d~start(+ibuild, :comment.build)

// Declarations builds the two declaration blocks for a marker and its specs.
// A start with one or two specs is one line. Three or more specs use the
// multi-line form, one parameter per line. A block style wraps the whole
// multi-line form in one block comment. See comment.build.
func Declarations(s Style, marker string, specs []string) (start, end string) {
	params := []string{"+" + marker}
	for _, sp := range specs {
		params = append(params, ":"+sp)
	}
	start = s.Start + sigil + "start(" + strings.Join(params, ", ") + ")" + s.End
	if len(specs) < 3 {
		end = s.Start + sigil + "end(+" + marker + ")" + s.End
		return start, end
	}
	// Multi-line: every line carries the sigil. A line style repeats the
	// prefix; a block style opens one comment and closes it after the ")".
	if s.End == "" {
		var b strings.Builder
		b.WriteString(s.Start + sigil + "start(" + "+" + marker + ",\n")
		for i, sp := range specs {
			sep := ","
			if i == len(specs)-1 {
				sep = ")"
			}
			b.WriteString(s.Start + sigil + "      :" + sp + sep + "\n")
		}
		start = strings.TrimRight(b.String(), "\n")
	} else {
		var b strings.Builder
		b.WriteString(s.Start + sigil + "start(+" + marker + ",\n")
		for i, sp := range specs {
			sep := ","
			if i == len(specs)-1 {
				sep = ")"
			}
			b.WriteString("   " + sigil + "      :" + sp + sep + "\n")
		}
		start = strings.TrimRight(b.String(), "\n") + s.End
	}
	end = s.Start + sigil + "end(+" + marker + ")" + s.End
	return start, end
}

// d~end(+ibuild)
