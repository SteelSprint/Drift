package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Tests for ReadMarkerContent (scanner.marker_content_read). It reads the
// region text by the 2.0 hash rule, so it must agree with the scanner.

func writeSample(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.go")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readContent(t *testing.T, path string, start, end int) string {
	t.Helper()
	got, err := ReadMarkerContent(path, start, end)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestReadMarkerContent_R1HalfOpen pins R1: the lines [startLine, endLine-1].
func TestReadMarkerContent_R1HalfOpen(t *testing.T) {
	path := writeSample(t, "package main\n\n// d~start(+foo, :m.a)\ncontent A\n// d~end(+foo)\n")
	if got := readContent(t, path, 4, 5); got != "content A\n" {
		t.Errorf("one line: got %q", got)
	}
	path = writeSample(t, "// d~start(+bar, :m.a)\nalpha\nbeta\ngamma\n// d~end(+bar)\n")
	if got := readContent(t, path, 2, 5); got != "alpha\nbeta\ngamma\n" {
		t.Errorf("three lines: got %q", got)
	}
}

// TestReadMarkerContent_R2DriftLines pins R2: on every Drift line in the
// range (nested, multi-line, and ignore declarations), the text from the
// sigil on is dropped, and the result equals the scanner's region text.
func TestReadMarkerContent_R2DriftLines(t *testing.T) {
	src := "// d~start(+outer, :m.a)\n" + // 1
		"x := 1\n" + // 2
		"/* d~start(+inner,\n" + // 3
		"   d~ :m.b) */\n" + // 4
		"y := 2\n" + // 5
		"keep // d~end(+inner)\n" + // 6
		"// d~ignoreStart()\n" + // 7
		"z := 3\n" + // 8
		"// d~ignoreEnd()\n" + // 9
		"// d~end(+outer)\n" // 10
	path := writeSample(t, src)
	got := readContent(t, path, 2, 10)
	want := "x := 1\n/* \n   \ny := 2\nkeep // \n// \nz := 3\n// \n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	decls, err := ParseDeclarations(path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range decls {
		if c := readContent(t, path, d.RegionStartLine, d.EndLine); c != d.Content {
			t.Errorf("+%s: ReadMarkerContent %q, scanner %q", d.ID, c, d.Content)
		}
	}
}

// TestReadMarkerContent_R3PastEOF pins R3: a range past the end of the file
// returns only the lines that exist.
func TestReadMarkerContent_R3PastEOF(t *testing.T) {
	path := writeSample(t, "// d~start(+a, :m.a)\nline two\nline three\n// d~end(+a)\n")
	if got := readContent(t, path, 2, 10); got != "line two\nline three\n// \n" {
		t.Errorf("got %q", got)
	}
}

// TestReadMarkerContent_R4Empty pins R4: an empty range is the empty string.
func TestReadMarkerContent_R4Empty(t *testing.T) {
	path := writeSample(t, "// d~start(+e, :m.a)\n// d~end(+e)\n")
	if got := readContent(t, path, 2, 2); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

// TestReadMarkerContent_CallerConvention pins the caller convention: the
// orchestrator passes the scanned marker's LineNumber+1 and EndLineNumber.
func TestReadMarkerContent_CallerConvention(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("main.drift.md", "# main\n\n## a\n\nA.\n")
	write("x.go", "package x\n// d~start(+cc,\n// d~ :main.a)\nbody\n// d~end(+cc)\n")
	res, err := NewFileScanner(dir).Scan()
	if err != nil {
		t.Fatal(err)
	}
	m := res.Markers[0]
	got := readContent(t, filepath.Join(dir, "x.go"), m.LineNumber+1, m.EndLineNumber)
	if got != "body\n" || sha1Hex(got) != m.Hash {
		t.Errorf("got %q (hash match %v)", got, sha1Hex(got) == m.Hash)
	}
}

// TestReadMarkerContent_DeclarationError pins that a declaration error in the
// file is returned.
func TestReadMarkerContent_DeclarationError(t *testing.T) {
	path := writeSample(t, "// d~start(+a, :m.a)\nbody\n")
	if _, err := ReadMarkerContent(path, 2, 3); !errors.Is(err, ErrDeclaration) {
		t.Fatalf("err = %v, want ErrDeclaration", err)
	}
}
