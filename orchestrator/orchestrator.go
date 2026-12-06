package orchestrator

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"drift/core"
	"drift/internal/fileio"
	"drift/scanner"
	"drift/statestore"
)

// d~start(+oerr, :orch.error_sentinels)
var (
	ErrDiffClosureNotFound     = fmt.Errorf("closure hash not found in current drift")
	ErrDiffNodeNotFound        = fmt.Errorf("no spec or marker found for diff")
	ErrAlreadyInitialized      = fmt.Errorf("project already initialized")
	ErrAcceptClosureNotFound   = fmt.Errorf("closure hash not found; run `drift status` to list current closures")
	ErrAcceptClosureOnlyBroken = fmt.Errorf("closure contains only broken-edge events; fix the spec text or restore the missing spec")
)

// d~end(+oerr)

// d~start(+octor, :links.scanned_links, :orch.orchestrator_construction)
type Orchestrator struct {
	stateStore statestore.StateStore
	scanner    scanner.Scanner
	core       *core.CoreAlgorithm
	baselines  *statestore.BaselineStore
}

func NewOrchestrator(stateStore statestore.StateStore, scanner scanner.Scanner, baselines *statestore.BaselineStore) *Orchestrator {
	return &Orchestrator{
		stateStore: stateStore,
		scanner:    scanner,
		core:       core.NewCoreAlgorithm(),
		baselines:  baselines,
	}
}

// d~end(+octor)

// d~start(+otypes, :orch.diff_types)
// DiffSide describes one side (spec or marker) of a drift event for diffing.
type DiffSide struct {
	ID           string
	Filepath     string
	Lines        string // "start-end" for markers, "" for specs
	BaselineHash string
	CurrentHash  string
	Baseline     string
	Current      string
	HasBaseline  bool
	Deleted      bool
}

// DiffResult holds a single spec/marker side. Closures may include both
// specs and markers; each is diffed independently. IsSeed reports whether
// this side's node ID is one of the closure's seeds (originated the
// closure) versus a transitively-reached citer. See output.diff_seed_label.
type DiffResult struct {
	Spec   *DiffSide
	Marker *DiffSide
	IsSeed bool
}

// ChangeSummary describes the mutations a state-changing operation would
// apply (or did apply, in dry-run vs post-apply modes). Returned by
// AcceptClosure in both preview and post-apply forms. See cli.accept_format.
type ChangeSummary struct {
	Operation   string // human-readable: "resolve closure a3f7b2c1"
	NodeChanges []NodeChange
	EdgeChanges []EdgeChange
}

// NodeChange describes a single spec/marker baseline change.
type NodeChange struct {
	ID      string
	Kind    string // "changed" / "added" / "removed"
	OldHash string // truncated to 8 chars at render time
	NewHash string
}

// EdgeChange describes a single edge add/remove.
type EdgeChange struct {
	From string
	To   string
	Kind string // "added" / "removed"
}

// d~end(+otypes)

// d~start(+owbase, :orch.write_baseline_helper)
// writeBaseline writes a content-addressed baseline entry for the given
// spec or marker using its current scanned hash. Best-effort.
func (o *Orchestrator) writeBaseline(sess *fileio.Session, scannedHash, filepath, specID string, startLine, endLine int, isSpec bool) error {
	if o.baselines == nil {
		return nil
	}
	absPath := o.resolvePath(filepath)
	var content string
	var err error
	if isSpec {
		content, err = scanner.ReadSpecContent(absPath, specID)
	} else {
		content, err = scanner.ReadMarkerContent(absPath, startLine, endLine)
	}
	if err != nil {
		return nil
	}
	return o.baselines.Write(sess, scannedHash, content)
}

func (o *Orchestrator) resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(o.scanner.Dir(), p)
}

// d~end(+owbase)

// d~start(+oinit, :cli.init_idempotent, :orch.init)
func (o *Orchestrator) Init(sess *fileio.Session) error {
	initialized, err := o.stateStore.Initialized()
	if err != nil {
		return fmt.Errorf("check initialized state: %w", err)
	}
	if initialized {
		return ErrAlreadyInitialized
	}
	return o.stateStore.Save(sess, statestore.State{})
}

// d~end(+oinit)

