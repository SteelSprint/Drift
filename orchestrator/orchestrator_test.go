package orchestrator_test

import (
	"errors"
	"strings"
	"testing"

	"drift/core"
	"drift/internal/fileio"
	"drift/internal/testutil"
	"drift/orchestrator"
	"drift/scanner"
	"drift/statestore"
)

type fakeStateStore struct {
	state          statestore.State
	loadErr        error
	saveErr        error
	saved          []statestore.State
	initialized    bool
	initializedErr error
}

func (f *fakeStateStore) Load(_ *fileio.Session) (statestore.State, error) {
	if f.loadErr != nil {
		return statestore.State{}, f.loadErr
	}
	return f.state, nil
}

func (f *fakeStateStore) Save(_ *fileio.Session, state statestore.State) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.state = state
	f.saved = append(f.saved, state)
	return nil
}

func (f *fakeStateStore) Initialized() (bool, error) {
	if f.initializedErr != nil {
		return false, f.initializedErr
	}
	return f.initialized, nil
}

type fakeScanner struct {
	result scanner.ScanResult
	err    error
}

func (f *fakeScanner) Scan() (scanner.ScanResult, error) {
	if f.err != nil {
		return scanner.ScanResult{}, f.err
	}
	return f.result, nil
}

func (f *fakeScanner) Dir() string {
	return ""
}

// TestOrchestrator_Todo_NoDrift: scan matches baseline → no closures.
func TestOrchestrator_Todo_NoDrift(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs:   []core.Spec{spec},
		Markers: []core.Marker{marker},
		Edges:   []core.Edge{link},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{spec},
		Markers: []core.Marker{marker},
		Edges:   []core.Edge{link},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 0)
}

// TestOrchestrator_Todo_SpecDrift: spec hash differs → closure includes spec + marker.
func TestOrchestrator_Todo_SpecDrift(t *testing.T) {
	baselineSpec := testutil.NewSpec("m.a", "old")
	scanSpec := testutil.NewSpec("m.a", "new")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs:   []core.Spec{baselineSpec},
		Markers: []core.Marker{marker},
		Edges:   []core.Edge{link},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{scanSpec},
		Markers: []core.Marker{marker},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	testutil.AssertNodeInClosure(t, state.Closures[0], "m.a")
	testutil.AssertNodeInClosure(t, state.Closures[0], "cval")
}

// TestOrchestrator_AcceptClosure: spec drift → reset → baseline synced.
func TestOrchestrator_AcceptClosure(t *testing.T) {
	baselineSpec := testutil.NewSpec("m.a", "old")
	scanSpec := testutil.NewSpec("m.a", "new")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{baselineSpec},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanSpec},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	hash := state.Closures[0].Hash

	_, err = orch.AcceptClosure(nil, hash)
	testutil.AssertNoError(t, err)

	if len(store.saved) != 1 {
		t.Fatalf("expected 1 save, got %d", len(store.saved))
	}
	saved := store.saved[0]
	if len(saved.Specs) != 1 || saved.Specs[0].Hash != "new" {
		t.Fatalf("baseline not synced: %+v", saved.Specs)
	}
}

// TestOrchestrator_AcceptClosure_NotFound: bad hash → ErrAcceptClosureNotFound.
func TestOrchestrator_AcceptClosure_NotFound(t *testing.T) {
	spec := testutil.NewSpec("m.a", "x")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{spec}}}
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{spec}}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	_, err := orch.AcceptClosure(nil, "deadbeef")
	if !errors.Is(err, orchestrator.ErrAcceptClosureNotFound) {
		t.Fatalf("expected ErrAcceptClosureNotFound, got %v", err)
	}
}

// TestOrchestrator_Todo_SpecRemoved: spec deleted from scan → closure with NODE_REMOVED event.
func TestOrchestrator_Todo_SpecRemoved(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{spec},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{}} // empty scan: spec deleted
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if len(state.Closures[0].Events) != 1 {
		t.Fatalf("want 1 event, got %d", len(state.Closures[0].Events))
	}
	if state.Closures[0].Events[0].Kind != core.EventNodeRemoved {
		t.Fatalf("want NODE_REMOVED, got %v", state.Closures[0].Events[0].Kind)
	}
}

// TestOrchestrator_AcceptClosure_SpecRemoved: deleting a spec then resetting
// the closure should remove the spec from baseline (no ghost node).
func TestOrchestrator_AcceptClosure_SpecRemoved(t *testing.T) {
	spec := testutil.NewSpec("m.a", "hash-a")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{spec},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	hash := state.Closures[0].Hash

	_, err = orch.AcceptClosure(nil, hash)
	testutil.AssertNoError(t, err)

	if len(store.saved) != 1 {
		t.Fatalf("expected 1 save, got %d", len(store.saved))
	}
	saved := store.saved[0]
	for _, s := range saved.Specs {
		if s.ID == "m.a" {
			t.Fatalf("ghost spec m.a remains in baseline after reset: %+v", saved.Specs)
		}
	}
	// Invariant: every edge endpoint must resolve to a node in the saved state.
	testutil.AssertEdgesResolve(t, saved)
}

