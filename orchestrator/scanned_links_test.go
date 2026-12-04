package orchestrator_test

// Orchestrator-level tests for marker-to-spec edges that come from the scan
// (links.scanned_links). The scan is the only source of links. These tests
// use the fake scanner, so each case sets the scanned links directly.

import (
	"os"
	"path/filepath"
	"testing"

	"drift/core"
	"drift/internal/testutil"
	"drift/orchestrator"
	"drift/scanner"
	"drift/statestore"
)

func eventKinds(c core.Closure) map[core.EventKind]int {
	k := map[core.EventKind]int{}
	for _, ev := range c.Events {
		k[ev.Kind]++
	}
	return k
}

func isUnlinked(state core.EvaluatedState, markerID string) bool {
	for _, e := range state.LinkEdges {
		if e.From == markerID {
			return false
		}
	}
	return true
}

// TestScannedLinks_AddLink pins the 2.0 add path: a link in the scan that the
// baseline lacks is an EDGE_ADDED event, accepting it stores the edge, and
// the next todo is clean.
func TestScannedLinks_AddLink(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{spec}, Markers: []core.Marker{marker},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{spec}, Markers: []core.Marker{marker}, Edges: []core.Edge{link},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if k := eventKinds(state.Closures[0]); k[core.EventEdgeAdded] != 1 || len(state.Closures[0].Events) != 1 {
		t.Fatalf("want one EDGE_ADDED, got %+v", state.Closures[0].Events)
	}
	if isUnlinked(state, "cval") {
		t.Fatal("a scanned link must count before it is accepted")
	}
	if len(state.Orphans) != 0 {
		t.Fatalf("scanned link must cover the spec, orphans=%v", state.Orphans)
	}

	_, err = orch.AcceptClosure(nil, state.Closures[0].Hash)
	testutil.AssertNoError(t, err)
	if len(store.state.Edges) != 1 || store.state.Edges[0] != link {
		t.Fatalf("link not stored: %+v", store.state.Edges)
	}
	state, err = orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 0)
}

// TestScannedLinks_RemoveLink pins the 2.0 remove path: a stored link that
// the scan lacks is an EDGE_REMOVED event, the marker is unlinked and the
// spec is an orphan at once, and accepting the event drops the edge.
func TestScannedLinks_RemoveLink(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{spec}, Markers: []core.Marker{marker}, Edges: []core.Edge{link},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{spec}, Markers: []core.Marker{marker},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if k := eventKinds(state.Closures[0]); k[core.EventEdgeRemoved] != 1 {
		t.Fatalf("want EDGE_REMOVED, got %+v", state.Closures[0].Events)
	}
	testutil.AssertNodeInClosure(t, state.Closures[0], "cval")
	if !isUnlinked(state, "cval") {
		t.Fatal("marker must be unlinked when the scan has no link")
	}
	if len(state.Orphans) != 1 || state.Orphans[0] != "m.a" {
		t.Fatalf("want orphan m.a, got %v", state.Orphans)
	}

	_, err = orch.AcceptClosure(nil, state.Closures[0].Hash)
	testutil.AssertNoError(t, err)
	if len(store.state.Edges) != 0 {
		t.Fatalf("link not dropped: %+v", store.state.Edges)
	}
	state, err = orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 0)
}

// TestScannedLinks_LinkToRemovedSpec pins the ordering rule: a scanned link
// to a spec that awaits its NODE_REMOVED accept is not broken yet, and is
// broken once the removal is accepted while the code still has the link.
func TestScannedLinks_LinkToRemovedSpec(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{spec}, Markers: []core.Marker{marker}, Edges: []core.Edge{link},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Markers: []core.Marker{marker}, Edges: []core.Edge{link},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if k := eventKinds(state.Closures[0]); k[core.EventNodeRemoved] != 1 || len(state.Closures[0].Events) != 1 {
		t.Fatalf("want only NODE_REMOVED, got %+v", state.Closures[0].Events)
	}
	testutil.AssertNodeInClosure(t, state.Closures[0], "cval")

	_, err = orch.AcceptClosure(nil, state.Closures[0].Hash)
	testutil.AssertNoError(t, err)
	state, err = orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if k := eventKinds(state.Closures[0]); k[core.EventEdgeBroken] != 1 {
		t.Fatalf("want EDGE_BROKEN after the removal is accepted, got %+v", state.Closures[0].Events)
	}
}

// TestScannedLinks_Coverage pins that coverage counts a marker as linked
// from the scanned links only, never from the stored links.
func TestScannedLinks_Coverage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("1\n2\n3\n4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := markerAt("cval", "a.go", 1, 4)
	link := testutil.NewLink("m.a", "cval")
	scan := func(edges []core.Edge) *coverageScanner {
		return &coverageScanner{dir: dir, result: scanner.ScanResult{
			Markers: []core.Marker{marker}, FilesWalked: []string{"a.go"}, Edges: edges,
		}}
	}
	stored := func() *fakeStateStore { return &fakeStateStore{state: statestore.State{Edges: []core.Edge{link}}} }
	cases := []struct {
		name   string
		orch   *orchestrator.Orchestrator
		linked int
	}{
		{"scanned", orchestrator.NewOrchestrator(&fakeStateStore{}, scan([]core.Edge{link}), nil), 1},
		{"stored only", orchestrator.NewOrchestrator(stored(), scan(nil), nil), 0},
	}
	for _, c := range cases {
		r, err := c.orch.Coverage(nil)
		testutil.AssertNoError(t, err)
		if r.Totals.MarkersLinked != c.linked {
			t.Fatalf("%s: linked markers=%d, want %d", c.name, r.Totals.MarkersLinked, c.linked)
		}
	}
}
