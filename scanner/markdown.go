package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Markdown spec files are plain Markdown. Drift adds conventions, not syntax:
// a level-one heading names the module, a level-two heading starts a spec, an
// "Imports" section lists spec files, and a link to a spec section is a ref.
// See scanner.markdown_module_file, scanner.markdown_spec_section,
// scanner.markdown_imports, scanner.markdown_ref, scanner.markdown_entry_file.
//
// D! id=smdparse range-start

var (
	// mdNameRe is the slug grammar for module and spec section names. It keeps
	// heading anchors (GitHub lowercases and hyphenates) identical to the ID.
	mdNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

	// mdLinkRe matches one inline Markdown link: [label](target) or
	// [label](<target with spaces>). Titles and nested brackets are not
	// supported; see scanner.markdown_limits.
	mdLinkRe = regexp.MustCompile(`\[([^\]]*)\]\((?:<([^>]*)>|([^)\s]+))\)`)

	// mdInlineCodeRe matches a single-backtick inline code span.
	mdInlineCodeRe = regexp.MustCompile("`[^`]*`")

	// mdLinkDefRe matches a reference-style link definition.
	mdLinkDefRe = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s+\S`)
)

// mdRef is one reference link in a spec section. Path is empty for a
// same-file ref. ID is the link fragment.
type mdRef struct {
	Path  string
	ID    string
	Label string
}

// mdSpec is one level-two section of a Markdown spec file.
type mdSpec struct {
	ID      string
	Content string // raw text, links verbatim
	Canon   string // text with ref links replaced by their labels
	Refs    []mdRef
}

// mdModule is one parsed Markdown spec file.
type mdModule struct {
	Module  string
	Specs   []mdSpec
	Imports []string // absolute paths
}

// mdLink is one Markdown link with its byte range in the section text.
type mdLink struct {
	Start  int
	End    int
	Label  string
	Target string
}

// parseMarkdownFile reads a Markdown spec file. The first level-one heading is
// the module name; each level-two heading starts a spec, except "Imports".
func parseMarkdownFile(path string) (mdModule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return mdModule{}, err
	}
	// Normalise line endings so a CRLF checkout hashes the same as LF,
	// matching the XML decoder's line-ending handling. Strip a UTF-8 BOM so
	// an editor that adds one does not hide the module heading.
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(text, "\n")

	moduleIdx := -1
	moduleName := ""
	inFence := false
	fence := ""
	for i, raw := range lines {
		if inFence {
			if strings.HasPrefix(strings.TrimLeft(raw, " \t"), fence) {
				inFence = false
				fence = ""
			}
			continue
		}
		if marker, ok := fenceMarker(raw); ok {
			inFence = true
			fence = marker
			continue
		}
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "# ") {
			moduleName = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			moduleIdx = i
			break
		}
	}
	if moduleIdx < 0 {
		return mdModule{}, fmt.Errorf("%s: missing level-one module heading (for example \"# auth\")", path)
	}
	if !mdNameRe.MatchString(moduleName) {
		return mdModule{}, fmt.Errorf("%s: module heading %q is not a lowercase slug (a-z, 0-9, _, -)", path, moduleName)
	}

	type section struct {
		name  string
		start int // first content line
		end   int // first line after the section
	}
	var sections []section
	inFence = false
	fence = ""
	for i := moduleIdx + 1; i < len(lines); i++ {
		raw := lines[i]
		if inFence {
			if strings.HasPrefix(strings.TrimLeft(raw, " \t"), fence) {
				inFence = false
				fence = ""
			}
			continue
		}
		if marker, ok := fenceMarker(raw); ok {
			inFence = true
			fence = marker
			continue
		}
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(line, "## "))
		if name != "Imports" && !mdNameRe.MatchString(name) {
			return mdModule{}, fmt.Errorf("%s:%d: section heading %q is not a lowercase slug (a-z, 0-9, _, -)", path, i+1, name)
		}
		if len(sections) > 0 {
			sections[len(sections)-1].end = i
		}
		sections = append(sections, section{name: name, start: i + 1})
	}
	if len(sections) > 0 {
		sections[len(sections)-1].end = len(lines)
	}

	dir := filepath.Dir(path)
	mod := mdModule{Module: moduleName}
	seen := make(map[string]bool)
	for _, sec := range sections {
		rawContent := strings.Join(lines[sec.start:sec.end], "\n")
		content := trimBlankLines(rawContent)
		baseLine := sec.start + 1 + leadingBlankLines(rawContent)
		if sec.name == "Imports" {
			links, err := extractMDLinks(content, baseLine)
			if err != nil {
				return mdModule{}, fmt.Errorf("%s: %w", path, err)
			}
			for _, link := range links {
				if strings.Contains(link.Target, "://") || strings.HasPrefix(link.Target, "#") {
					continue
				}
				if !hasSpecExtension(link.Target) {
					continue
				}
				target := stripFragment(link.Target)
				if filepath.IsAbs(target) {
					return mdModule{}, fmt.Errorf("%s: absolute import paths are not supported: %q", path, link.Target)
				}
				mod.Imports = append(mod.Imports, filepath.Clean(filepath.Join(dir, target)))
			}
			continue
		}
		if seen[sec.name] {
			return mdModule{}, fmt.Errorf("%s: duplicate spec section %q", path, sec.name)
		}
		seen[sec.name] = true
		canon, refs, err := canonicalizeMDRefs(content, dir, baseLine)
		if err != nil {
			return mdModule{}, fmt.Errorf("%s: %w", path, err)
		}
		mod.Specs = append(mod.Specs, mdSpec{ID: sec.name, Content: content, Canon: canon, Refs: refs})
	}
	return mod, nil
}

// canonicalizeMDRefs returns the hash input and the refs. A ref link becomes
// its label, the same rule the XML loader applies to <ref> elements, so a
// target rename does not invalidate the citing spec's hash.
func canonicalizeMDRefs(content, dir string, baseLine int) (string, []mdRef, error) {
	links, err := extractMDLinks(content, baseLine)
	if err != nil {
		return "", nil, err
	}
	var refs []mdRef
	var b strings.Builder
	prev := 0
	for _, link := range links {
		ref, ok := classifyMDRef(link.Target, dir)
		if !ok {
			continue
		}
		b.WriteString(content[prev:link.Start])
		b.WriteString(link.Label)
		prev = link.End
		refs = append(refs, ref)
	}
	b.WriteString(content[prev:])
	return strings.TrimSpace(b.String()), refs, nil
}

// classifyMDRef reports whether a link target names a spec. Same-file targets
// are "#id". Cross-file targets are "path.drift.md#id" or
// "path.drift.xml#id". Every other link is ordinary prose.
func classifyMDRef(target, dir string) (mdRef, bool) {
	if strings.HasPrefix(target, "#") {
		id := strings.TrimPrefix(target, "#")
		if id == "" {
			return mdRef{}, false
		}
		return mdRef{ID: id}, true
	}
	hash := strings.Index(target, "#")
	if hash < 0 || strings.Contains(target, "://") {
		return mdRef{}, false
	}
	path, id := target[:hash], target[hash+1:]
	if id == "" || !hasSpecExtension(path) {
		return mdRef{}, false
	}
	return mdRef{Path: filepath.Clean(filepath.Join(dir, path)), ID: id}, true
}

func stripFragment(target string) string {
	if hash := strings.Index(target, "#"); hash >= 0 {
		return target[:hash]
	}
	return target
}

func hasSpecExtension(target string) bool {
	path := stripFragment(target)
	return hasSuffixFold(path, ".drift.md") || hasSuffixFold(path, ".drift.xml")
}

// hasSuffixFold reports whether s ends with suffix, ignoring ASCII case.
// Windows file systems are case-insensitive, so the extension check must be
// too.
func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

// extractMDLinks finds links outside fenced code blocks, inline code spans,
// images, escaped brackets, and HTML comments. Documentation that shows link
// syntax stays prose, not an edge. Link syntax the small parser cannot read
// is an error, never silently prose.
func extractMDLinks(content string, baseLine int) ([]mdLink, error) {
	var links []mdLink
	offset := 0
	inFence := false
	fence := ""
	inComment := false
	for i, raw := range strings.SplitAfter(content, "\n") {
		lineNo := baseLine + i
		line := strings.TrimRight(raw, "\r\n")
		if inFence {
			if strings.HasPrefix(strings.TrimLeft(line, " \t"), fence) {
				inFence = false
				fence = ""
			}
			offset += len(raw)
			continue
		}
		if marker, ok := fenceMarker(line); ok {
			inFence = true
			fence = marker
			offset += len(raw)
			continue
		}
		commentAt, stillInComment := commentSpans(line, inComment)
		inComment = stillInComment
		codeSpans := mdInlineCodeRe.FindAllStringIndex(line, -1)
		var consumed [][]int
		for _, m := range mdLinkRe.FindAllStringSubmatchIndex(line, -1) {
			if insideAnySpan(m[0], codeSpans) || insideAnySpan(m[0], commentAt) {
				continue
			}
			consumed = append(consumed, []int{m[0], m[1]})
			if m[0] > 0 && (line[m[0]-1] == '!' || escapedAt(line, m[0])) {
				continue
			}
			var target string
			if m[4] != -1 {
				target = line[m[4]:m[5]]
			} else {
				target = line[m[6]:m[7]]
			}
			links = append(links, mdLink{
				Start:  offset + m[0],
				End:    offset + m[1],
				Label:  line[m[2]:m[3]],
				Target: target,
			})
		}
		if err := checkUnsupportedLinks(line, lineNo, codeSpans, commentAt, consumed); err != nil {
			return nil, err
		}
		offset += len(raw)
	}
	return links, nil
}

// checkUnsupportedLinks rejects link syntax the small parser cannot read.
// Silent data loss is worse than a rejected file: a missing edge makes drift
// report clean while a citation is gone.
func checkUnsupportedLinks(line string, lineNo int, codeSpans, commentSpans, consumed [][]int) error {
	skip := func(pos int) bool {
		return insideAnySpan(pos, codeSpans) || insideAnySpan(pos, commentSpans)
	}
	if m := mdLinkDefRe.FindStringIndex(line); m != nil && !skip(m[0]) {
		return fmt.Errorf("line %d: reference-style link definitions are not supported; use an inline link like [label](path.drift.md#id)", lineNo)
	}
	for i := 0; i+1 < len(line); i++ {
		if skip(i) {
			continue
		}
		if line[i] == ']' && line[i+1] == '[' {
			return fmt.Errorf("line %d: reference-style links are not supported; use an inline link like [label](path.drift.md#id)", lineNo)
		}
		if line[i] == ']' && line[i+1] == '(' && !insideAnySpan(i, consumed) {
			return fmt.Errorf("line %d: unsupported link syntax; use [label](path.drift.md#id) with no title and no spaces in the path", lineNo)
		}
	}
	return nil
}

// fenceMarker reports the opening fence marker when raw starts a fenced code
// block. A closing fence uses the same marker.
func fenceMarker(raw string) (string, bool) {
	trimmed := strings.TrimLeft(raw, " \t")
	switch {
	case strings.HasPrefix(trimmed, "```"):
		return "```", true
	case strings.HasPrefix(trimmed, "~~~"):
		return "~~~", true
	}
	return "", false
}