// TestOrchestrator_AcceptClosure_SpecRemoved_DropsInboundEdges is a regression
// test for a high-severity bug: resetting a NODE_REMOVED closure for a spec
// that another spec still cites used to write a dangling edge into the
// baseline (edge from m.a to the just-removed m.b), brickying every later
// command with "edge references unknown to-node". The fix has two layers:
// (1) acceptClosureInner filters scan edges against the spec set being WRITTEN
// (evaluated.Specs), not the pre-evaluation set; (2) FileStateStore.Save
// rejects any state where an edge endpoint is not a node. This test
// exercises layer 1 directly through the orchestrator; the fake store does
// not run the Save-layer guard, so the assertion must catch the dangling
// edge itself. See TestFileStateStore_Save_RejectsDanglingEdge for layer 2.
func TestOrchestrator_AcceptClosure_SpecRemoved_DropsInboundEdges(t *testing.T) {
	specA := testutil.NewSpec("m.a", "hash-a")
	specB := testutil.NewSpec("m.b", "hash-b")
	refAB := testutil.NewRef("m.a", "m.b") // m.a cites m.b
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{specA, specB},
		Edges: []core.Edge{refAB},
	}}
	// Scan sees only m.a; the citation in m.a's text still yields m.a → m.b.
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{specA},
		Edges: []core.Edge{refAB},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 2)

	// Find the NODE_REMOVED closure for m.b. The other closure is the
	// broken-edge closure and is correctly refused by AcceptClosure.
	var removedHash string
	for _, c := range state.Closures {
		for _, ev := range c.Events {
			if ev.Kind == core.EventNodeRemoved && ev.NodeID == "m.b" {
				removedHash = c.Hash
			}
		}
	}
	if removedHash == "" {
		t.Fatalf("no NODE_REMOVED closure for m.b in %+v", state.Closures)
	}

	if _, err := orch.AcceptClosure(nil, removedHash); err != nil {
		t.Fatalf("AcceptClosure: %v", err)
	}

	if len(store.saved) != 1 {
		t.Fatalf("expected 1 save, got %d", len(store.saved))
	}
	saved := store.saved[0]

	// m.b must be gone from the spec set.
	for _, s := range saved.Specs {
		if s.ID == "m.b" {
			t.Fatalf("removed spec m.b still in saved specs: %+v", saved.Specs)
		}
	}

	// No edge may reference m.b — neither as source nor target. This is the
	// crux of the regression: pre-fix, the m.a → m.b scan edge was re-admitted
	// because the filter validated against the stale pre-reset spec set.
	for _, e := range saved.Edges {
		if e.From == "m.b" || e.To == "m.b" {
			t.Fatalf("dangling edge to removed spec m.b in saved state: %+v", e)
		}
	}

	// Belt-and-braces: every remaining edge endpoint must resolve to a saved
	// node. This is the invariant the report asks to be checked after every
	// state-writing operation.
	testutil.AssertEdgesResolve(t, saved)
}

// TestOrchestrator_AcceptClosure_TypoRefWritesNoEdge covers the "typo route":
// a spec cites an ID that never existed. The closure mixes NODE_ADDED (the
// new spec) with BROKEN_EDGE (the dangling ref), so it is resettable; on
// reset the spec enters baseline but NO edge to the phantom ID may be
// written. The core never derives an EDGE_ADDED event for a broken target,
// and reset saves only event-synced edges, so the phantom edge is never
// written. This complements
// TestOrchestrator_AcceptClosure_SpecRemoved_DropsInboundEdges (the deletion
// route): together they exercise the no-phantom-edge invariant against both
// a spec that was just removed and a spec that never existed.
func TestOrchestrator_AcceptClosure_TypoRefWritesNoEdge(t *testing.T) {
	store := &fakeStateStore{state: statestore.State{}} // empty baseline
	specA := testutil.NewSpec("m.a", "hash-a")
	typoRef := testutil.NewRef("m.a", "m.typo") // m.typo does not exist anywhere
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{specA},
		Edges: []core.Edge{typoRef},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)

	if _, err := orch.AcceptClosure(nil, state.Closures[0].Hash); err != nil {
		t.Fatalf("AcceptClosure (mixed NODE_ADDED + BROKEN_EDGE): %v", err)
	}

	if len(store.saved) != 1 {
		t.Fatalf("expected 1 save, got %d", len(store.saved))
	}
	saved := store.saved[0]
	if len(saved.Specs) != 1 || saved.Specs[0].ID != "m.a" {
		t.Fatalf("spec m.a should be in baseline after reset: %+v", saved.Specs)
	}
	for _, e := range saved.Edges {
		if e.From == "m.typo" || e.To == "m.typo" {
			t.Fatalf("edge to phantom spec m.typo leaked into baseline: %+v", e)
		}
	}
	testutil.AssertEdgesResolve(t, saved)
}

