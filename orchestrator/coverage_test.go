package orchestrator_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"drift/core"
	"drift/internal/testutil"
	"drift/orchestrator"
	"drift/scanner"
)

// coverageScanner is a fake scanner that reports a fixed result from a real
// directory, so Coverage can read walked files to count lines.
type coverageScanner struct {
	result scanner.ScanResult
	dir    string
}

func (f *coverageScanner) Scan() (scanner.ScanResult, error) { return f.result, nil }
func (f *coverageScanner) Dir() string                       { return f.dir }

// newCoverageFixture builds a temp project dir and an orchestrator whose
// scanner reports the given markers and walked files; the walked files are
// written to disk so Coverage can count lines.
func newCoverageFixture(t *testing.T, edges []core.Edge, markers []core.Marker, files map[string]string) *orchestrator.Orchestrator {
	return newCoverageFixtureWithSpecs(t, edges, markers, nil, files)
}

func newCoverageFixtureWithSpecs(t *testing.T, edges []core.Edge, markers []core.Marker, specs []core.Spec, files map[string]string) *orchestrator.Orchestrator {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	walked := make([]string, 0, len(files))
	for name := range files {
		walked = append(walked, name)
	}
	sort.Strings(walked)
	store := &fakeStateStore{}
	sc := &coverageScanner{dir: dir, result: scanner.ScanResult{
		Specs:       specs,
		Markers:     markers,
		Edges:       edges, // the scanned links (links.scanned_links)
		FilesWalked: walked,
	}}
	return orchestrator.NewOrchestrator(store, sc, nil)
}

// markerAt builds a scan marker with explicit start/end lines.
func markerAt(id, file string, start, end int) core.Marker {
	return core.Marker{ID: id, Hash: "h-" + id, Filepath: file, LineNumber: start, EndLineNumber: end}
}

func findCoverageFile(t *testing.T, files []orchestrator.CoverageFile, path string) orchestrator.CoverageFile {
	t.Helper()
	for _, f := range files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("coverage file %q not found in report", path)
	return orchestrator.CoverageFile{}
}

// TestOrchestrator_Coverage_SingleMarker: interior lines = end - start - 1.
func TestOrchestrator_Coverage_SingleMarker(t *testing.T) {
	// 8 lines total; marker spans lines 2-7 → 4 interior lines (3,4,5,6)
	content := "line1\n" +
		"// d~start(+cval)\n" +
		"a\nb\nc\nd\n" +
		"// d~end(+cval)\n" +
		"line8\n"
	orch := newCoverageFixture(t,
		[]core.Edge{testutil.NewLink("m.a", "cval")},
		[]core.Marker{markerAt("cval", "main.go", 2, 7)},
		map[string]string{"main.go": content},
	)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)

	cf := findCoverageFile(t, report.Files, "main.go")
	if cf.TotalLines != 8 {
		t.Fatalf("TotalLines = %d, want 8", cf.TotalLines)
	}
	if cf.CoveredAny != 4 {
		t.Fatalf("CoveredAny = %d, want 4 (interior of lines 2-7)", cf.CoveredAny)
	}
	if cf.CoveredLinked != 4 {
		t.Fatalf("CoveredLinked = %d, want 4 (marker linked)", cf.CoveredLinked)
	}
	if cf.Markers != 1 || cf.LinkedMarkers != 1 {
		t.Fatalf("Markers=%d LinkedMarkers=%d, want 1/1", cf.Markers, cf.LinkedMarkers)
	}
	if report.Totals.TotalLines != 8 || report.Totals.CoveredAny != 4 || report.Totals.CoveredLinked != 4 {
		t.Fatalf("totals wrong: %+v", report.Totals)
	}
}

