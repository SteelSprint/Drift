package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI surface edge cases. This file pins the error paths, the JSON shapes,
// and the boundary behavior of every command that a user can reach. The
// fixture is module m with specs a (cites b) and b, and marker +ca.

func surfaceProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A cites [b](#b)."},
		[2]string{"b", "B."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\nfunc b() {}\n"+testutil.MarkerEnd("ca")+"\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	out, _ := run("status")
	acceptLoop(t, func(args ...string) (string, int) { return run(args...) }, out)
	if out, code := run("check"); code != 0 {
		t.Fatalf("fixture not clean: %d\n%s", code, out)
	}
	return dir
}

func surfaceRun(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(args, dir, output.PlainPresenter{})
}

func surfaceJSON(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(args, dir, output.JSONPresenter{})
}

// TestSurface_ErrorPaths pins the exit-2 error path of every command's bad
// input. A table keeps the whole surface in one place.
func TestSurface_ErrorPaths(t *testing.T) {
	dir := surfaceProject(t)
	cases := []struct {
		name string
		args []string
	}{
		{"unknown command", []string{"bogus"}},
		{"unknown flag", []string{"status", "--bogus"}},
		{"status bad hash", []string{"status", "zzz"}},
		{"status unknown hash", []string{"status", "ffffffff"}},
		{"status extra arg", []string{"status", ":m.a", ":m.b"}},
		{"accept no args", []string{"accept"}},
		{"accept bad hash", []string{"accept", "zz"}},
		{"accept unknown hash dry-run", []string{"accept", "--dry-run", "ffffffff"}},
		{"accept no token", []string{"accept", "ffffffff"}},
		{"inspect unknown spec", []string{"inspect", ":m.nope"}},
		{"inspect unknown marker", []string{"inspect", "+nope"}},
		{"inspect unknown module", []string{"inspect", ":nomod"}},
		{"inspect two refs", []string{"inspect", ":m.a", ":m.b"}},
		{"tree unknown spec", []string{"tree", ":m.nope"}},
		{"tree unknown marker", []string{"tree", "+nope"}},
		{"tree unknown module", []string{"tree", ":nomod"}},
		{"tree no arg", []string{"tree"}},
		{"tree bad depth", []string{"tree", "+ca", "--depth", "x"}},
		{"mark one arg", []string{"mark", "code.go:1-1"}},
		{"mark spec file", []string{"mark", "m.drift.md:1-1", "+x", ":m.a"}},
		{"mark unknown type", []string{"mark", "foo.xyz:1-1", "+x", ":m.a"}},
		{"mark reversed range", []string{"mark", "code.go:5-2", "+x", ":m.a"}},
		{"rename unknown source", []string{"rename", ":m.nope", ":m.q"}},
		{"rename kind mismatch", []string{"rename", ":m.a", "+ca"}},
		{"rename module mismatch", []string{"rename", ":m.a", ":other.q"}},
		{"rename one arg", []string{"rename", ":m.a"}},
		{"doctor no subcommand", []string{"doctor"}},
		{"doctor unknown subcommand", []string{"doctor", "bogus"}},
		{"docs unknown section", []string{"docs", "bogus"}},
		{"completion no shell", []string{"completion"}},
		{"completion bad shell", []string{"completion", "badshell"}},
		{"ref two dots", []string{"inspect", ":a.b.c"}},
		{"ref marker with dot", []string{"inspect", "+a.b"}},
		{"ref bare word", []string{"inspect", "core"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, code := surfaceRun(t, dir, c.args...)
			if code != 2 {
				t.Fatalf("%v: code=%d, want 2\n%s", c.args, code, out)
			}
			if strings.TrimSpace(out) == "" {
				t.Fatalf("%v: exit 2 with no message", c.args)
			}
		})
	}
}

// TestSurface_NotInitialized pins that every reader refuses an uninitialized
// directory with exit 2.
func TestSurface_NotInitialized(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"status"}, {"check"}, {"inspect"}, {"tree", "+ca"},
		{"coverage"},
	} {
		out, code := surfaceRun(t, dir, args...)
		if code != 2 {
			t.Fatalf("%v on a fresh dir: code=%d\n%s", args, code, out)
		}
	}
}

