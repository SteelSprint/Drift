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

// Tests for Phase D: the structure views (inspect, tree) must show the live
// scan, not the baseline. See cli.inspect_command and cli.tree_command.

// TestInspect_ShowsLiveEdges: a marker and a spec added on a dirty tree must
// appear in the inventory, its counts, and the Edges block.
func TestInspect_ShowsLiveEdges(t *testing.T) {
	dir := inspectProject(t)
	// Add a new spec m.c and a new marker +mc that links it. The baseline has
	// neither, so the live edge +mc → :m.c must appear.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b).\n\n## b\n\nB.\n\n## c\n\nC.\n")
	testutil.WriteCodeFile(t, dir, "code2.go", testutil.MarkerStart("mc", "m.c")+"\nfunc c() {}\n"+testutil.MarkerEnd("mc")+"\n")
	out, code := runInspect(t, dir, "inspect")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "+mc → :m.c") {
		t.Fatalf("inspect must show the live edge +mc → :m.c:\n%s", out)
	}
	if !strings.Contains(out, "3 specs, 2 markers, 4 edges") {
		t.Fatalf("inspect counts must be live:\n%s", out)
	}
}

// TestInspect_ShowsLiveRemovedEdge: an edge removed from the files must be
// gone from the inventory, even though the baseline still holds it.
func TestInspect_ShowsLiveRemovedEdge(t *testing.T) {
	dir := inspectProject(t)
	// Drop the link from m.a to m.b in the spec text.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n\n## b\n\nB.\n")
	out, code := runInspect(t, dir, "inspect")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if strings.Contains(out, ":m.a → :m.b") {
		t.Fatalf("inspect must not show a removed edge:\n%s", out)
	}
}

// TestInspect_DeletedSpecModule: a spec deleted from disk stays in the record
// as a `Deleted` node. It must still carry its module, so the inventory does
// not print an empty module `:`. See cli.inspect_command.
func TestInspect_DeletedSpecModule(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n\n")
	out, code := runInspect(t, dir, "inspect")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if strings.Contains(out, "\n  :              ") {
		t.Fatalf("deleted spec must not print an empty module:\n%s", out)
	}
}

// TestInspect_DeletedMarkerNotUnlinked: a marker deleted from disk stays in
// the record as a `Deleted` node. It must not also print `[unlinked]`, which
// would contradict `[deleted]`. See cli.inspect_command.
func TestInspect_DeletedMarkerNotUnlinked(t *testing.T) {
	dir := inspectProject(t)
	if err := os.Remove(filepath.Join(dir, "code.go")); err != nil {
		t.Fatal(err)
	}
	out, code := runInspect(t, dir, "inspect")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	// +ca is the only marker, and it is deleted, so no marker can be unlinked.
	if strings.Contains(out, "[unlinked]") {
		t.Fatalf("deleted marker must not also be [unlinked]:\n%s", out)
	}
}

// TestStatus_ClosureShowsAppliedEdges: a spec that newly cites a fresh spec
// opens an EDGE_ADDED whose far end is not a member of the closure. The
// accept applies that edge, so `status <hash>` must show it. See
// cli.status_and_check.
func TestStatus_ClosureShowsAppliedEdges(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b) and [c](#c).\n\n## b\n\nB.\n\n## c\n\nC.\n")
	out, _ := runStatus(t, dir, "status")
	var hash string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, ":m.a") {
			hash = strings.Fields(line)[0]
			break
		}
	}
	if hash == "" {
		t.Fatalf("no closure for :m.a:\n%s", out)
	}
	out, code := runStatus(t, dir, "status", hash)
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, ":m.a → :m.c") {
		t.Fatalf("status <hash> must show the applied edge add :m.a → :m.c:\n%s", out)
	}
}