// TestOrchestrator_AcceptClosure_BrokenEdgeOnlyRefused covers the orchestrator
// mapping for the broken-edge-only refusal: a closure whose events are ONLY
// broken-edge is refused with ErrAcceptClosureOnlyBroken. The core-layer guard
// (core.TestAcceptClosure_BrokenEdgeOnlyRefused) covers the algorithm; this
// confirms the orchestrator surfaces it as the user-facing error and writes
// no state.
func TestOrchestrator_AcceptClosure_BrokenEdgeOnlyRefused(t *testing.T) {
	specA := testutil.NewSpec("m.a", "hash-a")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{specA},
	}}
	// m.a unchanged; only drift is a brand-new dangling ref to m.typo.
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{specA},
		Edges: []core.Edge{testutil.NewRef("m.a", "m.typo")},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)

	_, err = orch.AcceptClosure(nil, state.Closures[0].Hash)
	if !errors.Is(err, orchestrator.ErrAcceptClosureOnlyBroken) {
		t.Fatalf("expected ErrAcceptClosureOnlyBroken, got %v", err)
	}
	if len(store.saved) != 0 {
		t.Fatalf("broken-edge-only reset must not write state, got %d saves", len(store.saved))
	}
}

// edgePresent reports whether an edge with the given endpoints exists.
func edgePresent(edges []core.Edge, from, to string) bool {
	for _, e := range edges {
		if e.From == from && e.To == to {
			return true
		}
	}
	return false
}

// specPresent reports whether a spec with the given ID exists.
func specPresent(specs []core.Spec, id string) bool {
	for _, s := range specs {
		if s.ID == id {
			return true
		}
	}
	return false
}

// markerPresent reports whether a marker with the given ID exists.
func markerPresent(markers []core.Marker, id string) bool {
	for _, m := range markers {
		if m.ID == id {
			return true
		}
	}
	return false
}

// findSpecHash returns the baseline hash of a spec, or "" when it is absent.
func findSpecHash(specs []core.Spec, id string) string {
	for _, s := range specs {
		if s.ID == id {
			return s.Hash
		}
	}
	return ""
}

// findMarkerHash returns the baseline hash of a marker, or "" when absent.
func findMarkerHash(markers []core.Marker, id string) string {
	for _, m := range markers {
		if m.ID == id {
			return m.Hash
		}
	}
	return ""
}

// assertNoEmptySpecHashes fails when a baseline spec carries the empty-hash
// sentinel. That sentinel means "seen in the scan, not accepted"; it must
// never be written to the record. See orch.accept_closure.
func assertNoEmptySpecHashes(t *testing.T, specs []core.Spec) {
	t.Helper()
	for _, s := range specs {
		if s.Hash == "" {
			t.Fatalf("baseline holds spec %q with an empty hash (an unaccepted node was written to the record): %+v", s.ID, specs)
		}
	}
}

// assertNoEmptyMarkerHashes is assertNoEmptySpecHashes for markers.
func assertNoEmptyMarkerHashes(t *testing.T, markers []core.Marker) {
	t.Helper()
	for _, m := range markers {
		if m.Hash == "" {
			t.Fatalf("baseline holds marker %q with an empty hash (an unaccepted node was written to the record): %+v", m.ID, markers)
		}
	}
}

// TestOrchestrator_Todo_NewSpecAdded: spec appears in scan only → closure with NODE_ADDED event.
func TestOrchestrator_Todo_NewSpecAdded(t *testing.T) {
	store := &fakeStateStore{state: statestore.State{}} // empty baseline
	scanSpec := testutil.NewSpec("m.a", "hash-a")
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanSpec},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	if state.Closures[0].Events[0].Kind != core.EventNodeAdded {
		t.Fatalf("want NODE_ADDED, got %v", state.Closures[0].Events[0].Kind)
	}
}

// TestOrchestrator_AcceptClosure_NewSpecAdded: resetting a NODE_ADDED closure
// establishes the baseline hash so the next todo is clean.
func TestOrchestrator_AcceptClosure_NewSpecAdded(t *testing.T) {
	store := &fakeStateStore{state: statestore.State{}}
	scanSpec := testutil.NewSpec("m.a", "hash-a")
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanSpec},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	hash := state.Closures[0].Hash

	_, err = orch.AcceptClosure(nil, hash)
	testutil.AssertNoError(t, err)

	if len(store.state.Specs) != 1 || store.state.Specs[0].Hash != "hash-a" {
		t.Fatalf("baseline not established: %+v", store.state.Specs)
	}
}

