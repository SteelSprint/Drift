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
	a, _ := canonicalizeMDRefs("See [the bite](./carbonation.drift.md#bite).", "/tmp")
	b, _ := canonicalizeMDRefs("See [the bite](./carbonation.drift.md#sharp_bite).", "/tmp")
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
