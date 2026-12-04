package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli/output"
	"drift/internal/testutil"
)

// Tests for the coverage policy in drift.jsonc (settings.coverage_policy):
// `drift coverage` shows the verdict and always exits 0; `drift check` fails
// on an unmet target.

// setupCoverageConfigProject builds a 2.0 project where coverage is 25%:
// code.go has 5 of 20 walked lines under a linked marker, and legacy/old.go
// has 10 unmarked lines.
func setupCoverageConfigProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"s", "Validate input."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go",
		"line1\nline2\n// d~start(+cval, :m.s)\nline4\nline5\nline6\nline7\n// d~end(+cval)\nline9\nline10\n")
	os.MkdirAll(filepath.Join(dir, "legacy"), 0755)
	testutil.WriteCodeFile(t, dir, "legacy/old.go",
		"l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\n")

	if out, code := RunWithRender([]string{"init"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	// The fixture has an open closure (the new spec and marker); accept it so
	// only the coverage reason remains.
	acceptAllHere(t, dir)
	return dir
}

// acceptAllHere accepts every open closure in dir, so the fixture is clean
// apart from the coverage target.
func acceptAllHere(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) (string, int) {
		return RunWithRender(args, dir, output.PlainPresenter{})
	}
	for i := 0; i < 20; i++ {
		out, _ := run("status")
		hash := ""
		for _, l := range strings.Split(out, "\n") {
			f := strings.Fields(l)
			if len(f) >= 2 && len(f[0]) == 8 && (f[1] == "spec" || f[1] == "marker") {
				hash = f[0]
				break
			}
		}
		if hash == "" {
			return
		}
		run("accept", "--dangerously-override-friction", hash)
	}
	t.Fatal("closures did not converge")
}

func writeSettings(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "drift.jsonc"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestCoverageCheck_NoTarget: without a coverage target, check has no
// coverage reason and coverage prints no target line.
func TestCoverageCheck_NoTarget(t *testing.T) {
	dir := setupCoverageConfigProject(t)
	out, code := RunWithRender([]string{"coverage"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("plain coverage: code=%d out=%s", code, out)
	}
	if strings.Contains(out, "Target:") {
		t.Fatalf("coverage without a target must not print a target line:\n%s", out)
	}
	if out, code := RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 || out != "PASS\n" {
		t.Fatalf("check without a target: code=%d out=%s", code, out)
	}
}

// TestCoverageCheck_Target: the global target shows in coverage and fails
// check when unmet; a lenient target passes.
func TestCoverageCheck_Target(t *testing.T) {
	dir := setupCoverageConfigProject(t)
	writeSettings(t, dir, `{"version":1,"coverage":{"target":80}}`)

	out, code := RunWithRender([]string{"coverage"}, dir, output.PlainPresenter{})
	if code != 0 || !strings.Contains(out, "Target: 80%") || !strings.Contains(out, "FAIL") {
		t.Fatalf("coverage must show target and verdict: code=%d\n%s", code, out)
	}

	out, code = RunWithRender([]string{"check"}, dir, output.PlainPresenter{})
	if code != 1 || !strings.Contains(out, "coverage target not met") || !strings.Contains(out, "20.0% < target 80%") {
		t.Fatalf("check must fail on the target: code=%d\n%s", code, out)
	}

	writeSettings(t, dir, `{"version":1,"coverage":{"target":20}}`)
	if out, code := RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("check above target must pass: code=%d\n%s", code, out)
	}
}

// TestCoverageCheck_PathTarget: a per-path target applies to the files under
// its pattern.
func TestCoverageCheck_PathTarget(t *testing.T) {
	dir := setupCoverageConfigProject(t)
	writeSettings(t, dir, `{"version":1,"coverage":{"target":20,"paths":[{"pattern":"legacy/","target":10}]}}`)
	out, code := RunWithRender([]string{"check"}, dir, output.PlainPresenter{})
	if code != 1 || !strings.Contains(out, "path legacy/") {
		t.Fatalf("per-path shortfall must fail: code=%d\n%s", code, out)
	}
	writeSettings(t, dir, `{"version":1,"coverage":{"target":20,"paths":[{"pattern":"legacy/","target":0}]}}`)
	if out, code := RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("satisfied path target must pass: code=%d\n%s", code, out)
	}
}

// TestCoverageCheck_InvalidConfig: a malformed drift.jsonc fails loud with
// exit 2.
func TestCoverageCheck_InvalidConfig(t *testing.T) {
	for _, bad := range []string{
		`{"version":1,"coverage":{"target":200}}`,
		`{"version":1,"coverage":{"target":1,"paths":[{"target":5}]}}`,
		`{"version":1,"nope":true}`,
		`{`,
	} {
		dir := setupCoverageConfigProject(t)
		writeSettings(t, dir, bad)
		out, code := RunWithRender([]string{"check"}, dir, output.PlainPresenter{})
		if code != 2 || strings.Contains(out, "PASS") {
			t.Fatalf("invalid config %q: code=%d\n%s", bad, code, out)
		}
	}
}