// d~start(+otodo, :orch.todo)
func (o *Orchestrator) Todo(sess *fileio.Session) (core.EvaluatedState, error) {
	state, err := o.stateStore.Load(sess)
	if err != nil {
		return core.EvaluatedState{}, err
	}

	scanResult, err := o.scanner.Scan()
	if err != nil {
		return core.EvaluatedState{}, err
	}

	reconciledSpecs, err := reconcileSpecs(state.Specs, scanResult.Specs)
	if err != nil {
		return core.EvaluatedState{}, err
	}

	reconciledMarkers, err := reconcileMarkers(state.Markers, scanResult.Markers)
	if err != nil {
		return core.EvaluatedState{}, err
	}

	scan := o.buildScan(scanResult, reconciledSpecs, reconciledMarkers)

	ctx := core.CoreAlgorithmContext{
		Specs:   reconciledSpecs,
		Markers: reconciledMarkers,
		Edges:   state.Edges,
		Action:  core.TodoAction{Scan: scan},
	}

	evaluated, err := o.core.EvaluateState(ctx)
	if err != nil {
		return core.EvaluatedState{}, err
	}
	evaluated.UnimportedSpecFiles = scanResult.UnimportedSpecFiles
	return evaluated, nil
}

// d~end(+otodo)

// d~start(+orest, :orch.accept_closure)
// AcceptClosure locates the closure by hash, applies its seed events to
// baseline (sync baseline hash → scan hash for NODE_CHANGED, add/remove
// edges for EDGE_ADDED/REMOVED, remove node for NODE_REMOVED), and saves.
// Broken-edge events are no-ops; closures with only broken-edge events
// are refused.
func (o *Orchestrator) AcceptClosure(sess *fileio.Session, hash string) (core.EvaluatedState, error) {
	evaluated, _, err := o.AcceptClosureWithSummary(sess, hash)
	return evaluated, err
}

// AcceptClosureWithSummary does the same work as AcceptClosure and additionally
// returns a ChangeSummary describing what mutated. Used by the CLI to print
// the per-event change summary after applying (see cli.accept_format).
func (o *Orchestrator) AcceptClosureWithSummary(sess *fileio.Session, hash string) (core.EvaluatedState, ChangeSummary, error) {
	return o.acceptClosureInner(sess, hash, true)
}

// PreviewAcceptClosure computes the ChangeSummary that AcceptClosure would
// apply, WITHOUT saving state. Used by --dry-run. See cli.accept_format.
func (o *Orchestrator) PreviewAcceptClosure(sess *fileio.Session, hash string) (ChangeSummary, error) {
	_, summary, err := o.acceptClosureInner(sess, hash, false)
	return summary, err
}

// acceptedNodeIDs returns the node IDs that belong in the baseline after one
// closure is accepted: the nodes already in the baseline, plus the nodes the
// closure's NODE_ADDED events add. Every other scan-only node is excluded, so
// an unreviewed addition never enters the record. The acceptance order
// (checkAcceptOrder) guarantees every accepted edge's endpoints are recorded
// already, so the baseline never holds a dangling link or a placeholder. See
// orch.accept_closure.
func acceptedNodeIDs(before statestore.State, events []core.DriftEvent) map[string]bool {
	keep := make(map[string]bool, len(before.Specs)+len(before.Markers))
	for _, s := range before.Specs {
		keep[s.ID] = true
	}
	for _, m := range before.Markers {
		keep[m.ID] = true
	}
	for _, ev := range events {
		if ev.Kind == core.EventNodeAdded {
			keep[ev.NodeID] = true
		}
	}
	return keep
}

// checkAcceptOrder enforces the foundation-first acceptance order. Accepting a
// closure that adds a link From -> To where To is neither in the baseline nor
// added by this closure would write a dangling baseline edge, so it is refused
// and the closure that adds To is named. See core.acceptance_order.
func checkAcceptOrder(before statestore.State, events []core.DriftEvent, closures []core.Closure) error {
	inBaseline := make(map[string]bool, len(before.Specs)+len(before.Markers))
	for _, s := range before.Specs {
		inBaseline[s.ID] = true
	}
	for _, m := range before.Markers {
		inBaseline[m.ID] = true
	}
	added := map[string]bool{}
	for _, ev := range events {
		if ev.Kind == core.EventNodeAdded {
			added[ev.NodeID] = true
		}
	}
	for _, ev := range events {
		if ev.Kind != core.EventEdgeAdded || ev.Edge == nil {
			continue
		}
		to := ev.Edge.To
		if inBaseline[to] || added[to] {
			continue
		}
		prereq := ""
		for _, c := range closures {
			for _, s := range c.Seeds {
				if s == to {
					prereq = c.Hash
					break
				}
			}
			if prereq != "" {
				break
			}
		}
		return fmt.Errorf("accept refused: this closure adds a link %s → %s, but %s is not accepted yet. Accept closure %s first (it adds %s).", ev.Edge.From, to, to, prereq, to)
	}
	return nil
}

