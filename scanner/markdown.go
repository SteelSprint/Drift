package scanner

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
)

// Markdown spec files are CommonMark documents. Drift adds conventions, not
// syntax: the first top-level level-one heading names the module, top-level
// level-two headings start specs, an "Imports" section lists spec files, and
// a link to a spec section is a ref.
//
// d~start(+smdparse, :markdown.commonmark_only, :markdown.content_read, :markdown.module_file, :markdown.ref_link, :markdown.spec_section)

var (
	// mdNameRe is the slug grammar for module and spec section names. It keeps
	// heading anchors (GitHub lowercases and hyphenates) identical to the ID.
	mdNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
)

// mdRef is one spec reference. Path is empty for a same-file ref.
type mdRef struct {
	Path  string
	ID    string
	Label string
}

// mdSpec is one top-level level-two section of a Markdown spec file.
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

// sourceIndex maps byte offsets to zero-based line numbers.
type sourceIndex struct {
	starts []int
}

func newSourceIndex(src []byte) *sourceIndex {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return &sourceIndex{starts: starts}
}

func (ix *sourceIndex) lineOf(pos int) int {
	if pos < 0 {
		return 0
	}
	return sort.Search(len(ix.starts), func(i int) bool { return ix.starts[i] > pos }) - 1
}

func (ix *sourceIndex) lineStart(line int) int {
	if line < 0 {
		return 0
	}
	if line >= len(ix.starts) {
		return ix.starts[len(ix.starts)-1]
	}
	return ix.starts[line]
}

func (ix *sourceIndex) lineCount() int { return len(ix.starts) }

type headingInfo struct {
	level        int
	kind         ast.HeadingKind
	text         string
	line         int
	contentStart int
}

type section struct {
	name         string
	headingLine  int
	contentStart int
	contentEnd   int
}

type linkInfo struct {
	pos   int
	end   int
	line  int
	dest  string
	label string
}

