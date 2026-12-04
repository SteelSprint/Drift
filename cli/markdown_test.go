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

// TestCLI_MarkdownSpecWorkflow pins the Markdown spec graph end to end: scan,
// the link in the start declaration, closure propagation, and resolution. Catches a regression where the
// scanner reads only XML, so Markdown specs stay invisible to every command.
func TestCLI_MarkdownSpecWorkflow(t *testing.T) {
	dir := t.TempDir()

	testutil.WriteSpecFile(t, dir, "main.drift.md",
		"# main\n\n## Imports\n\n- [Carbonation](./carbonation.drift.md)\n- [Drinks](./drinks.drift.md)\n")
	testutil.WriteSpecFile(t, dir, "carbonation.drift.md",
		"# carbonation\n\n## bite\n\nCarbonation makes a sharp feeling on the tongue.\n")
	testutil.WriteSpecFile(t, dir, "drinks.drift.md",
		"# drinks\n\n## soda\n\nSoda is sweet, with [a sharp bite](./carbonation.drift.md#bite).\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+soda_wire, :drinks.soda)\nfunc soda() {}\n// d~end(+soda_wire)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}

	// Two new specs and one new edge are pending review.
	out, code := run("todo")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	resetAll(t, run, out)

	if out, code := run("todo"); code != 0 {
		t.Fatalf("clean todo: code=%d out=%s", code, out)
	}

	// The Markdown link must be scanned as a spec-to-spec edge.
	out, code = run("list")
	if code != 0 {
		t.Fatalf("list: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "drinks.soda") || !strings.Contains(out, "carbonation.bite") {
		t.Fatalf("list missing Markdown specs:\n%s", out)
	}
	if !strings.Contains(out, "→") {
		t.Fatalf("list missing the Markdown ref edge:\n%s", out)
	}

	// A change to the cited spec must propagate to the citing spec.
	testutil.WriteSpecFile(t, dir, "carbonation.drift.md",
		"# carbonation\n\n## bite\n\nCarbonation makes a sharper feeling on the tongue.\n")
	out, code = run("todo")
	if code != 1 {
		t.Fatalf("drift todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "drinks.soda") {
		t.Fatalf("closure missing the citer drinks.soda:\n%s", out)
	}
	resetAll(t, run, out)

	if out, code := run("todo"); code != 0 {
		t.Fatalf("final todo: code=%d out=%s", code, out)
	}
}

// TestCLI_XMLEntryRejected pins that a 1.x XML entry spec file fails every
// scan with exit 2 and points to the migration (scan2.spec_files).
func TestCLI_XMLEntryRejected(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.xml", `<main><spec id="two">Two.</spec></main>`)

	out, code := cli.RunWithRender([]string{"init"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.drift.md")); err == nil {
		t.Fatal("init must not write main.drift.md next to main.drift.xml")
	}
	out, code = cli.RunWithRender([]string{"todo"}, dir, output.PlainPresenter{})
	if code != 2 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "main.drift.xml") || !strings.Contains(out, "drift doctor version-migrate") {
		t.Fatalf("error must name the file and the migration:\n%s", out)
	}
}

// resetAll resolves every closure in out, one review at a time. Tests bypass
// the reset rate limit; production keeps it.
func resetAll(t *testing.T, run func(...string) (string, int), out string) {
	t.Helper()
	for i := 0; i < 20; i++ {
		hash := firstClosureHashOrEmpty(out)
		if hash == "" {
			return
		}
		var code int
		if out, code = run("reset", "--dangerously-override-friction", hash); code != 0 {
			t.Fatalf("reset %s: code=%d out=%s", hash, code, out)
		}
		if out, code = run("todo"); code == 0 {
			return
		}
	}
	t.Fatalf("closures did not converge:\n%s", out)
}

func firstClosureHashOrEmpty(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Closure ") {
			parts := strings.SplitN(strings.TrimSpace(l), " ", 3)
			if len(parts) >= 2 {
				return parts[1]
			}
		}
	}
	return ""
}

// TestCLI_MarkdownShowAndDiff pins that show and diff read a Markdown spec's
// text through ReadSpecContent. Catches a dispatcher that leaves display and
// baseline snapshots on the XML reader.
func TestCLI_MarkdownShowAndDiff(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nOne.\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+m_a, :m.a)\nfunc a() {}\n// d~end(+m_a)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	out, code := run("todo")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	resetAll(t, run, out)

	out, code = run("show", "m.a")
	if code != 0 {
		t.Fatalf("show: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "One.") {
		t.Fatalf("show missing Markdown spec text:\n%s", out)
	}

	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nTwo.\n")
	out, code = run("todo")
	if code != 1 {
		t.Fatalf("drift todo: code=%d out=%s", code, out)
	}
	hash := firstClosureHash(t, out)
	out, code = run("diff", hash)
	if code != 0 {
		t.Fatalf("diff: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "One.") || !strings.Contains(out, "Two.") {
		t.Fatalf("diff must show baseline (One.) and current (Two.):\n%s", out)
	}
	out, code = run("todo")
	if code != 1 {
		t.Fatalf("todo before reset: code=%d out=%s", code, out)
	}
	resetAll(t, run, out)
	if out, code := run("todo"); code != 0 {
		t.Fatalf("final todo: code=%d out=%s", code, out)
	}
}

// TestCLI_MarkdownBrokenRef pins that a ref to an unimported file surfaces as
// a broken edge. Catches a typo in a spec link becoming invisible.
func TestCLI_MarkdownBrokenRef(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nSee [x](./missing.drift.md#x).\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	out, code := run("todo")
	if code != 1 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "BROKEN-EDGE") || !strings.Contains(out, "x") {
		t.Fatalf("todo must report the broken edge target x:\n%s", out)
	}
}

// TestCLI_MarkdownMissingImport pins the CLI error for a missing import file.
// Catches a partial graph being scanned without an error.
func TestCLI_MarkdownMissingImport(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [Missing](./missing.drift.md)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	out, code := run("todo")
	if code != 2 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "import path not found") {
		t.Fatalf("todo must name the missing import:\n%s", out)
	}
}

// TestCLI_MarkdownJSONDiffAllAndMarkerShow pins the remaining read paths:
// todo --json, diff --all, and show on a marker linked to a Markdown spec.
// Catches a presenter path that assumes XML spec files.
func TestCLI_MarkdownJSONDiffAllAndMarkerShow(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [M](./m.drift.md)\n")
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nOne.\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+m_a, :m.a)\nfunc a() {}\n// d~end(+m_a)\n")

	runPlain := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	runJSON := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.JSONPresenter{})
	}
	if out, code := runPlain("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	out, code := runPlain("todo")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	resetAll(t, runPlain, out)

	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nTwo.\n")

	out, code = runJSON("todo")
	if code != 1 {
		t.Fatalf("json todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, `"closures"`) || !strings.Contains(out, `"m.a"`) {
		t.Fatalf("JSON must carry the Markdown spec closure:\n%s", out)
	}

	out, code = runPlain("diff", "--all")
	if code != 0 {
		t.Fatalf("diff --all: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "One.") || !strings.Contains(out, "Two.") {
		t.Fatalf("diff --all must show baseline and current Markdown text:\n%s", out)
	}

	out, code = runPlain("show", "m_a")
	if code != 0 {
		t.Fatalf("show marker: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "m.a") {
		t.Fatalf("show marker must name the linked Markdown spec:\n%s", out)
	}

	out, code = runPlain("todo")
	if code != 1 {
		t.Fatalf("todo before reset: code=%d out=%s", code, out)
	}
	resetAll(t, runPlain, out)
	if out, code := runPlain("todo"); code != 0 {
		t.Fatalf("final todo: code=%d out=%s", code, out)
	}
}
