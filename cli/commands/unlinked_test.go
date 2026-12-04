package commands

import (
	"testing"

	"drift/core"
)

// TestHasUnlinkedMarkers_UsesLinkEdges pins that the todo exit code counts a
// marker as linked from the scanned links (LinkEdges), not the baseline
// edges (PLAN.md step 2).
func TestHasUnlinkedMarkers_UsesLinkEdges(t *testing.T) {
	markers := []core.Marker{{ID: "cval", Hash: "h"}}
	link := core.Edge{From: "cval", To: "m.a"}
	if hasUnlinkedMarkers(core.EvaluatedState{Markers: markers, LinkEdges: []core.Edge{link}}) {
		t.Fatal("scanned link ignored")
	}
	if !hasUnlinkedMarkers(core.EvaluatedState{Markers: markers, Edges: []core.Edge{link}}) {
		t.Fatal("baseline-only link counted")
	}
}