// TestOrchestrator_AcceptClosure_PreservesPendingNodeAdded: resetting closure
// A must not write a never-reviewed NEW node from closure B into the baseline.
// The baseline is the accepted set. If a NODE_ADDED node enters it early, then
// abandoning the addition yields a phantom NODE_REMOVED closure.
// See orch.accept_closure (one closure per accept).
func TestOrchestrator_AcceptClosure_PreservesPendingNodeAdded(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "s2")
	s3 := testutil.NewSpec("m.s3", "s3")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2, s3},
	}}
	scanS1 := testutil.NewSpec("m.s1", "new1") // closure A: NODE_CHANGED
	newSpec := testutil.NewSpec("m.s4", "s4")  // closure B: NODE_ADDED
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, s2, s3, newSpec},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	aClosure := testutil.FindClosureContainingNode(t, state, "m.s1")
	bClosure := testutil.FindClosureContainingNode(t, state, "m.s4")
	if aClosure.Hash == bClosure.Hash {
		t.Fatal("closures A and B should be distinct")
	}

	if _, err := orch.AcceptClosure(nil, aClosure.Hash); err != nil {
		t.Fatalf("AcceptClosure(A): %v", err)
	}

	if specPresent(store.state.Specs, "m.s4") {
		t.Fatalf("reset(A) wrote pending NODE_ADDED m.s4 into the baseline: %+v", store.state.Specs)
	}
	assertNoEmptySpecHashes(t, store.state.Specs)

	// Abandon the addition: a later scan without m.s4 must be clean.
	sc.result = scanner.ScanResult{Specs: []core.Spec{scanS1, s2, s3}}
	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state2, 0)
}

// TestOrchestrator_AcceptClosure_PreservesPendingMarkerAdded: the marker
// counterpart. Resetting A must not write a never-reviewed new marker from
// closure B into the baseline.
func TestOrchestrator_AcceptClosure_PreservesPendingMarkerAdded(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "s2")
	m1 := testutil.NewMarker("c1", "1")
	link1 := testutil.NewLink("m.s1", "c1")
	store := &fakeStateStore{state: statestore.State{
		Specs:   []core.Spec{s1, s2},
		Markers: []core.Marker{m1},
		Edges:   []core.Edge{link1},
	}}
	scanS1 := testutil.NewSpec("m.s1", "new1") // closure A: NODE_CHANGED
	m2 := testutil.NewMarker("c2", "2")        // closure B: NODE_ADDED marker
	link2 := testutil.NewLink("m.s2", "c2")
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{scanS1, s2},
		Markers: []core.Marker{m1, m2},
		Edges:   []core.Edge{link1, link2},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	aClosure := testutil.FindClosureContainingNode(t, state, "m.s1")

	if _, err := orch.AcceptClosure(nil, aClosure.Hash); err != nil {
		t.Fatalf("AcceptClosure(A): %v", err)
	}
	if markerPresent(store.state.Markers, "c2") {
		t.Fatalf("reset(A) wrote pending NODE_ADDED marker c2 into the baseline: %+v", store.state.Markers)
	}
	assertNoEmptyMarkerHashes(t, store.state.Markers)
}

// TestOrchestrator_AcceptClosure_DoesNotSyncOtherNodeHashes: accepting closure
// A leaves closure B's node hash at its baseline value, never the scan value.
func TestOrchestrator_AcceptClosure_DoesNotSyncOtherNodeHashes(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "old2")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{s1, s2}}}
	scanS1 := testutil.NewSpec("m.s1", "new1")
	scanS2 := testutil.NewSpec("m.s2", "new2") // closure B: NODE_CHANGED
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{scanS1, scanS2}}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	aClosure := testutil.FindClosureContainingNode(t, state, "m.s1")

	if _, err := orch.AcceptClosure(nil, aClosure.Hash); err != nil {
		t.Fatalf("AcceptClosure(A): %v", err)
	}
	if h := findSpecHash(store.state.Specs, "m.s2"); h != "old2" {
		t.Fatalf("reset(A) synced closure B's node hash: m.s2 = %q, want old2", h)
	}
}

// TestOrchestrator_AcceptClosure_MarkerAdded: accepting a NODE_ADDED marker
// closure establishes the marker's baseline hash, so the next todo is clean.
func TestOrchestrator_AcceptClosure_MarkerAdded(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "s1")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{s1}}}
	m1 := testutil.NewMarker("c1", "1")
	link := testutil.NewLink("m.s1", "c1")
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{s1},
		Markers: []core.Marker{m1},
		Edges:   []core.Edge{link},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	closure := testutil.FindClosureContainingNode(t, state, "c1")
	if _, err := orch.AcceptClosure(nil, closure.Hash); err != nil {
		t.Fatalf("AcceptClosure: %v", err)
	}
	if h := findMarkerHash(store.state.Markers, "c1"); h != "1" {
		t.Fatalf("marker baseline not established: c1 = %q, want 1", h)
	}
	assertNoEmptyMarkerHashes(t, store.state.Markers)
}

