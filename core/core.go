package core

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// d~start(+ctypes, :core.algorithm_types)
type CoreAlgorithm struct{}

func NewCoreAlgorithm() *CoreAlgorithm {
	return &CoreAlgorithm{}
}

type Spec struct {
	Filepath   string
	LineNumber int
	ID         string
	Module     string
	Hash       string
	Deleted    bool
}

type Marker struct {
	Filepath      string
	LineNumber    int
	EndLineNumber int
	ID            string
	Hash          string
	Deleted       bool
}

// Edge is the unified directed relationship between two nodes (specs and/or
// markers). From declares/stores the edge (citer); To is the target (cited).
// Two establishment kinds encoded by endpoint types: marker → spec (a link in the start declaration)
// and spec → spec (auto-parsed <ref>). Drift propagation follows the citer
// direction (cited → citer), transitive to fixpoint. Markers cannot be cited,
// so drift through a marker stops there.
type Edge struct {
	From string
	To   string
}

type Action interface {
	isAction()
}

type Scan struct {
	SpecHashes   map[string]string
	MarkerHashes map[string]string
	Edges        []Edge
}

type TodoAction struct {
	Scan Scan
}

func (TodoAction) isAction() {}

// AcceptClosureAction targets a closure by its 8-character hash. The closure
// is re-derived from scan+baseline, then its seed events are synced into
// baseline (baseline hash → scan hash, edge added/removed, etc.). Broken-edge
// events are no-ops on accept and persist until the user fixes the scan.
type AcceptClosureAction struct {
	Hash string
	Scan Scan
}

func (AcceptClosureAction) isAction() {}

type CoreAlgorithmContext struct {
	Specs   []Spec
	Markers []Marker
	Edges   []Edge
	Action  Action
}

// EventKind enumerates drift event categories.
type EventKind int

const (
	EventNodeChanged EventKind = iota
	EventNodeAdded
	EventNodeRemoved
	EventEdgeAdded
	EventEdgeRemoved
	EventEdgeBroken
)

// DriftEvent is one drift event associated with a seed node. Edge events
// carry the edge; node events carry the node ID and (for NODE_CHANGED) the
// old/new hashes.
type DriftEvent struct {
	Kind    EventKind
	NodeID  string // for node events
	Edge    *Edge  // for edge events
	OldHash string // for NODE_CHANGED
	NewHash string // for NODE_CHANGED
	Seed    string // ID of the seed node that originated this event
}

// NodeRef is a lightweight reference to a node with location info, for
// closure display. IsSpec is true for specs, false for markers.
type NodeRef struct {
	ID         string
	IsSpec     bool
	Filepath   string
	LineNumber int
}

// Closure is one drift-impacted connected subgraph derived per-seed. Hash
// is the first 8 hex chars of SHA1(sorted node IDs + sorted undirected edge
// keys). Closures with identical hashes are merged with combined events.
type Closure struct {
	Hash    string
	Nodes   []NodeRef    // sorted by ID
	Edges   []Edge       // sorted by canonicalized undirected key
	Events  []DriftEvent // events with seed in this closure
	Seeds   []string     // distinct seed node IDs (derived from Events[].Seed)
	WaitsOn []string     // closure hashes this one waits on; empty means ready
}

type EvaluatedState struct {
	Specs    []Spec
	Markers  []Marker
	Edges    []Edge
	Closures []Closure
	Orphans  []string
	// LinkEdges are the current marker-to-spec edges from the scan. The
	// unlinked and orphan checks use them. See links.link_edges.
	LinkEdges []Edge
	// UnimportedSpecFiles: *.drift.xml files found on disk but not reachable
	// from main.drift.xml via <import> (see scanner.unimported_spec_files).
	// Informational only — they do not affect exit codes.
	UnimportedSpecFiles []string
}

var (
	ErrDuplicateSpecID         = errors.New("duplicate spec id")
	ErrDuplicateMarkerID       = errors.New("duplicate marker id")
	ErrEdgeUnknownFrom         = errors.New("edge references unknown from-node")
	ErrEdgeUnknownTo           = errors.New("edge references unknown to-node")
	ErrDuplicateEdge           = errors.New("duplicate edge")
	ErrEdgeSelfReference       = errors.New("edge references its own source")
	ErrEdgeCycle               = errors.New("edge graph contains a directed cycle")
	ErrScanMissingSpecHash     = errors.New("scan missing spec hash")
	ErrScanMissingMarkerHash   = errors.New("scan missing marker hash")
	ErrScanUnknownSpecHash     = errors.New("scan contains unknown spec hash")
	ErrScanUnknownMarkerHash   = errors.New("scan contains unknown marker hash")
	ErrUnknownAction           = errors.New("unknown action")
	ErrClosureNotFound         = errors.New("closure hash not found in derived closures")
	ErrBrokenEdgeNotAcceptable = errors.New("closure contains only broken-edge events, which require scan fix")
)

