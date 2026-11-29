package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseMarkdownFile_CollectsSpecsImportsRefs pins the Markdown grammar:
// module heading, spec sections, Imports links, and ref links. Catches a
// parser regression that hides specs or invents edges from ordinary links.
func TestParseMarkdownFile_CollectsSpecsImportsRefs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "drinks.drift.md")
	write := "# drinks\n\n" +
		"## Imports\n\n- [Carbonation](./carbonation.drift.md)\n\n" +
		"## soda\n\nSoda has [a sharp bite](./carbonation.drift.md#bite) and a [website](https://example.com).\n\n" +
		"Docs show `[inline](./x.drift.md#nope)` and:\n\n```markdown\n[fenced](./x.drift.md#nope)\n```\n"
	if err := os.WriteFile(path, []byte(write), 0644); err != nil {
		t.Fatal(err)
	}

	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if mod.Module != "drinks" {
		t.Fatalf("module = %q, want drinks", mod.Module)
	}
	if len(mod.Imports) != 1 || filepath.Base(mod.Imports[0]) != "carbonation.drift.md" {
		t.Fatalf("imports = %v", mod.Imports)
	}
	if len(mod.Specs) != 1 || mod.Specs[0].ID != "soda" {
		t.Fatalf("specs = %+v", mod.Specs)
	}
	if len(mod.Specs[0].Refs) != 1 {
		t.Fatalf("refs = %+v, want exactly the cross-file ref", mod.Specs[0].Refs)
	}
	if got := mod.Specs[0].Refs[0].ID; got != "bite" {
		t.Fatalf("ref ID = %q, want bite", got)
	}
	if strings.Contains(mod.Specs[0].Canon, "carbonation.drift.md#bite") {
		t.Fatalf("canonical text still contains the ref target:\n%s", mod.Specs[0].Canon)
	}
	if !strings.Contains(mod.Specs[0].Canon, "a sharp bite") {
		t.Fatalf("canonical text lost the ref label:\n%s", mod.Specs[0].Canon)
	}
}

// TestParseMarkdownFile_RefRenameKeepsHash pins that changing a ref target
// (and nothing else) leaves the citing hash input unchanged, mirroring XML
// <ref>. Catches a ref rename rippling through every citing spec.
func TestParseMarkdownFile_RefRenameKeepsHash(t *testing.T) {
	dir := t.TempDir()
	parse := func(name, target string) mdSpec {
		path := filepath.Join(dir, name)
		body := "# m\n\n## a\n\nSee [the bite](" + target + ").\n"
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		mod, err := parseMarkdownFile(path)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return mod.Specs[0]
	}
	a := parse("a.drift.md", "./carbonation.drift.md#bite")
	b := parse("b.drift.md", "./carbonation.drift.md#sharp_bite")
	if a.Canon != b.Canon {
		t.Fatalf("hash input changed on target rename:\n%q\n%q", a.Canon, b.Canon)
	}
}

// TestParseMarkdownFile_DuplicateSection_Errors pins that two specs with the
// same ID in one module fail the scan. Catches a silent overwrite.
func TestParseMarkdownFile_DuplicateSection_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("# m\n\n## a\n\nOne.\n\n## a\n\nTwo.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil {
		t.Fatal("expected duplicate section error")
	} else if !strings.Contains(err.Error(), "duplicate spec section") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestParseMarkdownFile_MissingModuleHeading_Errors pins that a file without a
// level-one heading is refused. Catches a file silently becoming module "".
func TestParseMarkdownFile_MissingModuleHeading_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("## a\n\nOne.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil {
		t.Fatal("expected missing module heading error")
	}
}

// TestReadMarkdownSpecContent_ReturnsRawSection pins that display content keeps
// links verbatim, matching the XML ReadSpecContent contract.
func TestReadMarkdownSpecContent_ReturnsRawSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	write := "# m\n\n## a\n\nSee [the bite](./c.drift.md#bite).\n"
	if err := os.WriteFile(path, []byte(write), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := readMarkdownSpecContent(path, "m.a")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(got, "(./c.drift.md#bite)") {
		t.Fatalf("raw content lost the link: %q", got)
	}
}

