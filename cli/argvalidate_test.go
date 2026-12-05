package cli_test

import (
	"testing"

	"drift/cli"
	"drift/cli/commands"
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

// TestArgumentShapes_WellFormed is the safety net for cli.argument_validation:
// every registered command declares a shape, and every declared shape is
// well-formed. A forgotten or malformed declaration fails here rather than
// silently accepting any argument.
func TestArgumentShapes_WellFormed(t *testing.T) {
	for name, cmd := range cli.Registry {
		spec := cmd.Meta().Args
		if !spec.Declared() {
			t.Errorf("%s: declares no argument shape", name)
			continue
		}
		switch shape := spec.Args.(type) {
		case commands.Tuple:
			checkTuple(t, name, shape)
		case commands.Subcommands:
			if len(shape) == 0 {
				t.Errorf("%s: subcommands is empty", name)
			}
			for _, sc := range shape {
				if sc.Name == "" {
					t.Errorf("%s: a subcommand has no name", name)
				}
				if !sc.Args.Declared() {
					t.Errorf("%s %s: the subcommand declares no shape", name, sc.Name)
				}
			}
		default:
			t.Errorf("%s: unknown shape %T", name, shape)
		}
	}
}

func checkTuple(t *testing.T, name string, tup commands.Tuple) {
	t.Helper()
	variadic := false
	for i, slot := range tup.Slots {
		if len(slot.OneOf) == 0 {
			if slot.Kind == commands.KindInvalid {
				t.Errorf("%s slot %d: no kind and no OneOf", name, i)
			}
			if slot.Kind == commands.KindSection && len(slot.Values) == 0 {
				t.Errorf("%s slot %d: a section slot lists no values", name, i)
			}
		} else {
			for _, k := range slot.OneOf {
				if k == commands.KindInvalid {
					t.Errorf("%s slot %d: KindInvalid in OneOf", name, i)
				}
				if k == commands.KindHash || k == commands.KindSection {
					t.Errorf("%s slot %d: a union must hold only reference kinds", name, i)
				}
			}
		}
		if slot.Variadic {
			if variadic {
				t.Errorf("%s slot %d: a second variadic slot", name, i)
			}
			if i != len(tup.Slots)-1 {
				t.Errorf("%s slot %d: a variadic slot that is not last", name, i)
			}
			for j := 0; j < i; j++ {
				if tup.Slots[j].Optional {
					t.Errorf("%s slot %d: a fixed slot before a variadic slot is optional", name, j)
				}
			}
			variadic = true
		}
	}
	for _, pair := range tup.SameRefKind {
		for _, idx := range pair {
			if idx < 0 || idx >= len(tup.Slots) {
				t.Errorf("%s: SameRefKind index %d is out of range", name, idx)
			}
		}
	}
}