// d~end(+ctypes)

// d~start(+cval, :core.validate, :principles.specs_are_truth)
func (ctx CoreAlgorithmContext) Validate() error {
	seenSpecIDs := make(map[string]bool, len(ctx.Specs))
	for _, spec := range ctx.Specs {
		if seenSpecIDs[spec.ID] {
			return fmt.Errorf("%w: %q", ErrDuplicateSpecID, spec.ID)
		}
		seenSpecIDs[spec.ID] = true
	}
	seenMarkerIDs := make(map[string]bool, len(ctx.Markers))
	for _, marker := range ctx.Markers {
		if seenMarkerIDs[marker.ID] {
			return fmt.Errorf("%w: %q", ErrDuplicateMarkerID, marker.ID)
		}
		seenMarkerIDs[marker.ID] = true
	}
	knownNode := func(id string) bool {
		return seenSpecIDs[id] || seenMarkerIDs[id]
	}
	seenEdgeKeys := make(map[string]bool, len(ctx.Edges))
	for _, edge := range ctx.Edges {
		if !knownNode(edge.From) {
			return fmt.Errorf("%w: %q", ErrEdgeUnknownFrom, edge.From)
		}
		if !knownNode(edge.To) {
			return fmt.Errorf("%w: %q", ErrEdgeUnknownTo, edge.To)
		}
		if edge.From == edge.To {
			return fmt.Errorf("%w: %q", ErrEdgeSelfReference, edge.From)
		}
		key := edge.From + "\x00" + edge.To
		if seenEdgeKeys[key] {
			return fmt.Errorf("%w: from=%q to=%q", ErrDuplicateEdge, edge.From, edge.To)
		}
		seenEdgeKeys[key] = true
	}
	if err := detectEdgeCycle(ctx.Edges); err != nil {
		return err
	}
	return nil
}

// d~end(+cval)

// d~start(+crfv, :core.validate)
// DetectEdgeCycle reports the first directed cycle among spec-spec edges as
// an error wrapping ErrEdgeCycle. Marker edges are ignored (markers cannot
// be cited, so they cannot participate in a cycle). Exported for the
// orchestrator's accept guard: baseline-edge mutations must be validated
// BEFORE they are written, or a cycle-forming accept deadlocks status (the
// baseline graph is what todo validates, and closures are derived from it).
func DetectEdgeCycle(edges []Edge) error {
	return detectEdgeCycle(edges)
}

func detectEdgeCycle(edges []Edge) error {
	cycles := findAllEdgeCycles(edges)
	if len(cycles) == 0 {
		return nil
	}
	var parts []string
	for i, c := range cycles {
		if i > 0 {
			parts = append(parts, "; ")
		}
		parts = append(parts, joinPath(c))
	}
	return fmt.Errorf("%w: %s", ErrEdgeCycle, strings.Join(parts, ""))
}

