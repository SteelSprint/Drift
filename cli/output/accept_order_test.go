package output

import (
	"strings"
	"testing"

	"drift/core"
	"drift/orchestrator"
)

// Tests for the acceptance order of a listing (cli.status_and_check). The
// order is ready closures first, then blocked ones, with hash order inside
// each group. Synthetic closures pin it without depending on real hashes.

func syntheticClosure(hash string, waitsOn ...string) core.Closure {
	return core.Closure{Hash: hash, WaitsOn: waitsOn}
}

// TestOrderedClosures_ReadyFirst pins that a blocked closure never appears
// before its ready prerequisite, whatever the hash order is.
func TestOrderedClosures_ReadyFirst(t *testing.T) {
	// The blocked closure sorts first by hash, so hash order and listing
	// order disagree: this is the case that regressed.
	in := []core.Closure{
		syntheticClosure("aaaa0001", "zzzz0009"),
		syntheticClosure("zzzz0009"),
	}
	got := orderedClosures(in)
	if got[0].Hash != "zzzz0009" || got[1].Hash != "aaaa0001" {
		t.Fatalf("want the ready closure first, got %s then %s", got[0].Hash, got[1].Hash)
	}
}

// TestOrderedClosures_HashOrderInsideGroups pins that each group keeps the
// hash order it arrived in, so the output stays stable.
func TestOrderedClosures_HashOrderInsideGroups(t *testing.T) {
	in := []core.Closure{
		syntheticClosure("b0000001", "d0000004"),
		syntheticClosure("a0000001"),
		syntheticClosure("c0000001", "d0000004"),
		syntheticClosure("d0000004"),
	}
	got := orderedClosures(in)
	want := []string{"a0000001", "d0000004", "b0000001", "c0000001"}
	if len(got) != len(want) {
		t.Fatalf("want %d closures, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i].Hash != want[i] {
			t.Fatalf("position %d: want %s, got %s (all: %v)", i, want[i], got[i].Hash, hashesOf(got))
		}
	}
}

// TestOrderedClosures_DoesNotMutateInput pins that ordering copies, so a
// caller's slice keeps its order.
func TestOrderedClosures_DoesNotMutateInput(t *testing.T) {
	in := []core.Closure{
		syntheticClosure("aaaa0001", "zzzz0009"),
		syntheticClosure("zzzz0009"),
	}
	orderedClosures(in)
	if in[0].Hash != "aaaa0001" || in[1].Hash != "zzzz0009" {
		t.Fatalf("the input slice changed: %v", hashesOf(in))
	}
}

func hashesOf(cs []core.Closure) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Hash
	}
	return out
}

// TestStatusPresenter_ReadyGroupFirst pins the rendered listing order with
// synthetic closures: the renderer must use the listing order, not the state's
// hash order, for the list and for the sections below it.
func TestStatusPresenter_ReadyGroupFirst(t *testing.T) {
	blocked := core.Closure{
		Hash:    "aaaa0001",
		Nodes:   []core.NodeRef{{ID: "m.a", IsSpec: true}},
		Events:  []core.DriftEvent{{Kind: core.EventNodeChanged, NodeID: "m.a", Seed: "m.a"}},
		Seeds:   []string{"m.a"},
		WaitsOn: []string{"zzzz0009"},
	}
	ready := core.Closure{
		Hash:   "zzzz0009",
		Nodes:  []core.NodeRef{{ID: "m.d", IsSpec: true}},
		Events: []core.DriftEvent{{Kind: core.EventNodeAdded, NodeID: "m.d", Seed: "m.d"}},
		Seeds:  []string{"m.d"},
	}
	// Hash order puts the blocked closure first: the trap. The orchestrator
	// hands the diffs over in the same hash order.
	state := core.EvaluatedState{Closures: []core.Closure{blocked, ready}}
	diffs := []orchestrator.ClosureDiff{{Hash: "aaaa0001"}, {Hash: "zzzz0009"}}
	for _, level := range []int{1, 2, 3} {
		out := PlainPresenter{}.Status(StatusResult{State: state, Verbosity: level, AllDiffs: diffs})
		// The list, and then every section below it, in the same order.
		sections := []string{""}
		if level >= 2 {
			sections = append(sections, " events:")
		}
		if level >= 3 {
			sections = append(sections, " diff:")
		}
		for _, suffix := range sections {
			ri, bi := strings.Index(out, "zzzz0009"+suffix), strings.Index(out, "aaaa0001"+suffix)
			if ri < 0 || bi < 0 || ri > bi {
				t.Fatalf("level %d%s: the ready closure must come first:\n%s", level, suffix, out)
			}
		}
	}
}