func (o *Orchestrator) acceptClosureInner(sess *fileio.Session, hash string, save bool) (core.EvaluatedState, ChangeSummary, error) {
	beforeState, err := o.stateStore.Load(sess)
	if err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, err
	}

	scanResult, err := o.scanner.Scan()
	if err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, err
	}

	reconciledSpecs, err := reconcileSpecs(beforeState.Specs, scanResult.Specs)
	if err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, err
	}

	reconciledMarkers, err := reconcileMarkers(beforeState.Markers, scanResult.Markers)
	if err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, err
	}

	scan := o.buildScan(scanResult, reconciledSpecs, reconciledMarkers)

	ctx := core.CoreAlgorithmContext{
		Specs:   reconciledSpecs,
		Markers: reconciledMarkers,
		Edges:   beforeState.Edges,
		Action:  core.AcceptClosureAction{Hash: hash, Scan: scan},
	}

	evaluated, err := o.core.EvaluateState(ctx)
	if err != nil {
		if errors.Is(err, core.ErrClosureNotFound) {
			return core.EvaluatedState{}, ChangeSummary{}, ErrAcceptClosureNotFound
		}
		if errors.Is(err, core.ErrBrokenEdgeNotAcceptable) {
			return core.EvaluatedState{}, ChangeSummary{}, ErrAcceptClosureOnlyBroken
		}
		return core.EvaluatedState{}, ChangeSummary{}, err
	}
	evaluated.UnimportedSpecFiles = scanResult.UnimportedSpecFiles

	// The saved state is the accepted set, never the reconciled union. The
	// core returns the union (its engine working set); narrow it to the
	// baseline nodes plus only what this closure changes, so accepting one
	// closure never writes another closure's unreviewed nodes into the record.
	// The saved Edges are already event-synced by the core: baseline
	// edges plus only this closure's EDGE_ADDED/EDGE_REMOVED/NODE_REMOVED
	// effects. See model.provenance closure properties, orch.accept_closure,
	// principles.friction.
	var acceptedEvents []core.DriftEvent
	for _, c := range evaluated.Closures {
		if c.Hash == hash {
			acceptedEvents = c.Events
			break
		}
	}
	if err := checkAcceptOrder(beforeState, acceptedEvents, evaluated.Closures); err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, err
	}
	keep := acceptedNodeIDs(beforeState, acceptedEvents)
	afterState := statestore.State{Edges: evaluated.Edges}
	for _, s := range evaluated.Specs {
		if keep[s.ID] {
			afterState.Specs = append(afterState.Specs, s)
		}
	}
	for _, m := range evaluated.Markers {
		if keep[m.ID] {
			afterState.Markers = append(afterState.Markers, m)
		}
	}

	// Cycle guard: the post-accept baseline graph MUST stay acyclic. Writing
	// a cycle deadlocks every mutating command (status, accept, inspect all
	// validate the baseline graph before acting, and closures are derived
	// from it), leaving hand-editing of state.xml as the only repair. Refuse
	// BEFORE the write — this applies to dry-run previews too: a preview of
	// a reset that would be refused IS a refusal. See core.accept_action,
	// principles.red_before_green.
	if err := core.DetectEdgeCycle(afterState.Edges); err != nil {
		return core.EvaluatedState{}, ChangeSummary{}, fmt.Errorf(
			"accept refused: syncing this closure would create a directed cycle in the baseline (%w). Fix the scan instead: remove the spec link from the spec text, then re-run drift status.", err)
	}

	if save {
		if err := o.stateStore.Save(sess, afterState); err != nil {
			return core.EvaluatedState{}, ChangeSummary{}, err
		}
		// Best-effort: refresh baseline files for any node whose hash changed.
		for _, ev := range evaluated.Closures {
			if ev.Hash != hash {
				continue
			}
			for _, e := range ev.Events {
				switch e.Kind {
				case core.EventNodeChanged, core.EventNodeAdded:
					if s, ok := findSpecByID(scanResult.Specs, e.NodeID); ok {
						_ = o.writeBaseline(sess, s.Hash, s.Filepath, s.ID, 0, 0, true)
					}
					if m, ok := findMarkerByID(scanResult.Markers, e.NodeID); ok {
						_ = o.writeBaseline(sess, m.Hash, m.Filepath, "", m.LineNumber+1, m.EndLineNumber, false)
					}
				}
			}
		}
	}

	summary := computeChangeSummary(beforeState, afterState, "resolve closure "+hash)
	return evaluated, summary, nil
}

