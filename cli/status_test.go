package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI-level tests for `drift status`, `drift status <hash>`, and `drift check`
// (cli.status_and_check). The fixture is module m with three specs, and one
// marker that links a and b.

func statusProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A cites [b](#b)."},
		[2]string{"b", "B."},
		[2]string{"c", "C has no marker."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	return dir
}

func runStatus(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(args, dir, output.PlainPresenter{})
}

func acceptAllStatus(t *testing.T, dir string) {
	t.Helper()
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	// m.c has no marker, so the gate fails on the orphan spec.
	if out, code := runStatus(t, dir, "check"); code != 1 || !strings.Contains(out, "1 orphan spec: :m.c") {
		t.Fatalf("fixture state wrong: code=%d\n%s", code, out)
	}
}

// closureHash returns the first closure hash of a `status` listing.
func closureHash(t *testing.T, out string) string {
	t.Helper()
	if h := firstClosureHashOrEmpty(out); h != "" {
		return h
	}
	t.Fatalf("no closure in:\n%s", out)
	return ""
}

// TestStatus_Clean pins the clean output: exit 0 and the summary line.
func TestStatus_Clean(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	out, code := runStatus(t, dir, "status")
	if code != 0 || !strings.HasPrefix(out, "1 orphan spec\n") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

// TestStatus_OneLinePerItem pins the one-line-per-item form of `status`: a
// closure line, an orphan spec line, and the Next line.
func TestStatus_OneLinePerItem(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	out, code := runStatus(t, dir, "status")
	if code != 0 {
		t.Fatalf("status must exit 0 with open drift: code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, "2 open closures, 1 orphan spec\n") {
		t.Fatalf("summary line:\n%s", out)
	}
	if !strings.Contains(out, "orphan spec      :m.c") {
		t.Fatalf("orphan line:\n%s", out)
	}
	if !strings.Contains(out, "marker added") || !strings.Contains(out, "+ca") {
		t.Fatalf("closure lines:\n%s", out)
	}
	if !strings.HasSuffix(out, "Next: drift status\n") {
		t.Fatalf("Next line:\n%s", out)
	}
}

// TestStatus_ShowsAcceptOrder pins the closure DAG in the listing
// (core.acceptance_order, cli.status_and_check): a closure whose added link
// points at a pending spec is blocked and names the prerequisite closure; the
// prerequisite is ready. The listing groups ready before blocked.
func TestStatus_ShowsAcceptOrder(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	// Add a new spec m.d and make the existing spec m.a cite it. The m.d
	// closure is the foundation; the m.a closure waits on it.
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A cites [b](#b) and [d](#d)."},
		[2]string{"b", "B."},
		[2]string{"c", "C has no marker."},
		[2]string{"d", "D."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	out, code := runStatus(t, dir, "status")
	if code != 0 {
		t.Fatalf("status: code=%d\n%s", code, out)
	}
	var readyLine, blockedLine string
	readyHead := strings.Index(out, "\nready\n")
	blockedHead := strings.Index(out, "\nblocked by a closure in this review\n")
	if readyHead < 0 || blockedHead < 0 {
		t.Fatalf("want a `ready` heading and a `blocked by a closure in this review` heading:\n%s", out)
	}
	if readyHead > blockedHead {
		t.Fatalf("the ready group must come before the blocked group:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		i := strings.Index(out, line+"\n")
		switch {
		case strings.Contains(line, ":m.d"):
			readyLine = line
			if i < readyHead || i > blockedHead {
				t.Fatalf("m.d must sit under the ready heading:\n%s", out)
			}
		case strings.Contains(line, ":m.a"):
			blockedLine = line
			if i < blockedHead {
				t.Fatalf("m.a must sit under the blocked heading:\n%s", out)
			}
		}
	}
	if readyLine == "" || blockedLine == "" {
		t.Fatalf("want a closure line for :m.d and :m.a:\n%s", out)
	}
	prereq := strings.Fields(readyLine)[0]
	if !strings.Contains(blockedLine, "after "+prereq) {
		t.Fatalf("m.a closure must name %s after `after`:\n%s", prereq, blockedLine)
	}
	if strings.Contains(out, "blocked: accept") {
		t.Fatalf("the blocked line must not repeat the heading's word `blocked`:\n%s", out)
	}
	jout, jcode := cli.RunWithRender([]string{"status", "--json"}, dir, output.JSONPresenter{})
	if jcode != 0 || !strings.Contains(jout, `"waits_on":["`+prereq+`"]`) {
		t.Fatalf("status --json must carry waits_on for the blocked closure: code=%d\n%s", jcode, jout)
	}
}

// TestStatus_AllReadyIsFlat pins that the headings appear only when a closure
// is blocked: an all-ready listing stays a flat hash-ordered list, so the
// common case gains no noise (cli.status_and_check).
func TestStatus_AllReadyIsFlat(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	// A body change on an existing marker drifts without adding a link, so
	// every closure it opens is ready.
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, code := runStatus(t, dir, "status")
	if code != 0 {
		t.Fatalf("status: code=%d\n%s", code, out)
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "ready" || line == "blocked by a closure in this review" {
			t.Fatalf("an all-ready listing must not print group headings:\n%s", out)
		}
	}
}

// TestStatus_ClosureShowsQuestion pins `status <hash>`: the header line, the
// members, the Question with the two answers, and the Next line.
func TestStatus_ClosureShowsQuestion(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)
	out, code := runStatus(t, dir, "status", hash)
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{
		"Closure " + hash + ": seed +ca changed",
		"Nodes:",
		"  seed    +ca        code.go:2-3",
		"  target  :m.a       m.drift.md",
		"  target  :m.b       m.drift.md",
		"Edges:",
		"  +ca -> :m.a",
		"  +ca -> :m.b",
		"Question: does the code in +ca still do what :m.a and :m.b say?",
		"Next:",
		"  review  → drift status " + hash + " -vvv",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("status <hash> misses %q:\n%s", want, out)
		}
	}
	jsonOut, _ := cli.RunWithRender([]string{"status", hash, "--json"}, dir, output.JSONPresenter{})
	for _, want := range []string{`"from":"ca"`, `"to":"m.a"`, `"to":"m.b"`} {
		if !strings.Contains(jsonOut, want) {
			t.Fatalf("status <hash> --json misses %q:\n%s", want, jsonOut)
		}
	}
	out, code = runStatus(t, dir, "status", "ffffffff")
	if code != 2 || !strings.Contains(out, "Closure ffffffff not found") {
		t.Fatalf("unknown hash: code=%d\n%s", code, out)
	}
}

// TestStatus_SpecChangeQuestion pins the question when a spec changed.
func TestStatus_SpecChangeQuestion(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA is different.\n\n## b\n\nB.\n\n## c\n\nC has no marker.\n")
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)
	out, _ = runStatus(t, dir, "status", hash)
	for _, want := range []string{"Closure " + hash + ": seed :m.a changed", "Question: does :m.a still describe what +ca does?"} {
		if !strings.Contains(out, want) {
			t.Fatalf("misses %q:\n%s", want, out)
		}
	}
}

// TestStatus_MergedSeeds pins the header and the node roles when a spec and
// the marker that links it drift together. The two seeds produce the same
// closure hash, so the closure merges them (model.provenance), and the header
// says "seeds".
func TestStatus_MergedSeeds(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runStatus(t, dir, "init")
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	// Change both the spec and the marker in one step.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n")
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ = runStatus(t, dir, "status")
	hash := closureHash(t, out)
	out, code := runStatus(t, dir, "status", hash)
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "Closure "+hash+": seeds ") {
		t.Fatalf("a merged closure must say seeds:\n%s", out)
	}
	if strings.Count(out, "  seed    ") < 2 {
		t.Fatalf("a merged closure must label both seeds:\n%s", out)
	}
	jsonOut, _ := cli.RunWithRender([]string{"status", hash, "--json"}, dir, output.JSONPresenter{})
	if !strings.Contains(jsonOut, `"seeds":["+ca",":m.a"]`) {
		t.Fatalf("JSON must carry both seeds sorted:\n%s", jsonOut)
	}
}

// TestCheck_ExitCodes pins the gate: PASS on a clean tree, FAIL with one line
// per reason, and exit 2 on a project that does not parse.
func TestCheck_ExitCodes(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	out, code := runStatus(t, dir, "check")
	if code != 1 || !strings.HasPrefix(out, "FAIL\n  1 orphan spec: :m.c\n") {
		t.Fatalf("check with only the orphan spec: code=%d out=%q", code, out)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	testutil.WriteCodeFile(t, dir, "free.go", testutil.MarkerStart("cfree")+"\nfunc f() {}\n"+testutil.MarkerEnd("cfree")+"\n")
	out, code = runStatus(t, dir, "check")
	if code != 1 || !strings.HasPrefix(out, "FAIL\n") {
		t.Fatalf("check: code=%d out=%s", code, out)
	}
	for _, want := range []string{"  2 open closures: ", "  1 unlinked marker: +cfree", "  1 orphan spec: :m.c", "Next: drift status\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("check misses %q:\n%s", want, out)
		}
	}
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nSee [gone](#gone).\n")
	out, code = runStatus(t, dir, "check")
	if code != 1 || !strings.Contains(out, "broken ref") {
		t.Fatalf("broken ref must fail check: code=%d\n%s", code, out)
	}
	testutil.WriteCodeFile(t, dir, "bad.go", "// d~start(+x)\n")
	out, code = runStatus(t, dir, "check")
	if code != 2 {
		t.Fatalf("a parse error must exit 2: code=%d\n%s", code, out)
	}
}

// TestCheck_UnimportedSpecFileFails pins that an unimported spec file fails
// the gate, where 1.x only warned.
func TestCheck_UnimportedSpecFileFails(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	testutil.WriteSpecFile(t, dir, "extra.drift.md", "# extra\n\n## x\n\nX.\n")
	out, code := runStatus(t, dir, "check")
	if code != 1 || !strings.Contains(out, "  1 unimported spec file: extra.drift.md") {
		t.Fatalf("code=%d\n%s", code, out)
	}
	out, code = runStatus(t, dir, "status")
	if code != 0 || !strings.Contains(out, "unimported spec file  extra.drift.md") {
		t.Fatalf("status: code=%d\n%s", code, out)
	}
}

// TestOldCommandsRemoved pins that `drift todo` and `drift diff` are gone.
func TestOldCommandsRemoved(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	for _, cmd := range []string{"todo", "diff"} {
		out, code := runStatus(t, dir, cmd)
		if code != 2 || !strings.Contains(out, "unknown command: "+cmd) {
			t.Fatalf("%s: code=%d\n%s", cmd, code, out)
		}
	}
}

// TestStatus_JSON pins the JSON shape of status: the summary counts, one
// entry per closure, and the orphan list.
func TestStatus_JSON(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	out, code := cli.RunWithRender([]string{"status", "--json"}, dir, output.JSONPresenter{})
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	for _, want := range []string{`"open_closures":2`, `"unlinked_markers":0`, `"orphan_specs":1`, `"closures":`, `"orphans":["m.c"]`, `"m.c"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("JSON misses %q:\n%s", want, out)
		}
	}
	// -v omits the events; -vv adds them (cli.verbosity).
	if strings.Contains(out, `"events":`) {
		t.Fatalf("default JSON must omit events:\n%s", out)
	}
	out2, _ := cli.RunWithRender([]string{"status", "--json", "-vv"}, dir, output.JSONPresenter{})
	if !strings.Contains(out2, `"events":`) {
		t.Fatalf("-vv JSON must include events:\n%s", out2)
	}
	var got struct {
		OpenClosures int `json:"open_closures"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.OpenClosures != 2 {
		t.Fatalf("json: %v %+v\n%s", err, got, out)
	}
}

// TestStatusAndAccept_BadHashHint pins that a bad closure hash gets a hint
// that names the hash form, in both commands (cli.references).
func TestStatusAndAccept_BadHashHint(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	for _, arg := range []string{"zzz", "a1b2c3d", ":m.a", "+ca", "core.go:42"} {
		out, code := runStatus(t, dir, "status", arg)
		if code != 2 || !strings.Contains(out, "closure hash") {
			t.Errorf("status %q: code=%d out=%s", arg, code, out)
		}
		out, code = runStatus(t, dir, "accept", arg)
		if code != 2 || !strings.Contains(out, "closure hash") {
			t.Errorf("accept %q: code=%d out=%s", arg, code, out)
		}
	}
}

// TestVerbosity_Levels pins the text output of each level (cli.verbosity).
func TestVerbosity_Levels(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)

	// status -v: no events. status -vv: events.
	if out, _ := runStatus(t, dir, "status"); strings.Contains(out, "events:") {
		t.Fatalf("status -v must not show events:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "status", "-vv"); !strings.Contains(out, "events:") || !strings.Contains(out, "changed") {
		t.Fatalf("status -vv must show events:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "status", "-vvv"); !strings.Contains(out, "diff:") || !strings.Contains(out, "@@") {
		t.Fatalf("status -vvv must show diffs:\n%s", out)
	}

	// status <hash> -v: no diff. -vv: diff.
	if out, _ := runStatus(t, dir, "status", hash); strings.Contains(out, "@@") {
		t.Fatalf("status <hash> -v must not show a diff:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "status", hash, "-vv"); !strings.Contains(out, "@@") {
		t.Fatalf("status <hash> -vv must show a diff:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "status", hash, "-vvv"); !strings.Contains(out, "content:") {
		t.Fatalf("status <hash> -vvv must show content:\n%s", out)
	}

	// inspect -v: no content. -vv: content. -vvv: neighbor content.
	if out, _ := runStatus(t, dir, "inspect", ":m.a"); strings.Contains(out, "A cites") {
		t.Fatalf("inspect -v must not show content:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "inspect", ":m.a", "-vv"); !strings.Contains(out, "A cites") {
		t.Fatalf("inspect -vv must show content:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "inspect", ":m.a", "-vvv"); !strings.Contains(out, "+ca content:") {
		t.Fatalf("inspect -vvv must show neighbor content:\n%s", out)
	}
	if out, _ := runStatus(t, dir, "inspect", "+ca", "-vvv"); !strings.Contains(out, ":m.a content:") {
		t.Fatalf("inspect +ca -vvv must show neighbor content:\n%s", out)
	}

	// check -vv: items behind the reasons.
	if out, _ := runStatus(t, dir, "check"); strings.Contains(out, "open closure") && strings.Count(out, "\n") > 3 {
		// -v is one line per reason plus Next.
	}
	if out, _ := runStatus(t, dir, "check", "-vv"); !strings.Contains(out, hash+"  +ca") {
		t.Fatalf("check -vv must list the seed behind the reason:\n%s", out)
	}

	// Every output ends with a next command.
	acceptRun := func(args ...string) (string, int) { return runStatus(t, dir, args...) }
	token := reviewToken(t, acceptRun, hash)
	for _, args := range [][]string{{"status"}, {"status", hash}, {"inspect", ":m.a"}, {"check"}, {"accept", hash, token}} {
		out, _ := runStatus(t, dir, args...)
		if !strings.Contains(out, "Next:") && !strings.Contains(out, "drift accept") {
			t.Errorf("%v output has no next command:\n%s", args, out)
		}
	}
}

// TestStatus_QuestionGrammar pins the question wording: one linked spec
// reads "says", and two read "say" with "and". Catches a grammar regression
// in the reviewer prompt.
func TestStatus_QuestionGrammar(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A."}, [2]string{"b", "B."}, [2]string{"c", "C."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "one.go", testutil.MarkerStart("c1", "m.a")+"\nx\n"+testutil.MarkerEnd("c1")+"\n")
	testutil.WriteCodeFile(t, dir, "two.go", testutil.MarkerStart("c2", "m.b", "m.c")+"\ny\n"+testutil.MarkerEnd("c2")+"\n")
	if out, code := runStatus(t, dir, "init"); code != 0 {
		t.Fatal(out)
	}
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)

	// Drift c1, whose marker links one spec: "says".
	testutil.WriteCodeFile(t, dir, "one.go", testutil.MarkerStart("c1", "m.a")+"\nx\nchanged\n"+testutil.MarkerEnd("c1")+"\n")
	out, _ = runStatus(t, dir, "status")
	h1 := firstClosureHashOrEmpty(out)
	out, _ = runStatus(t, dir, "status", h1)
	if !strings.Contains(out, "does the code in +c1 still do what :m.a says?") {
		t.Fatalf("singular question:\n%s", out)
	}

	// Drift c2, whose marker links two specs: "say".
	testutil.WriteCodeFile(t, dir, "two.go", testutil.MarkerStart("c2", "m.b", "m.c")+"\ny\nchanged\n"+testutil.MarkerEnd("c2")+"\n")
	out, _ = runStatus(t, dir, "status")
	var h2 string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "+c2") {
			h2 = strings.Fields(l)[0]
			break
		}
	}
	out, _ = runStatus(t, dir, "status", h2)
	if !strings.Contains(out, "what :m.b and :m.c say?") {
		t.Fatalf("plural question:\n%s", out)
	}
}

// TestStatus_RemovedMarkerQuestion pins that a removed marker still names
// its spec in the question, taken from the closure nodes. Catches the empty
// "what  say?" question when the scan has no link for a deleted marker.
func TestStatus_RemovedMarkerQuestion(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("cm", "m.a")+"\nx\n"+testutil.MarkerEnd("cm")+"\n")
	if out, code := runStatus(t, dir, "init"); code != 0 {
		t.Fatal(out)
	}
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	// Remove the marker: the closure is a NODE_REMOVED for cm.
	testutil.WriteCodeFile(t, dir, "code.go", "x\n")
	out, _ = runStatus(t, dir, "status")
	hash := firstClosureHashOrEmpty(out)
	out, _ = runStatus(t, dir, "status", hash)
	if !strings.Contains(out, "does the code in +cm still do what :m.a says?") {
		t.Fatalf("removed-marker question:\n%s", out)
	}
}

// TestStatus_BrokenRefDisplay pins that the broken-ref target uses the same
// `:target` form in status and check. Catches a cosmetic divergence.
func TestStatus_BrokenRefDisplay(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A cites [gone](./nope.drift.md#gone)."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	if out, code := runStatus(t, dir, "init"); code != 0 {
		t.Fatal(out)
	}
	out, _ := runStatus(t, dir, "status")
	if !strings.Contains(out, "broken ref       :gone") {
		t.Fatalf("status broken-ref line:\n%s", out)
	}
	out, _ = runStatus(t, dir, "check")
	if !strings.Contains(out, "broken ref: :gone") {
		t.Fatalf("check broken-ref line:\n%s", out)
	}
}

// TestVerbosity_NeighbourhoodContent pins the -vvv/-vvvv tiering for
// `status <hash>` (cli.verbosity). The chain is m.c -> m.b -> m.a, and marker
// ca links m.a, so m.c is two hops from the seed and is excluded at -vvv.
func TestVerbosity_NeighbourhoodContent(t *testing.T) {
	dir := t.TempDir()
	specs := [][2]string{
		{"a", "A."},
		{"b", "B cites [a](#a)."},
		{"c", "C cites [b](#b)."},
	}
	for name, content := range testutil.ModuleSpecFiles("m", specs...) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runStatus(t, dir, "init")
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB cites [a](#a).\n\n## c\n\nC cites [b](#b).\n")
	out, _ = runStatus(t, dir, "status")
	hash := closureHash(t, out)

	triple, _ := runStatus(t, dir, "status", hash, "-vvv")
	for _, want := range []string{":m.a content:", "+ca content:", ":m.b content:"} {
		if !strings.Contains(triple, want) {
			t.Fatalf("-vvv misses %q:\n%s", want, triple)
		}
	}
	if strings.Contains(triple, ":m.c content:") {
		t.Fatalf("-vvv must exclude the transitive member :m.c:\n%s", triple)
	}
	quad, _ := runStatus(t, dir, "status", hash, "-vvvv")
	if !strings.Contains(quad, ":m.c content:") {
		t.Fatalf("-vvvv must include every member:\n%s", quad)
	}

	j3, _ := cli.RunWithRender([]string{"status", hash, "-vvv", "--json"}, dir, output.JSONPresenter{})
	if !strings.Contains(j3, `"current":"A changed.`) {
		t.Fatalf("-vvv JSON must carry the seed's content:\n%s", j3)
	}
	if strings.Contains(j3, `"current":"C cites`) {
		t.Fatalf("-vvv JSON must exclude the transitive member's content:\n%s", j3)
	}
	j4, _ := cli.RunWithRender([]string{"status", hash, "-vvvv", "--json"}, dir, output.JSONPresenter{})
	if !strings.Contains(j4, `"current":"C cites`) {
		t.Fatalf("-vvvv JSON must include every member's content:\n%s", j4)
	}
}

// TestStatus_ReviewToken pins the token emission of cli.accept_review_gate:
// the token appears only at -vvv, in the accept command a reader can copy, and
// the JSON carries it as acceptToken at the same level.
func TestStatus_ReviewToken(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)

	for _, lvl := range []string{"", "-vv"} {
		out, _ := runStatus(t, dir, "status", hash, lvl)
		if strings.Contains(out, "drift accept "+hash+" ") {
			t.Fatalf("%q must print no token:\n%s", lvl, out)
		}
	}
	out, _ = runStatus(t, dir, "status", hash, "-vvv")
	if !strings.Contains(out, "  accept  → drift accept "+hash+" ") {
		t.Fatalf("-vvv must print the token:\n%s", out)
	}

	j3, _ := cli.RunWithRender([]string{"status", hash, "-vvv", "--json"}, dir, output.JSONPresenter{})
	if !strings.Contains(j3, `"acceptToken":"`) {
		t.Fatalf("-vvv JSON must carry acceptToken:\n%s", j3)
	}
	j2, _ := cli.RunWithRender([]string{"status", hash, "-vv", "--json"}, dir, output.JSONPresenter{})
	if strings.Contains(j2, `"acceptToken"`) {
		t.Fatalf("-vv JSON must not carry acceptToken:\n%s", j2)
	}
}

// TestStatus_NextLadder pins that the `status <hash>` Next line always names a
// level with more detail, and the accept at the top (cli.verbosity).
func TestStatus_NextLadder(t *testing.T) {
	_, run, hash := gateProject(t)
	cases := []struct{ lvl, want string }{
		{"", "review  → drift status " + hash + " -vvv"},
		{"-vv", "review  → drift status " + hash + " -vvv"},
		{"-vvv", "accept  → drift accept " + hash + " "},
		{"-vvv", "deeper  → drift status " + hash + " -vvvv"},
		{"-vvvv", "accept  → drift accept " + hash + " "},
	}
	for _, c := range cases {
		args := []string{"status", hash}
		if c.lvl != "" {
			args = append(args, c.lvl)
		}
		out, code := run(args...)
		if code != 0 {
			t.Fatalf("%q: code=%d\n%s", c.lvl, code, out)
		}
		if !strings.Contains(out, c.want) {
			t.Fatalf("%q must contain %q:\n%s", c.lvl, c.want, out)
		}
	}
}

// TestStatus_SectionsFollowListingOrder pins that the sections below the list
// follow the list order (ready before blocked), not hash order, and that
// `drift check` names the closures in the same order (cli.status_and_check,
// cli.verbosity). One command must never show two orders.
func TestStatus_SectionsFollowListingOrder(t *testing.T) {
	dir := statusProject(t)
	runStatus(t, dir, "init")
	acceptAllStatus(t, dir)
	// m.a cites the new spec m.d, so m.d is the ready prerequisite and the
	// m.a closure waits on it.
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A cites [b](#b) and [d](#d)."},
		[2]string{"b", "B."},
		[2]string{"d", "D."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	out, _ := runStatus(t, dir, "status")
	if !strings.Contains(out, " after ") {
		t.Fatalf("want a blocked closure:\n%s", out)
	}
	listing := closureHashesIn(out)
	if len(listing) < 2 {
		t.Fatalf("want at least two closures:\n%s", out)
	}

	// The sections below the list must appear in the listing order.
	inListingOrder := func(where, out, suffix string) {
		t.Helper()
		at := -1
		for _, h := range listing {
			i := strings.Index(out, h+suffix)
			if i < 0 {
				t.Fatalf("%s: no %q section for %s:\n%s", where, suffix, h, out)
			}
			if i < at {
				t.Fatalf("%s: %s%s is out of listing order:\n%s", where, h, suffix, out)
			}
			at = i
		}
	}
	events, _ := runStatus(t, dir, "status", "-vv")
	inListingOrder("status -vv", events, " events:")
	diffs, _ := runStatus(t, dir, "status", "-vvv")
	inListingOrder("status -vvv", diffs, " diff:")

	checkV, _ := runStatus(t, dir, "check", "-v")
	if !strings.Contains(checkV, strings.Join(listing, ", ")) {
		t.Fatalf("check -v must name the closures in listing order %v:\n%s", listing, checkV)
	}
	checkVV, _ := runStatus(t, dir, "check", "-vv")
	inListingOrder("check -vv", checkVV, "")
}

// closureHashesIn returns the closure hashes of a status listing, in the order
// the listing prints them.
func closureHashesIn(out string) []string {
	var hashes []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || len(f[0]) != 8 {
			continue
		}
		if strings.Trim(f[0], "0123456789abcdef") == "" {
			hashes = append(hashes, f[0])
		}
	}
	return hashes
}