// TestOrchestrator_AcceptClosure_PreservesPendingNodeRemoved: resetting
// closure A must not resolve closure B's pending NODE_REMOVED. The node stays
// in the baseline with its hash, and its removal closure survives.
func TestOrchestrator_AcceptClosure_PreservesPendingNodeRemoved(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "s2")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{s1, s2}}}
	scanS1 := testutil.NewSpec("m.s1", "new1") // closure A: NODE_CHANGED
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{scanS1}}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	aClosure := testutil.FindClosureContainingNode(t, state, "m.s1")
	if _, err := orch.AcceptClosure(nil, aClosure.Hash); err != nil {
		t.Fatalf("AcceptClosure(A): %v", err)
	}
	if !specPresent(store.state.Specs, "m.s2") {
		t.Fatalf("reset(A) dropped pending NODE_REMOVED m.s2 from the baseline: %+v", store.state.Specs)
	}
	if h := findSpecHash(store.state.Specs, "m.s2"); h != "s2" {
		t.Fatalf("m.s2 baseline hash = %q, want s2", h)
	}

	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	bClosure := testutil.FindClosureContainingNode(t, state2, "m.s2")
	if bClosure.Events[0].Kind != core.EventNodeRemoved {
		t.Fatalf("pending removal closure did not survive: %+v", bClosure.Events)
	}
}

// TestOrchestrator_AcceptClosure_EdgeAddedToPendingNode: accepting a closure
// that adds an edge to a node whose own NODE_ADDED is still pending must be
// REFUSED, naming the prerequisite closure. The foundation-first order means
// the edge is accepted only after its target exists, so the baseline never
// holds a dangling link or a placeholder. See core.acceptance_order.
func TestOrchestrator_AcceptClosure_EdgeAddedToPendingNode(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "s1")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{s1}}}
	s2 := testutil.NewSpec("m.s2", "s2")
	s3 := testutil.NewSpec("m.s3", "s3")
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{s1, s2, s3},
		Edges: []core.Edge{testutil.NewRef("m.s2", "m.s3")},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	// Select the closure SEEDED at m.s2 (the edge's citer). m.s2 also appears
	// as a citer inside m.s3's closure, so "contains m.s2" is not enough.
	var aClosure core.Closure
	for _, c := range state.Closures {
		if len(c.Seeds) == 1 && c.Seeds[0] == "m.s2" {
			aClosure = c
			break
		}
	}
	if aClosure.Hash == "" {
		t.Fatalf("no closure seeded at m.s2: %+v", state.Closures)
	}
	if _, err := orch.AcceptClosure(nil, aClosure.Hash); err == nil {
		t.Fatal("accept of a link to a not-yet-accepted node must be refused")
	} else if !strings.Contains(err.Error(), "m.s3") || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("refusal must name the far end and the order: %v", err)
	}

	// The prerequisite is the closure that adds m.s3. Accept it first, then
	// re-derive and accept the edge closure.
	var bClosure core.Closure
	for _, c := range state.Closures {
		if len(c.Seeds) == 1 && c.Seeds[0] == "m.s3" {
			bClosure = c
			break
		}
	}
	if bClosure.Hash == "" {
		t.Fatalf("no closure seeded at m.s3: %+v", state.Closures)
	}
	if _, err := orch.AcceptClosure(nil, bClosure.Hash); err != nil {
		t.Fatalf("accept prerequisite: %v", err)
	}
	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	var a2 core.Closure
	for _, c := range state2.Closures {
		if len(c.Seeds) == 1 && c.Seeds[0] == "m.s2" {
			a2 = c
			break
		}
	}
	if a2.Hash == "" {
		t.Fatalf("edge closure gone after its prerequisite: %+v", state2.Closures)
	}
	if _, err := orch.AcceptClosure(nil, a2.Hash); err != nil {
		t.Fatalf("accept edge after its prerequisite: %v", err)
	}
	testutil.AssertEdgesResolve(t, store.state)
}

// TestOrchestrator_AcceptClosure_EdgeRemoved: accepting an EDGE_REMOVED closure
// removes the edge from the baseline. (The edge tests so far cover survival of
// a pending removal, not the application of one.)
func TestOrchestrator_AcceptClosure_EdgeRemoved(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "s1")
	s2 := testutil.NewSpec("m.s2", "s2")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2},
		Edges: []core.Edge{testutil.NewRef("m.s1", "m.s2")},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{s1, s2}}} // edge gone
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	closure := testutil.FindClosureContainingNode(t, state, "m.s1")
	if closure.Events[0].Kind != core.EventEdgeRemoved {
		t.Fatalf("want EDGE_REMOVED, got %v", closure.Events[0].Kind)
	}
	if _, err := orch.AcceptClosure(nil, closure.Hash); err != nil {
		t.Fatalf("AcceptClosure: %v", err)
	}
	if edgePresent(store.state.Edges, "m.s1", "m.s2") {
		t.Fatalf("accepting EDGE_REMOVED left the edge in the baseline: %+v", store.state.Edges)
	}
}

