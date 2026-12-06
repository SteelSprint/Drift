package core

import "testing"

// TestMergeDependentClosures_PreservesCollidingClosure: if two closures in an
// SCC merge into a hash that already belongs to a third closure outside the
// SCC, the third closure's events and seeds must be merged in, never
// overwritten. See core.acceptance_order.
func TestMergeDependentClosures_PreservesCollidingClosure(t *testing.T) {
	// C1 (nodes: a, x) and C2 (nodes: b, y) form a 2-node SCC.
	// Their merged node set is {a, b, x, y} — the exact same hash as C3, which
	// is outside the SCC (e.g. a NODE_CHANGED seed on c with no wait edges).
	e12 := Edge{From: "m.a", To: "m.b"}
	e21 := Edge{From: "m.b", To: "m.a"}
	c1 := &Closure{
		Hash:  closureHash([]string{"m.a", "m.x"}, nil),
		Nodes: []NodeRef{{ID: "m.a", IsSpec: true}, {ID: "m.x", IsSpec: true}},
		Events: []DriftEvent{
			{Kind: EventNodeAdded, NodeID: "m.a", Seed: "m.a"},
			{Kind: EventEdgeAdded, Edge: &e12, Seed: "m.a"},
		},
		Seeds: []string{"m.a"},
	}
	c2 := &Closure{
		Hash:  closureHash([]string{"m.b", "m.y"}, nil),
		Nodes: []NodeRef{{ID: "m.b", IsSpec: true}, {ID: "m.y", IsSpec: true}},
		Events: []DriftEvent{
			{Kind: EventNodeAdded, NodeID: "m.b", Seed: "m.b"},
			{Kind: EventEdgeAdded, Edge: &e21, Seed: "m.b"},
		},
		Seeds: []string{"m.b"},
	}
	mergedHash := closureHash([]string{"m.a", "m.b", "m.x", "m.y"}, nil)
	c3 := &Closure{
		Hash:  mergedHash,
		Nodes: []NodeRef{{ID: "m.a", IsSpec: true}, {ID: "m.b", IsSpec: true}, {ID: "m.x", IsSpec: true}, {ID: "m.y", IsSpec: true}},
		Events: []DriftEvent{
			{Kind: EventNodeChanged, NodeID: "m.x", OldHash: "old", NewHash: "new", Seed: "m.x"},
		},
		Seeds: []string{"m.x"},
	}

	byHash := map[string]*Closure{
		c1.Hash: c1,
		c2.Hash: c2,
		c3.Hash: c3,
	}
	eventsBySeed := map[string][]DriftEvent{
		"m.a": c1.Events,
		"m.b": c2.Events,
		"m.x": c3.Events,
	}

	mergeDependentClosures(byHash, eventsBySeed)

	got, ok := byHash[mergedHash]
	if !ok {
		t.Fatalf("merged closure %s missing from byHash: %+v", mergedHash, byHash)
	}
	foundX := false
	for _, s := range got.Seeds {
		if s == "m.x" {
			foundX = true
		}
	}
	if !foundX {
		t.Fatalf("colliding closure C3 (seed m.x) was overwritten and lost! seeds=%v events=%+v", got.Seeds, got.Events)
	}
	if len(got.Events) != 5 {
		t.Fatalf("want all 5 events (2+2+1), got %d: %+v", len(got.Events), got.Events)
	}
}
