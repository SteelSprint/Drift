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

// TestSkill_ContainsDecisionTree asserts that `drift skill`'s output
// includes the Decision tree section referenced by cli.skill_decision_tree.
func TestSkill_ContainsDecisionTree(t *testing.T) {
	if !strings.Contains(cli.SkillContent, "## Decision tree") {
		t.Fatalf("skill.md missing '## Decision tree' section header")
	}
	// Spot-check that the table covers every event kind.
	for _, kind := range []string{
		"NODE_CHANGED", "NODE_ADDED", "NODE_REMOVED",
		"EDGE_ADDED", "EDGE_REMOVED", "EDGE_BROKEN",
	} {
		if !strings.Contains(cli.SkillContent, kind) {
			t.Fatalf("skill.md decision tree missing event kind %q", kind)
		}
	}
}

// TestSkill_ContainsMarkerPlacement asserts that `drift skill`'s output
// includes the Marker placement section.
func TestSkill_ContainsMarkerPlacement(t *testing.T) {
	if !strings.Contains(cli.SkillContent, "## Marker placement") {
		t.Fatalf("skill.md missing '## Marker placement' section header")
	}
}

// TestSkill_ContainsReportedClarifications asserts the guide sections added
// from field feedback: directed cycles (LLMs create them by default), the
// line-endings pinning note (content-addressed hashing + CRLF/LF churn), the
// 2.0 link form (a parameter of the start declaration), and the
// review-terms one-closure-per-review rule.
func TestSkill_ContainsReportedClarifications(t *testing.T) {
	for _, want := range []string{
		"## No directed cycles",
		"edge graph contains a directed cycle",
		"## Line endings",
		".gitattributes",
		"A link is a parameter of the `start` declaration",
		"One closure per review",
		"Do not accept a\nclosure you have not read",
		"Review your own closures",
	} {
		if !strings.Contains(cli.SkillContent, want) {
			t.Fatalf("skill.md missing expected content %q", want)
		}
	}
}

// TestSkill_WorkflowNeutral pins principles.workflow_neutral in the guide: it
// must not prescribe a human-in-the-loop or an autonomous workflow. A loop is
// valid when each pass reviews its closure first, so the guide must not ban
// loops outright.
func TestSkill_WorkflowNeutral(t *testing.T) {
	for _, bad := range []string{
		"Do not script a loop of accepts",
		"tell the user",
		"ask the user",
		"ask a human",
	} {
		if strings.Contains(strings.ToLower(cli.SkillContent), strings.ToLower(bad)) {
			t.Errorf("skill.md must not prescribe a workflow via %q", bad)
		}
	}
	for _, want := range []string{
		"a person in\nthe loop and a fully autonomous loop are both valid",
		"when each pass reads its closure first",
	} {
		if !strings.Contains(cli.SkillContent, want) {
			t.Errorf("skill.md must state workflow neutrality %q", want)
		}
	}
}