// TestOrchestrator_Todo_MergesWaitsOnEachOther: when an all-new fixture makes
// two closures wait on each other (a marker links a spec and the spec that
// spec cites), DeriveClosures merges them into one closure so a foundation-
// first accept cannot deadlock. Accepting the merged closure yields a valid,
// clean baseline. See core.acceptance_order.
func TestOrchestrator_Todo_MergesWaitsOnEachOther(t *testing.T) {
	a := testutil.NewSpec("m.a", "a")
	b := testutil.NewSpec("m.b", "b")
	ca := testutil.NewMarker("ca", "ca")
	store := &fakeStateStore{state: statestore.State{}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{a, b},
		Markers: []core.Marker{ca},
		Edges: []core.Edge{
			testutil.NewRef("m.a", "m.b"), // a cites b
			testutil.NewLink("m.a", "ca"), // ca links a
			testutil.NewLink("m.b", "ca"), // ca links b
		},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	if len(state.Closures) != 1 {
		t.Fatalf("want 1 merged closure, got %d: %+v", len(state.Closures), state.Closures)
	}

	if _, err := orch.AcceptClosure(nil, state.Closures[0].Hash); err != nil {
		t.Fatalf("accept merged closure: %v", err)
	}
	testutil.AssertEdgesResolve(t, store.state)
	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	if len(state2.Closures) != 0 {
		t.Fatalf("not clean after accepting the merged closure: %+v", state2.Closures)
	}
}

// TestOrchestrator_AcceptClosure_PreservesPendingEdgeAdded: resetting closure
// A (spec drift) must not baseline a pending, never-reviewed ref edge that
// belongs to closure B. Reset syncs ONLY the target closure's seed events —
// resetting one closure never affects another. See model.provenance closure
// properties, orch.accept_closure, principles.friction.
func TestOrchestrator_AcceptClosure_PreservesPendingEdgeAdded(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "s2")
	s3 := testutil.NewSpec("m.s3", "s3")
	baselineEdges := []core.Edge{
		testutil.NewRef("m.s3", "m.s1"),
		testutil.NewRef("m.s3", "m.s2"),
	}
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2, s3},
		Edges: baselineEdges,
	}}
	scanS1 := testutil.NewSpec("m.s1", "new1") // drifted — closure A
	s4 := testutil.NewSpec("m.s4", "s4")       // new spec
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, s2, s3, s4},
		Edges: append(append([]core.Edge(nil), baselineEdges...),
			testutil.NewRef("m.s4", "m.s1")), // pending ref — closure B
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	s1Closure := testutil.FindClosureContainingNode(t, state, "m.s1")
	for _, ev := range s1Closure.Events {
		if ev.Kind != core.EventNodeChanged {
			t.Fatalf("closure A should carry only the NODE_CHANGED seed, got %v", ev.Kind)
		}
	}

	if _, err := orch.AcceptClosure(nil, s1Closure.Hash); err != nil {
		t.Fatalf("AcceptClosure: %v", err)
	}

	// The pending ref m.s4→m.s1 must NOT enter the baseline.
	if edgePresent(store.state.Edges, "m.s4", "m.s1") {
		t.Fatalf("reset absorbed pending ref m.s4→m.s1 into baseline: %+v", store.state.Edges)
	}
	if !edgePresent(store.state.Edges, "m.s3", "m.s1") || !edgePresent(store.state.Edges, "m.s3", "m.s2") {
		t.Fatalf("baseline ref edges dropped by reset: %+v", store.state.Edges)
	}
	testutil.AssertEdgesResolve(t, store.state)

	// Closure B (NODE_ADDED m.s4 + EDGE_ADDED m.s4→m.s1) must survive.
	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	bClosure := testutil.FindClosureContainingNode(t, state2, "m.s4")
	kinds := map[core.EventKind]bool{}
	for _, ev := range bClosure.Events {
		kinds[ev.Kind] = true
	}
	if !kinds[core.EventEdgeAdded] {
		t.Fatalf("EDGE_ADDED closure did not survive the unrelated reset: %+v", bClosure.Events)
	}
}

// TestOrchestrator_AcceptClosure_PreservesPendingEdgeRemoved: resetting
// closure A must not silently drop a baseline ref edge whose removal is
// still pending review as closure B (EDGE_REMOVED). The edge stays in the
// baseline until ITS closure is reviewed and reset.
func TestOrchestrator_AcceptClosure_PreservesPendingEdgeRemoved(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "s2")
	s3 := testutil.NewSpec("m.s3", "s3")
	baselineEdges := []core.Edge{
		testutil.NewRef("m.s3", "m.s1"),
		testutil.NewRef("m.s3", "m.s2"), // removed from scan — pending EDGE_REMOVED
	}
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2, s3},
		Edges: baselineEdges,
	}}
	scanS1 := testutil.NewSpec("m.s1", "new1") // drifted — closure A
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, s2, s3},
		Edges: []core.Edge{testutil.NewRef("m.s3", "m.s1")},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	s1Closure := testutil.FindClosureContainingNode(t, state, "m.s1")

	if _, err := orch.AcceptClosure(nil, s1Closure.Hash); err != nil {
		t.Fatalf("AcceptClosure: %v", err)
	}

	// The removed ref's edge must STAY in the baseline until its own
	// EDGE_REMOVED closure is reviewed and reset.
	if !edgePresent(store.state.Edges, "m.s3", "m.s2") {
		t.Fatalf("reset dropped baseline edge m.s3→m.s2 with unreviewed EDGE_REMOVED: %+v", store.state.Edges)
	}

	// Closure B (EDGE_REMOVED) must survive.
	state2, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	bClosure := testutil.FindClosureContainingNode(t, state2, "m.s3")
	if bClosure.Events[0].Kind != core.EventEdgeRemoved {
		t.Fatalf("want EDGE_REMOVED to survive, got %v", bClosure.Events[0].Kind)
	}
}