// TestParseMarkdownFile_CRLFMatchesLF pins that a CRLF file parses and hashes
// the same as an LF file, matching the XML loader's line-ending normalisation.
// Catches Windows checkouts producing phantom spec drift.
func TestParseMarkdownFile_CRLFMatchesLF(t *testing.T) {
	body := "# m\n\n## a\n\nOne.\nTwo.\n"
	dir := t.TempDir()
	lf := filepath.Join(dir, "lf.drift.md")
	crlf := filepath.Join(dir, "crlf.drift.md")
	if err := os.WriteFile(lf, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crlf, []byte(strings.ReplaceAll(body, "\n", "\r\n")), 0644); err != nil {
		t.Fatal(err)
	}
	gotLF, err := parseMarkdownFile(lf)
	if err != nil {
		t.Fatalf("LF parse: %v", err)
	}
	gotCRLF, err := parseMarkdownFile(crlf)
	if err != nil {
		t.Fatalf("CRLF parse: %v", err)
	}
	if gotLF.Specs[0].Canon != gotCRLF.Specs[0].Canon {
		t.Fatalf("CRLF changed the hash input:\nLF:   %q\nCRLF: %q", gotLF.Specs[0].Canon, gotCRLF.Specs[0].Canon)
	}
}

// TestParseMarkdownFile_ContentBoundaries pins what belongs to a spec section:
// deeper headings and internal blank lines stay, edge blank lines are trimmed.
// Catches a parser that cuts a spec at a "###" heading.
func TestParseMarkdownFile_ContentBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n\nFirst.\n\n### Sub\n\nSecond.\n\n\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := "First.\n\n### Sub\n\nSecond."
	if mod.Specs[0].Content != want {
		t.Fatalf("content = %q, want %q", mod.Specs[0].Content, want)
	}
}

// TestClassifyMDRef_Table pins the ref grammar: same-file, cross-file, and
// non-ref links. Catches an ordinary link becoming an edge.
func TestClassifyMDRef_Table(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		target string
		ok     bool
		path   string
		id     string
	}{
		{"#bite", true, "", "bite"},
		{"./c.drift.md#bite", true, filepath.Join(dir, "c.drift.md"), "bite"},
		{"./c.drift.xml#bite", true, filepath.Join(dir, "c.drift.xml"), "bite"},
		{"./c.md#bite", false, "", ""},
		{"./c.drift.md", false, "", ""},
		{"https://example.com#bite", false, "", ""},
		{"#", false, "", ""},
	}
	for _, c := range cases {
		ref, ok, err := classifyMDRef(c.target, dir)
		if err != nil {
			t.Fatalf("classifyMDRef(%q): %v", c.target, err)
		}
		if ok != c.ok || ref.Path != c.path || ref.ID != c.id {
			t.Errorf("classifyMDRef(%q) = (%+v, %v), want path=%q id=%q ok=%v", c.target, ref, ok, c.path, c.id, c.ok)
		}
	}
}

// TestReadSpecContent_MarkdownDispatch pins that the public ReadSpecContent
// routes .drift.md paths to the Markdown reader. Catches a suffix check that
// leaves show, diff, and list --verbose on the XML reader.
func TestReadSpecContent_MarkdownDispatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("# m\n\n## a\n\nOne.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSpecContent(path, "m.a")
	if err != nil {
		t.Fatalf("ReadSpecContent: %v", err)
	}
	if got != "One." {
		t.Fatalf("content = %q, want One.", got)
	}
	if _, err := ReadSpecContent(path, "nodot"); err == nil {
		t.Fatal("expected invalid spec ID error")
	}
	if _, err := ReadSpecContent(path, "m.missing"); err == nil {
		t.Fatal("expected missing spec error")
	}
}

// TestParseMarkdownFile_BOMAndFencedHeadings pins that a BOM is ignored and
// that headings inside fenced blocks are prose. Catches an editor BOM or a
// code example breaking the module, and a fenced "## x" inventing a spec.
func TestParseMarkdownFile_BOMAndFencedHeadings(t *testing.T) {
	t.Run("bom", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "m.drift.md")
		if err := os.WriteFile(path, []byte("\ufeff# m\n\n## a\n\nA.\n"), 0644); err != nil {
			t.Fatal(err)
		}
		mod, err := parseMarkdownFile(path)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if mod.Module != "m" || len(mod.Specs) != 1 {
			t.Fatalf("module=%q specs=%d, want m and 1", mod.Module, len(mod.Specs))
		}
	})

	t.Run("fenced", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "m.drift.md")
		body := "```markdown\n# fake\n```\n\n# m\n\n## a\n\n```markdown\n## fake\n```\n"
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		mod, err := parseMarkdownFile(path)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if mod.Module != "m" {
			t.Fatalf("module = %q, want m", mod.Module)
		}
		if len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
			t.Fatalf("specs = %+v, want only a", mod.Specs)
		}
		if !strings.Contains(mod.Specs[0].Content, "## fake") {
			t.Fatalf("fenced heading must stay in the spec text: %q", mod.Specs[0].Content)
		}
	})
}

