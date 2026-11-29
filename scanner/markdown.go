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

	// mdLinkRe matches one inline Markdown link. Titles and nested brackets
	// are not supported; see scanner.markdown_limits.
	mdLinkRe = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)

	// mdInlineCodeRe matches a single-backtick inline code span.
	mdInlineCodeRe = regexp.MustCompile("`[^`]*`")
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
	// matching the XML decoder's line-ending handling.
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	moduleIdx := -1
	moduleName := ""
	for i, raw := range lines {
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
	for i := moduleIdx + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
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
		content := trimBlankLines(strings.Join(lines[sec.start:sec.end], "\n"))
		if sec.name == "Imports" {
			for _, link := range extractMDLinks(content) {
				if strings.Contains(link.Target, "://") || strings.HasPrefix(link.Target, "#") {
					continue
				}
				if !hasSpecExtension(link.Target) {
					continue
				}
				mod.Imports = append(mod.Imports, filepath.Clean(filepath.Join(dir, link.Target)))
			}
			continue
		}
		if seen[sec.name] {
			return mdModule{}, fmt.Errorf("%s: duplicate spec section %q", path, sec.name)
		}
		seen[sec.name] = true
		canon, refs := canonicalizeMDRefs(content, dir)
		mod.Specs = append(mod.Specs, mdSpec{ID: sec.name, Content: content, Canon: canon, Refs: refs})
	}
	return mod, nil
}

// canonicalizeMDRefs returns the hash input and the refs. A ref link becomes
// its label, the same rule the XML loader applies to <ref> elements, so a
// target rename does not invalidate the citing spec's hash.
func canonicalizeMDRefs(content, dir string) (string, []mdRef) {
	links := extractMDLinks(content)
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
	return strings.TrimSpace(b.String()), refs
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

func hasSpecExtension(target string) bool {
	path := target
	if hash := strings.Index(path, "#"); hash >= 0 {
		path = path[:hash]
	}
	return strings.HasSuffix(path, ".drift.md") || strings.HasSuffix(path, ".drift.xml")
}

// extractMDLinks finds links outside fenced code blocks and inline code
// spans. Documentation that shows link syntax stays prose, not an edge.
func extractMDLinks(content string) []mdLink {
	var links []mdLink
	offset := 0
	inFence := false
	fence := ""
	for _, raw := range strings.SplitAfter(content, "\n") {
		line := strings.TrimRight(raw, "\r\n")
		trimmed := strings.TrimLeft(line, " \t")
		if !inFence && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			inFence = true
			fence = trimmed[:3]
			offset += len(raw)
			continue
		}
		if inFence {
			if strings.HasPrefix(trimmed, fence) {
				inFence = false
				fence = ""
			}
			offset += len(raw)
			continue
		}
		codeSpans := mdInlineCodeRe.FindAllStringIndex(line, -1)
		for _, m := range mdLinkRe.FindAllStringSubmatchIndex(line, -1) {
			if insideAnySpan(m[0], codeSpans) {
				continue
			}
			links = append(links, mdLink{
				Start:  offset + m[0],
				End:    offset + m[1],
				Label:  line[m[2]:m[3]],
				Target: line[m[4]:m[5]],
			})
		}
		offset += len(raw)
	}
	return links
}

func insideAnySpan(pos int, spans [][]int) bool {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return true
		}
	}
	return false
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