// d~end(+orest)

// d~start(+olookup, :orch.node_lookup_helpers)
func findSpecByID(specs []core.Spec, id string) (core.Spec, bool) {
	for _, s := range specs {
		if s.ID == id {
			return s, true
		}
	}
	return core.Spec{}, false
}

func findMarkerByID(markers []core.Marker, id string) (core.Marker, bool) {
	for _, m := range markers {
		if m.ID == id {
			return m, true
		}
	}
	return core.Marker{}, false
}

// d~end(+olookup)

// d~start(+ocsum2, :orch.change_summary)
// computeChangeSummary diffs two statestore.State values and returns a
// ChangeSummary describing the mutations. Used by accept in both
// preview (dry-run) and post-apply forms. See output.change_summary_format.
func computeChangeSummary(before, after statestore.State, operation string) ChangeSummary {
	summary := ChangeSummary{Operation: operation}

	beforeSpecs := make(map[string]core.Spec, len(before.Specs))
	for _, s := range before.Specs {
		beforeSpecs[s.ID] = s
	}
	afterSpecs := make(map[string]core.Spec, len(after.Specs))
	for _, s := range after.Specs {
		afterSpecs[s.ID] = s
	}
	for id, a := range afterSpecs {
		if b, ok := beforeSpecs[id]; ok {
			if b.Hash != a.Hash {
				summary.NodeChanges = append(summary.NodeChanges, NodeChange{
					ID: id, Kind: "changed", OldHash: b.Hash, NewHash: a.Hash,
				})
			}
		} else {
			summary.NodeChanges = append(summary.NodeChanges, NodeChange{
				ID: id, Kind: "added", NewHash: a.Hash,
			})
		}
	}
	for id, b := range beforeSpecs {
		if _, ok := afterSpecs[id]; !ok {
			summary.NodeChanges = append(summary.NodeChanges, NodeChange{
				ID: id, Kind: "removed", OldHash: b.Hash,
			})
		}
	}

	beforeMarkers := make(map[string]core.Marker, len(before.Markers))
	for _, m := range before.Markers {
		beforeMarkers[m.ID] = m
	}
	afterMarkers := make(map[string]core.Marker, len(after.Markers))
	for _, m := range after.Markers {
		afterMarkers[m.ID] = m
	}
	for id, a := range afterMarkers {
		if b, ok := beforeMarkers[id]; ok {
			if b.Hash != a.Hash {
				summary.NodeChanges = append(summary.NodeChanges, NodeChange{
					ID: id, Kind: "changed", OldHash: b.Hash, NewHash: a.Hash,
				})
			}
		} else {
			summary.NodeChanges = append(summary.NodeChanges, NodeChange{
				ID: id, Kind: "added", NewHash: a.Hash,
			})
		}
	}
	for id, b := range beforeMarkers {
		if _, ok := afterMarkers[id]; !ok {
			summary.NodeChanges = append(summary.NodeChanges, NodeChange{
				ID: id, Kind: "removed", OldHash: b.Hash,
			})
		}
	}

	beforeEdgeSet := make(map[string]bool, len(before.Edges))
	for _, e := range before.Edges {
		beforeEdgeSet[e.From+"\x00"+e.To] = true
	}
	afterEdgeSet := make(map[string]bool, len(after.Edges))
	for _, e := range after.Edges {
		afterEdgeSet[e.From+"\x00"+e.To] = true
	}
	for _, e := range after.Edges {
		if !beforeEdgeSet[e.From+"\x00"+e.To] {
			summary.EdgeChanges = append(summary.EdgeChanges, EdgeChange{
				From: e.From, To: e.To, Kind: "added",
			})
		}
	}
	for _, e := range before.Edges {
		if !afterEdgeSet[e.From+"\x00"+e.To] {
			summary.EdgeChanges = append(summary.EdgeChanges, EdgeChange{
				From: e.From, To: e.To, Kind: "removed",
			})
		}
	}

	return summary
}