// parseMarkdownFile parses one CommonMark spec file. The first top-level
// level-one heading is the module; each top-level level-two heading starts a
// spec, except "Imports".
func parseMarkdownFile(path string) (mdModule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return mdModule{}, err
	}
	text := stripFrontmatter(normalizeMarkdown(string(data)))
	src := []byte(text)
	ix := newSourceIndex(src)
	// CommonMark only. GFM adds tables, strikethrough, task lists, and link
	// autolinking; none of them change Drift's specs, refs, or hashes. See
	// scanner.markdown_commonmark_only.
	doc := parser.New().Parse(src)

	err = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		block, ok := node.(*ast.HTMLBlock)
		if !ok || block.HTMLBlockKind != ast.HTMLBlockKind2 {
			return ast.WalkContinue, nil
		}
		pos := block.Pos()
		if pos >= 0 && !strings.Contains(string(src[pos:]), "-->") {
			return ast.WalkStop, fmt.Errorf("%s:%d: unclosed HTML comment", path, ix.lineOf(pos)+1)
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return mdModule{}, err
	}

	var headings []headingInfo
	for node := range doc.Children() {
		heading, ok := node.(*ast.Heading)
		if !ok {
			continue
		}
		text := nodeText(heading, src)
		pos := heading.Pos()
		if pos < 0 {
			return mdModule{}, fmt.Errorf("%s: heading has no source position", path)
		}
		endPos := pos
		if segs := heading.Source(); len(segs) > 0 {
			last := segs[len(segs)-1]
			endPos = last.Stop - 1
			if endPos < last.Start {
				endPos = last.Start
			}
		}
		contentStart := ix.lineOf(endPos) + 1
		if heading.HeadingKind == ast.HeadingKindSetext {
			contentStart++ // skip the underline
		}
		if contentStart > ix.lineCount() {
			contentStart = ix.lineCount()
		}
		headings = append(headings, headingInfo{
			level:        heading.Level,
			kind:         heading.HeadingKind,
			text:         text,
			line:         ix.lineOf(pos),
			contentStart: contentStart,
		})
	}

	var module *headingInfo
	for i := range headings {
		if headings[i].level != 1 {
			continue
		}
		if module != nil {
			return mdModule{}, fmt.Errorf("%s:%d: a spec file must have exactly one level-one heading", path, headings[i].line+1)
		}
		module = &headings[i]
	}
	if module == nil {
		return mdModule{}, fmt.Errorf("%s: missing level-one module heading (for example \"# auth\")", path)
	}
	if !mdNameRe.MatchString(module.text) {
		return mdModule{}, fmt.Errorf("%s:%d: module heading %q is not a lowercase slug (a-z, 0-9, _, -)", path, module.line+1, module.text)
	}

	var sections []section
	for i := range headings {
		if headings[i].level != 2 {
			continue
		}
		name := headings[i].text
		if name != "Imports" && !mdNameRe.MatchString(name) {
			return mdModule{}, fmt.Errorf("%s:%d: section heading %q is not a lowercase slug (a-z, 0-9, _, -)", path, headings[i].line+1, name)
		}
		sections = append(sections, section{
			name:         name,
			headingLine:  headings[i].line,
			contentStart: headings[i].contentStart,
			contentEnd:   ix.lineCount(),
		})
	}
	for i := range sections {
		if i+1 < len(sections) {
			sections[i].contentEnd = sections[i+1].headingLine
		}
	}

	dir := filepath.Dir(path)
	mod := mdModule{Module: module.text}
	seen := make(map[string]bool)

	var links []linkInfo
	var definitions []sourceSpan
	err = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if def, ok := node.(*ast.LinkReferenceDefinition); ok {
			start := def.Pos()
			end := start
			indices := append(def.Label.Indices(), def.Destination.Index())
			indices = append(indices, def.Title.Indices()...)
			for _, idx := range indices {
				if idx.Stop > end {
					end = idx.Stop
				}
			}
			if nl := bytes.IndexByte(src[end:], '\n'); nl >= 0 {
				end += nl + 1
			} else {
				end = len(src)
			}
			if start >= 0 && end > start {
				definitions = append(definitions, sourceSpan{start: start, end: end})
			}
			return ast.WalkContinue, nil
		}
		link, ok := node.(*ast.Link)
		if !ok {
			return ast.WalkContinue, nil
		}
		pos := link.Pos()
		if pos < 0 {
			return ast.WalkContinue, nil
		}
		end, ok := linkExtent(src, pos)
		if !ok {
			return ast.WalkStop, fmt.Errorf("%s: cannot find the end of a link at byte %d", path, pos)
		}
		links = append(links, linkInfo{
			pos:   pos,
			end:   end,
			line:  ix.lineOf(pos),
			dest:  link.Destination.Value(src),
			label: nodeText(link, src),
		})
		return ast.WalkContinue, nil
	})
	if err != nil {
		return mdModule{}, err
	}
	sort.Slice(links, func(i, j int) bool { return links[i].pos < links[j].pos })

	for i := range sections {
		sec := &sections[i]
		rawStart := ix.lineStart(sec.contentStart)
		rawEnd := ix.lineStart(sec.contentEnd)
		raw := string(src[rawStart:rawEnd])

		var refs []mdRef
		var refLinks []linkInfo
		for _, link := range links {
			if link.line < sec.contentStart || link.line >= sec.contentEnd {
				continue
			}
			if sec.name == "Imports" {
				importPath, err := markdownImportPath(link.dest)
				if err != nil {
					return mdModule{}, fmt.Errorf("%s:%d: %w", path, link.line+1, err)
				}
				if importPath != "" {
					mod.Imports = append(mod.Imports, filepath.Clean(filepath.Join(dir, importPath)))
				}
				continue
			}
			if !strings.Contains(link.dest, "://") && !strings.HasPrefix(link.dest, "mailto:") &&
				hasSpecExtension(stripFragment(link.dest)) && !strings.Contains(link.dest, "#") {
				return mdModule{}, fmt.Errorf("%s:%d: a link to a spec file needs a #spec_id target: %q", path, link.line+1, link.dest)
			}
			ref, ok, err := classifyMDRef(link.dest, dir)
			if err != nil {
				return mdModule{}, fmt.Errorf("%s:%d: %w", path, link.line+1, err)
			}
			if !ok {
				continue
			}
			refs = append(refs, ref)
			refLinks = append(refLinks, link)
		}

		if sec.name == "Imports" {
			continue
		}
		if seen[sec.name] {
			return mdModule{}, fmt.Errorf("%s: duplicate spec section %q", path, sec.name)
		}
		seen[sec.name] = true

		canon := canonicalizeSection(raw, rawStart, refLinks, definitions, src)
		mod.Specs = append(mod.Specs, mdSpec{
			ID:      sec.name,
			Content: trimBlankLines(raw),
			Canon:   canon,
			Refs:    refs,
		})
	}
	return mod, nil
}

type sourceSpan struct {
	start int
	end   int
}

type sourceEdit struct {
	start int
	end   int
	text  string
}

