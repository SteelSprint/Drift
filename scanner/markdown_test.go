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

// TestCanonicalizeMDRefs_TargetRenameKeepsHash pins that changing a ref target
// (and nothing else) leaves the citing hash unchanged, mirroring XML <ref>.
// Catches a ref rename rippling through every citing spec.
func TestCanonicalizeMDRefs_TargetRenameKeepsHash(t *testing.T) {
	a, _, _ := canonicalizeMDRefs("See [the bite](./carbonation.drift.md#bite).", "/tmp", 1)
	b, _, _ := canonicalizeMDRefs("See [the bite](./carbonation.drift.md#sharp_bite).", "/tmp", 1)
	if a != b {
		t.Fatalf("hash input changed on target rename:\n%q\n%q", a, b)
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
	cases := []struct {
		target string
		ok     bool
		path   string
		id     string
	}{
		{"#bite", true, "", "bite"},
		{"./c.drift.md#bite", true, "/tmp/c.drift.md", "bite"},
		{"./c.drift.xml#bite", true, "/tmp/c.drift.xml", "bite"},
		{"./c.md#bite", false, "", ""},
		{"./c.drift.md", false, "", ""},
		{"https://example.com#bite", false, "", ""},
		{"#", false, "", ""},
	}
	for _, c := range cases {
		ref, ok := classifyMDRef(c.target, "/tmp")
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

// TestParseMarkdownFile_UnsupportedLinkSyntax_Errors pins the loud-failure
// rule. A link form the small parser cannot read must fail the scan, because a
// silent miss would drop a citation and still report clean.
func TestParseMarkdownFile_UnsupportedLinkSyntax_Errors(t *testing.T) {
	cases := map[string]string{
		"reference link":  "See [b][r].\n",
		"link definition": "[b]: ./x.drift.md#b\n",
		"title":           "See [b](./x.drift.md#b \"title\").\n",
		"space in path":   "See [b](./my spec.drift.md#b).\n",
		"nested brackets": "See [a [b]](./x.drift.md#b).\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "m.drift.md")
			if err := os.WriteFile(path, []byte("# m\n\n## a\n\n"+body), 0644); err != nil {
				t.Fatal(err)
			}
			_, err := parseMarkdownFile(path)
			if err == nil {
				t.Fatal("expected an unsupported-link error")
			}
			want := "not supported"
			if strings.Contains(err.Error(), "unsupported link syntax") {
				want = "unsupported link syntax"
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want a message containing %q", err, want)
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