// d~end(+ocsum2)

// d~start(+orspc, :orch.reconcile_specs)
func reconcileSpecs(baselined []core.Spec, scanned []core.Spec) ([]core.Spec, error) {
	baselinedByID := make(map[string]core.Spec, len(baselined))
	for _, s := range baselined {
		baselinedByID[s.ID] = s
	}

	scannedByID := make(map[string]bool, len(scanned))
	for _, s := range scanned {
		scannedByID[s.ID] = true
	}

	result := make([]core.Spec, 0, len(scanned)+len(baselined))
	for _, s := range scanned {
		if b, ok := baselinedByID[s.ID]; ok {
			result = append(result, core.Spec{
				ID:         s.ID,
				Hash:       b.Hash,
				Filepath:   s.Filepath,
				LineNumber: s.LineNumber,
				Module:     s.Module,
			})
		} else {
			// New spec in scan only — no baseline hash yet. Set Hash="" so
			// DeriveClosures detects it as a NODE_CHANGED event (baseline
			// empty vs scan non-empty).
			result = append(result, core.Spec{
				ID:         s.ID,
				Hash:       "",
				Filepath:   s.Filepath,
				LineNumber: s.LineNumber,
				Module:     s.Module,
			})
		}
	}
	for id, p := range baselinedByID {
		if !scannedByID[id] {
			result = append(result, core.Spec{
				ID:         p.ID,
				Hash:       p.Hash,
				Filepath:   p.Filepath,
				LineNumber: p.LineNumber,
				Module:     specModule(p.ID, p.Module),
				Deleted:    true,
			})
		}
	}
	return result, nil
}

// specModule returns the module name of a spec. state.xml does not store the
// module, so a baseline-only spec carries none; derive it from the
// module-qualified ID, so a deleted spec still groups under its module. See
// orch.reconcile_specs.
func specModule(id, module string) string {
	if module != "" {
		return module
	}
	if i := strings.IndexByte(id, '.'); i >= 0 {
		return id[:i]
	}
	return module
}

// d~end(+orspc)

// d~start(+ormrk, :orch.reconcile_markers)
func reconcileMarkers(baselined []core.Marker, scanned []core.Marker) ([]core.Marker, error) {
	baselinedByID := make(map[string]core.Marker, len(baselined))
	for _, m := range baselined {
		baselinedByID[m.ID] = m
	}

	scannedByID := make(map[string]bool, len(scanned))
	for _, m := range scanned {
		scannedByID[m.ID] = true
	}

	result := make([]core.Marker, 0, len(scanned)+len(baselined))
	for _, m := range scanned {
		if b, ok := baselinedByID[m.ID]; ok {
			result = append(result, core.Marker{
				ID:            m.ID,
				Hash:          b.Hash,
				Filepath:      m.Filepath,
				LineNumber:    m.LineNumber,
				EndLineNumber: m.EndLineNumber,
			})
		} else {
			// New marker in scan only — no baseline hash yet.
			result = append(result, core.Marker{
				ID:            m.ID,
				Hash:          "",
				Filepath:      m.Filepath,
				LineNumber:    m.LineNumber,
				EndLineNumber: m.EndLineNumber,
			})
		}
	}
	for id, p := range baselinedByID {
		if !scannedByID[id] {
			result = append(result, core.Marker{
				ID:            p.ID,
				Hash:          p.Hash,
				Filepath:      p.Filepath,
				LineNumber:    p.LineNumber,
				EndLineNumber: p.EndLineNumber,
				Deleted:       true,
			})
		}
	}
	return result, nil
}

// d~end(+ormrk)

