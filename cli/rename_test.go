package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI tests for `drift rename` (cli.rename_command). The fixture has module m
// with spec a (which cites b) and one marker that links a and b.

func renameProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [m](./m.drift.md)\n")
	writeFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b).\n\n## b\n\nB.\n")
	writeFile(t, dir, "code.go", "// d~start(+ca, :m.a, :m.b)\nfunc a() {}\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	out, _ := run("status")
	acceptLoop(t, func(args ...string) (string, int) { return run(args...) }, out)
	return dir
}

func TestRename_Spec(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("rename", ":m.b", ":m.bee"); code != 0 {
		t.Fatalf("rename: code=%d\n%s", code, out)
	}
	if got := readFile(t, dir, "m.drift.md"); !strings.Contains(got, "## bee") || strings.Contains(got, "\n## b\n") {
		t.Fatalf("heading:\n%s", got)
	}
	if got := readFile(t, dir, "m.drift.md"); !strings.Contains(got, "[b](#bee)") {
		t.Fatalf("ref target:\n%s", got)
	}
	if got := readFile(t, dir, "code.go"); !strings.Contains(got, ":m.bee") {
		t.Fatalf("marker link:\n%s", got)
	}
	// The rename must not open a closure: no content hash changed.
	if out, code := run("check"); code != 0 {
		t.Fatalf("rename opened drift: code=%d\n%s", code, out)
	}
	if out, _ := run("inspect", ":m.bee", "-vv"); !strings.Contains(out, "B.") {
		t.Fatalf("spec content changed:\n%s", out)
	}
}

func TestRename_Marker(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("rename", "+ca", "+cval"); code != 0 {
		t.Fatalf("rename: code=%d\n%s", code, out)
	}
	got := readFile(t, dir, "code.go")
	if !strings.Contains(got, "// d~start(+cval, :m.a, :m.b)") || !strings.Contains(got, "// d~end(+cval)") {
		t.Fatalf("code.go:\n%s", got)
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("rename opened drift: code=%d\n%s", code, out)
	}
	if out, _ := run("inspect"); !strings.Contains(out, "+cval") {
		t.Fatalf("marker not renamed:\n%s", out)
	}
}

func TestRename_Module(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("rename", ":m", ":auth"); code != 0 {
		t.Fatalf("rename: code=%d\n%s", code, out)
	}
	if got := readFile(t, dir, "m.drift.md"); !strings.HasPrefix(got, "# auth\n") {
		t.Fatalf("module heading:\n%s", got)
	}
	if got := readFile(t, dir, "code.go"); !strings.Contains(got, ":auth.a") || !strings.Contains(got, ":auth.b") {
		t.Fatalf("marker links:\n%s", got)
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("rename opened drift: code=%d\n%s", code, out)
	}
}

func TestRename_Errors(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("rename", ":m.a", ":other.a"); code != 2 || !strings.Contains(out, "within one module") {
		t.Fatalf("cross-module spec: code=%d\n%s", code, out)
	}
	if out, code := run("rename", ":m.gone", ":m.x"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown spec: code=%d\n%s", code, out)
	}
	if out, code := run("rename", "+gone", "+x"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown marker: code=%d\n%s", code, out)
	}
	if out, code := run("rename", ":m.a", "+x"); code != 2 {
		t.Fatalf("mixed kinds: code=%d\n%s", code, out)
	}
}

// TestRename_DoesNotBaselineOtherClosuresNodes: rename must save the baseline,
// not the reconciled union. A never-reviewed new spec or marker must not enter
// state.xml. See cli.rename_command and PLAN.md Phase C.
func TestRename_DoesNotBaselineOtherClosuresNodes(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	// An unaccepted new spec m.d with marker +cd.
	writeFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b).\n\n## b\n\nB.\n\n## d\n\nD.\n")
	writeFile(t, dir, "code.go", "// d~start(+ca, :m.a, :m.b)\nfunc a() {}\n// d~end(+ca)\n\n// d~start(+cd, :m.d)\nfunc d() {}\n// d~end(+cd)\n")
	if out, _ := run("status"); strings.Contains(out, "Clean") {
		t.Fatalf("expected an open addition closure:\n%s", out)
	}

	// Rename an unrelated, accepted spec.
	if out, code := run("rename", ":m.b", ":m.bee"); code != 0 {
		t.Fatalf("rename: code=%d\n%s", code, out)
	}

	// The unaccepted addition must not be written to the baseline.
	state, err := os.ReadFile(filepath.Join(dir, ".drift", "state.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(state), `id="m.d"`) || strings.Contains(string(state), `id="cd"`) {
		t.Fatalf("rename wrote an unaccepted node into state.xml:\n%s", state)
	}
}

func TestRename_DryRun(t *testing.T) {
	dir := renameProject(t)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	before := readFile(t, dir, "code.go")
	out, code := run("rename", "--dry-run", "+ca", "+cval")
	if code != 3 || !strings.Contains(out, "Preview") {
		t.Fatalf("dry-run: code=%d\n%s", code, out)
	}
	if readFile(t, dir, "code.go") != before {
		t.Fatal("dry-run changed the file")
	}
	_ = testutil.ModuleSpecFiles
}
