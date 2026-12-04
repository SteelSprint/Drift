package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/core"
	"drift/internal/testutil"
)

// CLI-level tests for `drift inspect` (cli.inspect_command): with no
// argument, with a module, a spec, a marker, and a file location. The
// fixture is module m with two specs (a cites b), one marker for both, and
// a clean baseline.

func inspectProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A cites [b](#b)."},
		[2]string{"b", "B."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\nfunc b() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runInspect(t, dir, "init")
	if out, code := runInspect(t, dir, "status"); code != 0 {
		t.Fatal(out)
	} else {
		acceptLoop(t, func(args ...string) (string, int) { return runInspect(t, dir, args...) }, out)
	}
	if out, code := runInspect(t, dir, "check"); code != 0 {
		t.Fatalf("fixture not clean: %s", out)
	}
	return dir
}

func runInspect(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(args, dir, output.PlainPresenter{})
}

// TestInspect_NoArgument pins the inventory: modules, specs with their
// markers and tags, markers with their specs, and the edges.
func TestInspect_NoArgument(t *testing.T) {
	dir := inspectProject(t)
	out, code := runInspect(t, dir, "inspect")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{
		"2 specs, 1 markers, 3 edges",
		"Modules:",
		"  :m              m.drift.md",
		"Specs:",
		"  :m.a            m.drift.md   +ca cites :m.b",
		"  :m.b            m.drift.md   +ca",
		"Markers:",
		"  +ca             code.go:2-4   :m.a   :m.b",
		"Edges:",
		"  +ca → :m.a",
		":m.a → :m.b",
		"Next: drift inspect :m.a",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("inspect misses %q:\n%s", want, out)
		}
	}
}

// TestInspect_Spec pins `inspect :module.spec`: the location, the content,
// the markers, the citers, and the next command.
func TestInspect_Spec(t *testing.T) {
	dir := inspectProject(t)
	out, code := runInspect(t, dir, "inspect", ":m.b", "-vv")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{
		"Spec :m.b   m.drift.md",
		"B.",
		"Markers:  +ca",
		"Cited by: :m.a",
		"Next: drift inspect +ca",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("inspect :m.b misses %q:\n%s", want, out)
		}
	}
}

// TestInspect_Marker pins `inspect +marker`: the location, the content, and
// the linked specs.
func TestInspect_Marker(t *testing.T) {
	dir := inspectProject(t)
	out, code := runInspect(t, dir, "inspect", "+ca", "-vv")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{"Marker +ca   code.go:2-4", "func a() {}", "Specs:  :m.a, :m.b", "Next: drift inspect :m.a"} {
		if !strings.Contains(out, want) {
			t.Fatalf("inspect +ca misses %q:\n%s", want, out)
		}
	}
}

// TestInspect_Module pins `inspect :module`: the spec file and the specs.
func TestInspect_Module(t *testing.T) {
	dir := inspectProject(t)
	out, code := runInspect(t, dir, "inspect", ":m")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{"Module :m   m.drift.md", ":m.a", ":m.b"} {
		if !strings.Contains(out, want) {
			t.Fatalf("inspect :m misses %q:\n%s", want, out)
		}
	}
}

// TestInspect_FileLine pins `inspect path:line`: the markers that contain
// the line, the specs they implement, and the specs that cite those specs.
func TestInspect_FileLine(t *testing.T) {
	dir := inspectProject(t)
	out, code := runInspect(t, dir, "inspect", "code.go:3")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{"code.go:3", "+ca         code.go:2-4", ":m.a", ":m.b", "cited by :m.a"} {
		if !strings.Contains(out, want) {
			t.Fatalf("inspect code.go:3 misses %q:\n%s", want, out)
		}
	}
	out, code = runInspect(t, dir, "inspect", "code.go:9")
	if code != 0 || !strings.Contains(out, "No marker contains code.go:9") {
		t.Fatalf("line outside every marker: code=%d\n%s", code, out)
	}
}

// TestInspect_Errors pins the exit code 2 for a bare word, an unknown
// reference, and a malformed location.
func TestInspect_Errors(t *testing.T) {
	dir := inspectProject(t)
	cases := map[string]string{
		"ca":         "+ca for the marker",
		"m.a":        "Use :m.a for the module or +m.a for the marker",
		"auth:login": "Use :auth.login for the spec",
		"+gone":      "not found",
		":m.gone":    "not found",
		":gone":      "not found",
		"code.go:x":  "is not a file location",
	}
	for arg, want := range cases {
		out, code := runInspect(t, dir, "inspect", arg)
		if code != 2 || !strings.Contains(out, want) {
			t.Errorf("inspect %q: code=%d\n%s", arg, code, out)
		}
	}
}

// TestInspect_JSON pins the JSON shape of `inspect` and `inspect <ref>`.
func TestInspect_JSON(t *testing.T) {
	dir := inspectProject(t)
	out, code := cli.RunWithRender([]string{"inspect", "--json"}, dir, output.JSONPresenter{})
	if code != 0 || !strings.Contains(out, `"specs":[`) || !strings.Contains(out, `"edges":[`) {
		t.Fatalf("code=%d\n%s", code, out)
	}
	out, code = cli.RunWithRender([]string{"inspect", ":m.b", "--json"}, dir, output.JSONPresenter{})
	if code != 0 || !strings.Contains(out, `"id":"m.b"`) || !strings.Contains(out, `"cited_by":["m.a"]`) {
		t.Fatalf("code=%d\n%s", code, out)
	}
}

var _ = core.Spec{}

// TestInspect_DeclarationLine pins that a line location on a marker's start
// or end declaration finds the marker, not only a line inside the region.
// Catches the surprising "no marker contains this line" on the declaration.
func TestInspect_DeclarationLine(t *testing.T) {
	dir := inspectProject(t)
	// The fixture's code.go is: 1 start, 2 func a, 3 func b, 4 end.
	for _, line := range []string{"code.go:1", "code.go:2", "code.go:4"} {
		out, code := runInspect(t, dir, "inspect", line)
		if code != 0 || !strings.Contains(out, "+ca") {
			t.Errorf("inspect %s: code=%d\n%s", line, code, out)
		}
	}
}