// TestSurface_InitIdempotent pins that a second `drift init` is a no-op that
// exits 0 and says so.
func TestSurface_InitIdempotent(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceRun(t, dir, "init")
	if code != 0 || !strings.Contains(out, "Already initialized") {
		t.Fatalf("second init: code=%d\n%s", code, out)
	}
}

// TestSurface_CleanJSON pins the JSON shape of a clean project: every count
// zero and every list an empty array, never null.
func TestSurface_CleanJSON(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceJSON(t, dir, "status", "--json")
	if code != 0 {
		t.Fatalf("status --json: code=%d\n%s", code, out)
	}
	var s struct {
		OpenClosures int               `json:"open_closures"`
		Closures     []json.RawMessage `json:"closures"`
		Unlinked     []string          `json:"unlinked"`
		Orphans      []string          `json:"orphans"`
		Broken       []string          `json:"broken"`
	}
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("status --json is not valid JSON: %v\n%s", err, out)
	}
	if s.OpenClosures != 0 || len(s.Closures) != 0 {
		t.Fatalf("clean project must have no closures: %+v", s)
	}
	// The lists must be `[]`, not `null`, so a consumer can iterate blindly.
	for _, want := range []string{`"unlinked":[]`, `"orphans":[]`, `"broken":[]`, `"closures":[]`} {
		if !strings.Contains(out, want) {
			t.Fatalf("clean JSON misses %q:\n%s", want, out)
		}
	}
}

// TestSurface_CheckJSON pins `check --json` on both a clean and a dirty tree.
func TestSurface_CheckJSON(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceJSON(t, dir, "check", "--json")
	if code != 0 {
		t.Fatalf("clean check --json: code=%d\n%s", code, out)
	}
	var clean struct {
		Pass    bool     `json:"pass"`
		Reasons []string `json:"reasons"`
	}
	if err := json.Unmarshal([]byte(out), &clean); err != nil || !clean.Pass {
		t.Fatalf("clean check JSON: err=%v got=%+v\n%s", err, clean, out)
	}
	// Dirty: add a spec with no marker, which fails the gate with an orphan.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b).\n\n## b\n\nB.\n\n## c\n\nC.\n")
	out, code = surfaceJSON(t, dir, "check", "--json")
	if code != 1 {
		t.Fatalf("dirty check --json: code=%d, want 1\n%s", code, out)
	}
	var dirty struct {
		Pass    bool     `json:"pass"`
		Reasons []string `json:"reasons"`
	}
	if err := json.Unmarshal([]byte(out), &dirty); err != nil || dirty.Pass || len(dirty.Reasons) == 0 {
		t.Fatalf("dirty check JSON: err=%v got=%+v\n%s", err, dirty, out)
	}
	if !strings.Contains(out, "orphan") {
		t.Fatalf("dirty reasons must name the orphan:\n%s", out)
	}
}

// TestSurface_InspectFileLocation pins the file-location form: a line inside a
// marker lists it, and a line outside every marker says so, both exit 0.
func TestSurface_InspectFileLocation(t *testing.T) {
	dir := surfaceProject(t)
	// code.go: the marker +ca spans lines 2-4 (1-based).
	out, code := surfaceRun(t, dir, "inspect", "code.go:3")
	if code != 0 || !strings.Contains(out, "+ca") {
		t.Fatalf("inspect code.go:3 must list +ca: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "inspect", "code.go:1")
	if code != 0 || !strings.Contains(out, "+ca") {
		t.Fatalf("inspect code.go:1 must list +ca (inside the marker): code=%d\n%s", code, out)
	}
	// A file with no marker at all, and a line past the end of a file, both
	// report that no marker contains the location, and both exit 0.
	writeFile(t, dir, "plain.go", "package main\n")
	out, code = surfaceRun(t, dir, "inspect", "plain.go:1")
	if code != 0 || !strings.Contains(out, "No marker contains plain.go:1") {
		t.Fatalf("inspect plain.go:1 must report none: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "inspect", "code.go:9999")
	if code != 0 || !strings.Contains(out, "No marker contains code.go:9999") {
		t.Fatalf("inspect code.go:9999: code=%d\n%s", code, out)
	}
}

// TestSurface_InspectJSONShapes pins the JSON object of each inspect form.
func TestSurface_InspectJSONShapes(t *testing.T) {
	dir := surfaceProject(t)
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"inspect", "--json"}, []string{`"specs":`, `"markers":`, `"edges":`, `"next":"drift inspect"`}},
		{[]string{"inspect", ":m", "--json"}, []string{`"id":"m"`, `"specs":`}},
		{[]string{"inspect", ":m.a", "--json"}, []string{`"id":"m.a"`, `"module":"m"`, `"cites":["m.b"]`}},
		{[]string{"inspect", "+ca", "--json"}, []string{`"id":"ca"`, `"specs":["m.a","m.b"]`}},
		{[]string{"inspect", "code.go:3", "--json"}, []string{`"path":"code.go"`}},
	}
	for _, c := range cases {
		out, code := surfaceJSON(t, dir, c.args...)
		if code != 0 {
			t.Fatalf("%v: code=%d\n%s", c.args, code, out)
		}
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Fatalf("%v: JSON misses %q:\n%s", c.args, want, out)
			}
		}
	}
}