func findAllEdgeCycles(edges []Edge) [][]string {
	adj := make(map[string][]string)
	for _, e := range edges {
		if !isSpecID(e.From) || !isSpecID(e.To) {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
	}
	var cycles [][]string
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int)
	var stack []string
	var visit func(node string)
	visit = func(node string) {
		color[node] = gray
		stack = append(stack, node)
		nexts := append([]string(nil), adj[node]...)
		sort.Strings(nexts)
		for _, next := range nexts {
			switch color[next] {
			case gray:
				start := 0
				for i, n := range stack {
					if n == next {
						start = i
						break
					}
				}
				path := append(append([]string{}, stack[start:]...), next)
				cycles = append(cycles, path)
			case white:
				visit(next)
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = black
	}
	var nodes []string
	for n := range adj {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	for _, n := range nodes {
		if color[n] == white {
			visit(n)
		}
	}
	return cycles
}

func joinPath(nodes []string) string {
	out := ""
	for i, n := range nodes {
		if i > 0 {
			out += " → "
		}
		out += n
	}
	return out
}

func isSpecID(id string) bool {
	first := strings.Index(id, ".")
	if first < 0 {
		return false
	}
	return strings.Index(id[first+1:], ".") < 0
}

// d~end(+crfv)

// d~start(+cscn, :core.scan_coverage)
func validateScanCoversAllNodes(scan Scan, specs []Spec, markers []Marker) error {
	for _, spec := range specs {
		if _, ok := scan.SpecHashes[spec.ID]; !ok {
			return fmt.Errorf("%w: %q", ErrScanMissingSpecHash, spec.ID)
		}
	}
	for _, marker := range markers {
		if _, ok := scan.MarkerHashes[marker.ID]; !ok {
			return fmt.Errorf("%w: %q", ErrScanMissingMarkerHash, marker.ID)
		}
	}
	for specID := range scan.SpecHashes {
		found := false
		for _, spec := range specs {
			if spec.ID == specID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: %q", ErrScanUnknownSpecHash, specID)
		}
	}
	for markerID := range scan.MarkerHashes {
		found := false
		for _, marker := range markers {
			if marker.ID == markerID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: %q", ErrScanUnknownMarkerHash, markerID)
		}
	}
	return nil
}

// d~end(+cscn)

// d~start(+ceval, :core.evaluate_state)
func (algorithm *CoreAlgorithm) EvaluateState(ctx CoreAlgorithmContext) (EvaluatedState, error) {
	if err := ctx.Validate(); err != nil {
		return EvaluatedState{}, err
	}
	switch action := ctx.Action.(type) {
	case TodoAction:
		return algorithm.evaluateTodoAction(ctx, action)
	case AcceptClosureAction:
		return algorithm.evaluateAcceptClosureAction(ctx, action)
	default:
		return EvaluatedState{}, fmt.Errorf("%w: %T", ErrUnknownAction, ctx.Action)
	}
}

// d~end(+ceval)

// d~start(+ctodo, :core.todo_action)

// LiveEdges returns the scan edges whose two endpoints are known nodes. A
// broken ref (a target that is not a spec or a marker) is dropped, so the
// structure views never draw a nonexistent node; the broken ref still
// surfaces as an EDGE_BROKEN event. The returned Edges are the live graph that
// inspect, tree, and the status counts render. See core.todo_action.
func LiveEdges(specs []Spec, markers []Marker, scanEdges []Edge) []Edge {
	known := make(map[string]bool, len(specs)+len(markers))
	for _, s := range specs {
		known[s.ID] = true
	}
	for _, m := range markers {
		known[m.ID] = true
	}
	out := make([]Edge, 0, len(scanEdges))
	for _, e := range scanEdges {
		if known[e.From] && known[e.To] {
			out = append(out, e)
		}
	}
	return out
}

func (algorithm *CoreAlgorithm) evaluateTodoAction(ctx CoreAlgorithmContext, action TodoAction) (EvaluatedState, error) {
	if err := validateScanCoversAllNodes(action.Scan, ctx.Specs, ctx.Markers); err != nil {
		return EvaluatedState{}, err
	}
	// A directed spec-spec cycle in the merged baseline+scan graph is a
	// structural defect. core.validate checks only the baseline, so a scan
	// that closes a cycle would slip through and make closure edge order
	// non-deterministic. Reject it here, so every display command fails until
	// the spec text is fixed. See core.todo_action.
	merged := append(append([]Edge{}, ctx.Edges...), action.Scan.Edges...)
	if err := DetectEdgeCycle(merged); err != nil {
		return EvaluatedState{}, err
	}
	closures := DeriveClosures(ctx.Specs, ctx.Markers, ctx.Edges, action.Scan)
	orphans := DeriveOrphans(ctx.Specs, action.Scan.Edges)
	return EvaluatedState{
		Specs:     ctx.Specs,
		Markers:   ctx.Markers,
		Edges:     LiveEdges(ctx.Specs, ctx.Markers, action.Scan.Edges),
		Closures:  closures,
		Orphans:   orphans,
		LinkEdges: LinkEdges(action.Scan.Edges),
	}, nil
}

// d~end(+ctodo)

// d~start(+coreach, :core.reachability)

// DeriveOrphans returns the IDs of specs that have no path from any marker,
// sorted ascending. A spec is reachable iff some marker links to it directly
// (a marker→spec edge in scanEdges), or a chain of spec→spec ref edges (also
// from scanEdges) connects it to a marker-linked spec.
//
// Both kinds of edge come from the current scan, so reachability reflects
// the LIVE graph, not a stale baseline snapshot. In 1.x mode the
// orchestrator adds the stored links to the scan (see links.scanned_links).
// Deleted specs (baseline-only, awaiting a NODE_REMOVED accept) are excluded
// from the orphan universe.
//
// This is the static complement of the closure model: a spec is an orphan
// iff its change-closure would contain no marker, i.e. drift could never
// enforce it. Cycles and self-refs are harmless (the covered visited-set
// prevents re-visiting). O(specs + edges).
func DeriveOrphans(specs []Spec, scanEdges []Edge) []string {
	covered := make(map[string]bool, len(specs))
	queue := make([]string, 0, len(specs))

	// Seed: every spec that is the target of a scanned marker→spec link edge.
	for _, e := range scanEdges {
		if isSpecID(e.From) {
			continue
		}
		if isSpecID(e.To) && !covered[e.To] {
			covered[e.To] = true
			queue = append(queue, e.To)
		}
	}

	// Forward adjacency from the live scan: spec→spec ref edges only.
	outgoing := make(map[string][]string)
	for _, e := range scanEdges {
		if isSpecID(e.From) && isSpecID(e.To) {
			outgoing[e.From] = append(outgoing[e.From], e.To)
		}
	}

	// BFS forward over ref edges to fixpoint.
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, next := range outgoing[curr] {
			if !covered[next] {
				covered[next] = true
				queue = append(queue, next)
			}
		}
	}

	var orphans []string
	for _, s := range specs {
		if s.Deleted {
			continue
		}
		if !covered[s.ID] {
			orphans = append(orphans, s.ID)
		}
	}
	sort.Strings(orphans)
	return orphans
}

// d~end(+coreach)

// d~start(+clinks, :links.link_edges)

// LinkEdges returns the marker-to-spec edges in edges, in their order. The
// From side of a link is a marker: its ID has no dot.
func LinkEdges(edges []Edge) []Edge {
	var out []Edge
	for _, e := range edges {
		if !isSpecID(e.From) && isSpecID(e.To) {
			out = append(out, e)
		}
	}
	return out
}

// d~end(+clinks)

// d~start(+crst, :core.accept_action)
// evaluateAcceptClosureAction locates the closure by hash in the
// freshly-derived set, then applies each of its events to baseline.
// Broken-edge-only closures are refused (require scan fix).
func (algorithm *CoreAlgorithm) evaluateAcceptClosureAction(ctx CoreAlgorithmContext, action AcceptClosureAction) (EvaluatedState, error) {
	if err := validateScanCoversAllNodes(action.Scan, ctx.Specs, ctx.Markers); err != nil {
		return EvaluatedState{}, err
	}
	closures := DeriveClosures(ctx.Specs, ctx.Markers, ctx.Edges, action.Scan)
	var target *Closure
	for i := range closures {
		if closures[i].Hash == action.Hash {
			target = &closures[i]
			break
		}
	}
	if target == nil {
		return EvaluatedState{}, fmt.Errorf("%w: %q", ErrClosureNotFound, action.Hash)
	}
	// Refuse if closure has ONLY broken-edge events. Mixed closures
	// (broken edge + node changed/added/removed) are allowed: the core
	// treats broken edges as no-ops, and the orchestrator's edge merge
	// filters out broken edges whose target doesn't resolve.
	allBroken := true
	for _, ev := range target.Events {
		if ev.Kind != EventEdgeBroken {
			allBroken = false
			break
		}
	}
	if allBroken && len(target.Events) > 0 {
		return EvaluatedState{}, fmt.Errorf("%w: closure %q", ErrBrokenEdgeNotAcceptable, action.Hash)
	}

	specsByID := copySpecsToMutableMap(ctx.Specs)
	markersByID := copyMarkersToMutableMap(ctx.Markers)
	edges := append([]Edge(nil), ctx.Edges...)

	for _, ev := range target.Events {
		switch ev.Kind {
		case EventNodeChanged:
			if s, ok := specsByID[ev.NodeID]; ok {
				s.Hash = ev.NewHash
			} else if m, ok := markersByID[ev.NodeID]; ok {
				m.Hash = ev.NewHash
			}
		case EventNodeAdded:
			// New node — establish baseline hash from scan. The reconciler
			// put the node in the baseline list with Hash=""; accept persists
			// the scan hash so the next todo is clean.
			if s, ok := specsByID[ev.NodeID]; ok {
				s.Hash = ev.NewHash
			} else if m, ok := markersByID[ev.NodeID]; ok {
				m.Hash = ev.NewHash
			}
		case EventNodeRemoved:
			delete(specsByID, ev.NodeID)
			delete(markersByID, ev.NodeID)
			// Remove edges touching the removed node.
			filtered := make([]Edge, 0, len(edges))
			for _, e := range edges {
				if e.From == ev.NodeID || e.To == ev.NodeID {
					continue
				}
				filtered = append(filtered, e)
			}
			edges = filtered
		case EventEdgeAdded:
			if ev.Edge != nil {
				edges = addEdgeIfMissing(edges, *ev.Edge)
			}
		case EventEdgeRemoved:
			if ev.Edge != nil {
				edges = removeEdge(edges, *ev.Edge)
			}
		case EventEdgeBroken:
			// No-op: requires scan fix.
		}
	}

	// For NODE_ADDED events, ensure the node is in the output (it already is,
	// via reconciliation). For NODE_CHANGED, the hash has been updated above.
	// For NODE_REMOVED, the node has been deleted from the maps above.

	return EvaluatedState{
		Specs:     specsFromMutableMap(specsByID),
		Markers:   markersFromMutableMap(markersByID),
		Edges:     edges,
		Closures:  closures,
		LinkEdges: LinkEdges(action.Scan.Edges),
	}, nil
}

// d~end(+crst)

// d~start(+cdrv, :core.provenance_closure, :links.link_edges)
// DeriveClosures implements the provenance-closure algorithm:
//
//  1. SEEDS — collect drift events. Each event has a seed node (the citer
//     side of the change — the node where the change is "from").
//  2. CLOSURE PER SEED — for each seed, BFS up the citer chain (walk
//     incoming edges). Markers cannot be cited, so propagation stops there.
//  3. MERGE same-hash closures (rare: tightly-coupled seed pairs).
//  4. SORT by hash for deterministic display.
//
// Closure membership is per-seed. Two seeds with overlapping citer chains
// produce two closures that share non-seed citers. Closures that wait on each
// other through an added link to a pending node merge into one; a closure with
// a one-way wait must be accepted after its prerequisite, and closures with no
// precedence between them remain independently acceptable. See
// core.acceptance_order.
func DeriveClosures(specs []Spec, markers []Marker, baselineEdges []Edge, scan Scan) []Closure {
	specsByID := copySpecsToMutableMap(specs)
	markersByID := copyMarkersToMutableMap(markers)

	baselineEdgeSet := make(map[string]bool, len(baselineEdges))
	for _, e := range baselineEdges {
		baselineEdgeSet[e.From+"\x00"+e.To] = true
	}
	scanEdgeSet := make(map[string]bool, len(scan.Edges))
	for _, e := range scan.Edges {
		scanEdgeSet[e.From+"\x00"+e.To] = true
	}

	eventsBySeed := map[string][]DriftEvent{}

	addEvent := func(seed string, ev DriftEvent) {
		ev.Seed = seed
		eventsBySeed[seed] = append(eventsBySeed[seed], ev)
	}

	// Node drift events. Branch on the reconciler's sentinel state so
	// reviewers see the right event kind:
	//   - Deleted==true    → NODE_REMOVED (baseline has it, scan doesn't)
	//   - Hash=="" && current != "" → NODE_ADDED (scan has it, baseline doesn't)
	//   - Hash != current  → NODE_CHANGED (both sides have it, content differs)
	for _, s := range specs {
		current := scan.SpecHashes[s.ID]
		switch {
		case s.Deleted:
			addEvent(s.ID, DriftEvent{
				Kind:   EventNodeRemoved,
				NodeID: s.ID,
			})
		case s.Hash == "" && current != "":
			addEvent(s.ID, DriftEvent{
				Kind:    EventNodeAdded,
				NodeID:  s.ID,
				NewHash: current,
			})
		case s.Hash != current:
			addEvent(s.ID, DriftEvent{
				Kind:    EventNodeChanged,
				NodeID:  s.ID,
				OldHash: s.Hash,
				NewHash: current,
			})
		}
	}
	for _, m := range markers {
		current := scan.MarkerHashes[m.ID]
		switch {
		case m.Deleted:
			addEvent(m.ID, DriftEvent{
				Kind:   EventNodeRemoved,
				NodeID: m.ID,
			})
		case m.Hash == "" && current != "":
			addEvent(m.ID, DriftEvent{
				Kind:    EventNodeAdded,
				NodeID:  m.ID,
				NewHash: current,
			})
		case m.Hash != current:
			addEvent(m.ID, DriftEvent{
				Kind:    EventNodeChanged,
				NodeID:  m.ID,
				OldHash: m.Hash,
				NewHash: current,
			})
		}
	}

	// New edges (in scan, not baseline). Skip edges whose To doesn't exist
	// in scan — those are EDGE_BROKEN events, not EDGE_ADDED.
	for _, e := range scan.Edges {
		if baselineEdgeSet[e.From+"\x00"+e.To] {
			continue
		}
		toExists := false
		if h, ok := scan.SpecHashes[e.To]; ok && h != "" {
			toExists = true
		}
		if !toExists {
			if h, ok := scan.MarkerHashes[e.To]; ok && h != "" {
				toExists = true
			}
		}
		if !toExists {
			continue
		}
		edgeCopy := e
		addEvent(e.From, DriftEvent{Kind: EventEdgeAdded, Edge: &edgeCopy})
	}
	// Removed edges (in baseline, not scan). Applies to ref edges and to
	// link edges: the scan is the source of both (see links.link_edges).
	for _, e := range baselineEdges {
		if scanEdgeSet[e.From+"\x00"+e.To] {
			continue
		}
		edgeCopy := e
		addEvent(e.From, DriftEvent{Kind: EventEdgeRemoved, Edge: &edgeCopy})
	}
	// Broken edges (scan edge whose To endpoint doesn't exist in scan).
	// A link to a spec that awaits its NODE_REMOVED accept is not broken
	// yet: the removal is reviewed first (see links.link_edges).
	deletedSpecs := map[string]bool{}
	for _, s := range specs {
		if s.Deleted {
			deletedSpecs[s.ID] = true
		}
	}
	for _, e := range scan.Edges {
		if !isSpecID(e.From) && deletedSpecs[e.To] {
			continue
		}
		toExists := false
		if _, ok := scan.SpecHashes[e.To]; ok && scan.SpecHashes[e.To] != "" {
			toExists = true
		}
		if !toExists {
			if _, ok := scan.MarkerHashes[e.To]; ok && scan.MarkerHashes[e.To] != "" {
				toExists = true
			}
		}
		if !toExists {
			edgeCopy := e
			addEvent(e.From, DriftEvent{Kind: EventEdgeBroken, Edge: &edgeCopy})
		}
	}

	// Build incoming-edge map: incoming[T] = set of nodes that have an edge T-ward.
	// Specifically, for edge (F, T), F is a citer of T. incoming[T] += F.
	// We union baseline and scan edges.
	allEdgesSet := make(map[string]Edge)
	for _, e := range baselineEdges {
		allEdgesSet[e.From+"\x00"+e.To] = e
	}
	for _, e := range scan.Edges {
		allEdgesSet[e.From+"\x00"+e.To] = e
	}
	incoming := map[string]map[string]bool{}
	for _, e := range allEdgesSet {
		if incoming[e.To] == nil {
			incoming[e.To] = map[string]bool{}
		}
		incoming[e.To][e.From] = true
	}

	// Derive closure per seed.
	closuresByHash := map[string]*Closure{}
	for seed, events := range eventsBySeed {
		nodes := map[string]bool{seed: true}
		// Marker seeds include their linked specs (outgoing edge targets)
		// so the reviewer can see the specs the marker implements. Spec
		// seeds do NOT include their cited specs (those specs' text is
		// independent of the seed's drift).
		if !isSpecID(seed) {
			for _, e := range allEdgesSet {
				if e.From == seed {
					nodes[e.To] = true
				}
			}
		}
		queue := []string{}
		for n := range nodes {
			queue = append(queue, n)
		}
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			for citer := range incoming[curr] {
				if nodes[citer] {
					continue
				}
				nodes[citer] = true
				queue = append(queue, citer)
			}
		}

		// Collect edges among closure nodes (undirected canonicalization).
		edgeKeySet := map[string]Edge{}
		for _, e := range allEdgesSet {
			if !nodes[e.From] || !nodes[e.To] {
				continue
			}
			key := canonicalEdgeKey(e.From, e.To)
			edgeKeySet[key] = e
		}

		nodeIDs := make([]string, 0, len(nodes))
		for id := range nodes {
			nodeIDs = append(nodeIDs, id)
		}
		sort.Strings(nodeIDs)

		edgeKeys := make([]string, 0, len(edgeKeySet))
		for k := range edgeKeySet {
			edgeKeys = append(edgeKeys, k)
		}
		sort.Strings(edgeKeys)

		hash := closureHash(nodeIDs, edgeKeys)

		// Build NodeRefs.
		nodeRefs := make([]NodeRef, 0, len(nodeIDs))
		for _, id := range nodeIDs {
			nodeRefs = append(nodeRefs, makeNodeRef(id, specsByID, markersByID))
		}

		// Build edge list (canonicalized).
		closureEdges := make([]Edge, 0, len(edgeKeys))
		for _, k := range edgeKeys {
			closureEdges = append(closureEdges, edgeKeySet[k])
		}

		if existing, ok := closuresByHash[hash]; ok {
			existing.Events = append(existing.Events, events...)
			if !containsString(existing.Seeds, seed) {
				existing.Seeds = append(existing.Seeds, seed)
			}
		} else {
			closuresByHash[hash] = &Closure{
				Hash:   hash,
				Nodes:  nodeRefs,
				Edges:  closureEdges,
				Events: append([]DriftEvent(nil), events...),
				Seeds:  []string{seed},
			}
		}
	}

	mergeDependentClosures(closuresByHash, eventsBySeed, allEdgesSet)

	out := make([]Closure, 0, len(closuresByHash))
	for _, c := range closuresByHash {
		// Deterministic ordering within a closure: events and seeds are
		// appended in map-iteration order during seed walking, which is
		// non-deterministic in Go. Sort both so closure display, hash
		// derivation downstream, and tests are stable across runs.
		sort.Slice(c.Events, func(i, j int) bool {
			return eventLess(c.Events[i], c.Events[j])
		})
		sort.Strings(c.Seeds)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Hash < out[j].Hash
	})
	return out
}