// TestOrchestrator_Coverage_NestedUnion: overlapping/nested markers union,
// no double counting.
func TestOrchestrator_Coverage_NestedUnion(t *testing.T) {
	// outer wraps lines 2-8 (interior 3..7 = 5 lines), inner wraps 4-6
	// (interior 5 = 1 line) — union is 5 lines.
	content := "l1\n" +
		"// d~start(+couter)\n" +
		"x\n" +
		"// d~start(+cinner)\n" +
		"mid\n" +
		"// d~end(+cinner)\n" +
		"y\n" +
		"// d~end(+couter)\n" +
		"l9\n"
	orch := newCoverageFixture(t,
		[]core.Edge{
			testutil.NewLink("m.a", "couter"),
			testutil.NewLink("m.b", "cinner"),
		},
		[]core.Marker{
			markerAt("couter", "nested.go", 2, 8),
			markerAt("cinner", "nested.go", 4, 6),
		},
		map[string]string{"nested.go": content},
	)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	cf := findCoverageFile(t, report.Files, "nested.go")
	if cf.TotalLines != 9 {
		t.Fatalf("TotalLines = %d, want 9", cf.TotalLines)
	}
	if cf.CoveredAny != 5 {
		t.Fatalf("CoveredAny = %d, want 5 (union of 3-7 and 5)", cf.CoveredAny)
	}
	if cf.CoveredLinked != 5 {
		t.Fatalf("CoveredLinked = %d, want 5 (both linked)", cf.CoveredLinked)
	}
}

// TestOrchestrator_Coverage_LinkedVsUnlinked: only baseline-linked markers
// count toward CoveredLinked.
func TestOrchestrator_Coverage_LinkedVsUnlinked(t *testing.T) {
	content := "l1\n" +
		"// d~start(+clink)\nx\ny\n// d~end(+clink)\n" +
		"l5\n" +
		"// d~start(+cfree)\nz\n// d~end(+cfree)\n" +
		"l8\nl9\nl10\n"
	orch := newCoverageFixture(t,
		[]core.Edge{testutil.NewLink("m.a", "clink")},
		[]core.Marker{
			markerAt("clink", "split.go", 2, 5),
			markerAt("cfree", "split.go", 7, 9),
		},
		map[string]string{"split.go": content},
	)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	cf := findCoverageFile(t, report.Files, "split.go")
	if cf.TotalLines != 12 {
		t.Fatalf("TotalLines = %d, want 12", cf.TotalLines)
	}
	if cf.CoveredAny != 3 {
		t.Fatalf("CoveredAny = %d, want 3 (2+1)", cf.CoveredAny)
	}
	if cf.CoveredLinked != 2 {
		t.Fatalf("CoveredLinked = %d, want 2 (only clink)", cf.CoveredLinked)
	}
	if cf.Markers != 2 || cf.LinkedMarkers != 1 {
		t.Fatalf("Markers=%d LinkedMarkers=%d, want 2/1", cf.Markers, cf.LinkedMarkers)
	}
	if report.Totals.MarkersLinked != 1 || report.Totals.MarkersTotal != 2 {
		t.Fatalf("totals markers wrong: %+v", report.Totals)
	}
}

// TestOrchestrator_Coverage_LanguageAgnostic: one bucket for every walked
// file — no markdown/code distinction. .md and Makefile land in the same
// totals.
func TestOrchestrator_Coverage_LanguageAgnostic(t *testing.T) {
	mdContent := "# Doc\n" +
		"<!-- d~start(+cdoc) -->\nprose\n<!-- d~end(+cdoc) -->\n" +
		"tail\n"
	orch := newCoverageFixture(t,
		[]core.Edge{
			testutil.NewLink("m.a", "cdoc"),
			testutil.NewLink("m.b", "cmk"),
		},
		[]core.Marker{
			markerAt("cdoc", "doc.md", 2, 4),
			markerAt("cmk", "Makefile", 1, 3),
		},
		map[string]string{
			"doc.md":   mdContent,
			"Makefile": "all:\n\ttrue\n",
		},
	)
	// Makefile: 2 lines on disk; marker spans 1-3 (end past EOF), interior = line 2 → 1 covered.
	// doc.md: 5 lines; marker lines 2-4, interior = line 3 → 1 covered.
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	if report.Totals.TotalLines != 7 {
		t.Fatalf("TotalLines = %d, want 7 (5+2)", report.Totals.TotalLines)
	}
	if report.Totals.CoveredAny != 2 {
		t.Fatalf("CoveredAny = %d, want 2", report.Totals.CoveredAny)
	}
	mk := findCoverageFile(t, report.Files, "Makefile")
	if mk.CoveredAny != 1 || mk.TotalLines != 2 {
		t.Fatalf("Makefile: covered=%d total=%d, want 1/2", mk.CoveredAny, mk.TotalLines)
	}
}