// TestOrchestrator_Todo_StrictDisjoint: S1 and S2 both drift, both cited by S3.
// Two closures; S3 in both. Resetting one doesn't affect the other.
func TestOrchestrator_Todo_StrictDisjoint(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "old2")
	s3 := testutil.NewSpec("m.s3", "s3")
	scanS1 := testutil.NewSpec("m.s1", "new1")
	scanS2 := testutil.NewSpec("m.s2", "new2")
	scanS3 := testutil.NewSpec("m.s3", "s3")
	baselineEdges := []core.Edge{
		testutil.NewRef("m.s3", "m.s1"),
		testutil.NewRef("m.s3", "m.s2"),
	}
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2, s3},
		Edges: baselineEdges,
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, scanS2, scanS3},
		Edges: baselineEdges, // refs preserved in scan
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 2)
	s1Closure := testutil.FindClosureContainingNode(t, state, "m.s1")
	s2Closure := testutil.FindClosureContainingNode(t, state, "m.s2")
	if s1Closure.Hash == s2Closure.Hash {
		t.Fatalf("strict-disjoint closures should have different hashes")
	}
	testutil.AssertNodeInClosure(t, s1Closure, "m.s3")
	testutil.AssertNodeInClosure(t, s2Closure, "m.s3")

	// Reset only closure_S1. closure_S2 should remain.
	_, err = orch.AcceptClosure(nil, s1Closure.Hash)
	testutil.AssertNoError(t, err)
	// saved state has S1 with new hash, S2 still has old hash.
	for _, s := range store.state.Specs {
		if s.ID == "m.s1" && s.Hash != "new1" {
			t.Fatalf("S1 not synced: %+v", s)
		}
		if s.ID == "m.s2" && s.Hash != "old2" {
			t.Fatalf("S2 unexpectedly modified: %+v", s)
		}
	}
}

// TestOrchestrator_DiffClosure: diff a closure by hash returns one DiffResult
// per node in the closure.
func TestOrchestrator_DiffClosure(t *testing.T) {
	spec := testutil.NewSpec("m.a", "old")
	scanSpec := testutil.NewSpec("m.a", "new")
	marker := testutil.NewMarker("cval", "hash-m")
	link := testutil.NewLink("m.a", "cval")
	store := &fakeStateStore{state: statestore.State{
		Specs:   []core.Spec{spec},
		Markers: []core.Marker{marker},
		Edges:   []core.Edge{link},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs:   []core.Spec{scanSpec},
		Markers: []core.Marker{marker},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	// Get the closure hash via Todo.
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 1)
	hash := state.Closures[0].Hash

	// DiffClosure should return one DiffResult per node (spec + marker = 2).
	diffs, err := orch.DiffClosure(nil, hash)
	testutil.AssertNoError(t, err)
	if len(diffs) != 2 {
		t.Fatalf("expected 2 diffs (spec + marker), got %d", len(diffs))
	}

	// Verify both spec and marker sides are present.
	specCount, markerCount := 0, 0
	for _, d := range diffs {
		if d.Spec != nil {
			specCount++
			if d.Spec.ID != "m.a" {
				t.Fatalf("spec diff ID = %q, want %q", d.Spec.ID, "m.a")
			}
			if d.Spec.BaselineHash != "old" {
				t.Fatalf("spec baseline hash = %q, want %q", d.Spec.BaselineHash, "old")
			}
			if d.Spec.CurrentHash != "new" {
				t.Fatalf("spec current hash = %q, want %q", d.Spec.CurrentHash, "new")
			}
		}
		if d.Marker != nil {
			markerCount++
			if d.Marker.ID != "cval" {
				t.Fatalf("marker diff ID = %q, want %q", d.Marker.ID, "cval")
			}
		}
	}
	if specCount != 1 {
		t.Fatalf("expected 1 spec diff, got %d", specCount)
	}
	if markerCount != 1 {
		t.Fatalf("expected 1 marker diff, got %d", markerCount)
	}
}

// TestOrchestrator_DiffClosure_NotFound: unknown hash returns ErrDiffClosureNotFound.
func TestOrchestrator_DiffClosure_NotFound(t *testing.T) {
	spec := testutil.NewSpec("m.a", "x")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{spec}}}
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{spec}}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	_, err := orch.DiffClosure(nil, "deadbeef")
	if !errors.Is(err, orchestrator.ErrDiffClosureNotFound) {
		t.Fatalf("expected ErrDiffClosureNotFound, got %v", err)
	}
}