// canonicalizeSection replaces each ref link with its visible label and drops
// link reference definitions. Link syntax and targets are not prose, so
// renaming a target does not change the citing spec's hash.
func canonicalizeSection(raw string, rawStart int, refs []linkInfo, definitions []sourceSpan, src []byte) string {
	var edits []sourceEdit
	for _, ref := range refs {
		start := ref.pos - rawStart
		end := ref.end - rawStart
		if start < 0 || end > len(raw) || start >= end {
			continue
		}
		edits = append(edits, sourceEdit{start: start, end: end, text: ref.label})
	}
	for _, def := range definitions {
		start := def.start - rawStart
		end := def.end - rawStart
		if start < 0 || end > len(raw) || start >= end {
			continue
		}
		edits = append(edits, sourceEdit{start: start, end: end})
	}
	if len(edits) == 0 {
		return strings.TrimSpace(raw)
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b strings.Builder
	prev := 0
	for _, edit := range edits {
		if edit.start < prev {
			continue
		}
		b.WriteString(raw[prev:edit.start])
		b.WriteString(edit.text)
		prev = edit.end
	}
	b.WriteString(raw[prev:])
	return strings.TrimSpace(b.String())
}

// markdownImportPath returns the imported file path, or "" when the link is
// not an import (absolute URL, same-file anchor, or non-spec file).
func markdownImportPath(dest string) (string, error) {
	if strings.Contains(dest, "://") || strings.HasPrefix(dest, "#") {
		return "", nil
	}
	path := stripFragment(dest)
	if !hasSpecExtension(path) {
		return "", nil
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return "", fmt.Errorf("invalid percent-encoding in import %q: %w", dest, err)
	}
	if filepath.IsAbs(decoded) {
		return "", fmt.Errorf("absolute import paths are not supported: %q", dest)
	}
	return decoded, nil
}

// nodeText returns the visible text of a node.
func nodeText(node ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			b.WriteString(v.Value.Value(src))
			if v.SoftLineBreak() || v.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.CodeSpan:
			b.WriteString(v.Value.Value(src))
		case *ast.AutoLink:
			b.WriteString(v.Label.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// linkExtent returns the byte offset just past a valid link that starts at
// start. Goldmark has already validated the syntax; this scan only measures
// the source span so the canonical text can replace the whole link.
func linkExtent(src []byte, start int) (int, bool) {
	if start < 0 || start >= len(src) || src[start] != '[' {
		return 0, false
	}
	i := start
	depth := 0
	for i < len(src) {
		switch src[i] {
		case '\\':
			i += 2
			continue
		case '`':
			i = skipCodeSpan(src, i)
			continue
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				i++
				goto afterLabel
			}
		}
		i++
	}
	return 0, false

afterLabel:
	if i < len(src) && src[i] == '(' {
		i++
		depth = 1
		for i < len(src) {
			switch src[i] {
			case '\\':
				i += 2
				continue
			case '<':
				i++
				for i < len(src) && src[i] != '>' {
					if src[i] == '\\' {
						i++
					}
					i++
				}
				if i < len(src) {
					i++
				}
				continue
			case '"', '\'':
				quote := src[i]
				i++
				for i < len(src) {
					if src[i] == '\\' {
						i += 2
						continue
					}
					if src[i] == quote {
						i++
						break
					}
					i++
				}
				continue
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return i + 1, true
				}
			}
			i++
		}
		return 0, false
	}
	if i < len(src) && src[i] == '[' {
		i++
		for i < len(src) {
			if src[i] == '\\' {
				i += 2
				continue
			}
			if src[i] == ']' {
				return i + 1, true
			}
			i++
		}
		return 0, false
	}
	return i, true
}

// skipCodeSpan returns the offset after a backtick code span starting at i.
func skipCodeSpan(src []byte, i int) int {
	run := 0
	for i+run < len(src) && src[i+run] == '`' {
		run++
	}
	j := i + run
	for j < len(src) {
		if src[j] != '`' {
			j++
			continue
		}
		n := 0
		for j+n < len(src) && src[j+n] == '`' {
			n++
		}
		if n == run {
			return j + n
		}
		j += n
	}
	return i + run
}

// classifyMDRef reports whether a link target names a spec. Same-file targets
// are "#id". Cross-file targets are "path.drift.md#id" or
// "path.drift.xml#id". Every other link is ordinary prose.
func classifyMDRef(target, dir string) (mdRef, bool, error) {
	if strings.HasPrefix(target, "#") {
		id := strings.TrimPrefix(target, "#")
		if id == "" {
			return mdRef{}, false, nil
		}
		return mdRef{ID: id}, true, nil
	}
	hash := strings.Index(target, "#")
	if hash < 0 || strings.Contains(target, "://") {
		return mdRef{}, false, nil
	}
	path, id := target[:hash], target[hash+1:]
	if id == "" || !hasSpecExtension(path) {
		return mdRef{}, false, nil
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return mdRef{}, false, fmt.Errorf("invalid percent-encoding in link target %q: %w", target, err)
	}
	return mdRef{Path: filepath.Clean(filepath.Join(dir, decoded)), ID: id}, true, nil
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

// stripFrontmatter removes a leading YAML (---) or TOML (+++) block. CommonMark
// has no frontmatter, so this is a Drift convention.
func stripFrontmatter(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 0 {
		return s
	}
	open := strings.TrimSpace(lines[0])
	if open != "---" && open != "+++" {
		return s
	}
	for i := 1; i < len(lines); i++ {
		close := strings.TrimSpace(lines[i])
		if close == open || (open == "---" && close == "...") {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return s
}

// normalizeMarkdown normalises line endings and removes a UTF-8 BOM so a CRLF
// checkout or an editor BOM does not change the graph.
func normalizeMarkdown(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimPrefix(s, "\ufeff")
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

// d~end(+smdparse)