// TestOrchestrator_Coverage_SpecsLinked: SpecsTotal counts non-deleted scan
// specs; SpecsLinked counts those named by a baseline link-style edge To.
func TestOrchestrator_Coverage_SpecsLinked(t *testing.T) {
	orch := newCoverageFixtureWithSpecs(t,
		[]core.Edge{
			testutil.NewLink("m.a", "cval"),
			testutil.NewRef("m.a", "m.b"),
		},
		[]core.Marker{markerAt("cval", "main.go", 1, 3)},
		[]core.Spec{
			testutil.NewSpecWithLocation("m.a", "h1", "main.drift.md", 1),
			testutil.NewSpecWithLocation("m.b", "h2", "main.drift.md", 2),
			testutil.NewSpecWithLocation("m.c", "h3", "main.drift.md", 3),
		},
		map[string]string{
			"main.go":       "x\ny\n",
			"main.drift.md": "# main\n\n## a\n\n## b\n",
		},
	)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	// m.a linked via cval; m.b cited but NOT linked (ref edge only); m.c orphan.
	if report.Totals.SpecsTotal != 3 {
		t.Fatalf("SpecsTotal = %d, want 3", report.Totals.SpecsTotal)
	}
	if report.Totals.SpecsLinked != 1 {
		t.Fatalf("SpecsLinked = %d, want 1 (only m.a)", report.Totals.SpecsLinked)
	}
}

// TestOrchestrator_Coverage_SpecLines: unique spec files in the import
// chain contribute their raw line count to SpecLines, and do NOT appear in
// the per-file list.
func TestOrchestrator_Coverage_SpecLines(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.drift.md"), []byte("# main\n\n## a\n\nx\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("a\nb\n"), 0644); err != nil {
		t.Fatal(err)
	}
	store := &fakeStateStore{}
	sc := &coverageScanner{dir: dir, result: scanner.ScanResult{
		Specs:       []core.Spec{testutil.NewSpecWithLocation("m.a", "h", "main.drift.md", 2)},
		FilesWalked: []string{"main.go"},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	if report.Totals.SpecLines != 5 {
		t.Fatalf("SpecLines = %d, want 5", report.Totals.SpecLines)
	}
	for _, cf := range report.Files {
		if cf.Path == "main.drift.md" {
			t.Fatal("spec files must not appear in Files list")
		}
	}
}

// TestOrchestrator_Coverage_EmptyAndZeroInterior: adjacent markers (no
// interior lines) contribute 0; walked files with zero lines are reported.
func TestOrchestrator_Coverage_EmptyAndZeroInterior(t *testing.T) {
	content := "// d~start(+cadj)\n// d~end(+cadj)\n"
	orch := newCoverageFixture(t,
		[]core.Edge{testutil.NewLink("m.a", "cadj")},
		[]core.Marker{markerAt("cadj", "adj.go", 1, 2)},
		map[string]string{
			"adj.go":   content,
			"empty.go": "",
		},
	)
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	cf := findCoverageFile(t, report.Files, "adj.go")
	if cf.CoveredAny != 0 || cf.TotalLines != 2 {
		t.Fatalf("adj.go: covered=%d total=%d, want 0/2", cf.CoveredAny, cf.TotalLines)
	}
	ef := findCoverageFile(t, report.Files, "empty.go")
	if ef.TotalLines != 0 {
		t.Fatalf("empty.go TotalLines = %d, want 0", ef.TotalLines)
	}
	if report.Totals.FilesWalked != 2 {
		t.Fatalf("FilesWalked = %d, want 2", report.Totals.FilesWalked)
	}
	if report.Totals.FilesWithMarkers != 1 {
		t.Fatalf("FilesWithMarkers = %d, want 1", report.Totals.FilesWithMarkers)
	}
}

// TestOrchestrator_Coverage_SortedDeterministic: Files sorted by path.
func TestOrchestrator_Coverage_SortedDeterministic(t *testing.T) {
	orch := newCoverageFixture(t, nil, nil,
		map[string]string{
			"zeta.go":  "a\n",
			"sub/b.go": "a\n",
			"alpha.go": "a\n",
		})
	report, err := orch.Coverage(nil)
	testutil.AssertNoError(t, err)
	if len(report.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(report.Files))
	}
	want := []string{"alpha.go", "sub/b.go", "zeta.go"}
	for i, w := range want {
		if report.Files[i].Path != w {
			t.Fatalf("Files[%d]=%q, want %q", i, report.Files[i].Path, w)
		}
	}
}