// TestOrchestrator_DiffAll: returns one ClosureDiff per drift closure,
// each carrying its hash, events, and per-node diffs.
func TestOrchestrator_DiffAll(t *testing.T) {
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "old2")
	scanS1 := testutil.NewSpec("m.s1", "new1")
	scanS2 := testutil.NewSpec("m.s2", "new2")
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2},
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, scanS2},
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	// Two drifts = two closures.
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	testutil.AssertClosureCount(t, state, 2)

	closures, _, err := orch.DiffAll(nil)
	testutil.AssertNoError(t, err)
	if len(closures) != 2 {
		t.Fatalf("expected 2 ClosureDiff entries, got %d", len(closures))
	}

	seenHashes := map[string]bool{}
	for _, cd := range closures {
		if seenHashes[cd.Hash] {
			t.Fatalf("duplicate closure hash in DiffAll output: %q", cd.Hash)
		}
		seenHashes[cd.Hash] = true
		if len(cd.Events) != 1 {
			t.Fatalf("closure %q: expected 1 event, got %d", cd.Hash, len(cd.Events))
		}
		if cd.Events[0].Kind != core.EventNodeChanged {
			t.Fatalf("closure %q: expected NODE_CHANGED, got %v", cd.Hash, cd.Events[0].Kind)
		}
		// Each closure has one spec node, so 1 diff entry.
		if len(cd.Diffs) != 1 {
			t.Fatalf("closure %q: expected 1 diff, got %d", cd.Hash, len(cd.Diffs))
		}
		if cd.Diffs[0].Spec == nil {
			t.Fatalf("closure %q: expected Spec diff, got nil", cd.Hash)
		}
	}
}

// TestOrchestrator_DiffAll_NoDrift: no drift → empty result, clean state.
func TestOrchestrator_DiffAll_NoDrift(t *testing.T) {
	spec := testutil.NewSpec("m.a", "x")
	store := &fakeStateStore{state: statestore.State{Specs: []core.Spec{spec}}}
	sc := &fakeScanner{result: scanner.ScanResult{Specs: []core.Spec{spec}}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)

	closures, state, err := orch.DiffAll(nil)
	testutil.AssertNoError(t, err)
	if len(closures) != 0 {
		t.Fatalf("expected 0 closures on clean tree, got %d", len(closures))
	}
	testutil.AssertClosureCount(t, state, 0)
}

// TestOrchestrator_ClosureMerge_DefensiveOnly: documents that the
// closure-merge case (two seeds → same hash → combined events) is
// unreachable in practice under Validate's directed-cycle rejection.
//
// Two seeds produce the same closure hash iff they have identical closure
// memberships, which requires each seed to be a transitive citer of the
// other — i.e., a directed cycle. Validate rejects directed cycles among
// spec-spec edges, and markers can't be cited at all, so the merge path
// in DeriveClosures is defensive-only. This test exists to document that
// invariant and catch regressions if cycle rejection is ever relaxed.
func TestOrchestrator_ClosureMerge_DefensiveOnly(t *testing.T) {
	// If we could construct two seeds with identical closure memberships,
	// they'd merge. Under directed-cycle rejection, this is impossible.
	// Verify by constructing the closest realistic case — two drifted
	// specs both cited by a third — and confirming they stay disjoint.
	s1 := testutil.NewSpec("m.s1", "old1")
	s2 := testutil.NewSpec("m.s2", "old2")
	s3 := testutil.NewSpec("m.s3", "s3")
	scanS1 := testutil.NewSpec("m.s1", "new1")
	scanS2 := testutil.NewSpec("m.s2", "new2")
	scanS3 := testutil.NewSpec("m.s3", "s3")
	edges := []core.Edge{
		testutil.NewRef("m.s3", "m.s1"),
		testutil.NewRef("m.s3", "m.s2"),
	}
	store := &fakeStateStore{state: statestore.State{
		Specs: []core.Spec{s1, s2, s3},
		Edges: edges,
	}}
	sc := &fakeScanner{result: scanner.ScanResult{
		Specs: []core.Spec{scanS1, scanS2, scanS3},
		Edges: edges,
	}}
	orch := orchestrator.NewOrchestrator(store, sc, nil)
	state, err := orch.Todo(nil)
	testutil.AssertNoError(t, err)
	// Two drifted specs cited by a shared citer → two strictly disjoint
	// closures (the merge path is NOT taken).
	testutil.AssertClosureCount(t, state, 2)
	if state.Closures[0].Hash == state.Closures[1].Hash {
		t.Fatalf("two seeds with shared citer should not merge: both hash = %q", state.Closures[0].Hash)
	}
}