// mergeDependentClosures merges closures that wait on each other through an
// added link to a pending node. The precedence relation is
// closure(From) depends-on closure(To) for an added link From -> To whose To
// is a pending addition. That relation follows the citation edges (already a
// DAG), but grouping the events into closures can still make two closures wait
// on each other, so each strongly-connected component is merged into one
// review unit. Without this, such a pair can never be accepted. See
// core.acceptance_order.
func mergeDependentClosures(byHash map[string]*Closure, eventsBySeed map[string][]DriftEvent, allEdges map[string]Edge) {
	// Loop until no strongly-connected component of size >= 2 remains. Every
	// merge strictly shrinks len(byHash), so the loop terminates. Recomposing
	// adj after each merge handles a hash collision with an existing closure
	// outside the SCC cleanly (fusing it in instead of overwriting it, and
	// catching any new cycle that fusion creates).
	for {
		seedHash := map[string]string{}
		for h, c := range byHash {
			for _, s := range c.Seeds {
				seedHash[s] = h
			}
		}
		adj := map[string][]string{}
		for h, c := range byHash {
			for _, ev := range c.Events {
				if ev.Kind != EventEdgeAdded || ev.Edge == nil {
					continue
				}
				if !hasNodeAdded(eventsBySeed[ev.Edge.To]) {
					continue // the far end is accepted already; no dependency
				}
				if dep := seedHash[ev.Edge.To]; dep != "" && dep != h {
					adj[h] = append(adj[h], dep)
				}
			}
		}
		mergedAny := false
		for _, comp := range tarjanSCC(adj) {
			if len(comp) < 2 {
				continue
			}
			merged := mergeClosures(comp, byHash, allEdges)
			for _, h := range comp {
				delete(byHash, h)
			}
			// If another closure outside comp already has merged.Hash, merge
			// it in rather than overwrite and drop its events.
			if existing, ok := byHash[merged.Hash]; ok {
				merged = mergeClosures([]string{"a", "b"}, map[string]*Closure{"a": existing, "b": merged}, allEdges)
			}
			byHash[merged.Hash] = merged
			mergedAny = true
			break
		}
		if !mergedAny {
			// Record on every closure the sorted hashes it waits on. See
			// core.acceptance_order.
			for h, c := range byHash {
				seen := map[string]bool{}
				c.WaitsOn = nil
				for _, d := range adj[h] {
					if d != h && !seen[d] {
						seen[d] = true
						c.WaitsOn = append(c.WaitsOn, d)
					}
				}
				sort.Strings(c.WaitsOn)
			}
			return
		}
	}
}