// TestParseMarkdownFile_IgnoresImagesEscapesAndComments pins that only real
// links become refs. Catches images, escaped brackets, and HTML comments
// inventing edges.
func TestParseMarkdownFile_IgnoresImagesEscapesAndComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n" +
		"![alt](./missing.drift.md#img)\n\n" +
		"\\[x](./missing.drift.md#esc)\n\n" +
		"<!-- [y](./missing.drift.md#one) -->\n\n" +
		"<!--\n[z](./missing.drift.md#multi)\n-->\n\n" +
		"[real](./other.drift.md#ok)\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	refs := mod.Specs[0].Refs
	if len(refs) != 1 || refs[0].ID != "ok" {
		t.Fatalf("refs = %+v, want only the real link with ID ok", refs)
	}
}

// TestParseMarkdownFile_EmptySection pins that a section with no body is an
// empty spec, not an error. Catches a parser that drops empty specs.
func TestParseMarkdownFile_EmptySection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("# m\n\n## a\n\n## b\n\nB.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs) != 2 || mod.Specs[0].ID != "a" || mod.Specs[0].Content != "" {
		t.Fatalf("specs = %+v, want empty spec a and spec b", mod.Specs)
	}
}

// TestParseMarkdownFile_CommonMarkLinks pins that CommonMark link forms are
// read: reference links, titles, nested brackets, and angle destinations.
// Catches a parser that only accepts one inline shape.
func TestParseMarkdownFile_CommonMarkLinks(t *testing.T) {
	cases := []struct {
		name string
		body string
		refs int
	}{
		{"reference link", "See [b][r].\n\n[r]: ./x.drift.md#b\n", 1},
		{"collapsed reference", "See [b][].\n\n[b]: ./x.drift.md#b\n", 1},
		{"title", "See [b](./x.drift.md#b \"title\").\n", 1},
		{"nested brackets", "See [a [b]](./x.drift.md#b).\n", 1},
		{"angle destination", "See [b](<./x drift.drift.md#b>).\n", 1},
		{"bare space is not a link", "See [b](./my spec.drift.md#b).\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "m.drift.md")
			if err := os.WriteFile(path, []byte("# m\n\n## a\n\n"+c.body), 0644); err != nil {
				t.Fatal(err)
			}
			mod, err := parseMarkdownFile(path)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := len(mod.Specs[0].Refs); got != c.refs {
				t.Fatalf("refs = %d, want %d: %+v", got, c.refs, mod.Specs[0].Refs)
			}
		})
	}
}

// TestParseMarkdownFile_AngleDestination pins that a standard angle-bracket
// destination is read, including one with spaces. Catches a valid link being
// rejected or silently ignored.
func TestParseMarkdownFile_AngleDestination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\nSee [b](<./other drift.drift.md#b>).\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	refs := mod.Specs[0].Refs
	if len(refs) != 1 || refs[0].ID != "b" || !strings.HasSuffix(refs[0].Path, "other drift.drift.md") {
		t.Fatalf("refs = %+v, want one ref to the angle destination", refs)
	}
}

// TestParseMarkdownFile_SetextHeadings pins that CommonMark setext headings
// work for the module and for specs. Catches a heading rule tied to "# ".
func TestParseMarkdownFile_SetextHeadings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "m\n===\n\na\n---\n\nA.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if mod.Module != "m" || len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
		t.Fatalf("module=%q specs=%+v, want m and a", mod.Module, mod.Specs)
	}
	if mod.Specs[0].Content != "A." {
		t.Fatalf("content = %q, want A.", mod.Specs[0].Content)
	}
}

// TestParseMarkdownFile_Frontmatter pins that a leading YAML block is
// skipped. Catches a "#" comment inside frontmatter becoming the module.
func TestParseMarkdownFile_Frontmatter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "---\n# comment\ntitle: x\n---\n\n# m\n\n## a\n\nA.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if mod.Module != "m" || len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
		t.Fatalf("module=%q specs=%+v, want m and a", mod.Module, mod.Specs)
	}
}

