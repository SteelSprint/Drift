package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMD(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func hasEdge(result ScanResult, from, to string) bool {
	for _, e := range result.Edges {
		if e.From == from && e.To == to {
			return true
		}
	}
	return false
}

// TestFileScanner_MarkdownSameFileRefAndDedupe pins that "#id" refs resolve to
// the current module and duplicate links make one edge. Catches same-file refs
// silently vanishing or doubling.
func TestFileScanner_MarkdownSameFileRefAndDedupe(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nSee [b](#b) and [b again](#b).\n\n## b\n\nB.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !hasEdge(result, "m.a", "m.b") {
		t.Fatalf("missing same-file edge m.a → m.b:\n%+v", result.Edges)
	}
	if n := len(result.Edges); n != 1 {
		t.Fatalf("edges = %d, want 1 (duplicate refs must dedupe):\n%+v", n, result.Edges)
	}
}

// TestFileScanner_MarkdownRefOutsideGraphIsUnqualified pins that a ref to an
// unimported file keeps an unqualified target, so drift reports a broken edge
// instead of hiding it.
func TestFileScanner_MarkdownRefOutsideGraphIsUnqualified(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nSee [x](./missing.drift.md#x).\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !hasEdge(result, "m.a", "x") {
		t.Fatalf("missing unqualified broken-edge target x:\n%+v", result.Edges)
	}
}

// TestFileScanner_MarkdownDuplicateModule_Errors pins that two Markdown files
// cannot claim one module name. Catches a silent overwrite of spec IDs.
func TestFileScanner_MarkdownDuplicateModule_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [A](./a.drift.md)\n- [B](./b.drift.md)\n")
	writeMD(t, dir, "a.drift.md", "# same\n\n## a\n\nA.\n")
	writeMD(t, dir, "b.drift.md", "# same\n\n## b\n\nB.\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "duplicate module name") {
		t.Fatalf("error = %v, want duplicate module name", err)
	}
}

// TestFileScanner_MarkdownMissingImport_Errors pins the missing-import failure.
// Catches a broken import chain that scans a partial graph silently.
func TestFileScanner_MarkdownMissingImport_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [Missing](./missing.drift.md)\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "import path not found") {
		t.Fatalf("error = %v, want import path not found", err)
	}
}

// TestFileScanner_MarkdownEntryHeading_Errors pins that the entry file must
// name module main. Catches a file whose heading silently renames the graph.
func TestFileScanner_MarkdownEntryHeading_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# notmain\n\n## a\n\nA.\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "# main") {
		t.Fatalf("error = %v, want entry heading error", err)
	}
}

// TestFileScanner_MarkdownSpecFileNotMarkerScanned pins that a .drift.md file
// is a spec host, not a marker host, and is still reported as unimported.
// Catches example marker syntax in a spec becoming a real marker.
func TestFileScanner_MarkdownSpecFileNotMarkerScanned(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n")
	writeMD(t, dir, "extra.drift.md", "# extra\n\n## a\n\nExample:\n\n// D! id=oops range-start\n// D! id=oops range-end\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, m := range result.Markers {
		if m.ID == "oops" {
			t.Fatalf("marker found inside a spec file: %+v", m)
		}
	}
	if len(result.UnimportedSpecFiles) != 1 || result.UnimportedSpecFiles[0] != "extra.drift.md" {
		t.Fatalf("unimported = %v, want [extra.drift.md]", result.UnimportedSpecFiles)
	}
	for _, f := range result.FilesWalked {
		if strings.HasSuffix(f, ".drift.md") {
			t.Fatalf("spec file appeared in FilesWalked: %s", f)
		}
	}
}

// TestFileScanner_MarkdownImportCycle_Errors pins cycle detection on the
// Markdown import path. Catches a loop that never finishes.
func TestFileScanner_MarkdownImportCycle_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [A](./a.drift.md)\n")
	writeMD(t, dir, "a.drift.md", "# a\n\n## Imports\n\n- [B](./b.drift.md)\n\n## one\n\nA.\n")
	writeMD(t, dir, "b.drift.md", "# b\n\n## Imports\n\n- [A](./a.drift.md)\n\n## two\n\nB.\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "cycle detected") {
		t.Fatalf("error = %v, want cycle detected", err)
	}
}

// TestFileScanner_NoEntryFile_Errors pins the missing-entry error. Catches a
// scan of an empty graph that reports clean.
func TestFileScanner_NoEntryFile_Errors(t *testing.T) {
	_, err := NewFileScanner(t.TempDir()).Scan()
	if err == nil || !strings.Contains(err.Error(), "main.drift.xml or main.drift.md not found") {
		t.Fatalf("error = %v, want missing entry error", err)
	}
}

// TestFileScanner_MarkdownUppercaseExtension pins that the extension check
// ignores case, as Windows file systems do. Catches a Windows checkout whose
// spec file is parsed as XML.
func TestFileScanner_MarkdownUppercaseExtension(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./M.DRIFT.MD)\n")
	writeMD(t, dir, "M.DRIFT.MD", "# m\n\n## a\n\nA.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 || result.Specs[0].ID != "m.a" {
		t.Fatalf("specs = %+v, want m.a", result.Specs)
	}
}