func hasNodeAdded(events []DriftEvent) bool {
	for _, ev := range events {
		if ev.Kind == EventNodeAdded {
			return true
		}
	}
	return false
}

// tarjanSCC returns the strongly-connected components of adj.
func tarjanSCC(adj map[string][]string) [][]string {
	index := 0
	idx := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var comps [][]string
	var strongconnect func(v string)
	strongconnect = func(v string) {
		idx[v] = index
		low[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adj[v] {
			if _, ok := idx[w]; !ok {
				strongconnect(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] && idx[w] < low[v] {
				low[v] = idx[w]
			}
		}
		if low[v] == idx[v] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			comps = append(comps, comp)
		}
	}
	nodes := make([]string, 0, len(adj))
	for n := range adj {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	for _, v := range nodes {
		if _, ok := idx[v]; !ok {
			strongconnect(v)
		}
	}
	return comps
}

// mergeClosures unions the members and events of a set of closures and
// recomputes the hash from the merged membership.
func mergeClosures(comp []string, byHash map[string]*Closure, allEdges map[string]Edge) *Closure {
	nodeSet := map[string]NodeRef{}
	var events []DriftEvent
	seedSeen := map[string]bool{}
	var seeds []string
	for _, h := range comp {
		c := byHash[h]
		for _, n := range c.Nodes {
			nodeSet[n.ID] = n
		}
		events = append(events, c.Events...)
		for _, s := range c.Seeds {
			if !seedSeen[s] {
				seedSeen[s] = true
				seeds = append(seeds, s)
			}
		}
	}
	// Re-derive the edges among the merged node set from all edges, so a
	// cross-edge between the two closures is not lost. See core.acceptance_order.
	edgeSet := map[string]Edge{}
	for _, e := range allEdges {
		if _, ok := nodeSet[e.From]; !ok {
			continue
		}
		if _, ok := nodeSet[e.To]; !ok {
			continue
		}
		edgeSet[canonicalEdgeKey(e.From, e.To)] = e
	}
	nodeIDs := make([]string, 0, len(nodeSet))
	for id := range nodeSet {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	edgeKeys := make([]string, 0, len(edgeSet))
	for k := range edgeSet {
		edgeKeys = append(edgeKeys, k)
	}
	sort.Strings(edgeKeys)
	nodeRefs := make([]NodeRef, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		nodeRefs = append(nodeRefs, nodeSet[id])
	}
	edges := make([]Edge, 0, len(edgeKeys))
	for _, k := range edgeKeys {
		edges = append(edges, edgeSet[k])
	}
	sort.Slice(events, func(i, j int) bool { return eventLess(events[i], events[j]) })
	sort.Strings(seeds)
	return &Closure{
		Hash:   closureHash(nodeIDs, edgeKeys),
		Nodes:  nodeRefs,
		Edges:  edges,
		Events: events,
		Seeds:  seeds,
	}
}

// eventLess defines a deterministic total order over DriftEvent values:
// primary key Kind (numeric — groups node events before edge events),
// then NodeID for node events, then Edge.From/Edge.To for edge events.
// OldHash/NewHash are tie-breakers for the rare case of two NODE_CHANGED
// events on the same node within one closure (shouldn't occur in practice
// since baseline stores one hash per node, but defends against regressions).
func eventLess(a, b DriftEvent) bool {
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	switch a.Kind {
	case EventNodeChanged, EventNodeAdded, EventNodeRemoved:
		if a.NodeID != b.NodeID {
			return a.NodeID < b.NodeID
		}
		// Fall through to hash tie-break.
	default:
		// Edge events: order by From, then To.
		af, at, bf, bt := "", "", "", ""
		if a.Edge != nil {
			af, at = a.Edge.From, a.Edge.To
		}
		if b.Edge != nil {
			bf, bt = b.Edge.From, b.Edge.To
		}
		if af != bf {
			return af < bf
		}
		if at != bt {
			return at < bt
		}
		return false
	}
	if a.OldHash != b.OldHash {
		return a.OldHash < b.OldHash
	}
	return a.NewHash < b.NewHash
}

// d~end(+cdrv)

// d~start(+cid, :core.closure_identity)
// canonicalEdgeKey returns an undirected canonicalization of an edge's
// endpoints: min(from,to) + separator + max(from,to). Two edges that
// differ only in direction produce the same key.
func canonicalEdgeKey(a, b string) string {
	if a < b {
		return a + "\x00" + b
	}
	return b + "\x00" + a
}

func closureHash(sortedNodeIDs, sortedEdgeKeys []string) string {
	h := sha1.New()
	for _, id := range sortedNodeIDs {
		h.Write([]byte(id))
		h.Write([]byte{0})
	}
	for _, k := range sortedEdgeKeys {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	full := hex.EncodeToString(h.Sum(nil))
	if len(full) >= 8 {
		return full[:8]
	}
	return full
}

func makeNodeRef(id string, specsByID map[string]*Spec, markersByID map[string]*Marker) NodeRef {
	if s, ok := specsByID[id]; ok {
		return NodeRef{ID: id, IsSpec: true, Filepath: s.Filepath, LineNumber: s.LineNumber}
	}
	if m, ok := markersByID[id]; ok {
		return NodeRef{ID: id, IsSpec: false, Filepath: m.Filepath, LineNumber: m.LineNumber}
	}
	return NodeRef{ID: id}
}

// d~end(+cid)

// d~start(+cnbr, :core.closure_neighbourhood)
// Neighbourhood returns the review scope of a closure: every seed plus every
// node that shares an edge with a seed in the closure, in either direction.
// The seed set is read once, so a neighbour of a neighbour is not included.
func Neighbourhood(c Closure) map[string]bool {
	seeds := make(map[string]bool, len(c.Seeds))
	out := make(map[string]bool, len(c.Seeds))
	for _, s := range c.Seeds {
		seeds[s] = true
		out[s] = true
	}
	for _, e := range c.Edges {
		if seeds[e.From] {
			out[e.To] = true
		}
		if seeds[e.To] {
			out[e.From] = true
		}
	}
	return out
}

// d~end(+cnbr)

// d~start(+ccopy, :core.copy_helpers)
// --- helpers ---

func copySpecsToMutableMap(specs []Spec) map[string]*Spec {
	specsByID := make(map[string]*Spec, len(specs))
	for i := range specs {
		spec := specs[i]
		specsByID[spec.ID] = &spec
	}
	return specsByID
}

func copyMarkersToMutableMap(markers []Marker) map[string]*Marker {
	markersByID := make(map[string]*Marker, len(markers))
	for i := range markers {
		marker := markers[i]
		markersByID[marker.ID] = &marker
	}
	return markersByID
}

func specsFromMutableMap(specsByID map[string]*Spec) []Spec {
	out := make([]Spec, 0, len(specsByID))
	for _, spec := range specsByID {
		out = append(out, *spec)
	}
	return out
}

func markersFromMutableMap(markersByID map[string]*Marker) []Marker {
	out := make([]Marker, 0, len(markersByID))
	for _, marker := range markersByID {
		out = append(out, *marker)
	}
	return out
}

// d~end(+ccopy)

// d~start(+cedge, :core.edge_helpers)
func addEdgeIfMissing(edges []Edge, e Edge) []Edge {
	for _, existing := range edges {
		if existing == e {
			return edges
		}
	}
	return append(edges, e)
}

func containsString(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// removeEdge drops any edge matching target in either direction. The
// undirected match is safe because Validate rejects directed cycles among
// spec-spec edges, so a baseline edge and its reverse can never coexist.
// If the cycle-rejection invariant is ever relaxed, this function must
// restrict itself to forward-only matching.
func removeEdge(edges []Edge, target Edge) []Edge {
	out := make([]Edge, 0, len(edges))
	for _, e := range edges {
		if (e.From == target.From && e.To == target.To) ||
			(e.From == target.To && e.To == target.From) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// d~end(+cedge)
