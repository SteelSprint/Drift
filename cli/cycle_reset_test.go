package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli/output"
	"drift/internal/testutil"
)

// TestCycleFormingReset_Refused: a directed spec-spec cycle is a structural
// defect. Every display command (check, status) fails with the cycle until
// the spec text is fixed, and the baseline is unchanged.
//
// Regression background: a cycle used to be caught only when an accept wrote
// it into the baseline — and a scan-only cycle was not caught at all, so the
// closure edge order became non-deterministic. Both are now caught at Todo.
// See core.todo_action and core.accept_action.
func TestCycleFormingReset_Refused(t *testing.T) {
	dir := t.TempDir()

	testutil.WriteSpecFile(t, dir, "main.drift.md",
		"# main\n\n## Imports\n\n- [alpha](./alpha.drift.md)\n- [beta](./beta.drift.md)\n")
	testutil.WriteSpecFile(t, dir, "alpha.drift.md",
		"# alpha\n\n## spec_a\n\nAlpha describes the base rule.\n")
	testutil.WriteSpecFile(t, dir, "beta.drift.md",
		"# beta\n\n## spec_b\n\nBeta is cited by alpha.\n")

	run := func(args ...string) (string, int) {
		return RunWithRender(args, dir, output.PlainPresenter{})
	}

	// firstHash reads the first closure hash of a `check` reason line.
	firstHash := func(out string) string {
		t.Helper()
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, "open closure") {
				f := strings.Fields(l)
				return f[len(f)-1]
			}
		}
		t.Fatalf("no closure in output:\n%s", out)
		return ""
	}

	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}

	// Baseline the two specs (NODE_ADDED orphans).
	out, _ := run("check")
	if out, code := acceptOverride(t, run, firstHash(out)); code != 0 {
		t.Fatalf("reset alpha: code=%d out=%s", code, out)
	}
	out, _ = run("check")
	if out, code := acceptOverride(t, run, firstHash(out)); code != 0 {
		t.Fatalf("reset beta: code=%d out=%s", code, out)
	}

	// alpha cites beta → EDGE_ADDED → reset → baseline edge alpha→beta.
	testutil.WriteSpecFile(t, dir, "alpha.drift.md",
		"# alpha\n\n## spec_a\n\nAlpha describes the base rule. See [beta](./beta.drift.md#spec_b).\n")
	out, _ = run("check")
	if out, code := acceptOverride(t, run, firstHash(out)); code != 0 {
		t.Fatalf("reset alpha-cites-beta: code=%d out=%s", code, out)
	}
	if out, code := run("check"); code == 2 || strings.Contains(out, "closure(s) with drift") {
		t.Fatalf("setup: unexpected todo state, code=%d out=%s", code, out)
	}

	statePath := filepath.Join(dir, ".drift", "state.xml")
	baselineBefore, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}

	// A cycle is now a structural defect: every display command fails with the
	// cycle until the spec text is fixed, and nothing is written.
	testutil.WriteSpecFile(t, dir, "beta.drift.md",
		"# beta\n\n## spec_b\n\nBeta cites alpha. See [alpha](./alpha.drift.md#spec_a).\n")
	out, code := run("check")
	if code != 2 || !strings.Contains(out, "cycle") {
		t.Fatalf("a scan cycle must fail check with exit 2:\ncode=%d\n%s", code, out)
	}
	if statusOut, code := run("status"); code != 2 || !strings.Contains(statusOut, "cycle") {
		t.Fatalf("a scan cycle must fail status too:\ncode=%d\n%s", code, statusOut)
	}

	// Baseline must be unchanged — no command writes the cycle edge.
	baselineAfter, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(baselineAfter) != string(baselineBefore) {
		t.Fatalf("a scan cycle mutated state.xml")
	}

	// Repair path: remove the ref. The cycle is gone, so check no longer fails
	// on it (the two unmarked specs remain orphans, which is unrelated).
	testutil.WriteSpecFile(t, dir, "beta.drift.md",
		"# beta\n\n## spec_b\n\nBeta is cited by alpha.\n")
	if out, code := run("check"); code == 2 || strings.Contains(out, "closure(s) with drift") {
		t.Fatalf("after repair, the cycle is gone: code=%d out=%s", code, out)
	}
}