// TestFileScanner_MarkdownImportWithFragment pins that a fragment on an
// Imports link does not stop the file from loading. Catches a copy-pasted
// spec link that is meant as an import.
func TestFileScanner_MarkdownImportWithFragment(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md#a)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 || result.Specs[0].ID != "m.a" {
		t.Fatalf("specs = %+v, want m.a", result.Specs)
	}
}

// TestFileScanner_MarkdownIgnoredSpecFileNotReported pins that drift.ignore
// hides an unimported spec file from the walk and the warning list. Catches a
// warning for a file the user chose to ignore.
func TestFileScanner_MarkdownIgnoredSpecFileNotReported(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n")
	writeMD(t, dir, "extra.drift.md", "# extra\n\n## x\n\nX.\n")
	if err := os.WriteFile(filepath.Join(dir, "drift.ignore"), []byte("extra.drift.md\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.UnimportedSpecFiles) != 0 {
		t.Fatalf("unimported = %v, want none", result.UnimportedSpecFiles)
	}
	for _, f := range result.FilesWalked {
		if f == "extra.drift.md" {
			t.Fatalf("ignored spec file appeared in FilesWalked")
		}
	}
}

// TestFileScanner_MarkdownSymlinkedSpecFile pins that a symlinked spec file
// loads. Catches a path check that rejects links.
func TestFileScanner_MarkdownSymlinkedSpecFile(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./link.drift.md)\n")
	writeMD(t, dir, "real.drift.md", "# m\n\n## a\n\nA.\n")
	if err := os.Symlink("real.drift.md", filepath.Join(dir, "link.drift.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 || result.Specs[0].ID != "m.a" {
		t.Fatalf("specs = %+v, want m.a", result.Specs)
	}
}

// TestFileScanner_MarkdownSymlinkLoop_Errors pins that a symlink loop fails
// instead of scanning forever. Catches an import walk that follows links
// without a visited set.
func TestFileScanner_MarkdownSymlinkLoop_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [A](./a.drift.md)\n")
	if err := os.Symlink("b.drift.md", filepath.Join(dir, "a.drift.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("a.drift.md", filepath.Join(dir, "b.drift.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := NewFileScanner(dir).Scan(); err == nil {
		t.Fatal("expected an error for a symlink loop")
	}
}

// TestFileScanner_MarkdownAbsoluteImport_Errors pins that an absolute import
// path is rejected. Catches a path that silently resolves to the wrong file.
func TestFileScanner_MarkdownAbsoluteImport_Errors(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.ToSlash(filepath.Join(t.TempDir(), "missing.drift.md"))
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M]("+abs+")\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "absolute import paths are not supported") {
		t.Fatalf("error = %v, want absolute import error", err)
	}
}

// TestFileScanner_MarkdownPercentEncodedImport pins that a percent-encoded
// path loads the file it names. Catches a literal %20 lookup.
func TestFileScanner_MarkdownPercentEncodedImport(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./my%20spec.drift.md)\n")
	writeMD(t, dir, "my spec.drift.md", "# m\n\n## a\n\nA.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 || result.Specs[0].ID != "m.a" {
		t.Fatalf("specs = %+v, want m.a", result.Specs)
	}
}

// TestFileScanner_MarkdownAngleImport pins that an angle-bracket import
// destination with spaces loads. Catches a path split at the first space.
func TestFileScanner_MarkdownAngleImport(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](<./my spec.drift.md>)\n")
	writeMD(t, dir, "my spec.drift.md", "# m\n\n## a\n\nA.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 || result.Specs[0].ID != "m.a" {
		t.Fatalf("specs = %+v, want m.a", result.Specs)
	}
}

// TestFileScanner_MarkdownInvalidPercentImport_Errors pins the bad-escape
// error. Catches a malformed path being silently skipped.
func TestFileScanner_MarkdownInvalidPercentImport_Errors(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m%zz.drift.md)\n")

	_, err := NewFileScanner(dir).Scan()
	if err == nil || !strings.Contains(err.Error(), "invalid percent-encoding") {
		t.Fatalf("error = %v, want invalid percent-encoding", err)
	}
}

// TestFileScanner_MarkdownDuplicateImport pins that importing one file twice
// loads it once. Catches a duplicate module error from a harmless double
// import.
func TestFileScanner_MarkdownDuplicateImport(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n- [Again](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.Specs) != 1 {
		t.Fatalf("specs = %+v, want one", result.Specs)
	}
}

// TestFileScanner_MarkdownRefInList pins that a link in a list item still
// makes a spec edge. Catches line assignment that only reads paragraphs.
func TestFileScanner_MarkdownRefInList(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\n- [b](#b)\n\n## b\n\nB.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !hasEdge(result, "m.a", "m.b") {
		t.Fatalf("missing list ref edge:\n%+v", result.Edges)
	}
}

// TestFileScanner_MarkdownRefInBlockquote pins that a link inside a blockquote
// still makes a spec edge. Catches line assignment tied to top-level paragraphs.
func TestFileScanner_MarkdownRefInBlockquote(t *testing.T) {
	dir := t.TempDir()
	writeMD(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	writeMD(t, dir, "m.drift.md", "# m\n\n## a\n\n> See [b](#b).\n\n## b\n\nB.\n")

	result, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !hasEdge(result, "m.a", "m.b") {
		t.Fatalf("missing blockquote ref edge:\n%+v", result.Edges)
	}
}