// TestParseMarkdownFile_IgnoresCodeAndHTMLBlocks pins that headings inside
// indented code, fenced code, list items, and HTML blocks are not specs.
// Catches a flattened line scan inventing specs.
func TestParseMarkdownFile_IgnoresCodeAndHTMLBlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n" +
		"    ## indented\n\n" +
		"```markdown\n## fenced\n```\n\n" +
		"- item\n  ## listed\n\n" +
		"<pre>\n## preformatted\n</pre>\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
		t.Fatalf("specs = %+v, want only a", mod.Specs)
	}
}

// TestParseMarkdownFile_DoubleBacktickCode pins that a link inside a
// double-backtick code span is not a ref. Catches single-backtick-only
// masking.
func TestParseMarkdownFile_DoubleBacktickCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n``[x](./missing.drift.md#x)``\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs[0].Refs) != 0 {
		t.Fatalf("refs = %+v, want none", mod.Specs[0].Refs)
	}
}

// TestParseMarkdownFile_CommentInInlineCode pins that "<!--" inside a code
// span does not hide a later link. Catches a comment scan that ignores code
// spans.
func TestParseMarkdownFile_CommentInInlineCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n`<!--` See [x](./x.drift.md#id).\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs[0].Refs) != 1 || mod.Specs[0].Refs[0].ID != "id" {
		t.Fatalf("refs = %+v, want one ref with ID id", mod.Specs[0].Refs)
	}
}

// TestParseMarkdownFile_UnclosedComment_Errors pins that an unclosed HTML
// comment fails the scan. Catches a stray "<!--" hiding the rest of a file.
func TestParseMarkdownFile_UnclosedComment_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n<!--\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil || !strings.Contains(err.Error(), "unclosed HTML comment") {
		t.Fatalf("error = %v, want unclosed HTML comment", err)
	}
}

// TestParseMarkdownFile_ModuleLevelLink_Errors pins that a link to a spec
// file with no fragment is rejected. Catches a citation that silently makes
// no edge.
func TestParseMarkdownFile_ModuleLevelLink_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\nSee [x](./x.drift.md).\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil || !strings.Contains(err.Error(), "needs a #spec_id") {
		t.Fatalf("error = %v, want a #spec_id error", err)
	}
}

// TestParseMarkdownFile_HTMLAnchorIsNotARef pins that raw HTML links are not
// Drift refs. Catches a regex that reads HTML as a Markdown link.
func TestParseMarkdownFile_HTMLAnchorIsNotARef(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n<a href=\"./x.drift.md#id\">x</a>\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs[0].Refs) != 0 {
		t.Fatalf("refs = %+v, want none", mod.Specs[0].Refs)
	}
}

// TestParseMarkdownFile_SetextSectionBoundary pins that a setext spec ends
// before the next setext heading. Catches the next heading text leaking into
// the previous spec.
func TestParseMarkdownFile_SetextSectionBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "m\n===\n\na\n---\n\nFirst.\n\nb\n---\n\nSecond.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs) != 2 {
		t.Fatalf("specs = %+v, want two", mod.Specs)
	}
	if mod.Specs[0].Content != "First." || mod.Specs[1].Content != "Second." {
		t.Fatalf("contents = %q, %q", mod.Specs[0].Content, mod.Specs[1].Content)
	}
}

// TestParseMarkdownFile_MultipleH1_Errors pins that a second level-one
// heading fails the scan. Catches a file claiming two modules.
func TestParseMarkdownFile_MultipleH1_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("# m\n\n# second\n\n## a\n\nA.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil || !strings.Contains(err.Error(), "exactly one level-one heading") {
		t.Fatalf("error = %v, want multiple H1 error", err)
	}
}

// TestParseMarkdownFile_FrontmatterVariants pins TOML frontmatter, the "..."
// YAML terminator, and unterminated frontmatter. Catches a strip rule that
// only knows one form.
func TestParseMarkdownFile_FrontmatterVariants(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"toml", "+++\ntitle = \"x\"\n+++\n\n# m\n\n## a\n\nA.\n"},
		{"yaml dots", "---\ntitle: x\n...\n\n# m\n\n## a\n\nA.\n"},
		{"unterminated is prose", "---\ntitle: x\n\n# m\n\n## a\n\nA.\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "m.drift.md")
			if err := os.WriteFile(path, []byte(c.body), 0644); err != nil {
				t.Fatal(err)
			}
			mod, err := parseMarkdownFile(path)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if mod.Module != "m" {
				t.Fatalf("module = %q, want m", mod.Module)
			}
		})
	}
}

