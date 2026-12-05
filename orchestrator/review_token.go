package orchestrator

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"

	"drift/core"
)

// d~start(+orevtoken, :cli.accept_review_gate)
// ReviewToken returns the review token of a closure: a 12-character checksum
// of its provenance (the closure hash, its nodes, edges, and events) and its
// diff. The token is keyed by the closure hash, so two closures never share
// one, and it changes when a member's content or the closure's edges change.
// The input is the closure's canonical data before any presenter renders it,
// so Plain, Color, and JSON yield the same token. See cli.accept_review_gate.
func ReviewToken(clos core.Closure, diffs []DiffResult) string {
	parts := []string{"hash\x00" + clos.Hash}
	for _, n := range clos.Nodes {
		parts = append(parts, "node\x00"+n.ID)
	}
	for _, e := range clos.Edges {
		parts = append(parts, "edge\x00"+tokenPairKey(e.From, e.To))
	}
	for _, ev := range clos.Events {
		parts = append(parts, fmt.Sprintf("event\x00%d\x00%s\x00%s\x00%s\x00%s\x00%s", ev.Kind, ev.NodeID, tokenEdgeKey(ev.Edge), ev.OldHash, ev.NewHash, ev.Seed))
	}
	for _, d := range diffs {
		side := d.Spec
		if side == nil {
			side = d.Marker
		}
		if side == nil {
			continue
		}
		parts = append(parts, "diff\x00"+side.ID+"\x00"+side.BaselineHash+"\x00"+side.CurrentHash+"\x00"+side.Baseline+"\x00"+side.Current)
	}
	// Sort the parts so the token does not depend on the closure's slice order,
	// which DeriveClosures builds from map iteration. See cli.accept_review_gate
	// (deterministic across processes).
	sort.Strings(parts)
	h := sha1.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	full := hex.EncodeToString(h.Sum(nil))
	if len(full) > 12 {
		return full[:12]
	}
	return full
}

// tokenEdgeKey renders an event's edge for the token input.
func tokenEdgeKey(e *core.Edge) string {
	if e == nil {
		return ""
	}
	return e.From + ">" + e.To
}

// tokenPairKey renders an unordered pair in a fixed order, so the token does
// not depend on a closure edge's stored direction.
func tokenPairKey(a, b string) string {
	if a <= b {
		return a + "\x00" + b
	}
	return b + "\x00" + a
}

// d~end(+orevtoken)
