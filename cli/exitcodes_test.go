package cli_test

import (
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestExitCodes_UsageErrors pins the DESIGN section 10 contract: exit 1 is
// for `check` only (not clean). Every usage or argument error is exit 2.
// Catches the many commands that returned 1 for a usage error.
func TestExitCodes_UsageErrors(t *testing.T) {
	dir := t.TempDir()
	if out, code := cli.RunWithRender([]string{"init"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	cases := [][]string{
		{"accept"},
		{"accept", "notahash"},
		{"mark"},
		{"mark", "core"}, // a bare word, not a reference
		{"rename"},
		{"rename", "core", "core2"},
		{"doctor"},
		{"docs", "no-such-section"},
		{"nope"},             // unknown command
		{"status", "--nope"}, // unknown flag
	}
	for _, args := range cases {
		out, code := cli.RunWithRender(args, dir, output.PlainPresenter{})
		if code != 2 {
			t.Errorf("%v: code=%d, want 2\n%s", args, code, out)
		}
	}
	if _, code := cli.RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 {
		t.Errorf("check on a clean tree must be 0, got %d", code)
	}
}