// TestParseMarkdownFile_UnclosedCommentInFence pins that a comment opener
// inside a fenced code block does not fail the scan. Catches an HTML-block
// check that ignores code fences.
func TestParseMarkdownFile_UnclosedCommentInFence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\n```\n<!--\n```\n\nA.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs) != 1 {
		t.Fatalf("specs = %+v, want one", mod.Specs)
	}
}

// TestParseMarkdownFile_ATXClosingHashes pins that "# m #" and "## a #" keep
// only the heading text. Catches the closing sequence entering a slug.
func TestParseMarkdownFile_ATXClosingHashes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	if err := os.WriteFile(path, []byte("# m #\n\n## a #\n\nA.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if mod.Module != "m" || len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
		t.Fatalf("module=%q specs=%+v, want m and a", mod.Module, mod.Specs)
	}
}

// TestParseMarkdownFile_RefCanonicalForms pins the hash input for inline,
// titled, reference, formatted, nested-parenthesis, angle, and empty-label
// links. Catches a link span that leaves the target in the hash.
func TestParseMarkdownFile_RefCanonicalForms(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"title", "See [b](./x.drift.md#b \"title\").\n"},
		{"reference", "See [b][r].\n\n[r]: ./x.drift.md#b\n"},
		{"formatted label", "See [**b**](#b).\n"},
		{"nested parentheses", "See [b](./a(b).drift.md#b).\n"},
		{"angle destination", "See [b](<./my drift.drift.md#b>).\n"},
		{"empty label", "See [](x.drift.md#b).\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "m.drift.md")
			if err := os.WriteFile(path, []byte("# m\n\n## a\n\n"+c.body), 0644); err != nil {
				t.Fatal(err)
			}
			mod, err := parseMarkdownFile(path)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			canon := mod.Specs[0].Canon
			if strings.Contains(canon, "x.drift.md") || strings.Contains(canon, "drift.drift.md") {
				t.Fatalf("canonical text still contains a target:\n%s", canon)
			}
			if len(mod.Specs[0].Refs) != 1 {
				t.Fatalf("refs = %+v, want one", mod.Specs[0].Refs)
			}
		})
	}
}

// TestReadSpecContent_EntryFile pins that the entry file's specs are readable.
// Catches a reader that only accepts module files.
func TestReadSpecContent_EntryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.drift.md")
	if err := os.WriteFile(path, []byte("# main\n\n## a\n\nOne.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSpecContent(path, "main.a")
	if err != nil {
		t.Fatalf("ReadSpecContent: %v", err)
	}
	if got != "One." {
		t.Fatalf("content = %q, want One.", got)
	}
}

// TestParseMarkdownFile_LinkSpanForms pins the link spans our canonicaliser
// must measure: code spans in labels, multi-line labels, escaped quotes,
// escaped parentheses, and parenthesised titles. Catches a span that leaves
// part of the target in the hash.
func TestParseMarkdownFile_LinkSpanForms(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"code span label", "See [`]`](./x.drift.md#b).\n"},
		{"multi-line label", "See [a\nb](./x.drift.md#b).\n"},
		{"escaped quote title", "See [b](./x.drift.md#b \"a \\\"quote\\\"\").\n"},
		{"escaped paren destination", "See [b](./a\\)b.drift.md#b).\n"},
		{"parenthesised title", "See [b](./x.drift.md#b (title)).\n"},
		{"single-quote title", "See [b](./x.drift.md#b 'title').\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "m.drift.md")
			if err := os.WriteFile(path, []byte("# m\n\n## a\n\n"+c.body), 0644); err != nil {
				t.Fatal(err)
			}
			mod, err := parseMarkdownFile(path)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if len(mod.Specs[0].Refs) != 1 {
				t.Fatalf("refs = %+v, want one", mod.Specs[0].Refs)
			}
			if strings.Contains(mod.Specs[0].Canon, ".drift.md") {
				t.Fatalf("canonical text still contains a target:\n%s", mod.Specs[0].Canon)
			}
		})
	}
}

