package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	out, code := run("check")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	acceptLoop(t, run, out)

	if out, code := run("check"); code != 0 {
		t.Fatalf("clean todo: code=%d out=%s", code, out)
	}

	// The Markdown link must be scanned as a spec-to-spec edge.
	out, code = run("inspect")
	if code != 0 {
		t.Fatalf("inspect: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, ":drinks.soda") || !strings.Contains(out, ":carbonation.bite") {
		t.Fatalf("inspect missing Markdown specs:\n%s", out)
	}
	if !strings.Contains(out, ":drinks.soda → :carbonation.bite") {
		t.Fatalf("inspect missing the Markdown ref edge:\n%s", out)
	}

	// A change to the cited spec must propagate to the citing spec.
	testutil.WriteSpecFile(t, dir, "carbonation.drift.md",
		"# carbonation\n\n## bite\n\nCarbonation makes a sharper feeling on the tongue.\n")
	out, code = run("status")
	if code != 0 {
		t.Fatalf("drift status: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, ":carbonation.bite") {
		t.Fatalf("closure line missing the changed spec:\n%s", out)
	}
	hash := firstClosureHashOrEmpty(out)
	closure, _ := run("status", hash)
	if !strings.Contains(closure, ":drinks.soda") {
		t.Fatalf("closure missing the citer drinks.soda:\n%s", closure)
	}
	acceptLoop(t, run, out)

	if out, code := run("check"); code != 0 {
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
	out, code = cli.RunWithRender([]string{"check"}, dir, output.PlainPresenter{})
	if code != 2 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "main.drift.xml") || !strings.Contains(out, "drift doctor version-migrate") {
		t.Fatalf("error must name the file and the migration:\n%s", out)
	}
}

// acceptLoop resolves every closure in out, one review at a time. Tests bypass
// the reset rate limit; production keeps it.
// acceptLoop resolves every closure in the status output out, one review at a
// time. Tests bypass the reset rate limit; production keeps it.
// acceptLoop accepts the open closures until the tree is clean. With the
// closure-DAG build an accept can be refused until its prerequisite is
// accepted, so it tries each closure and retries after each success.
func acceptLoop(t *testing.T, run func(...string) (string, int), out string) {
	t.Helper()
	for i := 0; i < 40; i++ {
		hashes := closureHashes(out)
		if len(hashes) == 0 {
			return
		}
		progressed := false
		var last string
		for _, h := range hashes {
			res, code := run("accept", "--dangerously-override-friction", h, reviewToken(t, run, h))
			if code == 0 {
				progressed = true
				out, _ = run("status")
				break
			}
			last = res
		}
		if !progressed {
			t.Fatalf("no closure could be accepted (missing order or deadlock):\n%s\nlast refusal:\n%s", out, last)
		}
	}
	t.Fatalf("closures did not converge:\n%s", out)
}

// closureHashes returns every 8-hex closure hash named in `out`. It accepts
// both a `status` listing and a `check` reason line (hashes comma-separated).
func closureHashes(out string) []string {
	var hs []string
	for _, w := range strings.Fields(out) {
		w = strings.TrimSuffix(w, ",")
		if len(w) == 8 && isHex(w) && !strings.HasPrefix(w, "0000") {
			hs = append(hs, w)
		}
	}
	return hs
}

// reviewToken runs `status <hash> -vvv` and returns the review token printed in
// the accept line (cli.accept_review_gate). Tests that must accept compute the
// token this way, the way a reader would.
func reviewToken(t *testing.T, run func(...string) (string, int), hash string) string {
	t.Helper()
	out, code := run("status", hash, "-vvv")
	if code != 0 {
		t.Fatalf("status %s -vvv: code=%d\n%s", hash, code, out)
	}
	p := "drift accept " + hash + " "
	i := strings.Index(out, p)
	if i < 0 {
		t.Fatalf("no review token for %s:\n%s", hash, out)
	}
	f := strings.Fields(out[i+len(p):])
	if len(f) == 0 {
		t.Fatalf("empty review token for %s:\n%s", hash, out)
	}
	// Age the token past the minimum review delay, so the test does not sleep
	// (cli.accept_review_gate, MinReviewElapsed).
	return testutil.AgeToken(f[0], 2*time.Second)
}

// acceptReviewed accepts one closure after a review, with its token.
func acceptReviewed(t *testing.T, run func(...string) (string, int), hash string) (string, int) {
	t.Helper()
	return run("accept", hash, reviewToken(t, run, hash))
}

// acceptOverride accepts one closure with the friction override and the review
// token. The override bypasses the rate limit only, not the gate
// (cli.accept_review_gate).
func acceptOverride(t *testing.T, run func(...string) (string, int), hash string) (string, int) {
	t.Helper()
	return run("accept", "--dangerously-override-friction", hash, reviewToken(t, run, hash))
}

// firstClosureHashOrEmpty returns the first closure hash in the output of
// `status` or `check`: an 8-character hex word that is not a count.
func firstClosureHashOrEmpty(out string) string {
	for _, w := range strings.Fields(out) {
		if len(w) == 8 && isHex(w) && !strings.HasPrefix(w, "0000") {
			return w
		}
	}
	return ""
}

func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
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
	out, code := run("check")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	acceptLoop(t, run, out)

	out, code = run("inspect", ":m.a", "-vv")
	if code != 0 {
		t.Fatalf("inspect: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "One.") {
		t.Fatalf("inspect missing Markdown spec text:\n%s", out)
	}

	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nTwo.\n")
	out, code = run("status")
	if code != 0 {
		t.Fatalf("drift status: code=%d out=%s", code, out)
	}
	hash := firstClosureHash(t, out)
	out, code = run("status", hash)
	if code != 0 {
		t.Fatalf("status <hash>: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "seed :m.a changed") {
		t.Fatalf("status <hash> must name the changed spec:\n%s", out)
	}
	out, code = run("check")
	if code != 1 {
		t.Fatalf("todo before reset: code=%d out=%s", code, out)
	}
	acceptLoop(t, run, out)
	if out, code := run("check"); code != 0 {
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
	out, code := run("status")
	if code != 0 {
		t.Fatalf("status: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "1 broken ref") || !strings.Contains(out, "x") {
		t.Fatalf("status must report the broken edge target x:\n%s", out)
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
	out, code := run("check")
	if code != 2 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "import path not found") {
		t.Fatalf("todo must name the missing import:\n%s", out)
	}
}

// TestCLI_MarkdownJSONStatus pins status --json on a Markdown project: the
// closure carries the spec. Catches a presenter path that assumes XML spec
// files.
func TestCLI_MarkdownJSONStatus(t *testing.T) {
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
	out, code := runPlain("check")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	acceptLoop(t, runPlain, out)

	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nTwo.\n")

	out, code = runJSON("status", "--json")
	if code != 0 {
		t.Fatalf("json status: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, `"closures"`) || !strings.Contains(out, `"m.a"`) {
		t.Fatalf("JSON must carry the Markdown spec closure:\n%s", out)
	}

	out, code = runPlain("check")
	if code != 1 {
		t.Fatalf("todo before reset: code=%d out=%s", code, out)
	}
	acceptLoop(t, runPlain, out)
	if out, code := runPlain("check"); code != 0 {
		t.Fatalf("final todo: code=%d out=%s", code, out)
	}
}
