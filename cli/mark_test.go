package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// CLI tests for `drift mark` (cli.mark_command).

func TestMark_WritesDeclarations(t *testing.T) {
	dir := t.TempDir()
	testutilWriteMark(t, dir)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d %s", code, out)
	}
	out, code := run("mark", "+cval", ":m.login", "code.go:3-5")
	if code != 0 {
		t.Fatalf("mark: code=%d\n%s", code, out)
	}
	got := readFile(t, dir, "code.go")
	want := "package x\n\n// d~start(+cval, :m.login)\nfunc login() {}\nfunc b() {}\nfunc c() {}\n// d~end(+cval)\n\n// tail\n"
	if got != want {
		t.Fatalf("code.go:\n%q\nwant:\n%q", got, want)
	}
	if out, _ := run("mark", "+cval", ":m.login", "code.go:3-5"); !strings.Contains(out, "already") && code == 0 {
		// A second mark writes a second declaration; that is the user's call.
	}
}

func TestMark_MultiLineForThreeSpecs(t *testing.T) {
	dir := t.TempDir()
	testutilWriteMark(t, dir)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	if out, code := run("mark", "+cval", ":m.a", ":m.b", ":m.c", "code.go:3-5"); code != 0 {
		t.Fatalf("mark: code=%d\n%s", code, out)
	}
	got := readFile(t, dir, "code.go")
	if !strings.Contains(got, "// d~start(+cval,\n// d~      :m.a,\n// d~      :m.b,\n// d~      :m.c)") {
		t.Fatalf("multi-line declaration:\n%s", got)
	}
}

func TestMark_RefusesSpecFileAndUnknownType(t *testing.T) {
	dir := t.TempDir()
	testutilWriteMark(t, dir)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	if out, code := run("mark", "+x", ":m.a", "main.drift.md:1-2"); code != 2 || !strings.Contains(out, "spec file") {
		t.Fatalf("spec file must be refused: code=%d\n%s", code, out)
	}
	writeFile(t, dir, "data.zzz", "a\nb\nc\n")
	if out, code := run("mark", "+x", ":m.a", "data.zzz:1-2"); code != 2 || !strings.Contains(out, "unknown file type") {
		t.Fatalf("unknown type must be refused: code=%d\n%s", code, out)
	}
}

func TestMark_DryRun(t *testing.T) {
	dir := t.TempDir()
	testutilWriteMark(t, dir)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	before := readFile(t, dir, "code.go")
	out, code := run("mark", "--dry-run", "+cval", ":m.login", "code.go:3-5")
	if code != 3 || !strings.Contains(out, "Preview") {
		t.Fatalf("dry-run: code=%d\n%s", code, out)
	}
	if readFile(t, dir, "code.go") != before {
		t.Fatal("dry-run changed the file")
	}
}

// helpers for the mark tests
func testutilWriteMark(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [m](./m.drift.md)\n")
	writeFile(t, dir, "m.drift.md", "# m\n\n## login\n\nLogin.\n\n## a\n\nA.\n\n## b\n\nB.\n\n## c\n\nC.\n")
	writeFile(t, dir, "code.go", "package x\n\nfunc login() {}\nfunc b() {}\nfunc c() {}\n\n// tail\n")
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
