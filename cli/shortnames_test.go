package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI tests for the short names (cli.short_names): s, c, i, a.

func TestShortNames_Dispatch(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", "// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d %s", code, out)
	}
	// s = status, c = check, i = inspect, a = accept.
	if out, code := run("s"); code != 0 || !strings.Contains(out, "open closure") {
		t.Fatalf("s: code=%d\n%s", code, out)
	}
	if out, code := run("c"); code != 1 || !strings.Contains(out, "FAIL") {
		t.Fatalf("c: code=%d\n%s", code, out)
	}
	if out, code := run("i"); code != 0 || !strings.Contains(out, "specs, 1 markers") {
		t.Fatalf("i: code=%d\n%s", code, out)
	}
	out, _ := run("s")
	hash := firstClosureHash(t, out)
	if out, code := run("a", hash, reviewToken(t, run, hash)); code != 0 || !strings.Contains(out, "Closure "+hash+" resolved") {
		t.Fatalf("a: code=%d\n%s", code, out)
	}
}

func TestShortNames_HelpShowsThem(t *testing.T) {
	dir := t.TempDir()
	out, _ := cli.RunWithRender([]string{"help"}, dir, output.PlainPresenter{})
	for _, want := range []string{"s, status", "c, check", "i, inspect", "a, accept"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help missing short name %q:\n%s", want, out)
		}
	}
}

func TestShortNames_NoPrefixMatch(t *testing.T) {
	dir := t.TempDir()
	for _, arg := range []string{"st", "sta", "ins", "acc", "ch"} {
		out, code := cli.RunWithRender([]string{arg}, dir, output.PlainPresenter{})
		if code != 2 || !strings.Contains(out, "unknown command: "+arg) {
			t.Fatalf("%q: code=%d\n%s", arg, code, out)
		}
	}
}
