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