// d~start(+odiff, :orch.diff_all, :orch.diff_closure)
// DiffClosure returns per-node diff results for every node referenced by
// the closure: each spec node produces a DiffResult with Spec set, each
// marker node produces a DiffResult with Marker set.
func (o *Orchestrator) DiffClosure(sess *fileio.Session, hash string) ([]DiffResult, error) {
	state, err := o.stateStore.Load(sess)
	if err != nil {
		return nil, err
	}

	scanResult, err := o.scanner.Scan()
	if err != nil {
		return nil, err
	}

	reconciledSpecs, err := reconcileSpecs(state.Specs, scanResult.Specs)
	if err != nil {
		return nil, err
	}
	reconciledMarkers, err := reconcileMarkers(state.Markers, scanResult.Markers)
	if err != nil {
		return nil, err
	}

	scan := o.buildScan(scanResult, reconciledSpecs, reconciledMarkers)
	closures := core.DeriveClosures(reconciledSpecs, reconciledMarkers, state.Edges, scan)

	var target *core.Closure
	for i := range closures {
		if closures[i].Hash == hash {
			target = &closures[i]
			break
		}
	}
	if target == nil {
		return nil, ErrDiffClosureNotFound
	}

	seen := map[string]bool{}
	seedSet := make(map[string]bool, len(target.Seeds))
	for _, s := range target.Seeds {
		seedSet[s] = true
	}
	var out []DiffResult
	for _, n := range target.Nodes {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		isSeed := seedSet[n.ID]
		if n.IsSpec {
			side := o.buildSpecDiffSide(sess, n.ID, reconciledSpecs, scanResult)
			if side != nil {
				out = append(out, DiffResult{Spec: side, IsSeed: isSeed})
			}
		} else {
			side := o.buildMarkerDiffSide(sess, n.ID, reconciledMarkers, scanResult)
			if side != nil {
				out = append(out, DiffResult{Marker: side, IsSeed: isSeed})
			}
		}
	}
	return out, nil
}

// DiffAll returns per-closure diff results, one entry per closure.
type ClosureDiff struct {
	Hash   string
	Events []core.DriftEvent
	Diffs  []DiffResult
}

func (o *Orchestrator) DiffAll(sess *fileio.Session) ([]ClosureDiff, core.EvaluatedState, error) {
	state, err := o.stateStore.Load(sess)
	if err != nil {
		return nil, core.EvaluatedState{}, err
	}

	scanResult, err := o.scanner.Scan()
	if err != nil {
		return nil, core.EvaluatedState{}, err
	}

	reconciledSpecs, err := reconcileSpecs(state.Specs, scanResult.Specs)
	if err != nil {
		return nil, core.EvaluatedState{}, err
	}
	reconciledMarkers, err := reconcileMarkers(state.Markers, scanResult.Markers)
	if err != nil {
		return nil, core.EvaluatedState{}, err
	}

	scan := o.buildScan(scanResult, reconciledSpecs, reconciledMarkers)
	closures := core.DeriveClosures(reconciledSpecs, reconciledMarkers, state.Edges, scan)

	evaluated := core.EvaluatedState{
		Specs:     reconciledSpecs,
		Markers:   reconciledMarkers,
		Edges:     core.LiveEdges(reconciledSpecs, reconciledMarkers, scan.Edges),
		Closures:  closures,
		LinkEdges: core.LinkEdges(scan.Edges),
	}

	out := make([]ClosureDiff, 0, len(closures))
	for _, c := range closures {
		var diffs []DiffResult
		seen := map[string]bool{}
		seedSet := make(map[string]bool, len(c.Seeds))
		for _, s := range c.Seeds {
			seedSet[s] = true
		}
		for _, n := range c.Nodes {
			if seen[n.ID] {
				continue
			}
			seen[n.ID] = true
			isSeed := seedSet[n.ID]
			if n.IsSpec {
				if side := o.buildSpecDiffSide(sess, n.ID, reconciledSpecs, scanResult); side != nil {
					diffs = append(diffs, DiffResult{Spec: side, IsSeed: isSeed})
				}
			} else {
				if side := o.buildMarkerDiffSide(sess, n.ID, reconciledMarkers, scanResult); side != nil {
					diffs = append(diffs, DiffResult{Marker: side, IsSeed: isSeed})
				}
			}
		}
		out = append(out, ClosureDiff{
			Hash:   c.Hash,
			Events: c.Events,
			Diffs:  diffs,
		})
	}
	return out, evaluated, nil
}

