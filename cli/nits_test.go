package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// Display nits found by review, pinned as tests.

// Nit 4: `inspect :module` must tag a deleted spec [deleted], like the
// inventory and the single-spec view.
func TestNit_InspectModuleTagsDeleted(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b).\n\n")
	out, code := runInspect(t, dir, "inspect", ":m")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, ":m.b") || !strings.Contains(out, "[deleted]") {
		t.Fatalf("inspect :m must tag the deleted spec:\n%s", out)
	}
	jout, _ := cli.RunWithRender([]string{"inspect", ":m", "--json"}, dir, output.JSONPresenter{})
	if !strings.Contains(jout, `"deleted":true`) {
		t.Fatalf("inspect :m --json must set deleted:true:\n%s", jout)
	}
}

// Nit 2: `status --json` closure-node `line` must be the 1-based start line,
// matching `inspect --json`'s `lines` range.
func TestNit_StatusJSONNodeLineIsOneBased(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\nfunc b() {}\n"+testutil.MarkerEnd("ca")+"\n")
	jout, code := cli.RunWithRender([]string{"status", "--json"}, dir, output.JSONPresenter{})
	if code != 0 {
		t.Fatalf("status --json: code=%d\n%s", code, jout)
	}
	var st struct {
		Closures []struct {
			Nodes []struct {
				ID   string `json:"id"`
				Line int    `json:"line"`
			} `json:"nodes"`
		} `json:"closures"`
	}
	if err := json.Unmarshal([]byte(jout), &st); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, jout)
	}
	// The marker +ca spans code.go lines 2-4 (1-based); inspect --json says 2-4.
	want := markerLine(t, dir, "ca")
	for _, c := range st.Closures {
		for _, n := range c.Nodes {
			if n.ID == "ca" && n.Line != want {
				t.Fatalf("closure node ca line=%d, want %d (1-based, as inspect --json reports)", n.Line, want)
			}
		}
	}
}

func markerLine(t *testing.T, dir, id string) int {
	t.Helper()
	jout, _ := cli.RunWithRender([]string{"inspect", "+" + id, "--json"}, dir, output.JSONPresenter{})
	var m struct {
		Lines string `json:"lines"`
	}
	if err := json.Unmarshal([]byte(jout), &m); err != nil {
		t.Fatalf("inspect +%s --json: %v\n%s", id, err, jout)
	}
	start, _, _ := strings.Cut(m.Lines, "-")
	n := 0
	for _, r := range start {
		n = n*10 + int(r-'0')
	}
	return n
}

// Nit 3: `inspect +marker` must not present a broken link target as a plain
// spec, and its Next must not point at a target that then errors.
func TestNit_InspectMarkerBrokenTarget(t *testing.T) {
	dir := inspectProject(t)
	writeFile(t, dir, "code2.go", "// d~start(+cz, :m.zzz)\nfunc z() {}\n// d~end(+cz)\n")
	out, code := runInspect(t, dir, "inspect", "+cz")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "[broken]") {
		t.Fatalf("inspect +cz must mark the broken target:\n%s", out)
	}
	if strings.Contains(out, "Next: drift inspect :m.zzz") {
		t.Fatalf("Next must not point at a broken target:\n%s", out)
	}
}

// Nit 6: a closure question must not name a broken link target.
func TestNit_QuestionSkipsBrokenTarget(t *testing.T) {
	dir := inspectProject(t)
	writeFile(t, dir, "code2.go", "// d~start(+cz, :m.zzz)\nfunc z() {}\n// d~end(+cz)\n")
	out, _ := runStatus(t, dir, "status")
	h := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "+cz") {
			h = strings.Fields(line)[0]
		}
	}
	if h == "" {
		t.Fatalf("no +cz closure:\n%s", out)
	}
	body, _ := runStatus(t, dir, "status", h)
	q := ""
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "Question:") {
			q = line
		}
	}
	if strings.Contains(q, ":m.zzz") {
		t.Fatalf("the question must not name the broken target: %q", q)
	}
}

// Nit 1: a backup or editor copy of a marked file must not be scanned, or it
// produces a duplicate marker shortcode and fails every command.
func TestNit_BackupFilesIgnored(t *testing.T) {
	dir := inspectProject(t)
	data := readFile(t, dir, "code.go")
	for _, name := range []string{"code.go.bak", "code.go~", ".#code.go", "code.go.orig", "code.go.swp"} {
		writeFile(t, dir, name, data)
	}
	out, code := runStatus(t, dir, "status")
	if code != 0 {
		t.Fatalf("backup files must be ignored: code=%d\n%s", code, out)
	}
	if strings.Contains(out, "duplicate marker") {
		t.Fatalf("a backup copy caused a duplicate marker:\n%s", out)
	}
}