// TestInspect_DeletedMarkerSingleView: the `inspect +marker` view must not call
// a deleted marker [unlinked]; it must show [deleted], like the list view.
func TestInspect_DeletedMarkerSingleView(t *testing.T) {
	dir := inspectProject(t)
	if err := os.Remove(filepath.Join(dir, "code.go")); err != nil {
		t.Fatal(err)
	}
	out, code := runInspect(t, dir, "inspect", "+ca")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if strings.Contains(out, "[unlinked]") {
		t.Fatalf("deleted marker must not be [unlinked]:\n%s", out)
	}
	if !strings.Contains(out, "[deleted]") {
		t.Fatalf("deleted marker must show [deleted]:\n%s", out)
	}
	jout, jcode := cli.RunWithRender([]string{"inspect", "+ca", "--json"}, dir, output.JSONPresenter{})
	if jcode != 0 || !strings.Contains(jout, `"deleted":true`) || strings.Contains(jout, `"unlinked":true`) {
		t.Fatalf("inspect +ca --json must set deleted:true and not unlinked:true: code=%d\n%s", jcode, jout)
	}
}

// TestInspect_DeletedSpecSingleView: the `inspect :spec` view must show
// [deleted], must not call a deleted spec [orphan], and JSON must carry
// deleted:true.
func TestInspect_DeletedSpecSingleView(t *testing.T) {
	dir := inspectProject(t)
	if err := os.Remove(filepath.Join(dir, "code.go")); err != nil {
		t.Fatal(err)
	}
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA.\n\n")
	out, code := runInspect(t, dir, "inspect", ":m.b")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "[deleted]") {
		t.Fatalf("deleted spec must show [deleted]:\n%s", out)
	}
	if strings.Contains(out, "[orphan]") {
		t.Fatalf("deleted spec must not be [orphan]:\n%s", out)
	}
	jout, jcode := cli.RunWithRender([]string{"inspect", ":m.b", "--json"}, dir, output.JSONPresenter{})
	if jcode != 0 || !strings.Contains(jout, `"deleted":true`) {
		t.Fatalf("inspect :m.b --json must set deleted:true: code=%d\n%s", jcode, jout)
	}
}

// TestStatus_JSON_WaitsOnAlways: a closure that waits on nothing must still
// carry `waits_on` as an empty array, so a JSON consumer can parse the field
// unconditionally (cli.status_and_check).
func TestStatus_JSON_WaitsOnAlways(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB.\n")
	jout, code := cli.RunWithRender([]string{"status", "--json"}, dir, output.JSONPresenter{})
	if code != 0 || !strings.Contains(jout, `"waits_on":[]`) {
		t.Fatalf("a ready closure must carry waits_on:[] : code=%d\n%s", code, jout)
	}
}

// TestStatus_BlockedClosureNext: the Next block for a blocked closure must not
// offer its accept; it must point at the prerequisite first.
func TestStatus_BlockedClosureNext(t *testing.T) {
	dir := inspectProject(t)
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA cites [b](#b) and [c](#c).\n\n## b\n\nB.\n\n## c\n\nC.\n")
	out, _ := runStatus(t, dir, "status")
	var blocked string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "blocked") {
			blocked = strings.Fields(line)[0]
		}
	}
	if blocked == "" {
		t.Fatalf("want a blocked closure:\n%s", out)
	}
	body, code := runStatus(t, dir, "status", blocked, "-vvv")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, body)
	}
	next := body[strings.Index(body, "Next:"):]
	if strings.Contains(next, "the code and the spec agree") {
		t.Fatalf("a blocked closure must not claim agreement:\n%s", next)
	}
	if !strings.Contains(next, "blocked") || !strings.Contains(next, "first") {
		t.Fatalf("the Next block must label the accept as blocked:\n%s", next)
	}
}

// TestTree_ShowsLiveEdges: a marker added on a dirty tree must appear in the
// tree of its spec.
func TestTree_ShowsLiveEdges(t *testing.T) {
	dir := treeProject(t)
	// Add a new spec m.d and a marker +md that links it.
	testutil.WriteSpecFile(t, dir, "m.drift.md", "# m\n\n## a\n\nA changed.\n\n## b\n\nB cites [a](#a).\n\n## c\n\nC cites [b](#b).\n\n## d\n\nD.\n")
	testutil.WriteCodeFile(t, dir, "code2.go", testutil.MarkerStart("md", "m.d")+"\nfunc d() {}\n"+testutil.MarkerEnd("md")+"\n")
	out, code := runTree(t, dir, ":m.d")
	if code != 0 {
		t.Fatalf("code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "+md") {
		t.Fatalf("tree :m.d must show the live marker +md:\n%s", out)
	}
}
