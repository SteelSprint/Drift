package cli_test

import (
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// TestArgumentValidation_RejectsExtraArgs pins cli.argument_validation: a
// command MUST reject a positional argument it does not accept. Before this
// change, several commands silently ignored extra arguments and exited 0.
func TestArgumentValidation_RejectsExtraArgs(t *testing.T) {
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

	// Commands that accepted and ignored extra args before the change.
	cases := [][]string{
		{"init", "extra"},
		{"coverage", "extra"},
		{"check", "extra"},
		{"skill", "extra"},
		{"version", "extra"},
		{"docs", "getting-started", "extra"},
		{"inspect", ":m.a", ":m.a"},
	}
	for _, args := range cases {
		out, code := run(args...)
		if code != 2 {
			t.Errorf("%v: code=%d, want 2 (reject the extra argument)\n%s", args, code, out)
		}
	}
}

// TestArgumentValidation_AcceptsValid pins that the change does not reject
// valid input.
func TestArgumentValidation_AcceptsValid(t *testing.T) {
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

	// (args, wantCode). check exits 1 on a dirty tree; that is expected.
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"version"}, 0},
		{[]string{"skill"}, 0},
		{[]string{"coverage"}, 0},
		{[]string{"check"}, 1},
		{[]string{"status"}, 0},
		{[]string{"docs"}, 0},
		{[]string{"docs", "getting-started"}, 0},
		{[]string{"inspect"}, 0},
		{[]string{"inspect", ":m.a"}, 0},
	}
	for _, c := range cases {
		out, code := run(c.args...)
		if code != c.want {
			t.Errorf("%v: code=%d, want %d\n%s", c.args, code, c.want, out)
		}
	}
}