// TestCLI_ClosureWorkflow exercises the closure-driven UX end-to-end:
// init → review the new nodes → drift → todo shows closures → reset by
// hash → clean. The link is in the start declaration.
func TestCLI_ClosureWorkflow(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"validate", "Validate input."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+cval, :m.validate)\npackage main\nfunc validate() {}\n// d~end(+cval)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}

	// The new spec and marker are pending review. Reset the NODE_ADDED
	// closures to establish the baseline.
	out, code := run("check")
	if code != 1 {
		t.Fatalf("new-node todo: code=%d out=%s", code, out)
	}
	acceptLoop(t, run, out)

	// Baseline should be clean.
	out, code = run("check")
	if code != 0 {
		t.Fatalf("clean todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "PASS") {
		t.Fatalf("clean check: unexpected output: %s", out)
	}

	// Mutate the spec.
	writeModM(t, dir, [2]string{"validate", "Validate input more strictly."})

	// todo should show 1 closure.
	out, code = run("check")
	if code != 1 {
		t.Fatalf("drifted todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "1 open closure: ") {
		t.Fatalf("expected closure output: %s", out)
	}

	// Reset by hash.
	out, code = acceptReviewed(t, run, firstClosureHash(t, out))
	if code != 0 {
		t.Fatalf("reset: code=%d out=%s", code, out)
	}

	// todo should now be clean.
	out, code = run("check")
	if code != 0 {
		t.Fatalf("post-reset todo: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "PASS") {
		t.Fatalf("post-reset check should be clean: %s", out)
	}
}

// TestCLI_JSONTodo: JSON output structure for closures.
func TestCLI_JSONTodo(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"a", "A spec."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.JSONPresenter{})
	}
	if _, code := run("init"); code != 0 {
		t.Fatal("init failed")
	}
	acceptAll(t, dir)

	// Drift the spec.
	writeModM(t, dir, [2]string{"a", "A spec that changed."})

	out, code := run("status", "--json")
	if code != 0 {
		t.Fatalf("status --json: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, `"closures"`) {
		t.Fatalf("JSON missing closures field: %s", out)
	}
	if !strings.Contains(out, `"hash"`) {
		t.Fatalf("JSON missing hash field: %s", out)
	}
}

// TestCLI_InspectEdgesSorted verifies the inspect command emits edges in
// (From, To) lexicographic order — required for diff-stable output
// across runs.
func TestCLI_InspectEdgesSorted(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"a", "A."}, [2]string{"b", "B."}, [2]string{"c", "C."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+za, :m.c)\npackage main\n// d~end(+za)\n"+
			"// d~start(+aa, :m.a)\nvar _ = 1\n// d~end(+aa)\n"+
			"// d~start(+ma, :m.b)\nvar _ = 2\n// d~end(+ma)\n")

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if _, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d", code)
	}
	// The markers are in non-alphabetical order in the file, to expose any
	// storage-order dependence.
	acceptAll(t, dir)

	out, code := run("inspect")
	if code != 0 {
		t.Fatalf("inspect: code=%d\n%s", code, out)
	}

	// Extract the Edges block.
	lines := strings.Split(out, "\n")
	var edgeLines []string
	inEdges := false
	for _, l := range lines {
		if l == "Edges:" {
			inEdges = true
			continue
		}
		if inEdges {
			if l == "" || !strings.HasPrefix(l, "  ") {
				break
			}
			edgeLines = append(edgeLines, strings.TrimSpace(l))
		}
	}
	if len(edgeLines) != 3 {
		t.Fatalf("expected 3 edge lines, got %d: %v", len(edgeLines), edgeLines)
	}
	// Expected order (by From, To):
	//   aa → m.a
	//   ma → m.b
	//   za → m.c
	want := []string{"+aa", "+ma", "+za"}
	for i, w := range want {
		if !strings.HasPrefix(edgeLines[i], w+" ") {
			t.Fatalf("edge %d = %q, expected prefix %q\nfull edge block:\n%s",
				i, edgeLines[i], w, strings.Join(edgeLines, "\n"))
		}
	}
}

// TestCLI_DiffSeedLabel verifies that drift diff annotates each node with
// [SEED] or [citer] based on whether it originated the closure.
func TestCLI_DiffSeedLabel(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"a", "A spec."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if _, code := run("init"); code != 0 {
		t.Fatal("init failed")
	}
	acceptAll(t, dir)

	// Drift the spec. Marker ca is a citer of m.a (via the link edge),
	// so when m.a drifts, m.a is the SEED and ca is the citer.
	writeModM(t, dir, [2]string{"a", "A spec that changed."})

	out, code := run("check")
	if code != 1 {
		t.Fatalf("todo: code=%d out=%s", code, out)
	}
	hash := firstClosureHash(t, out)

	out, code = run("status", hash)
	if code != 0 {
		t.Fatalf("status <hash>: code=%d out=%s", code, out)
	}
	// The seed is the spec. The marker is a citer of the seed.
	if !strings.Contains(out, "Closure "+hash+": seed :m.a changed") {
		t.Fatalf("expected the spec as the seed:\n%s", out)
	}
	if !strings.Contains(out, "  seed    :m.a") {
		t.Fatalf("expected the spec node to be labeled seed:\n%s", out)
	}
	if !strings.Contains(out, "  citer   +ca") {
		t.Fatalf("expected marker +ca as a citer:\n%s", out)
	}
}

// TestCLI_ResetDryRun verifies:
// - Output contains the change-summary lines (preview).
// - state.xml is NOT modified — next todo still reports drift.
// - Exit code is 3 (special dry-run code).
func TestCLI_ResetDryRun(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"a", "A spec."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if _, code := run("init"); code != 0 {
		t.Fatal("init failed")
	}
	acceptAll(t, dir)
	// Drift the spec.
	writeModM(t, dir, [2]string{"a", "A spec that changed."})
	out, code := run("check")
	if code != 1 {
		t.Fatalf("todo: code=%d", code)
	}
	hash := firstClosureHash(t, out)

	// Snapshot state.xml to detect mutation.
	statePath := dir + "/.drift/state.xml"
	beforeBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}

	out, code = run("accept", "--dry-run", hash)
	if code != 3 {
		t.Fatalf("dry-run reset: expected exit 3, got %d\n%s", code, out)
	}
	if !strings.Contains(out, "Preview — no changes written") {
		t.Fatalf("missing preview banner:\n%s", out)
	}
	if !strings.Contains(out, hash) {
		t.Fatalf("missing closure hash in preview:\n%s", out)
	}
	if !strings.Contains(out, "m.a") {
		t.Fatalf("missing spec id in preview:\n%s", out)
	}
	if !strings.Contains(out, "changed") {
		t.Fatalf("missing 'changed' kind in preview:\n%s", out)
	}

	// state.xml must be unchanged.
	afterBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatalf("dry-run mutated state.xml (before=%d bytes, after=%d bytes)", len(beforeBytes), len(afterBytes))
	}

	// Next todo still reports drift.
	out, code = run("check")
	if code != 1 {
		t.Fatalf("after dry-run: expected todo to still drift (code=%d)\n%s", code, out)
	}
}

