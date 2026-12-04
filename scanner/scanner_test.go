package scanner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/internal/testutil"
	"drift/scanner"
)

// writeMainMD writes an empty Markdown entry spec file.
func writeMainMD(t *testing.T, dir string) {
	t.Helper()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n")
}

func assertScanError(t *testing.T, scanner *scanner.FileScanner, errContains string) {
	t.Helper()
	_, err := scanner.Scan()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", errContains)
	}
	if strings.Contains(err.Error(), errContains) {
		return
	}
	t.Fatalf("expected error containing %q, got %q", errContains, err.Error())
}

func TestScannerEmptyProject(t *testing.T) {
	t.Run("missing_main_md_errors", func(t *testing.T) {
		dir := t.TempDir()
		scanner := scanner.NewFileScanner(dir)
		assertScanError(t, scanner, "main.drift.md")
	})

	t.Run("empty_main_returns_no_specs", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)
		if len(result.Specs) != 0 {
			t.Fatalf("expected 0 specs, got %d", len(result.Specs))
		}
	})

	t.Run("empty_main_still_discovers_markers", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("m1")+`
func a() {}
`+testutil.MarkerEnd("m1")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)
		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker, got %d", len(result.Markers))
		}
	})

}

func TestScannerMarkerDiscovery(t *testing.T) {
	t.Run("one_code_file_one_marker", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.go", `package main

`+testutil.MarkerStart("abc123")+`
func handleRequest() {
	doSomething()
}
`+testutil.MarkerEnd("abc123")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker, got %d", len(result.Markers))
		}
		marker, ok := testutil.FindScanResultMarker(result.Markers, "abc123")
		if !ok {
			t.Fatalf("expected marker abc123, not found")
		}
		if marker.Filepath != "main.go" {
			t.Fatalf("filepath = %q, want %q", marker.Filepath, "main.go")
		}
		if marker.Hash == "" {
			t.Fatalf("expected non-empty hash")
		}
		if marker.LineNumber != 3 {
			t.Fatalf("LineNumber = %d, want 3", marker.LineNumber)
		}
		if marker.EndLineNumber != 7 {
			t.Fatalf("EndLineNumber = %d, want 7", marker.EndLineNumber)
		}
	})

	t.Run("one_code_file_many_markers", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.go", `package main

`+testutil.MarkerStart("m1")+`
func handlerA() {
	a()
}
`+testutil.MarkerEnd("m1")+`

`+testutil.MarkerStart("m2")+`
func handlerB() {
	b()
}
`+testutil.MarkerEnd("m2")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 2 {
			t.Fatalf("expected 2 markers, got %d", len(result.Markers))
		}
		for _, id := range []string{"m1", "m2"} {
			if _, ok := testutil.FindScanResultMarker(result.Markers, id); !ok {
				t.Fatalf("expected marker %s, not found", id)
			}
		}
	})

	t.Run("many_code_files", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "a.go", testutil.MarkerStart("ma")+`
func a() { x() }
`+testutil.MarkerEnd("ma")+`
`)
		testutil.WriteCodeFile(t, dir, "b.go", testutil.MarkerStart("mb")+`
func b() { y() }
`+testutil.MarkerEnd("mb")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 2 {
			t.Fatalf("expected 2 markers, got %d", len(result.Markers))
		}
		for _, id := range []string{"ma", "mb"} {
			if _, ok := testutil.FindScanResultMarker(result.Markers, id); !ok {
				t.Fatalf("expected marker %s, not found", id)
			}
		}
	})

	t.Run("duplicate_marker_shortcodes_error", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "a.go", testutil.MarkerStart("dup")+`
func a() { }
`+testutil.MarkerEnd("dup")+`
`)
		testutil.WriteCodeFile(t, dir, "b.go", testutil.MarkerStart("dup")+`
func b() { }
`+testutil.MarkerEnd("dup")+`
`)

		scanner := scanner.NewFileScanner(dir)
		assertScanError(t, scanner, "duplicate marker")
	})

	t.Run("marker_hash_is_sha1_deterministic", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("abc")+`
func handler() {
	doSomething()
}
`+testutil.MarkerEnd("abc")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result1, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		result2, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		m1, _ := testutil.FindScanResultMarker(result1.Markers, "abc")
		m2, _ := testutil.FindScanResultMarker(result2.Markers, "abc")

		if m1.Hash != m2.Hash {
			t.Fatalf("hash not deterministic: %q vs %q", m1.Hash, m2.Hash)
		}
	})
}

func TestScannerRangeHashing(t *testing.T) {
	t.Run("hashes_lines_between_start_and_end_exclusive", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		code := testutil.MarkerStart("abc") + `
line2
line3
line4
` + testutil.MarkerEnd("abc") + `
line6
`
		testutil.WriteCodeFile(t, dir, "main.go", code)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		marker, _ := testutil.FindScanResultMarker(result.Markers, "abc")

		expectedContent := `line2
line3
line4
`
		expectedHash := testutil.ExpectedSha1Hex(expectedContent)
		if marker.Hash != expectedHash {
			t.Fatalf("hash = %q, want %q (content hash of lines between start and end)", marker.Hash, expectedHash)
		}
	})

	t.Run("empty_range_hashes_empty_string", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		code := testutil.MarkerStart("abc") + `
` + testutil.MarkerEnd("abc") + `
`
		testutil.WriteCodeFile(t, dir, "main.go", code)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		marker, _ := testutil.FindScanResultMarker(result.Markers, "abc")

		expectedHash := testutil.ExpectedSha1Hex("")
		if marker.Hash != expectedHash {
			t.Fatalf("hash = %q, want %q (empty range)", marker.Hash, expectedHash)
		}
	})

	t.Run("stores_start_and_end_line_numbers", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		code := `package main

` + testutil.MarkerStart("abc") + `
func handler() {
	doSomething()
}
` + testutil.MarkerEnd("abc") + `
`
		testutil.WriteCodeFile(t, dir, "main.go", code)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		marker, _ := testutil.FindScanResultMarker(result.Markers, "abc")
		if marker.LineNumber != 3 {
			t.Fatalf("LineNumber = %d, want 3", marker.LineNumber)
		}
		if marker.EndLineNumber != 7 {
			t.Fatalf("EndLineNumber = %d, want 7", marker.EndLineNumber)
		}
	})

	t.Run("single_line_range_hashes_single_content_line", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		code := testutil.MarkerStart("abc") + `
only_line
` + testutil.MarkerEnd("abc") + `
`
		testutil.WriteCodeFile(t, dir, "main.go", code)

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		marker, _ := testutil.FindScanResultMarker(result.Markers, "abc")

		expectedHash := testutil.ExpectedSha1Hex("only_line\n")
		if marker.Hash != expectedHash {
			t.Fatalf("hash = %q, want %q (single content line)", marker.Hash, expectedHash)
		}
	})
}

func TestScannerMixedSpecsAndMarkers(t *testing.T) {
	t.Run("specs_and_markers_across_multiple_files", func(t *testing.T) {
		dir := t.TempDir()
		testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [specs](./specs.drift.md)\n")
		testutil.WriteSpecFile(t, dir, "specs.drift.md", "# specs\n\n## validate_input\n\ninput must be validated\n\n## auth_check\n\nauth must be checked\n")
		testutil.WriteCodeFile(t, dir, "auth.go", testutil.MarkerStart("m1")+`
func auth() { check() }
`+testutil.MarkerEnd("m1")+`
`)
		testutil.WriteCodeFile(t, dir, "input.go", testutil.MarkerStart("m2")+`
func validate() { check() }
`+testutil.MarkerEnd("m2")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Specs) != 2 {
			t.Fatalf("expected 2 specs, got %d", len(result.Specs))
		}
		if len(result.Markers) != 2 {
			t.Fatalf("expected 2 markers, got %d", len(result.Markers))
		}
	})
}

func TestScannerDriftIgnore(t *testing.T) {
	t.Run("no_drift_ignore_scans_all", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		testutil.WriteCodeFile(t, dir, "main_test.go", testutil.MarkerStart("drop")+`
func b() {}
`+testutil.MarkerEnd("drop")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 2 {
			t.Fatalf("expected 2 markers without drift.ignore, got %d", len(result.Markers))
		}
	})

	t.Run("star_test_go_excludes_test_files", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteIgnoreFile(t, dir, "*_test.go\n")
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		testutil.WriteCodeFile(t, dir, "main_test.go", testutil.MarkerStart("drop")+`
func b() {}
`+testutil.MarkerEnd("drop")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "keep"); !ok {
			t.Fatalf("expected marker 'keep', not found")
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "drop"); ok {
			t.Fatalf("marker 'drop' should have been excluded")
		}
	})

	t.Run("trailing_slash_skips_directory_subtree", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteIgnoreFile(t, dir, ".git/\n")
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		gitDir := filepath.Join(dir, ".git")
		os.Mkdir(gitDir, 0755)
		testutil.WriteCodeFile(t, gitDir, "hook.go", testutil.MarkerStart("drop")+`
func b() {}
`+testutil.MarkerEnd("drop")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "keep"); !ok {
			t.Fatalf("expected marker 'keep', not found")
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "drop"); ok {
			t.Fatalf("marker 'drop' from .git/ should have been excluded")
		}
	})

	t.Run("comments_and_empty_lines_ignored", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteIgnoreFile(t, dir, "# this is a comment\n\n*_test.go\n# another comment\n")
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		testutil.WriteCodeFile(t, dir, "main_test.go", testutil.MarkerStart("drop")+`
func b() {}
`+testutil.MarkerEnd("drop")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "keep"); !ok {
			t.Fatalf("expected marker 'keep', not found")
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "drop"); ok {
			t.Fatalf("marker 'drop' should have been excluded")
		}
	})

	t.Run("path_pattern_excludes_specific_file", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteIgnoreFile(t, dir, "sub/skip.go\n")
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		subDir := filepath.Join(dir, "sub")
		os.Mkdir(subDir, 0755)
		testutil.WriteCodeFile(t, subDir, "skip.go", testutil.MarkerStart("drop")+`
func b() {}
`+testutil.MarkerEnd("drop")+`
`)
		testutil.WriteCodeFile(t, subDir, "keep.go", testutil.MarkerStart("also_keep")+`
func c() {}
`+testutil.MarkerEnd("also_keep")+`
`)

		scanner := scanner.NewFileScanner(dir)
		result, err := scanner.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 2 {
			t.Fatalf("expected 2 markers, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "drop"); ok {
			t.Fatalf("marker 'drop' should have been excluded by path pattern")
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "keep"); !ok {
			t.Fatalf("expected marker 'keep', not found")
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "also_keep"); !ok {
			t.Fatalf("expected marker 'also_keep', not found")
		}
	})
}

func TestScannerIgnoresNonPinXmlNonCodeFiles(t *testing.T) {
	t.Run("json_files_are_scanned_as_text", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "data.json", "# d~start(+should_find)\n{}\n# d~end(+should_find)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		// JSON is text, so it IS scanned now (language-agnostic). This test
		// was renamed conceptually: we now verify binary files are skipped,
		// not text files with "non-code" extensions.
		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .json file (text), got %d", len(result.Markers))
		}
		if len(result.Specs) != 0 {
			t.Fatalf("expected 0 specs, got %d", len(result.Specs))
		}
	})
}

func TestScannerNonGoExtensions(t *testing.T) {
	t.Run("py_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "script.py", "# d~start(+py1)\ndef hello():\n    pass\n# d~end(+py1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .py file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "py1"); !ok {
			t.Fatalf("expected marker py1, not found")
		}
	})

	t.Run("js_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "app.js", "// d~start(+js1)\nfunction hello() {\n  return 1;\n}\n// d~end(+js1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .js file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "js1"); !ok {
			t.Fatalf("expected marker js1, not found")
		}
	})
}

func TestScannerTextFileDetection(t *testing.T) {
	t.Run("txt_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "notes.txt", "# d~start(+note1)\nsome text\n# d~end(+note1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .txt file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "note1"); !ok {
			t.Fatalf("expected marker note1, not found")
		}
	})

	t.Run("md_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "README.md", "<!-- d~start(+doc1) -->\n# Title\n<!-- d~end(+doc1) -->\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .md file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "doc1"); !ok {
			t.Fatalf("expected marker doc1, not found")
		}
	})

	t.Run("yaml_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "config.yaml", "# d~start(+cfg1)\nkey: value\n# d~end(+cfg1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .yaml file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "cfg1"); !ok {
			t.Fatalf("expected marker cfg1, not found")
		}
	})

	t.Run("no_extension_file_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "Makefile", "# d~start(+mk1)\ntarget:\n\techo hi\n# d~end(+mk1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from extensionless file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "mk1"); !ok {
			t.Fatalf("expected marker mk1, not found")
		}
	})

	t.Run("unknown_extension_zig_markers_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "main.zig", "// d~start(+zig1)\npub fn main() void {}\n// d~end(+zig1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from .zig file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "zig1"); !ok {
			t.Fatalf("expected marker zig1, not found")
		}
	})

	t.Run("binary_file_skipped_by_extension", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		// a .png with a marker-shaped comment inside (won't be read at all)
		testutil.WriteCodeFile(t, dir, "image.png", "\x89PNG\r\n\x1a\n// d~start(+should_not_find)\nbinary garbage\n// d~end(+should_not_find)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 0 {
			t.Fatalf("expected 0 markers from binary .png, got %d", len(result.Markers))
		}
	})

	t.Run("binary_file_skipped_by_null_byte_detection", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		// a file with an unknown extension that contains null bytes (binary)
		content := "// d~start(+should_not_find)\n" + string([]byte{0x00, 0x01, 0x02}) + "\n// d~end(+should_not_find)\n"
		testutil.WriteCodeFile(t, dir, "data.weirdbin", content)

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 0 {
			t.Fatalf("expected 0 markers from binary file, got %d", len(result.Markers))
		}
	})

	t.Run("text_file_with_unicode_discovered", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "poem.txt", "# d~start(+p1)\nhéllo wörld 日本語\n# d~end(+p1)\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.Markers) != 1 {
			t.Fatalf("expected 1 marker from unicode text file, got %d", len(result.Markers))
		}
		if _, ok := testutil.FindScanResultMarker(result.Markers, "p1"); !ok {
			t.Fatalf("expected marker p1, not found")
		}
	})
}

func TestScannerFilesWalked(t *testing.T) {
	t.Run("records_all_scanned_text_files_relative_sorted", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "zeta.go", "package main\n")
		testutil.WriteCodeFile(t, dir, "alpha.go", "package main\n")
		os.Mkdir(filepath.Join(dir, "sub"), 0755)
		testutil.WriteCodeFile(t, filepath.Join(dir, "sub"), "mid.go", "package sub\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		want := []string{"alpha.go", "sub/mid.go", "zeta.go"}
		if len(result.FilesWalked) != len(want) {
			t.Fatalf("expected %d files walked, got %d: %v", len(want), len(result.FilesWalked), result.FilesWalked)
		}
		for i, w := range want {
			if result.FilesWalked[i] != w {
				t.Fatalf("expected FilesWalked[%d]=%q, got %q (all: %v)", i, w, result.FilesWalked[i], result.FilesWalked)
			}
		}
	})

	t.Run("excludes_ignored_and_binary_and_drift_dir", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteIgnoreFile(t, dir, "*_test.go\n")
		testutil.WriteCodeFile(t, dir, "main.go", testutil.MarkerStart("keep")+`
func a() {}
`+testutil.MarkerEnd("keep")+`
`)
		testutil.WriteCodeFile(t, dir, "main_test.go", "package main\n")
		os.Mkdir(filepath.Join(dir, ".drift"), 0755)
		os.WriteFile(filepath.Join(dir, ".drift", "state.xml"), []byte("<state></state>\n"), 0644)
		testutil.WriteCodeFile(t, dir, "logo.png", "\x89PNG\r\n\x1a\nbinary")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		want := []string{"drift.ignore", "main.go"}
		if len(result.FilesWalked) != len(want) {
			t.Fatalf("expected %d files walked, got %d: %v", len(want), len(result.FilesWalked), result.FilesWalked)
		}
		for i, w := range want {
			if result.FilesWalked[i] != w {
				t.Fatalf("expected FilesWalked[%d]=%q, got %q (all: %v)", i, w, result.FilesWalked[i], result.FilesWalked)
			}
		}
	})

	t.Run("includes_files_without_markers", func(t *testing.T) {
		dir := t.TempDir()
		writeMainMD(t, dir)
		testutil.WriteCodeFile(t, dir, "marked.go", testutil.MarkerStart("m")+`
x
`+testutil.MarkerEnd("m")+`
`)
		testutil.WriteCodeFile(t, dir, "plain.go", "package main\n")
		testutil.WriteSpecFile(t, dir, "README.md", "# Doc\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		want := []string{"README.md", "marked.go", "plain.go"}
		if len(result.FilesWalked) != len(want) {
			t.Fatalf("expected %d files walked, got %d: %v", len(want), len(result.FilesWalked), result.FilesWalked)
		}
		for i, w := range want {
			if result.FilesWalked[i] != w {
				t.Fatalf("expected FilesWalked[%d]=%q, got %q (all: %v)", i, w, result.FilesWalked[i], result.FilesWalked)
			}
		}
	})
}

// Tests for scanner.unimported_spec_files: *.drift.md files on disk that
// are not reachable from main.drift.md through its Imports section are
// reported in ScanResult.UnimportedSpecFiles (sorted, relative paths).
func TestScannerUnimportedSpecFiles(t *testing.T) {
	t.Run("unimported_file_reported", func(t *testing.T) {
		dir := t.TempDir()
		testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## a\n\nMain spec.\n")
		testutil.WriteSpecFile(t, dir, "requirements.drift.md", "# requirements\n\n## readme\n\nThe README must exist.\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.UnimportedSpecFiles) != 1 || result.UnimportedSpecFiles[0] != "requirements.drift.md" {
			t.Fatalf("UnimportedSpecFiles = %v, want [requirements.drift.md]", result.UnimportedSpecFiles)
		}
		// The unimported file's specs must NOT be scanned.
		if _, ok := testutil.FindScanResultSpec(result.Specs, "requirements.readme"); ok {
			t.Fatalf("unimported spec should not be scanned")
		}
	})

	t.Run("imported_file_not_reported", func(t *testing.T) {
		dir := t.TempDir()
		testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [core](./core.drift.md)\n\n## a\n\nMain spec.\n")
		testutil.WriteSpecFile(t, dir, "core.drift.md", "# core\n\n## validate\n\nValidation.\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.UnimportedSpecFiles) != 0 {
			t.Fatalf("UnimportedSpecFiles = %v, want empty", result.UnimportedSpecFiles)
		}
	})

	t.Run("transitively_imported_not_reported", func(t *testing.T) {
		dir := t.TempDir()
		testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [core](./core.drift.md)\n")
		testutil.WriteSpecFile(t, dir, "core.drift.md", "# core\n\n## Imports\n\n- [leaf](./sub/leaf.drift.md)\n\n## validate\n\nValidation.\n")
		_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
		testutil.WriteSpecFile(t, dir, "sub/leaf.drift.md", "# leaf\n\n## x\n\nLeaf spec.\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.UnimportedSpecFiles) != 0 {
			t.Fatalf("UnimportedSpecFiles = %v, want empty", result.UnimportedSpecFiles)
		}
	})

	t.Run("ignored_files_not_reported", func(t *testing.T) {
		dir := t.TempDir()
		testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## a\n\nMain spec.\n")
		_ = os.MkdirAll(filepath.Join(dir, "vendor"), 0o755)
		testutil.WriteSpecFile(t, dir, "vendor/vendored.drift.md", "# vendored\n\n## x\n\nVendored.\n")
		testutil.WriteIgnoreFile(t, dir, "vendor/\n")

		sc := scanner.NewFileScanner(dir)
		result, err := sc.Scan()
		testutil.AssertNoError(t, err)

		if len(result.UnimportedSpecFiles) != 0 {
			t.Fatalf("UnimportedSpecFiles = %v, want empty (drift.ignore excludes vendor/)", result.UnimportedSpecFiles)
		}
	})
}
