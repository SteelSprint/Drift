package output

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"drift/core"
	"drift/internal/diff"
	"drift/orchestrator"
	"drift/ref"
)

// d~start(+ojson, :output_impl.json_presenter)
// JSONPresenter serializes each Result as a JSON object. Field order is
// deterministic (struct-defined). Output is a single JSON object with no
// trailing newline (main.go adds the newline). JSON output never contains
// ANSI sequences.
type JSONPresenter struct{}

// marshal serializes v to JSON with HTML escaping disabled for readability.
func marshal(v interface{}) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(b.String(), "\n")
}

// --- Todo ---

type jsonTodo struct {
	Ok                  bool          `json:"ok"`
	Specs               int           `json:"specs"`
	Markers             int           `json:"markers"`
	Edges               int           `json:"edges"`
	Closures            []jsonClosure `json:"closures"`
	UnlinkedMarkers     int           `json:"unlinkedMarkers"`
	Orphans             []string      `json:"orphans"`
	UnimportedSpecFiles []string      `json:"unimported_spec_files"`
}

type jsonClosure struct {
	Hash    string            `json:"hash"`
	Nodes   []jsonNodeRef     `json:"nodes"`
	Edges   []jsonClosureEdge `json:"edges"`
	WaitsOn []string          `json:"waits_on"`
	Events  []jsonEvent       `json:"events,omitempty"`
	Diffs   []jsonDiffEntry   `json:"diffs,omitempty"`
}

// waitsOnJSON renders the prerequisite list as an array that is never null, so
// a JSON consumer can parse `waits_on` unconditionally.
func waitsOnJSON(w []string) []string {
	if w == nil {
		return []string{}
	}
	return w
}

type jsonNodeRef struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Filepath string `json:"filepath,omitempty"`
	Line     int    `json:"line"`
}

type jsonClosureEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type jsonEvent struct {
	Kind    string           `json:"kind"`
	NodeID  string           `json:"nodeId,omitempty"`
	Edge    *jsonClosureEdge `json:"edge,omitempty"`
	OldHash string           `json:"oldHash,omitempty"`
	NewHash string           `json:"newHash,omitempty"`
	Seed    string           `json:"seed"`
}

func eventKindString(k core.EventKind) string {
	switch k {
	case core.EventNodeChanged:
		return "nodeChanged"
	case core.EventNodeAdded:
		return "nodeAdded"
	case core.EventNodeRemoved:
		return "nodeRemoved"
	case core.EventEdgeAdded:
		return "edgeAdded"
	case core.EventEdgeRemoved:
		return "edgeRemoved"
	case core.EventEdgeBroken:
		return "brokenEdge"
	default:
		return "unknown"
	}
}

func closureToJSON(c core.Closure, withEvents bool) jsonClosure {
	nodes := make([]jsonNodeRef, 0, len(c.Nodes))
	for _, n := range c.Nodes {
		kind := "marker"
		if n.IsSpec {
			kind = "spec"
		}
		nodes = append(nodes, jsonNodeRef{
			ID:       n.ID,
			Kind:     kind,
			Filepath: n.Filepath,
			Line:     n.LineNumber + 1,
		})
	}
	edges := make([]jsonClosureEdge, 0, len(c.Edges))
	for _, e := range c.Edges {
		edges = append(edges, jsonClosureEdge{From: e.From, To: e.To})
	}
	if !withEvents {
		return jsonClosure{Hash: c.Hash, Nodes: nodes, Edges: edges, WaitsOn: waitsOnJSON(c.WaitsOn)}
	}
	return jsonClosure{
		Hash:    c.Hash,
		Nodes:   nodes,
		Edges:   edges,
		WaitsOn: waitsOnJSON(c.WaitsOn),
		Events:  eventsToJSON(c.Events),
	}
}

// eventsToJSON renders a closure's events for the JSON output.
func eventsToJSON(events []core.DriftEvent) []jsonEvent {
	out := make([]jsonEvent, 0, len(events))
	for _, ev := range events {
		je := jsonEvent{
			Kind:    eventKindString(ev.Kind),
			NodeID:  ev.NodeID,
			OldHash: ev.OldHash,
			NewHash: ev.NewHash,
			Seed:    ev.Seed,
		}
		if ev.Edge != nil {
			je.Edge = &jsonClosureEdge{From: ev.Edge.From, To: ev.Edge.To}
		}
		out = append(out, je)
	}
	return out
}