func (o *Orchestrator) buildSpecDiffSide(sess *fileio.Session, specID string, reconciledSpecs []core.Spec, scanResult scanner.ScanResult) *DiffSide {
	var spec *core.Spec
	for i := range reconciledSpecs {
		if reconciledSpecs[i].ID == specID {
			spec = &reconciledSpecs[i]
			break
		}
	}
	if spec == nil {
		return nil
	}
	side := &DiffSide{
		ID:           spec.ID,
		Filepath:     spec.Filepath,
		BaselineHash: spec.Hash,
		CurrentHash:  scanHashForSpec(scanResult, spec.ID),
		Deleted:      spec.Deleted,
	}
	if !spec.Deleted {
		if content, err := scanner.ReadSpecContent(o.resolvePath(spec.Filepath), spec.ID); err == nil {
			side.Current = content
		}
	}
	if o.baselines != nil {
		if content, ok := o.baselines.Read(sess, spec.Hash); ok {
			side.Baseline = content
			side.HasBaseline = true
		}
	}
	return side
}

func (o *Orchestrator) buildMarkerDiffSide(sess *fileio.Session, markerID string, reconciledMarkers []core.Marker, scanResult scanner.ScanResult) *DiffSide {
	var marker *core.Marker
	for i := range reconciledMarkers {
		if reconciledMarkers[i].ID == markerID {
			marker = &reconciledMarkers[i]
			break
		}
	}
	if marker == nil {
		return nil
	}
	side := &DiffSide{
		ID:           marker.ID,
		Filepath:     marker.Filepath,
		Lines:        fmt.Sprintf("%d-%d", marker.LineNumber, marker.EndLineNumber),
		BaselineHash: marker.Hash,
		CurrentHash:  scanHashForMarker(scanResult, marker.ID),
		Deleted:      marker.Deleted,
	}
	if !marker.Deleted {
		if content, err := scanner.ReadMarkerContent(o.resolvePath(marker.Filepath), marker.LineNumber+1, marker.EndLineNumber); err == nil {
			side.Current = content
		}
	}
	if o.baselines != nil {
		if content, ok := o.baselines.Read(sess, marker.Hash); ok {
			side.Baseline = content
			side.HasBaseline = true
		}
	}
	return side
}

func scanHashForSpec(scanResult scanner.ScanResult, id string) string {
	for _, s := range scanResult.Specs {
		if s.ID == id {
			return s.Hash
		}
	}
	return ""
}

func scanHashForMarker(scanResult scanner.ScanResult, id string) string {
	for _, m := range scanResult.Markers {
		if m.ID == id {
			return m.Hash
		}
	}
	return ""
}

// d~end(+odiff)

// d~start(+oscan, :links.scanned_links, :orch.scan_building)
func (o *Orchestrator) buildScan(scanResult scanner.ScanResult, reconciledSpecs []core.Spec, reconciledMarkers []core.Marker) core.Scan {
	specHashes := make(map[string]string, len(scanResult.Specs))
	for _, s := range scanResult.Specs {
		specHashes[s.ID] = s.Hash
	}
	scannedSpecIDs := make(map[string]bool, len(scanResult.Specs))
	for _, s := range scanResult.Specs {
		scannedSpecIDs[s.ID] = true
	}
	for _, s := range reconciledSpecs {
		if !scannedSpecIDs[s.ID] {
			specHashes[s.ID] = ""
		}
	}

	markerHashes := make(map[string]string, len(scanResult.Markers))
	for _, m := range scanResult.Markers {
		markerHashes[m.ID] = m.Hash
	}
	scannedMarkerIDs := make(map[string]bool, len(scanResult.Markers))
	for _, m := range scanResult.Markers {
		scannedMarkerIDs[m.ID] = true
	}
	for _, m := range reconciledMarkers {
		if !scannedMarkerIDs[m.ID] {
			markerHashes[m.ID] = ""
		}
	}

	return core.Scan{
		SpecHashes:   specHashes,
		MarkerHashes: markerHashes,
		Edges:        o.scanEdges(scanResult),
	}
}

// scanEdges returns the edges of the scan: the refs and the links that the
// scanner found. Stored links are never added. See links.scanned_links.
func (o *Orchestrator) scanEdges(scanResult scanner.ScanResult) []core.Edge {
	return scanResult.Edges
}

// d~end(+oscan)