// TestCLI_ResetSummary verifies that reset prints the change-summary lines
// after applying (same shape as the dry-run preview).
func TestCLI_ResetSummary(t *testing.T) {
	dir := t.TempDir()
	writeModM(t, dir, [2]string{"a", "A spec."})
	testutil.WriteCodeFile(t, dir, "code.go",
		"// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	acceptAll(t, dir)
	writeModM(t, dir, [2]string{"a", "A spec that changed."})
	out, _ := run("check")
	hash := firstClosureHash(t, out)

	out, code := acceptReviewed(t, run, hash)
	if code != 0 {
		t.Fatalf("reset: code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "Closure "+hash+" resolved") {
		t.Fatalf("missing 'Closure HASH resolved' line:\n%s", out)
	}
	if !strings.Contains(out, "m.a") {
		t.Fatalf("missing spec id in post-reset summary:\n%s", out)
	}
	if !strings.Contains(out, "changed") {
		t.Fatalf("missing 'changed' kind in post-reset summary:\n%s", out)
	}

	// Verify baseline actually updated.
	out, code = run("check")
	if code != 0 {
		t.Fatalf("post-reset todo should be clean: code=%d\n%s", code, out)
	}
}

// writeModM writes an entry spec file that imports module m, and m.drift.md
// with one section per spec (local ID, text).
func writeModM(t *testing.T, dir string, specs ...[2]string) {
	t.Helper()
	testutil.WriteSpecFile(t, dir, "main.drift.md", "# main\n\n## Imports\n\n- [m](./m.drift.md)\n")
	var b strings.Builder
	b.WriteString("# m\n")
	for _, sp := range specs {
		b.WriteString("\n## " + sp[0] + "\n\n" + sp[1] + "\n")
	}
	testutil.WriteSpecFile(t, dir, "m.drift.md", b.String())
}

// acceptAll resets every open closure, so the project starts clean.
func acceptAll(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	out, _ := run("check")
	acceptLoop(t, run, out)
	if out, code := run("check"); code != 0 {
		t.Fatalf("project not clean: code=%d\n%s", code, out)
	}
}

// firstClosureHash extracts the first closure hash from a `status` listing.
// It reads the first line that starts with the hash.
func firstClosureHash(t *testing.T, out string) string {
	t.Helper()
	if h := firstClosureHashOrEmpty(out); h != "" {
		return h
	}
	t.Fatalf("could not extract closure hash from output:\n%s", out)
	return ""
}

// TestCLI_LinkCommandsRemoved pins that `drift link` and `drift unlink` are
// gone: links live in the start declarations, so both are unknown commands
// with exit 1, and help does not list them.
func TestCLI_LinkCommandsRemoved(t *testing.T) {
	dir := t.TempDir()
	if out, code := cli.RunWithRender([]string{"init"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	for _, cmd := range []string{"link", "unlink"} {
		out, code := cli.RunWithRender([]string{cmd, "m1", "main.first_spec"}, dir, output.PlainPresenter{})
		if code != 2 || !strings.Contains(out, "unknown command: "+cmd) {
			t.Fatalf("%s: code=%d out=%s", cmd, code, out)
		}
	}
	help, _ := cli.RunWithRender([]string{"help"}, dir, output.PlainPresenter{})
	for _, l := range strings.Split(help, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && (f[0] == "link" || f[0] == "unlink") {
			t.Fatalf("help still lists %q", l)
		}
	}
}

// TestCLI_InitWritesMarkdownStarter pins the 2.0 init: a starter
// main.drift.md with one spec, the 2.0 lock file in .drift/.gitignore, and a
// clean scan of the starter.
func TestCLI_InitWritesMarkdownStarter(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"init"}, dir, output.PlainPresenter{})
	if code != 0 || !strings.Contains(out, "main.drift.md") {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.drift.xml")); err == nil {
		t.Fatal("init must not write main.drift.xml")
	}
	main, err := os.ReadFile(filepath.Join(dir, "main.drift.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Normalize CRLF: a Windows checkout of the embedded template may use it.
	starter := strings.ReplaceAll(string(main), "\r\n", "\n")
	if !strings.HasPrefix(starter, "# main\n") || !strings.Contains(starter, "d~start(") {
		t.Fatalf("starter:\n%s", main)
	}
	// The starter example is not a real spec, so a fresh project is clean.
	if out, code := cli.RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("a fresh init must pass check: code=%d\n%s", code, out)
	}
	ignore, err := os.ReadFile(filepath.Join(dir, ".drift", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignore), "drift-session.lock\n") || strings.Contains(string(ignore), "state.lock") {
		t.Fatalf(".drift/.gitignore:\n%s", ignore)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift", "drift-session.lock")); err != nil {
		t.Fatalf("lock file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift", "state.lock")); err == nil {
		t.Fatal("the 1.x lock file must not be created")
	}
	if out, code := cli.RunWithRender([]string{"check"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("check on the starter: code=%d out=%s", code, out)
	}
}

// TestCLI_MissingEntryFile pins the error when the project has no entry spec
// file: exit 2, and the message names only the 2.0 entry file.
func TestCLI_MissingEntryFile(t *testing.T) {
	dir := t.TempDir()
	if out, code := cli.RunWithRender([]string{"init"}, dir, output.PlainPresenter{}); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	if err := os.Remove(filepath.Join(dir, "main.drift.md")); err != nil {
		t.Fatal(err)
	}
	out, code := cli.RunWithRender([]string{"check"}, dir, output.PlainPresenter{})
	if code != 2 || !strings.Contains(out, "main.drift.md not found") || strings.Contains(out, "drift.xml") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

// TestCLI_AcceptReplacesReset pins step 7: `drift accept <hash>` resolves a
// closure, and `drift reset` is an unknown command. The rate limit and the
// override flag are on accept.
func TestCLI_AcceptReplacesReset(t *testing.T) {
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
	out, _ := run("status")
	hash := firstClosureHash(t, out)
	out, code := acceptReviewed(t, run, hash)
	if code != 0 || !strings.Contains(out, "Closure "+hash+" resolved") {
		t.Fatalf("accept: code=%d\n%s", code, out)
	}
	if out, code := run("reset", hash); code != 2 || !strings.Contains(out, "unknown command: reset") {
		t.Fatalf("reset must be removed: code=%d\n%s", code, out)
	}
	if out, code := run("accept", "--dangerously-override-friction", hash); code != 2 {
		t.Fatalf("accept with an unknown hash: code=%d\n%s", code, out)
	}
	if help, _ := run("help"); strings.Contains(help, "  reset ") || !strings.Contains(help, "a, accept ") {
		t.Fatalf("help must list accept, not reset:\n%s", help)
	}
}

// TestHelp_ConciseAndPerCommand pins the slimmed help menu and
// `drift help <command>`. Catches a return of the long 1.x-style menu and a
// missing per-command help path.
func TestHelp_ConciseAndPerCommand(t *testing.T) {
	dir := t.TempDir()
	help, code := cli.RunWithRender([]string{"help"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("help: code=%d", code)
	}
	for _, gone := range []string{"Closure-driven workflow", "Marker syntax:", "Spec files:", "Themes:"} {
		if strings.Contains(help, gone) {
			t.Errorf("main help still has %q:\n%s", gone, help)
		}
	}
	if !strings.Contains(help, "drift help <command>") {
		t.Errorf("main help must point at `drift help <command>`:\n%s", help)
	}
	out, code := cli.RunWithRender([]string{"help", "status"}, dir, output.PlainPresenter{})
	if code != 0 || !strings.Contains(out, "drift status") {
		t.Fatalf("help status: code=%d\n%s", code, out)
	}
	if _, code := cli.RunWithRender([]string{"help", "nope"}, dir, output.PlainPresenter{}); code != 2 {
		t.Fatalf("help nope must exit 2, got %d", code)
	}
}

// TestError_HelpIsNotRed pins that the help menu after an error is not
// colored. Catches the whole ErrorResult.Message being wrapped in red.
func TestError_HelpIsNotRed(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"nope"}, dir, output.ColorPresenter{Theme: output.DefaultTheme})
	if code != 2 {
		t.Fatalf("code=%d", code)
	}
	if out != "\x1b[31munknown command: nope\x1b[0m" {
		t.Fatalf("output must be only the red error line:\n%q", out)
	}
}
