package orchestrator_test

import (
	"testing"
	"time"

	"drift/core"
	"drift/orchestrator"
)

// TestReviewToken pins the token of cli.accept_review_gate: a short, stable
// checksum of a closure's provenance and diff, keyed by the closure hash.
func TestReviewToken(t *testing.T) {
	closure := core.Closure{
		Hash:  "be89d414",
		Seeds: []string{"m.a"},
		Nodes: []core.NodeRef{{ID: "m.a", IsSpec: true}, {ID: "ca", IsSpec: false}},
		Edges: []core.Edge{{From: "ca", To: "m.a"}},
		Events: []core.DriftEvent{{
			Kind: core.EventNodeChanged, NodeID: "m.a", OldHash: "old", NewHash: "new", Seed: "m.a",
		}},
	}
	side := func(current string) *orchestrator.DiffSide {
		return &orchestrator.DiffSide{ID: "m.a", BaselineHash: "old", CurrentHash: "new", HasBaseline: true, Baseline: "A.", Current: current}
	}
	diffs := func(current string) []orchestrator.DiffResult {
		return []orchestrator.DiffResult{{Spec: side(current)}}
	}

	base := orchestrator.ReviewToken(closure, diffs("A changed."))
	if len(base) != 12 {
		t.Fatalf("token length = %d, want 12", len(base))
	}
	if got := orchestrator.ReviewToken(closure, diffs("A changed.")); got != base {
		t.Fatalf("token is not deterministic: %s != %s", got, base)
	}

	// A one-byte change in a member's content changes the token.
	if got := orchestrator.ReviewToken(closure, diffs("A changed!")); got == base {
		t.Fatal("a content change must change the token")
	}
	// A change in the closure's edges, with unchanged content, changes the token.
	edgeChanged := closure
	edgeChanged.Edges = []core.Edge{{From: "cb", To: "m.a"}}
	if got := orchestrator.ReviewToken(edgeChanged, diffs("A changed.")); got == base {
		t.Fatal("an edge change must change the token")
	}
	// A different closure never shares a token.
	other := closure
	other.Hash = "ffffffff"
	if got := orchestrator.ReviewToken(other, diffs("A changed.")); got == base {
		t.Fatal("a different closure must not share a token")
	}
	// A single-node closure produces a token.
	single := core.Closure{Hash: "aaaaaaaa", Seeds: []string{"m.x"}, Nodes: []core.NodeRef{{ID: "m.x", IsSpec: true}}}
	if got := orchestrator.ReviewToken(single, nil); len(got) != 12 {
		t.Fatalf("single-node token = %q", got)
	}
	// The token does not depend on the closure's slice order, which
	// DeriveClosures builds from map iteration (deterministic across
	// processes).
	shuffled := core.Closure{
		Hash:   closure.Hash,
		Seeds:  closure.Seeds,
		Nodes:  []core.NodeRef{closure.Nodes[1], closure.Nodes[0]},
		Edges:  closure.Edges,
		Events: closure.Events,
	}
	if got := orchestrator.ReviewToken(shuffled, diffs("A changed.")); got != base {
		t.Fatalf("token must not depend on slice order: %s != %s", got, base)
	}
}

// TestMintReviewToken pins the minted token of cli.accept_review_gate: a
// millisecond mint-time prefix, then the content checksum. SplitReviewToken
// recovers the mint time and the checksum.
func TestMintReviewToken(t *testing.T) {
	closure := core.Closure{Hash: "be89d414", Seeds: []string{"m.a"}, Nodes: []core.NodeRef{{ID: "m.a", IsSpec: true}}}
	at := time.UnixMilli(1733400000123)
	tok := orchestrator.MintReviewToken(closure, nil, at)

	got, checksum, ok := orchestrator.SplitReviewToken(tok)
	if !ok {
		t.Fatalf("SplitReviewToken(%q) reported not minted", tok)
	}
	if !got.Equal(at) {
		t.Fatalf("mint time = %v, want %v", got, at)
	}
	if want := orchestrator.ReviewToken(closure, nil); checksum != want {
		t.Fatalf("checksum = %q, want %q", checksum, want)
	}

	// The mint time changes the token; the content checksum does not.
	other := orchestrator.MintReviewToken(closure, nil, at.Add(time.Second))
	if _, gotChecksum, _ := orchestrator.SplitReviewToken(other); gotChecksum != checksum {
		t.Fatal("the mint time must not change the content checksum")
	}
	if other == tok {
		t.Fatal("a different mint time must change the token")
	}

	// A malformed token is reported as not minted.
	for _, bad := range []string{"", "abc", "zzzzzzzzzzzz-0123456789ab", "0123456789ab"} {
		if _, _, ok := orchestrator.SplitReviewToken(bad); ok {
			t.Fatalf("SplitReviewToken(%q) must report not minted", bad)
		}
	}
}
