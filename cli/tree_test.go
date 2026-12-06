package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI-level tests for `drift tree` (cli.tree_command). The fixture is a
// citation chain: m.c cites m.b cites m.a, and marker ca links m.a.

func treeProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A."},
		[2]string{"b", "B cites [a](#a)."},
		[2]string{"c", "C cites [b](#b)."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runStatus(t, dir, "init")
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB cites [a](#a).\n\n## c\n\nC cites [b](#b).\n")
	return dir
}

func runTree(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(append([]string{"tree"}, args...), dir, output.PlainPresenter{})
}

// TestTree_ClosureHash pins the drawn tree of a closure hash, rooted at the
// seed, with children toward the citers.
func TestTree_ClosureHash(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)
	out, code := runTree(t, dir, hash)
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	want := ":m.a\n├─ +ca\n└─ :m.b\n   └─ :m.c\n4 nodes, 3 edges, depth 2\nNext: drift status " + hash + "\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

// TestTree_MarkerAndSpec pin the marker root (its linked specs, then citers)
// and the DAG rule (a node drawn once, a later occurrence marked).
func TestTree_MarkerAndSpec(t *testing.T) {
	dir := treeProject(t)
	out, code := runTree(t, dir, "+ca")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	want := "+ca\n└─ :m.a\n   ├─ ...\n   └─ :m.b\n      └─ :m.c\n"
	if !strings.HasPrefix(out, want) {
		t.Fatalf("got:\n%s\nwant prefix:\n%s", out, want)
	}
	out, code = runTree(t, dir, ":m.b")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, ":m.b\n└─ :m.c\n") {
		t.Fatalf("spec root:\n%s", out)
	}
}

// TestTree_Depth pins the --depth bound and the summary footer.
func TestTree_Depth(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)
	out, code := runTree(t, dir, hash, "--depth", "0")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, ":m.a\n1 node, 0 edges, depth 0\n") {
		t.Fatalf("--depth 0 must print the root alone:\n%s", out)
	}
	out, code = runTree(t, dir, hash, "--depth", "1")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, ":m.a\n├─ +ca\n└─ :m.b\n3 nodes, 2 edges, depth 1\n") {
		t.Fatalf("--depth 1 must print the root and its children:\n%s", out)
	}
	if out, code := runTree(t, dir, hash, "--depth", "x"); code != 2 {
		t.Fatalf("a bad --depth must exit 2: code=%d\n%s", code, out)
	}
}

// TestTree_Levels pins the -v/-vv/-vvv detail and the no-closure marker.
func TestTree_Levels(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)

	// -v: refs only, no location.
	out, _ = runTree(t, dir, hash)
	if strings.Contains(out, "m.drift.md") {
		t.Fatalf("-v must not show the location:\n%s", out)
	}
	// -vv: the open closure hash.
	out, _ = runTree(t, dir, hash, "-vv")
	if !strings.Contains(out, hash) {
		t.Fatalf("-vv must show the open closure hash:\n%s", out)
	}
	// -vvv: the location.
	out, _ = runTree(t, dir, hash, "-vvv")
	if !strings.Contains(out, "m.drift.md") {
		t.Fatalf("-vvv must show the location:\n%s", out)
	}
}

// TestTree_NoClosure pins that a node in no open closure shows `-`, and that a
// clean project still draws a tree.
func TestTree_NoClosure(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"a", "A."},
		[2]string{"b", "B cites [a](#a)."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runStatus(t, dir, "init")
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	out, code := runTree(t, dir, ":m.a", "-vv")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.HasPrefix(out, ":m.a  -\n") {
		t.Fatalf("a clean node must show `-`:\n%s", out)
	}
}

// TestTree_Unknown pins the error paths: an unknown hash and a bare word.
func TestTree_Unknown(t *testing.T) {
	dir := treeProject(t)
	if out, code := runTree(t, dir, "ffffffff"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown hash: code=%d\n%s", code, out)
	}
	if out, code := runTree(t, dir, "nonsense"); code != 2 {
		t.Fatalf("a bare word must exit 2: code=%d\n%s", code, out)
	}
	// A well-formed but unknown reference is also an error (cli.tree_command):
	// the tree must not synthesize a phantom node.
	if out, code := runTree(t, dir, ":m.nope"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown spec ref: code=%d\n%s", code, out)
	}
	if out, code := runTree(t, dir, "+nope"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown marker ref: code=%d\n%s", code, out)
	}
	if out, code := runTree(t, dir, ":nomodule"); code != 2 || !strings.Contains(out, "not found") {
		t.Fatalf("unknown module ref: code=%d\n%s", code, out)
	}
}

// TestTree_JSON pins that the JSON tree carries the same nodes and children as
// the drawn tree.
func TestTree_JSON(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)
	jsonOut, code := cli.RunWithRender([]string{"tree", hash, "--json"}, dir, output.JSONPresenter{})
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, jsonOut)
	}
	for _, want := range []string{`"ref":":m.a"`, `"ref":":m.b"`, `"ref":":m.c"`, `"ref":"+ca"`, `"from":"ca"`, `"to":"m.a"`, `"next":"drift status ` + hash + `"`} {
		if !strings.Contains(jsonOut, want) {
			t.Fatalf("JSON misses %q:\n%s", want, jsonOut)
		}
	}
}

// TestTree_FooterCountsUnique pins that the footer counts unique nodes, not
// drawn visits: a marker root draws its own spec, whose citer is the root
// again, and that repeat must not inflate the count (cli.tree_command).
func TestTree_FooterCountsUnique(t *testing.T) {
	dir := treeProject(t)
	out, code := runTree(t, dir, "+ca")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "├─ ...") {
		t.Fatalf("the marker root must recur as a `...` leaf:\n%s", out)
	}
	if !strings.Contains(out, "4 nodes, 3 edges, depth 3\n") {
		t.Fatalf("the footer must count unique nodes:\n%s", out)
	}
}