// TestParseMarkdownFile_MultilineDefinition pins that a definition with a
// destination and title on the next lines is removed from the hash. Catches a
// span that stops at the first line.
func TestParseMarkdownFile_MultilineDefinition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\nSee [b][r].\n\n[r]:\n  ./x.drift.md#b\n  \"title\"\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs[0].Refs) != 1 {
		t.Fatalf("refs = %+v, want one", mod.Specs[0].Refs)
	}
	if strings.Contains(mod.Specs[0].Canon, "x.drift.md") || strings.Contains(mod.Specs[0].Canon, "[r]:") {
		t.Fatalf("definition left in the hash:\n%s", mod.Specs[0].Canon)
	}
}

// TestParseMarkdownFile_DefinitionInAnotherSpec pins that a definition in one
// spec is removed from that spec's hash while the usage in another spec still
// makes an edge. Catches a document-scoped definition leaking into a hash.
func TestParseMarkdownFile_DefinitionInAnotherSpec(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\nSee [b][r].\n\n## b\n\nB.\n\n[r]: #b\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs) != 2 {
		t.Fatalf("specs = %+v, want two", mod.Specs)
	}
	if len(mod.Specs[0].Refs) != 1 {
		t.Fatalf("spec a refs = %+v, want one", mod.Specs[0].Refs)
	}
	if strings.Contains(mod.Specs[1].Canon, "[r]:") {
		t.Fatalf("definition left in spec b's hash:\n%s", mod.Specs[1].Canon)
	}
}

// TestParseMarkdownFile_SetextMultilineHeading_Errors pins that a multi-line
// setext heading is recognised and rejected by the slug rule, not missed as a
// heading. Catches a content slice that starts at the wrong line.
func TestParseMarkdownFile_SetextMultilineHeading_Errors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "m\nx\n===\n\n## a\n\nA.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseMarkdownFile(path); err == nil || !strings.Contains(err.Error(), "not a lowercase slug") {
		t.Fatalf("error = %v, want a slug error", err)
	}
}

// TestParseMarkdownFile_IndentedATXHeadings pins that a heading indented by
// up to three spaces is still a heading, as CommonMark defines. Catches a
// column-zero-only rule.
func TestParseMarkdownFile_IndentedATXHeadings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "   # m\n\n  ## a\n\nA.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if mod.Module != "m" || len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
		t.Fatalf("module=%q specs=%+v, want m and a", mod.Module, mod.Specs)
	}
}

// TestParseMarkdownFile_HTMLBlockType6 pins the CommonMark boundary: a
// heading after a blank line resumes Markdown, and a heading before the blank
// line stays inside the HTML block. Catches a whole-block HTML skip.
func TestParseMarkdownFile_HTMLBlockType6(t *testing.T) {
	t.Run("blank line resumes Markdown", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "m.drift.md")
		body := "# m\n\n## a\n\n<div>\n\n## after-div\n\nA.\n"
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		mod, err := parseMarkdownFile(path)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(mod.Specs) != 2 || mod.Specs[1].ID != "after-div" {
			t.Fatalf("specs = %+v, want a and after-div", mod.Specs)
		}
	})
	t.Run("no blank line stays HTML", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "m.drift.md")
		body := "# m\n\n## a\n\n<div>\n## hidden\n\nA.\n"
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		mod, err := parseMarkdownFile(path)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if len(mod.Specs) != 1 || mod.Specs[0].ID != "a" {
			t.Fatalf("specs = %+v, want only a", mod.Specs)
		}
	})
}

// TestParseMarkdownFile_CommonMarkOnly pins that GFM extensions are off:
// strikethrough tildes stay in the label, and a bare URL is not a ref. GFM
// would strip the tildes from the label text, so this test catches it being
// enabled by accident.
func TestParseMarkdownFile_CommonMarkOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.drift.md")
	body := "# m\n\n## a\n\nSee [~~b~~](#b) and https://example.com.\n\n## b\n\nB.\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	mod, err := parseMarkdownFile(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(mod.Specs[0].Refs) != 1 {
		t.Fatalf("refs = %+v, want one (the bare URL is prose)", mod.Specs[0].Refs)
	}
	if !strings.Contains(mod.Specs[0].Canon, "~~b~~") {
		t.Fatalf("strikethrough tildes were removed from the label:\n%s", mod.Specs[0].Canon)
	}
}