// escapedAt reports whether the character at pos is escaped by an odd number
// of backslashes.
func escapedAt(line string, pos int) bool {
	n := 0
	for i := pos - 1; i >= 0 && line[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

// commentSpans returns the HTML comment ranges on one line and the comment
// state at the end of the line. Links inside these ranges are not refs.
func commentSpans(line string, inComment bool) ([][]int, bool) {
	var spans [][]int
	pos := 0
	for pos < len(line) {
		if inComment {
			end := strings.Index(line[pos:], "-->")
			if end < 0 {
				spans = append(spans, []int{pos, len(line)})
				return spans, true
			}
			end += pos
			spans = append(spans, []int{pos, end + 3})
			pos = end + 3
			inComment = false
			continue
		}
		start := strings.Index(line[pos:], "<!--")
		if start < 0 {
			break
		}
		start += pos
		end := strings.Index(line[start+4:], "-->")
		if end < 0 {
			spans = append(spans, []int{start, len(line)})
			inComment = true
			break
		}
		end += start + 4
		spans = append(spans, []int{start, end + 3})
		pos = end + 3
	}
	return spans, inComment
}

func insideAnySpan(pos int, spans [][]int) bool {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return true
		}
	}
	return false
}

// leadingBlankLines counts the blank lines removed by trimBlankLines, so a
// parse error can name the file line instead of the section-relative line.
func leadingBlankLines(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			break
		}
		n++
	}
	return n
}

func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// readMarkdownSpecContent returns a spec section verbatim (links included).
// It matches ReadSpecContent's XML contract.
func readMarkdownSpecContent(path, specID string) (string, error) {
	parts := strings.SplitN(specID, ".", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid spec ID %q", specID)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		return "", err
	}
	for _, spec := range mod.Specs {
		if spec.ID == parts[1] {
			return spec.Content, nil
		}
	}
	return "", fmt.Errorf("spec %q not found in %s", specID, path)
}

// D! id=smdparse range-end