func countUnlinkedMarkers(state core.EvaluatedState) int {
	linked := make(map[string]bool)
	for _, e := range state.LinkEdges {
		linked[e.From] = true
	}
	n := 0
	for _, m := range state.Markers {
		if !m.Deleted && !linked[m.ID] {
			n++
		}
	}
	return n
}

// --- List ---

type jsonList struct {
	Specs   []jsonListSpec   `json:"specs"`
	Markers []jsonListMarker `json:"markers"`
	Edges   []jsonListEdge   `json:"edges"`
}

type jsonListSpec struct {
	ID       string `json:"id"`
	Filepath string `json:"filepath"`
	Deleted  bool   `json:"deleted"`
	Unlinked bool   `json:"unlinked"`
	Drifted  bool   `json:"drifted"`
	Text     string `json:"text,omitempty"`
}

type jsonListMarker struct {
	ID        string `json:"id"`
	Filepath  string `json:"filepath"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Deleted   bool   `json:"deleted"`
	Unlinked  bool   `json:"unlinked"`
	Drifted   bool   `json:"drifted"`
	Preview   string `json:"preview,omitempty"`
}

type jsonListEdge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

type jsonDiffSide struct {
	ID           string `json:"id"`
	Filepath     string `json:"filepath,omitempty"`
	Lines        string `json:"lines,omitempty"`
	BaselineHash string `json:"baselineHash"`
	CurrentHash  string `json:"currentHash"`
	HasBaseline  bool   `json:"hasBaseline"`
	Deleted      bool   `json:"deleted"`
	Baseline     string `json:"baseline,omitempty"`
	Current      string `json:"current,omitempty"`
	Patch        string `json:"patch,omitempty"`
}

type jsonDiffEntry struct {
	Kind   string        `json:"kind"`
	IsSeed bool          `json:"isSeed"`
	Role   string        `json:"role"` // "seed" or "citer"
	Spec   *jsonDiffSide `json:"spec,omitempty"`
	Marker *jsonDiffSide `json:"marker,omitempty"`
}

// diffSideToJSON renders one side of a diff. The full baseline and current
// content is included only when withContent is true, so a low verbosity can
// carry the patch without the whole member (cli.verbosity).
func diffSideToJSON(side orchestrator.DiffSide, withContent bool) jsonDiffSide {
	out := jsonDiffSide{
		ID:           side.ID,
		Filepath:     side.Filepath,
		Lines:        side.Lines,
		BaselineHash: side.BaselineHash,
		CurrentHash:  side.CurrentHash,
		HasBaseline:  side.HasBaseline,
		Deleted:      side.Deleted,
	}
	if side.HasBaseline && side.Baseline != side.Current {
		out.Patch = diff.UnifiedDiff(side.Baseline, side.Current)
	}
	if withContent {
		out.Baseline = side.Baseline
		out.Current = side.Current
	}
	return out
}

func diffEntryToJSON(d orchestrator.DiffResult, withContent bool) jsonDiffEntry {
	out := jsonDiffEntry{IsSeed: d.IsSeed}
	if d.IsSeed {
		out.Role = "seed"
	} else {
		out.Role = "citer"
	}
	if d.Spec != nil {
		out.Kind = "spec"
		s := diffSideToJSON(*d.Spec, withContent)
		out.Spec = &s
	} else if d.Marker != nil {
		out.Kind = "marker"
		s := diffSideToJSON(*d.Marker, withContent)
		out.Marker = &s
	}
	return out
}

type jsonDiffClosure struct {
	Hash   string          `json:"hash"`
	Events []jsonEvent     `json:"events"`
	Diffs  []jsonDiffEntry `json:"diffs"`
}

// --- Ok / Error / Text / Version ---

type jsonOk struct {
	Ok      bool   `json:"ok"`
	Command string `json:"command"`
	Message string `json:"message"`
}

func (p JSONPresenter) Ok(r OkResult) string {
	return marshal(jsonOk{Ok: true, Command: r.Command, Message: r.Message})
}

type jsonError struct {
	Ok    bool   `json:"ok"`
	Error string `json:"error"`
	Hint  string `json:"hint,omitempty"`
	Exit  int    `json:"exit"`
}

func (p JSONPresenter) Error(r ErrorResult) string {
	return marshal(jsonError{Ok: false, Error: r.Message, Hint: r.Hint, Exit: r.Exit})
}

type jsonText struct {
	Text string `json:"text"`
}

func (p JSONPresenter) Text(r TextResult) string {
	return marshal(jsonText{Text: r.Text})
}

// d~start(+ojcsum, :output.change_summary_format)
type jsonChangeNode struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	OldHash string `json:"oldHash,omitempty"`
	NewHash string `json:"newHash,omitempty"`
}

type jsonChangeEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type jsonChangeSummary struct {
	Operation   string           `json:"operation"`
	NodeChanges []jsonChangeNode `json:"nodeChanges,omitempty"`
	EdgeChanges []jsonChangeEdge `json:"edgeChanges,omitempty"`
}

type jsonChangeSummaryResult struct {
	Preview bool              `json:"preview"`
	Message string            `json:"message,omitempty"`
	Warning string            `json:"warning,omitempty"`
	Summary jsonChangeSummary `json:"summary"`
	Next    string            `json:"next,omitempty"`
}

func truncateHash(h string) string {
	if len(h) <= 8 {
		return h
	}
	return h[:8]
}

func (p JSONPresenter) ChangeSummary(r ChangeSummaryResult) string {
	jcs := jsonChangeSummary{Operation: r.Summary.Operation}
	for _, nc := range r.Summary.NodeChanges {
		jcs.NodeChanges = append(jcs.NodeChanges, jsonChangeNode{
			ID: nc.ID, Kind: nc.Kind,
			OldHash: truncateHash(nc.OldHash),
			NewHash: truncateHash(nc.NewHash),
		})
	}
	for _, ec := range r.Summary.EdgeChanges {
		jcs.EdgeChanges = append(jcs.EdgeChanges, jsonChangeEdge{
			From: ec.From, To: ec.To, Kind: ec.Kind,
		})
	}
	return marshal(jsonChangeSummaryResult{
		Preview: r.Preview,
		Message: r.Message,
		Warning: r.Warning,
		Summary: jcs,
		Next:    r.Next,
	})
}

// d~end(+ojcsum)

type jsonVersion struct {
	Version string `json:"version"`
}

func (p JSONPresenter) Version(r VersionResult) string {
	return marshal(jsonVersion{Version: r.Version})
}

// d~end(+ojson)

// d~start(+ojcov, :cli.coverage_output)
type jsonCoverageFile struct {
	Path          string `json:"path"`
	TotalLines    int    `json:"totalLines"`
	CoveredAny    int    `json:"coveredAny"`
	CoveredLinked int    `json:"coveredLinked"`
	Markers       int    `json:"markers"`
	LinkedMarkers int    `json:"linkedMarkers"`
}

type jsonCoverageTotals struct {
	FilesWalked      int `json:"filesWalked"`
	FilesWithMarkers int `json:"filesWithMarkers"`
	TotalLines       int `json:"totalLines"`
	CoveredAny       int `json:"coveredAny"`
	CoveredLinked    int `json:"coveredLinked"`
	MarkersTotal     int `json:"markersTotal"`
	MarkersLinked    int `json:"markersLinked"`
	SpecLines        int `json:"specLines"`
	SpecsTotal       int `json:"specsTotal"`
	SpecsLinked      int `json:"specsLinked"`
}

type jsonCoverageCheckFailure struct {
	Group  string `json:"group"`
	Actual int    `json:"actual"`
	Target int    `json:"target"`
}

type jsonCoverageCheck struct {
	Target   int                        `json:"target"`
	Passed   bool                       `json:"passed"`
	Failures []jsonCoverageCheckFailure `json:"failures"`
}

type jsonCoverage struct {
	Files  []jsonCoverageFile `json:"files"`
	Totals jsonCoverageTotals `json:"totals"`
	Check  *jsonCoverageCheck `json:"check,omitempty"`
}

func (p JSONPresenter) Coverage(r CoverageResult) string {
	files := make([]jsonCoverageFile, 0, len(r.Report.Files))
	for _, f := range r.Report.Files {
		files = append(files, jsonCoverageFile{
			Path:          f.Path,
			TotalLines:    f.TotalLines,
			CoveredAny:    f.CoveredAny,
			CoveredLinked: f.CoveredLinked,
			Markers:       f.Markers,
			LinkedMarkers: f.LinkedMarkers,
		})
	}
	t := r.Report.Totals
	var check *jsonCoverageCheck
	if r.Check != nil {
		failures := make([]jsonCoverageCheckFailure, 0, len(r.Check.Failures))
		for _, f := range r.Check.Failures {
			failures = append(failures, jsonCoverageCheckFailure{Group: f.Group, Actual: f.Actual, Target: f.Target})
		}
		check = &jsonCoverageCheck{Target: r.Check.Target, Passed: r.Check.Passed(), Failures: failures}
	}
	return marshal(jsonCoverage{
		Files: files,
		Totals: jsonCoverageTotals{
			FilesWalked:      t.FilesWalked,
			FilesWithMarkers: t.FilesWithMarkers,
			TotalLines:       t.TotalLines,
			CoveredAny:       t.CoveredAny,
			CoveredLinked:    t.CoveredLinked,
			MarkersTotal:     t.MarkersTotal,
			MarkersLinked:    t.MarkersLinked,
			SpecLines:        t.SpecLines,
			SpecsTotal:       t.SpecsTotal,
			SpecsLinked:      t.SpecsLinked,
		},
		Check: check,
	})
}

// d~end(+ojcov)

// d~start(+ojsonstatus, :cli.status_and_check)

// Status renders `drift status` in JSON. With no hash: the counts and the
// items. With a hash: the closure with its members, the question, and the
// next commands.
func (p JSONPresenter) Status(r StatusResult) string {
	s := r.State
	if r.Hash == "" {
		unlinked := unlinkedMarkerIDs(s)
		if unlinked == nil {
			unlinked = []string{}
		}
		orphans := s.Orphans
		if orphans == nil {
			orphans = []string{}
		}
		broken := brokenTargets(s)
		if broken == nil {
			broken = []string{}
		}
		unimported := s.UnimportedSpecFiles
		if unimported == nil {
			unimported = []string{}
		}
		closures := make([]jsonClosure, 0, len(s.Closures))
		for _, c := range s.Closures {
			j := closureToJSON(c, r.Verbosity >= 2)
			if r.Verbosity >= 3 {
				for _, cd := range r.AllDiffs {
					if cd.Hash != c.Hash {
						continue
					}
					for _, d := range cd.Diffs {
						j.Diffs = append(j.Diffs, diffEntryToJSON(d, true))
					}
				}
			}
			closures = append(closures, j)
		}
		return marshal(jsonStatus{
			OpenClosures:        len(s.Closures),
			UnlinkedMarkers:     len(unlinked),
			OrphanSpecs:         len(s.Orphans),
			BrokenRefs:          len(broken),
			UnimportedSpecFiles: len(unimported),
			Specs:               len(s.Specs),
			Markers:             len(s.Markers),
			Edges:               len(s.Edges),
			Closures:            closures,
			Unlinked:            unlinked,
			Orphans:             orphans,
			Broken:              broken,
			Unimported:          unimported,
			Next:                "drift status",
		})
	}
	var c *core.Closure
	for i := range s.Closures {
		if s.Closures[i].Hash == r.Hash {
			c = &s.Closures[i]
		}
	}
	if c == nil {
		return marshal(jsonError{Ok: false, Error: "Closure " + r.Hash + " not found", Exit: 2})
	}
	seed := seedOf(c)
	seeds := make([]string, 0, len(c.Seeds))
	for _, id := range c.Seeds {
		seeds = append(seeds, refOf(id))
	}
	seedSet := map[string]bool{}
	linked := map[string]bool{}
	for _, id := range c.Seeds {
		seedSet[id] = true
		if isMarkerID(id) {
			for _, specID := range linkedSpecs(s, id) {
				linked[specID] = true
			}
		}
	}
	members := make([]jsonMember, 0, len(c.Nodes))
	for _, n := range c.Nodes {
		role := "citer"
		if seedSet[n.ID] {
			role = "seed"
		} else if linked[n.ID] {
			role = "target"
		}
		loc := markerLocation(s, n.ID)
		if n.IsSpec {
			loc = specLocation(s, n.ID)
		}
		members = append(members, jsonMember{ID: n.ID, Ref: refOf(n.ID), Role: role, Location: loc})
	}
	edges := make([]jsonClosureEdge, 0, len(c.Edges))
	for _, e := range c.Edges {
		edges = append(edges, jsonClosureEdge{From: e.From, To: e.To})
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	var diffs []jsonDiffEntry
	if r.Verbosity >= 2 {
		inScope := core.Neighbourhood(*c)
		for _, e := range r.Diffs {
			nodeID := ""
			if e.Spec != nil {
				nodeID = e.Spec.ID
			} else if e.Marker != nil {
				nodeID = e.Marker.ID
			}
			withContent := r.Verbosity >= 4 || (r.Verbosity >= 3 && inScope[nodeID])
			diffs = append(diffs, diffEntryToJSON(e.DiffResult, withContent))
		}
	}
	next := statusClosureNext(c.Hash, r.AcceptToken, r.Verbosity)
	var cc core.Closure = *c
	return marshal(jsonClosureStatus{
		Hash:        c.Hash,
		Seed:        refOf(seed),
		Seeds:       seeds,
		Event:       eventWord(c.Events[0].Kind),
		Members:     members,
		Edges:       edges,
		WaitsOn:     waitsOnJSON(c.WaitsOn),
		Events:      eventsToJSON(c.Events),
		Diffs:       diffs,
		Question:    closureQuestion(s, &cc),
		Accept:      "drift accept " + c.Hash,
		AcceptToken: r.AcceptToken,
		Next:        next,
	})
}

// Check renders `drift check` in JSON: pass or fail, with the reasons.
func (p JSONPresenter) Check(r CheckResult) string {
	reasons := r.Reasons
	if reasons == nil {
		reasons = checkReasons(r.State)
	}
	return marshal(jsonCheck{Pass: len(reasons) == 0, Reasons: reasons, Next: "drift status"})
}

type jsonStatus struct {
	OpenClosures        int           `json:"open_closures"`
	UnlinkedMarkers     int           `json:"unlinked_markers"`
	OrphanSpecs         int           `json:"orphan_specs"`
	BrokenRefs          int           `json:"broken_refs"`
	UnimportedSpecFiles int           `json:"unimported_spec_files"`
	Specs               int           `json:"specs"`
	Markers             int           `json:"markers"`
	Edges               int           `json:"edges"`
	Closures            []jsonClosure `json:"closures"`
	Unlinked            []string      `json:"unlinked"`
	Orphans             []string      `json:"orphans"`
	Broken              []string      `json:"broken"`
	Unimported          []string      `json:"unimported"`
	Next                string        `json:"next"`
}

type jsonMember struct {
	ID       string `json:"id"`
	Ref      string `json:"ref"`
	Role     string `json:"role"`
	Location string `json:"location"`
}

type jsonClosureStatus struct {
	Hash        string            `json:"hash"`
	Seed        string            `json:"seed"`
	Seeds       []string          `json:"seeds"`
	Event       string            `json:"event"`
	Members     []jsonMember      `json:"members"`
	Edges       []jsonClosureEdge `json:"edges"`
	WaitsOn     []string          `json:"waits_on"`
	Events      []jsonEvent       `json:"events,omitempty"`
	Diffs       []jsonDiffEntry   `json:"diffs,omitempty"`
	Question    string            `json:"question"`
	Accept      string            `json:"accept"`
	AcceptToken string            `json:"acceptToken,omitempty"`
	Next        string            `json:"next"`
}

type jsonCheck struct {
	Pass    bool     `json:"pass"`
	Reasons []string `json:"reasons"`
	Next    string   `json:"next"`
}

// d~end(+ojsonstatus)

// d~start(+ojsoninspect, :cli.inspect_command)

// Inspect renders `drift inspect` in JSON: the inventory, or one item with
// its neighbors.
func (p JSONPresenter) Inspect(r InspectResult) string {
	s := r.State
	if !r.HasRef {
		specs := make([]jsonSpecItem, 0, len(s.Specs))
		for _, id := range sortedSpecIDs(s) {
			sp, _ := specByID(s, id)
			specs = append(specs, jsonSpecItem{ID: id, Ref: ":" + id, Module: sp.Module, File: sp.Filepath, Markers: markersOfSpec(s, id), Cites: cites(s, id), Deleted: sp.Deleted})
		}
		markers := make([]jsonMarkerItem, 0, len(s.Markers))
		for _, id := range sortedMarkerIDs(s) {
			m, _ := markerByID(s, id)
			unlinked := len(specsOfMarker(s, id)) == 0 && !m.Deleted
			markers = append(markers, jsonMarkerItem{ID: id, Ref: "+" + id, File: m.Filepath, Lines: fmt.Sprintf("%d-%d", m.LineNumber+1, m.EndLineNumber), Specs: specsOfMarker(s, id), Unlinked: unlinked, Deleted: m.Deleted})
		}
		edges := make([]jsonEdgeItem, 0, len(s.Edges))
		for _, e := range s.Edges {
			edges = append(edges, jsonEdgeItem{From: e.From, To: e.To})
		}
		return marshal(jsonInventory{Specs: specs, Markers: markers, Edges: edges, Orphans: orphans(s), Next: "drift inspect"})
	}
	content := ""
	if r.Verbosity >= 2 {
		content = r.Content
	}
	switch r.Ref.Kind {
	case ref.Spec:
		id := r.Ref.Spec
		sp, _ := specByID(s, id)
		return marshal(jsonSpecItem{ID: id, Ref: ":" + id, Module: sp.Module, File: sp.Filepath, Content: content, Markers: markersOfSpec(s, id), Cites: cites(s, id), CitedBy: citedBy(s, id), Deleted: sp.Deleted})
	case ref.Marker:
		id := r.Ref.Marker
		m, _ := markerByID(s, id)
		unlinked := len(specsOfMarker(s, id)) == 0 && !m.Deleted
		return marshal(jsonMarkerItem{ID: id, Ref: "+" + id, File: m.Filepath, Lines: fmt.Sprintf("%d-%d", m.LineNumber+1, m.EndLineNumber), Content: content, Specs: specsOfMarker(s, id), Unlinked: unlinked, Deleted: m.Deleted})
	case ref.Module:
		var specs []jsonSpecItem
		for _, id := range sortedSpecIDs(s) {
			if sp, _ := specByID(s, id); sp.Module == r.Ref.Module {
				specs = append(specs, jsonSpecItem{ID: id, Ref: ":" + id, Module: sp.Module, File: sp.Filepath, Markers: markersOfSpec(s, id), Deleted: sp.Deleted})
			}
		}
		return marshal(jsonModuleItem{ID: r.Ref.Module, Ref: ":" + r.Ref.Module, File: moduleFile(s, r.Ref.Module), Specs: specs})
	default:
		return marshal(jsonFileLocation{Path: r.Ref.Path, Line: r.Ref.Line, End: r.Ref.End, Markers: markersAt(s, r.Ref)})
	}
}

func orphans(s core.EvaluatedState) []string {
	out := append([]string{}, s.Orphans...)
	return out
}

func markersAt(s core.EvaluatedState, r ref.Ref) []jsonMarkerItem {
	to := r.Line
	if r.Kind == ref.FileRange {
		to = r.End
	}
	var out []jsonMarkerItem
	for _, id := range sortedMarkerIDs(s) {
		m, _ := markerByID(s, id)
		if m.Filepath == r.Path && !m.Deleted && m.LineNumber+1 <= to && m.EndLineNumber >= r.Line {
			out = append(out, jsonMarkerItem{ID: id, Ref: "+" + id, File: m.Filepath, Lines: fmt.Sprintf("%d-%d", m.LineNumber+1, m.EndLineNumber), Specs: specsOfMarker(s, id)})
		}
	}
	return out
}

type jsonSpecItem struct {
	ID      string   `json:"id"`
	Ref     string   `json:"ref"`
	Module  string   `json:"module,omitempty"`
	File    string   `json:"file"`
	Content string   `json:"content,omitempty"`
	Markers []string `json:"markers"`
	Cites   []string `json:"cites,omitempty"`
	CitedBy []string `json:"cited_by,omitempty"`
	Deleted bool     `json:"deleted,omitempty"`
}

type jsonMarkerItem struct {
	ID       string   `json:"id"`
	Ref      string   `json:"ref"`
	File     string   `json:"file"`
	Lines    string   `json:"lines"`
	Content  string   `json:"content,omitempty"`
	Specs    []string `json:"specs"`
	Unlinked bool     `json:"unlinked,omitempty"`
	Deleted  bool     `json:"deleted,omitempty"`
}

type jsonEdgeItem struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type jsonInventory struct {
	Specs   []jsonSpecItem   `json:"specs"`
	Markers []jsonMarkerItem `json:"markers"`
	Edges   []jsonEdgeItem   `json:"edges"`
	Orphans []string         `json:"orphans"`
	Next    string           `json:"next"`
}

type jsonModuleItem struct {
	ID    string         `json:"id"`
	Ref   string         `json:"ref"`
	File  string         `json:"file"`
	Specs []jsonSpecItem `json:"specs"`
}

type jsonFileLocation struct {
	Path    string           `json:"path"`
	Line    int              `json:"line"`
	End     int              `json:"end,omitempty"`
	Markers []jsonMarkerItem `json:"markers"`
}

// d~end(+ojsoninspect)

// d~start(+ojsontree, :cli.tree_command)
// Tree renders `drift tree` in JSON: the nested tree, then the next command.
// The fields follow the verbosity: closures at -vv, location at -vvv.
func (p JSONPresenter) Tree(r TreeResult) string {
	next := "drift inspect " + r.Arg
	if r.IsHash {
		next = "drift status " + r.Arg
	}
	edges := make([]jsonClosureEdge, 0, len(r.Edges))
	for _, e := range r.Edges {
		edges = append(edges, jsonClosureEdge{From: e.From, To: e.To})
	}
	return marshal(jsonTree{Root: treeNodeToJSON(r.Root, r.Verbosity), Edges: edges, Next: next})
}

type jsonTreeNode struct {
	Ref      string         `json:"ref"`
	Closures []string       `json:"closures,omitempty"`
	Location string         `json:"location,omitempty"`
	Repeat   bool           `json:"repeat,omitempty"`
	Children []jsonTreeNode `json:"children,omitempty"`
}

type jsonTree struct {
	Root  jsonTreeNode      `json:"root"`
	Edges []jsonClosureEdge `json:"edges"`
	Next  string            `json:"next"`
}

// treeNodeToJSON copies a tree node, adding the closure list at -vv and the
// location at -vvv, so the JSON matches the Plain tiers.
func treeNodeToJSON(n *TreeNode, verbosity int) jsonTreeNode {
	out := jsonTreeNode{Ref: n.Ref, Repeat: n.Repeat}
	if verbosity >= 2 {
		out.Closures = n.Closures
	}
	if verbosity >= 3 {
		out.Location = n.Location
	}
	for _, c := range n.Children {
		out.Children = append(out.Children, treeNodeToJSON(c, verbosity))
	}
	return out
}

// d~end(+ojsontree)

// d~start(+ojsoncomp, :cli.complete_command)
// Complete renders `drift complete` in JSON: the candidate list.
func (p JSONPresenter) Complete(r CompleteResult) string {
	list := r.Candidates
	if list == nil {
		list = []string{}
	}
	return marshal(jsonComplete{Candidates: list})
}

type jsonComplete struct {
	Candidates []string `json:"candidates"`
}

// d~end(+ojsoncomp)