// TestSurface_TreeDepth pins the --depth boundary: 0 prints the root alone and
// the footer still counts the root.
func TestSurface_TreeDepth(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceRun(t, dir, "tree", "+ca", "--depth", "0")
	if code != 0 {
		t.Fatalf("tree --depth 0: code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, "+ca\n") || !strings.Contains(out, "1 node, 0 edges, depth 0") {
		t.Fatalf("tree --depth 0 must print the root alone:\n%s", out)
	}
	// A negative depth is not a valid --depth, so it must exit 2.
	if out, code := surfaceRun(t, dir, "tree", "+ca", "--depth", "-1"); code != 2 {
		t.Fatalf("tree --depth -1 must exit 2: code=%d\n%s", code, out)
	}
}

// TestSurface_Complete pins the completion source: without `--` the words are
// not a command line (all commands print); with `--` the position decides the
// candidates, and an unknown command prints nothing.
func TestSurface_Complete(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceRun(t, dir, "complete", "--", "st")
	if code != 0 || !strings.Contains(out, "status") || strings.Contains(out, "check") {
		t.Fatalf("complete -- st: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "complete", "--", "status", "-")
	if code != 0 || !strings.Contains(out, "--json") {
		t.Fatalf("complete -- status -: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "complete", "--", "inspect", ":")
	if code != 0 || !strings.Contains(out, ":m.a") {
		t.Fatalf("complete -- inspect :: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "complete", "--", "bogus", "cmd")
	if code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("complete -- bogus cmd must print nothing: code=%d\n%s", code, out)
	}
}

// TestSurface_CompletionKnownShells pins that each supported shell prints a
// script and exits 0.
func TestSurface_CompletionKnownShells(t *testing.T) {
	dir := surfaceProject(t)
	for _, shell := range []string{"bash", "fish", "powershell", "zsh"} {
		out, code := surfaceRun(t, dir, "completion", shell)
		if code != 0 || strings.TrimSpace(out) == "" {
			t.Fatalf("completion %s: code=%d\n%s", shell, code, out)
		}
	}
}

// TestSurface_CoverageJSON pins the coverage report shape on a small project.
func TestSurface_CoverageJSON(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceJSON(t, dir, "coverage", "--json")
	if code != 0 {
		t.Fatalf("coverage --json: code=%d\n%s", code, out)
	}
	var cov struct {
		Files  []json.RawMessage `json:"files"`
		Totals struct {
			MarkersTotal int `json:"markersTotal"`
		} `json:"totals"`
	}
	if err := json.Unmarshal([]byte(out), &cov); err != nil {
		t.Fatalf("coverage --json is not valid JSON: %v\n%s", err, out)
	}
	if cov.Totals.MarkersTotal != 1 {
		t.Fatalf("want 1 marker counted, got %+v", cov.Totals)
	}
}

// TestSurface_MarkDryRunWritesNothing pins that `mark --dry-run` exits 3 and
// leaves the file byte-identical.
func TestSurface_MarkDryRunWritesNothing(t *testing.T) {
	dir := surfaceProject(t)
	before := readFile(t, dir, "code.go")
	out, code := surfaceRun(t, dir, "mark", "--dry-run", "code.go:2-3", "+cb", ":m.a")
	if code != 3 {
		t.Fatalf("mark --dry-run must exit 3: code=%d\n%s", code, out)
	}
	if after := readFile(t, dir, "code.go"); after != before {
		t.Fatalf("mark --dry-run edited the file:\n%s", after)
	}
}

// TestSurface_MarkUnknownFileType pins the hint when the file type is unknown.
func TestSurface_MarkUnknownFileType(t *testing.T) {
	dir := surfaceProject(t)
	writeFile(t, dir, "data.unknownext", "one\ntwo\nthree\n")
	out, code := surfaceRun(t, dir, "mark", "data.unknownext:1-2", "+cx", ":m.a")
	if code != 2 || !strings.Contains(out, "unknown file type") {
		t.Fatalf("mark unknown type: code=%d\n%s", code, out)
	}
}

// TestSurface_RenameDryRunWritesNothing pins that `rename --dry-run` exits 3,
// lists the files, and changes nothing.
func TestSurface_RenameDryRunWritesNothing(t *testing.T) {
	dir := surfaceProject(t)
	before := readFile(t, dir, "m.drift.md")
	out, code := surfaceRun(t, dir, "rename", "--dry-run", ":m.b", ":m.bee")
	if code != 3 || !strings.Contains(out, "Would edit") {
		t.Fatalf("rename --dry-run must exit 3 and list files: code=%d\n%s", code, out)
	}
	if after := readFile(t, dir, "m.drift.md"); after != before {
		t.Fatalf("rename --dry-run edited the file:\n%s", after)
	}
}

// TestSurface_DoctorVersionMigrateOnCurrent pins that migration on an already
// 2.0 project writes nothing and exits 2.
func TestSurface_DoctorVersionMigrateOnCurrent(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceRun(t, dir, "doctor", "version-migrate")
	if code != 2 || !strings.Contains(out, "Nothing was written") {
		t.Fatalf("doctor version-migrate on 2.0: code=%d\n%s", code, out)
	}
}

// TestSurface_DocsListAndSection pins the docs command: the list, a known
// section, and an unknown section.
func TestSurface_DocsListAndSection(t *testing.T) {
	dir := surfaceProject(t)
	out, code := surfaceRun(t, dir, "docs")
	if code != 0 || !strings.Contains(out, "getting-started") {
		t.Fatalf("docs list: code=%d\n%s", code, out)
	}
	out, code = surfaceRun(t, dir, "docs", "getting-started")
	if code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("docs getting-started: code=%d\n%s", code, out)
	}
}

// TestSurface_HelpForms pins the help surface: global help, a subcommand's
// usage, and the error for an unknown target.
func TestSurface_HelpForms(t *testing.T) {
	dir := surfaceProject(t)
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"--help"}, 0},
		{[]string{"-h"}, 0},
		{[]string{"help"}, 0},
		{[]string{"help", "status"}, 0},
		{[]string{"help", "accept"}, 0},
		{[]string{"status", "--help"}, 0},
		{[]string{"status", "-h"}, 0},
		{[]string{"help", "bogus"}, 2},
		{[]string{"bogus", "--help"}, 2},
	}
	for _, c := range cases {
		out, code := surfaceRun(t, dir, c.args...)
		if code != c.want {
			t.Fatalf("%v: code=%d, want %d\n%s", c.args, code, c.want, out)
		}
	}
}

// TestSurface_AcceptCrossToken pins that the review token is bound to its own
// closure: a token from closure A must not accept closure B.
func TestSurface_AcceptCrossToken(t *testing.T) {
	dir := surfaceProject(t)
	run := func(args ...string) (string, int) { return surfaceRun(t, dir, args...) }
	// Two independent spec changes open two ready closures with no waits.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b); one.\n\n## b\n\nB two.\n")
	out, _ := run("status")
	hs := closureHashes(out)
	if len(hs) < 2 {
		t.Fatalf("want 2 independent closures:\n%s", out)
	}
	tokenA := reviewToken(t, run, hs[0])
	if out, code := run("accept", "--dangerously-override-friction", hs[1], tokenA); code != 2 {
		t.Fatalf("a token from %s must not accept %s: code=%d\n%s", hs[0], hs[1], code, out)
	}
}

// TestSurface_CompleteOpenClosures pins that completion offers the open
// closure hashes for the accept argument.
func TestSurface_CompleteOpenClosures(t *testing.T) {
	dir := surfaceProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB.\n")
	out, _ := surfaceRun(t, dir, "status")
	hs := closureHashes(out)
	if len(hs) == 0 {
		t.Fatalf("want an open closure:\n%s", out)
	}
	cout, code := surfaceRun(t, dir, "complete", "--", "accept", hs[0][:4])
	if code != 0 || !strings.Contains(cout, hs[0]) {
		t.Fatalf("complete -- accept <prefix> must list %s: code=%d\n%s", hs[0], code, cout)
	}
}

// TestSurface_AllProblemsAtOnce pins the summary line and the check reasons
// when every kind of problem is present at once. The order is fixed:
// closures, unlinked markers, orphan specs, broken refs.
func TestSurface_AllProblemsAtOnce(t *testing.T) {
	dir := surfaceProject(t)
	writeFile(t, dir, "extra.go", "// d~start(+cx)\nfunc x() {}\n// d~end(+cx)\n")
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b) and [nope](#nope).\n\n## b\n\nB.\n\n## c\n\nC.\n")

	out, code := surfaceRun(t, dir, "status")
	if code != 0 {
		t.Fatalf("status: code=%d\n%s", code, out)
	}
	first := strings.SplitN(out, "\n", 2)[0]
	if first != "3 open closures, 1 unlinked marker, 1 orphan spec, 1 broken ref" {
		t.Fatalf("summary line order: %q\n%s", first, out)
	}
	for _, want := range []string{"unlinked marker  +cx", "orphan spec      :m.c", "broken ref       :m.nope"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status misses %q:\n%s", want, out)
		}
	}

	cout, ccode := surfaceRun(t, dir, "check")
	if ccode != 1 {
		t.Fatalf("check must fail with exit 1: code=%d\n%s", ccode, cout)
	}
	for _, want := range []string{
		"FAIL\n",
		"  3 open closures: ",
		"  1 unlinked marker: +cx\n",
		"  1 orphan spec: :m.c\n",
		"  1 broken ref: :m.nope\n",
	} {
		if !strings.Contains(cout, want) {
			t.Fatalf("check misses %q:\n%s", want, cout)
		}
	}
}

// TestSurface_AcceptDryRunValid pins that `accept --dry-run` on a real open
// closure previews and exits 3 without a token.
func TestSurface_AcceptDryRunValid(t *testing.T) {
	dir := surfaceProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB.\n")
	out, _ := surfaceRun(t, dir, "status")
	hs := closureHashes(out)
	if len(hs) == 0 {
		t.Fatalf("want an open closure:\n%s", out)
	}
	pout, code := surfaceRun(t, dir, "accept", "--dry-run", hs[0])
	if code != 3 || !strings.Contains(pout, "Preview") {
		t.Fatalf("accept --dry-run must exit 3 with a preview: code=%d\n%s", code, pout)
	}
}

// TestSurface_StatusVerbosityJSON pins that `status -vv --json` adds the
// events of each closure, and `-v` omits them.
func TestSurface_StatusVerbosityJSON(t *testing.T) {
	dir := surfaceProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB.\n")
	vout, code := surfaceJSON(t, dir, "status", "--json")
	if code != 0 || strings.Contains(vout, `"events"`) {
		t.Fatalf("status --json at -v must omit events:\n%s", vout)
	}
	vvout, code := surfaceJSON(t, dir, "status", "-vv", "--json")
	if code != 0 || !strings.Contains(vvout, `"events"`) {
		t.Fatalf("status -vv --json must include events:\n%s", vvout)
	}
}

// TestSurface_ReaderCommandsExitZero pins that every read-only informational
// command exits 0 on a clean project.
func TestSurface_ReaderCommandsExitZero(t *testing.T) {
	dir := surfaceProject(t)
	for _, args := range [][]string{
		{"version"}, {"help"}, {"skill"}, {"status"}, {"coverage"},
		{"inspect"}, {"inspect", ":m.a"}, {"inspect", "+ca"},
		{"tree", "+ca"}, {"tree", ":m.a"}, {"tree", ":m"},
	} {
		out, code := surfaceRun(t, dir, args...)
		if code != 0 {
			t.Fatalf("%v: code=%d, want 0\n%s", args, code, out)
		}
	}
}
