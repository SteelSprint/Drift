// Tests for the 2.0 scan mode (scanner/v2.drift.md): the default
// FileScanner reads Markdown specs and d~ declarations, returns links as
// edges, and rejects XML spec files. WithOneX reads the 1.x format for the
// migration; cli/migrate_test.go covers it end to end.
package scanner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/core"
	"drift/scanner"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func scanV2(t *testing.T, dir string) (scanner.ScanResult, error) {
	t.Helper()
	return scanner.NewFileScanner(dir).Scan()
}

const v2Main = "# main\n\n## Imports\n\n- [core](./core.drift.md)\n"
const v2Core = "# core\n\n## a\n\nSpec a.\n\n## b\n\nSpec b cites [a](#a).\n"

// TestScanV2_MarkersAndLinks pins the 2.0 happy path: markers come from
// declarations with the region-line convention, and links are edges next
// to the refs.
func TestScanV2_MarkersAndLinks(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"main.drift.md": v2Main,
		"core.drift.md": v2Core,
		"x.go":          "package x\n// d~start(\n// d~ +cval, :core.a, :core.b)\nfunc a() {}\n// d~end(+cval)\n",
	})
	res, err := scanV2(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Markers) != 1 {
		t.Fatalf("markers: %+v", res.Markers)
	}
	m := res.Markers[0]
	if m.ID != "cval" || m.Filepath != "x.go" || m.LineNumber != 3 || m.EndLineNumber != 5 {
		t.Fatalf("marker: %+v", m)
	}
	want := map[core.Edge]bool{
		{From: "core.b", To: "core.a"}: true,
		{From: "cval", To: "core.a"}:   true,
		{From: "cval", To: "core.b"}:   true,
	}
	if len(res.Edges) != len(want) {
		t.Fatalf("edges: %+v", res.Edges)
	}
	for _, e := range res.Edges {
		if !want[e] {
			t.Fatalf("unexpected edge %+v", e)
		}
	}
}

// TestScanV2_BrokenLinkKept pins that a link to a missing spec stays in the
// edges, so core reports it as broken instead of losing it.
func TestScanV2_BrokenLinkKept(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"main.drift.md": v2Main, "core.drift.md": v2Core,
		"x.go": "// d~start(+cval, :core.gone)\nx\n// d~end(+cval)\n",
	})
	res, err := scanV2(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range res.Edges {
		if e == (core.Edge{From: "cval", To: "core.gone"}) {
			found = true
		}
	}
	if !found {
		t.Fatalf("broken link dropped: %+v", res.Edges)
	}
}

// TestScanV2_RejectsXML pins every way an XML spec file can reach a 2.0
// scan: as the entry, as an import, and as a stray file on disk.
func TestScanV2_RejectsXML(t *testing.T) {
	cases := map[string]map[string]string{
		"entry":  {"main.drift.xml": "<main></main>"},
		"import": {"main.drift.md": "# main\n\n## Imports\n\n- [o](./old.drift.xml)\n", "old.drift.xml": "<module name=\"old\"></module>"},
		"stray":  {"main.drift.md": "# main\n", "sub/old.drift.xml": "<module name=\"old\"></module>"},
	}
	for name, files := range cases {
		_, err := scanV2(t, writeTree(t, files))
		if err == nil || !strings.Contains(err.Error(), "XML spec files are not supported in 2.0. Run `drift doctor version-migrate`.") {
			t.Fatalf("%s: want the XML error, got %v", name, err)
		}
	}
}

// TestScanV2_IgnoredXMLAllowed pins that drift.ignore still applies: an
// ignored XML file is not a 2.0 error.
func TestScanV2_IgnoredXMLAllowed(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"main.drift.md": "# main\n", "drift.ignore": "fixtures/\n",
		"fixtures/old.drift.xml": "<module name=\"old\"></module>",
	})
	if _, err := scanV2(t, dir); err != nil {
		t.Fatalf("ignored XML file must not fail: %v", err)
	}
}

// TestScanV2_DeclarationErrors pins that a declaration error and a marker ID
// in two files both fail the scan.
func TestScanV2_DeclarationErrors(t *testing.T) {
	base := map[string]string{"main.drift.md": "# main\n"}
	bad := map[string]string{"x.go": "// d~strat(+a)\n"}
	dup := map[string]string{
		"x.go": "// d~start(+a)\n// d~end(+a)\n",
		"y.go": "// d~start(+a)\n// d~end(+a)\n",
	}
	for name, extra := range map[string]map[string]string{"bad": bad, "dup": dup} {
		files := map[string]string{}
		for k, v := range base {
			files[k] = v
		}
		for k, v := range extra {
			files[k] = v
		}
		_, err := scanV2(t, writeTree(t, files))
		if err == nil {
			t.Fatalf("%s: want an error", name)
		}
		if name == "bad" && !strings.Contains(err.Error(), "Did you mean `start`?") {
			t.Fatalf("bad: %v", err)
		}
		if name == "dup" && !strings.Contains(err.Error(), `duplicate marker shortcode "a"`) {
			t.Fatalf("dup: %v", err)
		}
	}
}

// TestScanV2_OneXLinesIgnored pins that 2.0 mode does not read 1.x marker
// lines, and that WithOneX reads XML spec files and 1.x marker lines but not
// declarations (scan2.one_x).
func TestScanV2_OneXLinesIgnored(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"main.drift.md": "# main\n",
		"x.go":          "// D! id=old range-start\nx\n// D! id=old range-end\n",
	})
	res, err := scanV2(t, dir)
	if err != nil || len(res.Markers) != 0 {
		t.Fatalf("2.0 mode read a 1.x marker: %+v %v", res.Markers, err)
	}
	dir = writeTree(t, map[string]string{
		"main.drift.xml": "<main><spec id=\"a\">A.</spec></main>",
		"x.go":           "// d~start(+a)\nx\n// d~end(+a)\n// D! id=old range-start\ny\n// D! id=old range-end\n",
	})
	res, err = scanner.NewFileScanner(dir).WithOneX().Scan()
	if err != nil || len(res.Markers) != 1 || res.Markers[0].ID != "old" {
		t.Fatalf("1.x mode: want only the 1.x marker: %+v %v", res.Markers, err)
	}
	if len(res.Specs) != 1 || res.Specs[0].ID != "main.a" || len(res.Edges) != 0 {
		t.Fatalf("1.x mode: specs %+v edges %+v", res.Specs, res.Edges)
	}
}
