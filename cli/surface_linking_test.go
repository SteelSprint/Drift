package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/scanner"
)

// These tests guard that a user-facing surface is inside a marker linked to a
// spec, so editing the surface (or its spec) opens a closure. Before the fix,
// the help text, the command Meta, the completion scripts, and the docs index
// were unmarked: editing them opened no closure.

func surfaceMarkers(t *testing.T, path string) []scanner.DeclaredMarker {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	markers, err := scanner.ParseDeclarations(path, data)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return markers
}

func linksSpec(markers []scanner.DeclaredMarker, spec string) bool {
	for _, m := range markers {
		for _, s := range m.Specs {
			if s == spec {
				return true
			}
		}
	}
	return false
}

func markerCovers(markers []scanner.DeclaredMarker, line int) bool {
	for _, m := range markers {
		if m.StartLine <= line && line <= m.EndLine {
			return true
		}
	}
	return false
}

func lineOf(t *testing.T, path, needle string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for i, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	t.Fatalf("%s: no line contains %q", path, needle)
	return 0
}

// TestLinking_HelpText: cli/help.txt must be inside a marker linked to cli.help.
func TestLinking_HelpText(t *testing.T) {
	m := surfaceMarkers(t, "help.txt")
	if !linksSpec(m, "cli.help") {
		t.Fatalf("cli/help.txt has no marker linked to cli.help; editing the help text opens no closure")
	}
}

// TestLinking_CommandMeta: each command's Meta() (its --help text) must be
// inside a marker linked to cli.command_meta.
func TestLinking_CommandMeta(t *testing.T) {
	files, err := filepath.Glob("commands/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		m := surfaceMarkers(t, f)
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(data), "\n") {
			if !strings.Contains(l, ") Meta() Meta {") {
				continue
			}
			if !markerCovers(m, i+1) {
				t.Errorf("%s:%d: Meta() is outside every marker; editing --help opens no closure", f, i+1)
			}
		}
	}
}

// TestLinking_CompletionScripts: the shell registration scripts must be inside
// a marker linked to cli.completion_command.
func TestLinking_CompletionScripts(t *testing.T) {
	path := "commands/completion.go"
	m := surfaceMarkers(t, path)
	if !linksSpec(m, "cli.completion_command") {
		t.Fatalf("%s has no marker linked to cli.completion_command", path)
	}
	for _, needle := range []string{"var completionScripts", `"powershell":`} {
		if !markerCovers(m, lineOf(t, path, needle)) {
			t.Errorf("%s: %q is outside the marker; editing the script opens no closure", path, needle)
		}
	}
}

// TestLinking_DocsIndex: docs/index.md (the chapter list) must be inside a
// marker linked to docs.index.
func TestLinking_DocsIndex(t *testing.T) {
	m := surfaceMarkers(t, "../docs/index.md")
	if !linksSpec(m, "docs.index") {
		t.Fatalf("docs/index.md has no marker linked to docs.index; editing the list opens no closure")
	}
}

// TestLinking_DocsChapters: every docs chapter must be fully inside a marker
// linked to its docs.chapter_* spec, including the title and the top
// navigation line.
func TestLinking_DocsChapters(t *testing.T) {
	files, err := filepath.Glob("../docs/0*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 9 {
		t.Fatalf("want at least 9 chapters, found %d", len(files))
	}
	for _, f := range files {
		m := surfaceMarkers(t, f)
		linked := false
		for _, mk := range m {
			for _, s := range mk.Specs {
				if strings.HasPrefix(s, "docs.chapter_") {
					linked = true
				}
			}
		}
		if !linked {
			t.Errorf("%s: no marker links a docs.chapter_* spec", f)
		}
		if !markerCovers(m, 1) {
			t.Errorf("%s: line 1 (the title) is outside every marker; editing the intro opens no closure", f)
		}
	}
}

// TestLinking_MigrateGuide: docs/migrate-from-1.6.x-to-2.0.0.md must be inside
// a marker linked to docs.migrate_guide.
func TestLinking_MigrateGuide(t *testing.T) {
	m := surfaceMarkers(t, "../docs/migrate-from-1.6.x-to-2.0.0.md")
	if !linksSpec(m, "docs.migrate_guide") {
		t.Fatalf("the migration guide has no marker linked to docs.migrate_guide")
	}
	if !markerCovers(m, 1) {
		t.Fatalf("the migration guide's line 1 is outside every marker")
	}
}
