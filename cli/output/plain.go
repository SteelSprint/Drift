package output

import (
	"fmt"
	"sort"
	"strings"

	"drift/core"
	"drift/internal/diff"
	"drift/orchestrator"
	"drift/ref"
)

// d~start(+oplain, :output_impl.plain_presenter)

// PlainPresenter is the byte-identical continuation of pre-output-layer output.
type PlainPresenter struct{}

// markerSyntax is the user-facing shorthand for marker comments.
// The sigil is never one literal in this file, so a scan finds no
// declaration here.
var markerSyntax = "d" + "~start(+<marker>, :<module.spec>)"

func unimportedSpecFilesWarning(files []string) string {
	if len(files) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, f := range files {
		sb.WriteString(fmt.Sprintf("warning: %s is not imported by the entry spec file and was not scanned. Add it to the entry file's imports.\n", f))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// eventKindLabel returns the 1.x label of an event kind, used by list and show.
func eventKindLabel(k core.EventKind) string {
	switch k {
	case core.EventNodeChanged:
		return "NODE-CHANGED"
	case core.EventNodeAdded:
		return "NODE-ADDED"
	case core.EventNodeRemoved:
		return "NODE-REMOVED"
	case core.EventEdgeAdded:
		return "EDGE-ADDED"
	case core.EventEdgeRemoved:
		return "EDGE-REMOVED"
	case core.EventEdgeBroken:
		return "BROKEN-EDGE"
	}
	return "UNKNOWN"
}

// nodeKindFor returns "spec" or "marker" for the kind of a node ID.
func nodeKindFor(id string) string {
	if isSpecID(id) {
		return "spec"
	}
	return "marker"
}

// d~start(+oidpred, :output_impl.id_predicates)
// isSpecID reports whether id has exactly one dot, as a spec ID has.
func isSpecID(id string) bool {
	first := strings.Index(id, ".")
	if first < 0 {
		return false
	}
	return strings.Index(id[first+1:], ".") < 0
}

// d~end(+oidpred)

// specIDSuggestions maps unqualified local spec ids to their module-qualified
// IDs. Ambiguous local ids (same local id in two modules) are omitted —
// guessing between two candidates would be worse than no suggestion.
func shortHash(h string) string {
	if len(h) <= 8 {
		return h
	}
	return h[:8]
}

func specIDSuggestions(specs []core.Spec) map[string]string {
	counts := make(map[string]int, len(specs))
	for _, s := range specs {
		if i := strings.Index(s.ID, "."); i >= 0 {
			counts[s.ID[i+1:]]++
		}
	}
	suggestions := make(map[string]string, len(specs))
	for _, s := range specs {
		i := strings.Index(s.ID, ".")
		if i < 0 || counts[s.ID[i+1:]] != 1 {
			continue
		}
		suggestions[s.ID[i+1:]] = s.ID
	}
	return suggestions
}

// unlinkedMarkerWarning returns the one-line warning summary for non-deleted
// markers that have no link-style edges, or "" when there are none.
func unlinkedMarkerWarning(state core.EvaluatedState) string {
	linkedMarkers := make(map[string]bool)
	for _, e := range state.LinkEdges {
		linkedMarkers[e.From] = true
	}
	unlinked := 0
	for _, m := range state.Markers {
		if m.Deleted {
			continue
		}
		if !linkedMarkers[m.ID] {
			unlinked++
		}
	}
	if unlinked == 0 {
		return ""
	}
	if unlinked == 1 {
		return "1 unlinked marker found — run `drift inspect` to review."
	}
	return fmt.Sprintf("%d unlinked markers found — run `drift inspect` to review.", unlinked)
}

// orphanSpecsBlock returns the grouped orphan-specs block, or "" when there
// are none. Orphans are specs with no path from any marker (see
// core.reachability). Grouped by module; local IDs listed under each module
// heading. The three remediations are exhaustive and exclusive.
func orphanSpecsBlock(state core.EvaluatedState) string {
	if len(state.Orphans) == 0 {
		return ""
	}
	moduleOf := make(map[string]string, len(state.Specs))
	for _, s := range state.Specs {
		moduleOf[s.ID] = s.Module
	}
	byModule := make(map[string][]string)
	for _, id := range state.Orphans {
		mod := moduleOf[id]
		if mod == "" {
			mod = "unknown"
		}
		localID := id
		if i := strings.Index(id, "."); i >= 0 {
			localID = id[i+1:]
		}
		byModule[mod] = append(byModule[mod], localID)
	}
	modules := make([]string, 0, len(byModule))
	for m := range byModule {
		modules = append(modules, m)
	}
	sort.Strings(modules)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%d orphan specs (no path from any marker):\n", len(state.Orphans)))
	for _, m := range modules {
		ids := byModule[m]
		sort.Strings(ids)
		sb.WriteString(fmt.Sprintf("  %s (%d):\n", m, len(ids)))
		for _, id := range ids {
			sb.WriteString("    " + id + "\n")
		}
	}
	sb.WriteString("Resolve each by: link the spec from a marker's start declaration, add a link to it from a reachable spec, or delete the spec.")
	return sb.String()
}

// d~end(+oplain)

// d~start(+ocsum, :output.change_summary_format)
// formatChangeSummary renders a ChangeSummary as a stable text block.
// Used by both --dry-run preview (with banner) and post-apply printing
// (with optional Message lead-in). Hashes are truncated to 8 chars.
func formatChangeSummary(r ChangeSummaryResult) string {
	var sb strings.Builder
	if r.Warning != "" {
		sb.WriteString("[" + r.Warning + "]\n")
	}
	if r.Preview {
		sb.WriteString("Preview — no changes written\n")
	}
	if r.Message != "" {
		sb.WriteString(r.Message + "\n")
	}
	sb.WriteString(fmt.Sprintf("  operation: %s\n", r.Summary.Operation))
	for _, nc := range r.Summary.NodeChanges {
		old := shortHash(nc.OldHash)
		new := shortHash(nc.NewHash)
		switch nc.Kind {
		case "changed":
			sb.WriteString(fmt.Sprintf("  %-8s %s  %s → %s\n", nc.Kind, nc.ID, old, new))
		case "added":
			sb.WriteString(fmt.Sprintf("  %-8s %s  → %s\n", nc.Kind, nc.ID, new))
		case "removed":
			sb.WriteString(fmt.Sprintf("  %-8s %s  %s →\n", nc.Kind, nc.ID, old))
		}
	}
	for _, ec := range r.Summary.EdgeChanges {
		sb.WriteString(fmt.Sprintf("  edge %-8s %s → %s\n", ec.Kind, ec.From, ec.To))
	}
	if r.Next != "" {
		sb.WriteString("Next: " + r.Next + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (p PlainPresenter) ChangeSummary(r ChangeSummaryResult) string {
	return formatChangeSummary(r)
}

// d~end(+ocsum)

func (p PlainPresenter) Ok(r OkResult) string {
	return r.Message
}

func (p PlainPresenter) Error(r ErrorResult) string {
	if r.Hint != "" {
		return r.Message + "\n" + r.Hint
	}
	return r.Message
}

func (p PlainPresenter) Text(r TextResult) string {
	return r.Text
}

func (p PlainPresenter) Version(r VersionResult) string {
	return "drift version " + r.Version
}

// d~start(+opcov, :cli.coverage_output)
func (p PlainPresenter) Coverage(r CoverageResult) string {
	t := r.Report.Totals
	if t.FilesWalked == 0 {
		return "No files walked. Run `drift init` and create spec files first."
	}

	withMarkers, without := buildCoverageRows(r.Report.Files)

	var sb strings.Builder
	sb.WriteString("Spec coverage\n\n")

	pct := func(n, d int) string {
		if d == 0 {
			return "n/a"
		}
		return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(d))
	}
	unlinkedSpecs := t.SpecsTotal - t.SpecsLinked
	sb.WriteString(fmt.Sprintf("  Specs     %d linked to a marker", t.SpecsLinked))
	if unlinkedSpecs > 0 {
		sb.WriteString(fmt.Sprintf(" · %d without a marker", unlinkedSpecs))
	}
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("  Markers   %d total · %d linked\n", t.MarkersTotal, t.MarkersLinked))
	sb.WriteString(fmt.Sprintf("  Lines     %s of %s covered (%s) · %s linked (%s)\n",
		formatInt(t.CoveredAny), formatInt(t.TotalLines), pct(t.CoveredAny, t.TotalLines),
		formatInt(t.CoveredLinked), pct(t.CoveredLinked, t.TotalLines)))
	sb.WriteString(fmt.Sprintf("  Files     %d of %d contain markers · %d lines of spec text\n",
		t.FilesWithMarkers, t.FilesWalked, t.SpecLines))

	sb.WriteString("\n  what this means:\n")
	sb.WriteString("  covered — lines inside a marker range; drift detects edits to them\n")
	sb.WriteString("  linked  — subset whose marker is tied to a spec; changes here open\n")
	sb.WriteString("            closures that pull in the spec and its citers\n")
	if unlinkedSpecs > 0 {
		sb.WriteString("  specs without markers are visible but unenforced — wrap their code\n")
		sb.WriteString("  in a marker whose start declaration links the spec\n")
	}

	sb.WriteString("\nCovered files:\n")
	for _, row := range withMarkers {
		sb.WriteString(fmt.Sprintf("  ✓ %s %s %s\n",
			fmt.Sprintf("%-42s", row.label),
			fmt.Sprintf("%10s", fmt.Sprintf("%d/%d", row.coveredAny, row.total)),
			fmt.Sprintf("%d marker%s", row.markers, plural(row.markers))))
	}
	if len(without) > 0 {
		sb.WriteString("Without markers:\n")
		for _, row := range without {
			sym := "✗"
			if row.collapsed {
				sym = "·"
			}
			sb.WriteString(fmt.Sprintf("  %s %s %s\n",
				sym,
				fmt.Sprintf("%-42s", row.label),
				fmt.Sprintf("%d lines", row.total)))
		}
	}

	sb.WriteString(fmt.Sprintf("\nChecked %d files. %s of lines are under spec protection.\n",
		t.FilesWalked, pct(t.CoveredAny, t.TotalLines)))
	if r.Check != nil {
		verb := "PASS"
		if !r.Check.Passed() {
			verb = "FAIL"
		}
		sb.WriteString(fmt.Sprintf("\nTarget: %d%% — %s\n", r.Check.Target, verb))
		for _, f := range r.Check.Failures {
			sb.WriteString(fmt.Sprintf("  %s: %d%% vs target %d%%\n", f.Group, f.Actual, f.Target))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// d~end(+opcov)

// d~start(+opstatus, :cli.status_and_check)

// Summary of the state of a project: the counts that are not zero, in the
// order closures, unlinked markers, orphan specs, broken refs, unimported
// spec files. When every count is zero, the line is "Clean." and the totals.
func summaryLine(s core.EvaluatedState) string {
	counts := []struct {
		n    int
		one  string
		many string
	}{
		{len(s.Closures), "open closure", "open closures"},
		{len(unlinkedMarkerIDs(s)), "unlinked marker", "unlinked markers"},
		{len(s.Orphans), "orphan spec", "orphan specs"},
		{len(brokenTargets(s)), "broken ref", "broken refs"},
		{len(s.UnimportedSpecFiles), "unimported spec file", "unimported spec files"},
	}
	var parts []string
	for _, c := range counts {
		switch {
		case c.n == 1:
			parts = append(parts, "1 "+c.one)
		case c.n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.many))
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Clean. %d specs, %d markers, %d edges.", len(s.Specs), len(s.Markers), len(s.Edges))
	}
	return strings.Join(parts, ", ")
}

// unlinkedMarkerIDs returns, sorted, the markers that link to no spec.
func unlinkedMarkerIDs(s core.EvaluatedState) []string {
	linked := map[string]bool{}
	for _, e := range s.LinkEdges {
		linked[e.From] = true
	}
	var ids []string
	for _, m := range s.Markers {
		if !m.Deleted && !linked[m.ID] {
			ids = append(ids, m.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

// brokenTargets returns, sorted, the To side of every broken-edge event.
func brokenTargets(s core.EvaluatedState) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range s.Closures {
		for _, e := range c.Events {
			if e.Kind == core.EventEdgeBroken && e.Edge != nil && !seen[e.Edge.To] {
				seen[e.Edge.To] = true
				out = append(out, e.Edge.To)
			}
		}
	}
	sort.Strings(out)
	return out
}

// refOf formats a node ID as a 2.0 reference: +marker or :module.spec.
func refOf(id string) string {
	if strings.Contains(id, ".") {
		return ":" + id
	}
	return "+" + id
}

// isMarkerID reports whether id is a marker (no dot).
func isMarkerID(id string) bool { return !strings.Contains(id, ".") }

// markerLocation returns "file:first-last" of a marker in the state.
func markerLocation(s core.EvaluatedState, id string) string {
	for _, m := range s.Markers {
		if m.ID == id {
			return fmt.Sprintf("%s:%d-%d", m.Filepath, m.LineNumber+1, m.EndLineNumber)
		}
	}
	return ""
}

// specLocation returns the spec file of a spec in the state.
func specLocation(s core.EvaluatedState, id string) string {
	for _, sp := range s.Specs {
		if sp.ID == id {
			return sp.Filepath
		}
	}
	return ""
}

// linkedSpecs returns, sorted, the specs that marker links to.
func linkedSpecs(s core.EvaluatedState, marker string) []string {
	var ids []string
	for _, e := range s.LinkEdges {
		if e.From == marker {
			ids = append(ids, e.To)
		}
	}
	sort.Strings(ids)
	return ids
}

// knownSpecIDs filters ids to the specs the state knows, so a broken link
// target never reaches a question or a label.
func knownSpecIDs(s core.EvaluatedState, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := specByID(s, id); ok {
			out = append(out, id)
		}
	}
	return out
}

// joinRefs formats spec IDs as references with ": " and " and ".
func joinRefs(ids []string) string {
	refs := make([]string, len(ids))
	for i, id := range ids {
		refs[i] = ":" + id
	}
	switch len(refs) {
	case 0:
		return ""
	case 1:
		return refs[0]
	case 2:
		return refs[0] + " and " + refs[1]
	}
	return strings.Join(refs[:len(refs)-1], ", ") + ", and " + refs[len(refs)-1]
}

// eventWord returns the word for an event kind in the status lines.
func eventWord(k core.EventKind) string {
	switch k {
	case core.EventNodeChanged:
		return "changed"
	case core.EventNodeAdded:
		return "added"
	case core.EventNodeRemoved:
		return "removed"
	case core.EventEdgeAdded:
		return "ref added"
	case core.EventEdgeRemoved:
		return "ref removed"
	}
	return "broken"
}

// seedOf returns the seed of a closure: the node that the first event names.
func seedOf(c *core.Closure) string {
	return c.Events[0].Seed
}

// Status renders `drift status`: the summary line, one line per item, and the
// next command. With a hash it shows one closure (see statusClosure).
func (p PlainPresenter) Status(r StatusResult) string {
	if r.Hash != "" {
		return statusClosure(r)
	}
	var b strings.Builder
	b.WriteString(summaryLine(r.State) + "\n")
	ready, blocked := statusClosureGroups(r.State.Closures)
	ordered := orderedClosures(r.State.Closures)
	if len(blocked) == 0 {
		for _, c := range ready {
			b.WriteString(closureListLine(c) + "\n")
		}
	} else {
		if len(ready) > 0 {
			b.WriteString("\nready\n")
			for _, c := range ready {
				b.WriteString(closureListLine(c) + "\n")
			}
		}
		b.WriteString("\nblocked by a closure in this review\n")
		for _, c := range blocked {
			b.WriteString(closureListLine(c) + "\n")
		}
	}
	for _, id := range unlinkedMarkerIDs(r.State) {
		fmt.Fprintf(&b, "          unlinked marker  +%-20s %s\n", id, markerLocation(r.State, id))
	}
	for _, id := range r.State.Orphans {
		fmt.Fprintf(&b, "          orphan spec      :%-20s %s\n", id, specLocation(r.State, id))
	}
	for _, id := range brokenTargets(r.State) {
		fmt.Fprintf(&b, "          broken ref       :%s%s\n", id, brokenHint(r.State, id))
	}
	for _, f := range r.State.UnimportedSpecFiles {
		fmt.Fprintf(&b, "          unimported spec file  %s\n", f)
	}
	if r.Verbosity >= 2 {
		for _, c := range ordered {
			fmt.Fprintf(&b, "\n%s events:\n", c.Hash)
			for _, ev := range c.Events {
				b.WriteString("  " + eventLine(ev) + "\n")
			}
		}
	}
	if r.Verbosity >= 3 {
		for _, cd := range orderedDiffs(r.State.Closures, r.AllDiffs) {
			fmt.Fprintf(&b, "\n%s diff:\n", cd.Hash)
			b.WriteString(renderDiffs(cd.Diffs))
		}
	}
	b.WriteString("Next: drift status\n")
	return b.String()
}

// eventLine is one line for one drift event.
func eventLine(ev core.DriftEvent) string {
	label := eventWord(ev.Kind)
	switch ev.Kind {
	case core.EventEdgeAdded, core.EventEdgeRemoved, core.EventEdgeBroken:
		if ev.Edge != nil {
			return fmt.Sprintf("%-11s %s → %s", label, refOf(ev.Edge.From), refOf(ev.Edge.To))
		}
	case core.EventNodeChanged:
		return fmt.Sprintf("%-11s %-20s %s → %s", label, refOf(ev.NodeID), shortHash(ev.OldHash), shortHash(ev.NewHash))
	default:
		return fmt.Sprintf("%-11s %s", label, refOf(ev.NodeID))
	}
	return label
}

// renderDiffs renders one unified diff per changed node side.
func renderDiffs(diffs []orchestrator.DiffResult) string {
	var b strings.Builder
	for _, d := range diffs {
		side := d.Spec
		if side == nil {
			side = d.Marker
		}
		if side == nil || side.Baseline == side.Current {
			continue
		}
		oldHash := shortHash(side.BaselineHash)
		if oldHash == "" {
			oldHash = "none"
		}
		newHash := shortHash(side.CurrentHash)
		if newHash == "" {
			newHash = "none"
		}
		fmt.Fprintf(&b, "\n--- %s %s\n", refOf(side.ID), oldHash)
		fmt.Fprintf(&b, "+++ %s %s\n", refOf(side.ID), newHash)
		ud := diff.UnifiedDiff(side.Baseline, side.Current)
		b.WriteString(ud)
		if !strings.HasSuffix(ud, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// acceptAfterWord names the closures a blocked closure waits on, as
// "after <hash>, <hash>". It is empty for a ready closure, because the group
// heading already says the group is ready. See core.acceptance_order.
func acceptAfterWord(c core.Closure) string {
	if len(c.WaitsOn) == 0 {
		return ""
	}
	return "after " + strings.Join(c.WaitsOn, ", ")
}

// statusClosureGroups splits the closures by acceptance order, ready first.
// Hash order holds inside each group, so the listing stays deterministic.
func statusClosureGroups(closures []core.Closure) (ready, blocked []core.Closure) {
	for _, c := range closures {
		if len(c.WaitsOn) == 0 {
			ready = append(ready, c)
			continue
		}
		blocked = append(blocked, c)
	}
	return ready, blocked
}

// orderedClosures returns the closures in listing order: ready first, then
// blocked, with hash order inside each group. Every section of a status or a
// check listing follows this order, so one command never shows two orders.
func orderedClosures(closures []core.Closure) []core.Closure {
	ready, blocked := statusClosureGroups(closures)
	out := make([]core.Closure, 0, len(ready)+len(blocked))
	out = append(out, ready...)
	return append(out, blocked...)
}

// orderedDiffs returns the closure diffs in listing order. The orchestrator
// returns them in closure hash order, so the diff section is re-ordered to
// match the list above it. A diff whose hash is not an open closure keeps its
// place at the end, so nothing is dropped.
func orderedDiffs(closures []core.Closure, diffs []orchestrator.ClosureDiff) []orchestrator.ClosureDiff {
	pos := make(map[string]int, len(closures))
	for i, c := range orderedClosures(closures) {
		pos[c.Hash] = i
	}
	out := append([]orchestrator.ClosureDiff(nil), diffs...)
	sort.SliceStable(out, func(i, j int) bool {
		pi, iok := pos[out[i].Hash]
		pj, jok := pos[out[j].Hash]
		if iok != jok {
			return iok
		}
		if !iok {
			return false
		}
		return pi < pj
	})
	return out
}

// closureListLine renders one closure of the status listing: the hash, the
// kind and event of the seed, the seed reference, the counts, and the
// acceptance-order note.
func closureListLine(c core.Closure) string {
	id := seedOf(&c)
	s := fmt.Sprintf("%s  %s %-11s %-20s %d citers, %d markers", c.Hash, kindWord(id), eventWord(c.Events[0].Kind), refOf(id), len(c.Nodes)-1, countMarkers(c))
	if after := acceptAfterWord(c); after != "" {
		s += "  " + after
	}
	return s
}

// kindWord returns "spec" or "marker" for the kind of a node ID.
func kindWord(id string) string {
	if isMarkerID(id) {
		return "marker"
	}
	return "spec"
}

// countMarkers returns the markers of a closure.
func countMarkers(c core.Closure) int {
	n := 0
	for _, node := range c.Nodes {
		if !node.IsSpec {
			n++
		}
	}
	return n
}

// statusClosure renders `drift status <hash>`: the header, the members, the
// question, and the next command. An unknown hash is an error.
func statusClosure(r StatusResult) string {
	s := r.State
	var c *core.Closure
	for i := range s.Closures {
		if s.Closures[i].Hash == r.Hash {
			c = &s.Closures[i]
		}
	}
	if c == nil {
		return "Closure " + r.Hash + " not found\n"
	}
	kind := eventWord(c.Events[0].Kind)
	var b strings.Builder
	seedRefs := make([]string, 0, len(c.Seeds))
	seeds := map[string]bool{}
	linked := map[string]bool{}
	for _, id := range c.Seeds {
		seedRefs = append(seedRefs, refOf(id))
		seeds[id] = true
		if isMarkerID(id) {
			for _, specID := range linkedSpecs(s, id) {
				linked[specID] = true
			}
		}
	}
	seedLabel := "seed"
	if len(seedRefs) > 1 {
		seedLabel = "seeds"
	}
	fmt.Fprintf(&b, "Closure %s: %s %s %s\n", c.Hash, seedLabel, strings.Join(seedRefs, ", "), kind)
	b.WriteString("Nodes:\n")
	for _, n := range c.Nodes {
		word, loc := "citer", ""
		if seeds[n.ID] {
			word = "seed"
		} else if linked[n.ID] {
			word = "target"
		}
		if n.IsSpec {
			loc = specLocation(s, n.ID)
		} else {
			loc = markerLocation(s, n.ID)
		}
		fmt.Fprintf(&b, "  %-7s %-10s %s\n", word, refOf(n.ID), loc)
	}
	b.WriteString("Edges:\n")
	edges := append([]core.Edge(nil), c.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	for _, e := range edges {
		fmt.Fprintf(&b, "  %s -> %s\n", refOf(e.From), refOf(e.To))
	}
	// The Events block lists exactly what the accept applies, including an
	// edge whose far end is not a member of the closure. See
	// cli.status_and_check.
	b.WriteString("Events:\n")
	for _, ev := range c.Events {
		fmt.Fprintf(&b, "  %s\n", eventLine(ev))
	}
	fmt.Fprintf(&b, "Question: %s\n", closureQuestion(s, c))
	if len(c.WaitsOn) > 0 {
		fmt.Fprintf(&b, "Blocked: accept %s first.\n", strings.Join(c.WaitsOn, ", "))
	}
	if r.Verbosity >= 2 {
		var dr []orchestrator.DiffResult
		for _, e := range r.Diffs {
			dr = append(dr, e.DiffResult)
		}
		if d := renderDiffs(dr); d != "" {
			b.WriteString("\n" + d)
		}
	}
	if r.Verbosity >= 3 {
		inScope := core.Neighbourhood(*c)
		for _, e := range r.Diffs {
			side := e.Spec
			if side == nil {
				side = e.Marker
			}
			if side == nil || side.Current == "" {
				continue
			}
			if r.Verbosity < 4 && !inScope[side.ID] {
				continue
			}
			content := side.Current
			if !strings.HasSuffix(content, "\n") {
				content += "\n"
			}
			fmt.Fprintf(&b, "\n%s content:\n%s", refOf(side.ID), content)
		}
	}
	// A short block that names the options and why. See cli.status_and_check.
	b.WriteString("Next:\n")
	if r.AcceptToken != "" {
		// A blocked closure would refuse its own accept, so label that in the
		// same line rather than hide the token. See core.acceptance_order.
		note := "the code and the spec agree"
		if len(c.WaitsOn) > 0 {
			note = "blocked: accept " + strings.Join(c.WaitsOn, ", ") + " first"
		}
		fmt.Fprintf(&b, "  accept  → drift accept %s %s   (%s)\n", c.Hash, r.AcceptToken, note)
		b.WriteString("  differ  → fix the code or the spec, then review again (the token changes)\n")
		if r.Verbosity < 4 {
			fmt.Fprintf(&b, "  deeper  → drift status %s -vvvv   (every member's content)\n", c.Hash)
		}
	} else {
		fmt.Fprintf(&b, "  review  → drift status %s -vvv   (the diff, the neighbourhood's content, and the token)\n", c.Hash)
	}
	return b.String()
}

// statusClosureNext returns the primary next command for `status <hash>`: the
// review below the token level, the accept at and above it. JSON carries this
// command; the Plain block lists the other options. See cli.status_and_check.
func statusClosureNext(hash, token string, verbosity int) string {
	if verbosity >= 3 {
		accept := "drift accept " + hash
		if token != "" {
			accept += " " + token
		}
		return accept
	}
	return "drift status " + hash + " -vvv"
}

// closureQuestion returns the reviewer question for a closure, without the
// "Question: " prefix. A marker seed names its linked specs, from the scan or
// from the closure nodes when the marker was removed. One spec reads "says",
// three or more use an Oxford comma. A spec seed names the markers that link
// it.
func closureQuestion(s core.EvaluatedState, c *core.Closure) string {
	seed := seedOf(c)
	if !isMarkerID(seed) {
		return fmt.Sprintf("does %s still describe what %s does?", refOf(seed), joinMarkerRefs(s, seed))
	}
	specs := knownSpecIDs(s, linkedSpecs(s, seed))
	if len(specs) == 0 {
		var all []string
		for _, n := range c.Nodes {
			if n.IsSpec {
				all = append(all, n.ID)
			}
		}
		specs = knownSpecIDs(s, all)
		sort.Strings(specs)
	}
	switch len(specs) {
	case 0:
		return fmt.Sprintf("does the code in %s still do what its spec says?", refOf(seed))
	case 1:
		return fmt.Sprintf("does the code in %s still do what %s says?", refOf(seed), joinRefs(specs))
	}
	return fmt.Sprintf("does the code in %s still do what %s say?", refOf(seed), joinRefs(specs))
}

// Check renders `drift check`: PASS, or FAIL with one line per reason and the
// next command.
func (p PlainPresenter) Check(r CheckResult) string {
	reasons := r.Reasons
	if reasons == nil {
		reasons = checkReasons(r.State)
	}
	if len(reasons) == 0 {
		return "PASS\n"
	}
	var b strings.Builder
	b.WriteString("FAIL\n")
	for _, l := range reasons {
		b.WriteString("  " + l + "\n")
	}
	if r.Verbosity >= 2 {
		b.WriteString(checkItems(r.State))
	}
	b.WriteString("Next: drift status\n")
	return b.String()
}

// checkItems lists the items behind each check reason, for -vv.
func checkItems(s core.EvaluatedState) string {
	var b strings.Builder
	for _, c := range orderedClosures(s.Closures) {
		fmt.Fprintf(&b, "    %s  %s\n", c.Hash, refOf(seedOf(&c)))
	}
	for _, id := range unlinkedMarkerIDs(s) {
		fmt.Fprintf(&b, "    unlinked marker  +%s  %s\n", id, markerLocation(s, id))
	}
	for _, id := range s.Orphans {
		fmt.Fprintf(&b, "    orphan spec      :%s  %s\n", id, specLocation(s, id))
	}
	for _, id := range brokenTargets(s) {
		fmt.Fprintf(&b, "    broken ref       %s\n", id)
	}
	for _, f := range s.UnimportedSpecFiles {
		fmt.Fprintf(&b, "    unimported file  %s\n", f)
	}
	return b.String()
}

// checkReasons returns the failure reasons of the state, in the order of
// cli.status_and_check.
func checkReasons(s core.EvaluatedState) []string {
	var out []string
	if n := len(s.Closures); n > 0 {
		var hashes []string
		for _, c := range orderedClosures(s.Closures) {
			hashes = append(hashes, c.Hash)
		}
		out = append(out, fmt.Sprintf("%d open closure%s: %s", n, pluralS(n), strings.Join(hashes, ", ")))
	}
	if ids := unlinkedMarkerIDs(s); len(ids) > 0 {
		out = append(out, fmt.Sprintf("%d unlinked marker%s: %s", len(ids), pluralS(len(ids)), joinWith(ids, "+")))
	}
	if n := len(s.Orphans); n > 0 {
		out = append(out, fmt.Sprintf("%d orphan spec%s: %s", n, pluralS(n), joinWith(s.Orphans, ":")))
	}
	if ids := brokenTargets(s); len(ids) > 0 {
		out = append(out, fmt.Sprintf("%d broken ref%s: %s", len(ids), pluralS(len(ids)), joinWith(ids, ":")))
	}
	if n := len(s.UnimportedSpecFiles); n > 0 {
		out = append(out, fmt.Sprintf("%d unimported spec file%s: %s", n, pluralS(n), strings.Join(s.UnimportedSpecFiles, ", ")))
	}
	return out
}

// pluralS returns "" for one and "s" for more.
func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func joinWith(ids []string, prefix string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = prefix + id
	}
	return strings.Join(out, ", ")
}

// d~end(+opstatus)

// CheckReasons returns the failure reasons of a state, for `drift check`.
func CheckReasons(s core.EvaluatedState) []string { return checkReasons(s) }

// joinMarkerRefs returns, sorted, the markers that link to spec as
// references, joined with ", " and " and ".
func joinMarkerRefs(s core.EvaluatedState, spec string) string {
	var ids []string
	for _, e := range s.LinkEdges {
		if e.To == spec {
			ids = append(ids, e.From)
		}
	}
	sort.Strings(ids)
	refs := make([]string, len(ids))
	for i, id := range ids {
		refs[i] = "+" + id
	}
	switch len(refs) {
	case 0:
		return "the code"
	case 1:
		return refs[0]
	case 2:
		return refs[0] + " and " + refs[1]
	}
	return strings.Join(refs[:len(refs)-1], ", ") + ", and " + refs[len(refs)-1]
}

// brokenHint returns " — did you mean :module.spec?" when the broken target
// is the local ID of exactly one known spec, else "".
func brokenHint(s core.EvaluatedState, target string) string {
	sugg := specIDSuggestions(s.Specs)
	if id, ok := sugg[target]; ok {
		return fmt.Sprintf(" — did you mean :%s?", id)
	}
	return ""
}

// d~start(+opinspect, :cli.inspect_command)

// Inspect renders `drift inspect`: the inventory with no reference, or one
// module, spec, marker, or file location.
func (p PlainPresenter) Inspect(r InspectResult) string {
	if !r.HasRef {
		return inspectInventory(r.State)
	}
	content := ""
	if r.Verbosity >= 2 {
		content = r.Content
	}
	switch r.Ref.Kind {
	case ref.Spec:
		out := inspectSpec(r.State, r.Ref.Spec, content)
		if r.Verbosity >= 3 {
			out += inspectNeighbors(r)
		}
		return out
	case ref.Marker:
		out := inspectMarker(r.State, r.Ref.Marker, content)
		if r.Verbosity >= 3 {
			out += inspectNeighbors(r)
		}
		return out
	case ref.Module:
		return inspectModule(r.State, r.Ref.Module)
	default:
		return inspectFileLine(r.State, r.Ref)
	}
}

// inspectNeighbors prints the content of the immediate neighbors of an item,
// for `inspect <ref> -vvv` (cli.verbosity). The command reads the content and
// passes it in NeighborContents.
func inspectNeighbors(r InspectResult) string {
	var b strings.Builder
	var ids []string
	for id := range r.NeighborContents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := r.NeighborContents[id]
		if c != "" {
			fmt.Fprintf(&b, "\n%s content:\n%s", refOf(id), c)
		}
	}
	return b.String()
}

// moduleFile returns the spec file of the first spec of a module.
func moduleFile(s core.EvaluatedState, module string) string {
	for _, sp := range s.Specs {
		if sp.Module == module {
			return sp.Filepath
		}
	}
	return ""
}

// sortedModuleNames returns the module names of the specs, sorted.
func sortedModuleNames(s core.EvaluatedState) []string {
	seen := map[string]bool{}
	var out []string
	for _, sp := range s.Specs {
		if !seen[sp.Module] {
			seen[sp.Module] = true
			out = append(out, sp.Module)
		}
	}
	sort.Strings(out)
	return out
}

// sortedSpecIDs returns the spec IDs, sorted.
func sortedSpecIDs(s core.EvaluatedState) []string {
	out := make([]string, 0, len(s.Specs))
	for _, sp := range s.Specs {
		out = append(out, sp.ID)
	}
	sort.Strings(out)
	return out
}

// sortedMarkerIDs returns every marker ID, sorted.
func sortedMarkerIDs(s core.EvaluatedState) []string {
	out := make([]string, 0, len(s.Markers))
	for _, m := range s.Markers {
		out = append(out, m.ID)
	}
	sort.Strings(out)
	return out
}

// markersOfSpec returns, sorted, the markers that link to spec.
func markersOfSpec(s core.EvaluatedState, spec string) []string {
	var ids []string
	for _, e := range s.LinkEdges {
		if e.To == spec {
			ids = append(ids, e.From)
		}
	}
	sort.Strings(ids)
	return ids
}

// specsOfMarker returns, sorted, the specs that marker links to.
func specsOfMarker(s core.EvaluatedState, marker string) []string {
	var ids []string
	for _, e := range s.LinkEdges {
		if e.From == marker {
			ids = append(ids, e.To)
		}
	}
	sort.Strings(ids)
	return ids
}

// specEdges returns the spec-to-spec edges of the state: from → to.
func specEdges(s core.EvaluatedState) []core.Edge {
	var out []core.Edge
	for _, e := range s.Edges {
		if isSpecID(e.From) && isSpecID(e.To) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// cites returns, sorted, the specs that spec links to.
func cites(s core.EvaluatedState, spec string) []string {
	var ids []string
	for _, e := range specEdges(s) {
		if e.From == spec {
			ids = append(ids, e.To)
		}
	}
	return ids
}

// citedBy returns, sorted, the specs that link to spec.
func citedBy(s core.EvaluatedState, spec string) []string {
	var ids []string
	for _, e := range specEdges(s) {
		if e.To == spec {
			ids = append(ids, e.From)
		}
	}
	return ids
}

// inspectInventory renders the inventory: counts, modules, specs, markers,
// and edges.
func inspectInventory(s core.EvaluatedState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d specs, %d markers, %d edges\n", len(s.Specs), len(s.Markers), len(s.Edges))
	b.WriteString("Modules:\n")
	for _, m := range sortedModuleNames(s) {
		fmt.Fprintf(&b, "  :%-14s %s\n", m, moduleFile(s, m))
	}
	b.WriteString("Specs:\n")
	orphans := map[string]bool{}
	for _, id := range s.Orphans {
		orphans[id] = true
	}
	for _, id := range sortedSpecIDs(s) {
		sp, _ := specByID(s, id)
		fmt.Fprintf(&b, "  :%-14s %-12s", id, sp.Filepath)
		for _, m := range markersOfSpec(s, id) {
			fmt.Fprintf(&b, " +%s", m)
		}
		for _, c := range cites(s, id) {
			fmt.Fprintf(&b, " cites :%s", c)
		}
		if orphans[id] {
			b.WriteString("   [orphan]")
		}
		if sp.Deleted {
			b.WriteString("   [deleted]")
		}
		b.WriteString("\n")
	}
	b.WriteString("Markers:\n")
	for _, id := range sortedMarkerIDs(s) {
		m, _ := markerByID(s, id)
		fmt.Fprintf(&b, "  +%-14s %s:%d-%d", id, m.Filepath, m.LineNumber+1, m.EndLineNumber)
		for _, sp := range specsOfMarker(s, id) {
			if _, ok := specByID(s, sp); ok {
				fmt.Fprintf(&b, "   :%s", sp)
			} else {
				fmt.Fprintf(&b, "   :%s [broken]", sp)
			}
		}
		if len(specsOfMarker(s, id)) == 0 && !m.Deleted {
			b.WriteString("   [unlinked]")
		}
		if m.Deleted {
			b.WriteString("   [deleted]")
		}
		b.WriteString("\n")
	}
	b.WriteString("Edges:\n")
	edges := append([]core.Edge{}, s.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	for _, e := range edges {
		fmt.Fprintf(&b, "  %s → %s\n", refOf(e.From), refOf(e.To))
	}
	if len(s.UnimportedSpecFiles) > 0 {
		b.WriteString("Unimported spec files:\n")
		for _, f := range s.UnimportedSpecFiles {
			b.WriteString("  " + f + "\n")
		}
	}
	b.WriteString("Next: drift inspect :m.a\n")
	return b.String()
}

// inspectSpec renders one spec.
func inspectSpec(s core.EvaluatedState, id, content string) string {
	sp, _ := specByID(s, id)
	var b strings.Builder
	fmt.Fprintf(&b, "Spec :%s   %s", id, sp.Filepath)
	if sp.Deleted {
		b.WriteString("   [deleted]")
	}
	b.WriteString("\n")
	if content != "" {
		b.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
	}
	if ms := markersOfSpec(s, id); len(ms) > 0 {
		b.WriteString("Markers:  " + joinWith(ms, "+") + "\n")
	} else if sp.Deleted {
		b.WriteString("Markers:  none\n")
	} else {
		b.WriteString("Markers:  none [orphan]\n")
	}
	if cs := cites(s, id); len(cs) > 0 {
		b.WriteString("Cites:    " + joinWith(cs, ":") + "\n")
	}
	if cs := citedBy(s, id); len(cs) > 0 {
		b.WriteString("Cited by: " + joinWith(cs, ":") + "\n")
	}
	next := "drift inspect :" + id
	if len(markersOfSpec(s, id)) > 0 {
		next = "drift inspect +" + markersOfSpec(s, id)[0]
	}
	b.WriteString("Next: " + next + "\n")
	return b.String()
}

// inspectMarker renders one marker.
func inspectMarker(s core.EvaluatedState, id, content string) string {
	m, _ := markerByID(s, id)
	var b strings.Builder
	fmt.Fprintf(&b, "Marker +%s   %s:%d-%d\n", id, m.Filepath, m.LineNumber+1, m.EndLineNumber)
	if content != "" {
		b.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
	}
	ss := specsOfMarker(s, id)
	if len(ss) > 0 {
		parts := make([]string, 0, len(ss))
		for _, sp := range ss {
			part := ":" + sp
			if _, ok := specByID(s, sp); !ok {
				part += " [broken]"
			}
			parts = append(parts, part)
		}
		b.WriteString("Specs:  " + strings.Join(parts, ", ") + "\n")
	} else if m.Deleted {
		b.WriteString("Specs:  none [deleted]\n")
	} else {
		b.WriteString("Specs:  none [unlinked]\n")
	}
	// The Next must point at a real spec. A broken target would error.
	next := "drift inspect +" + id
	for _, sp := range ss {
		if _, ok := specByID(s, sp); ok {
			next = "drift inspect :" + sp
			break
		}
	}
	b.WriteString("Next: " + next + "\n")
	return b.String()
}

// inspectModule renders one module: its file and its specs.
func inspectModule(s core.EvaluatedState, module string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Module :%s   %s\n", module, moduleFile(s, module))
	b.WriteString("Specs:\n")
	for _, id := range sortedSpecIDs(s) {
		if sp, _ := specByID(s, id); sp.Module == module {
			fmt.Fprintf(&b, "  :%-14s", id)
			for _, m := range markersOfSpec(s, id) {
				fmt.Fprintf(&b, " +%s", m)
			}
			if sp.Deleted {
				b.WriteString("   [deleted]")
			}
			b.WriteString("\n")
		}
	}
	if len(sortedModuleNames(s)) > 0 {
		b.WriteString("Next: drift inspect :" + module + "." + firstLocal(s, module) + "\n")
	}
	return b.String()
}

// firstLocal returns the local ID of the first spec of a module.
func firstLocal(s core.EvaluatedState, module string) string {
	for _, id := range sortedSpecIDs(s) {
		if strings.HasPrefix(id, module+".") {
			return id[len(module)+1:]
		}
	}
	return ""
}

// inspectFileLine renders the markers that contain a line or a range, the
// specs they implement, and the specs that cite those specs.
func inspectFileLine(s core.EvaluatedState, r ref.Ref) string {
	from, to := r.Line, r.Line
	if r.Kind == ref.FileRange {
		to = r.End
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s:%d\n", r.Path, r.Line)
	if r.Kind == ref.FileRange {
		fmt.Fprintf(&b, "%s:%d-%d\n", r.Path, r.Line, r.End)
	}
	found := false
	cited := map[string]bool{}
	for _, id := range sortedMarkerIDs(s) {
		m, _ := markerByID(s, id)
		if m.Filepath != r.Path || m.Deleted || m.LineNumber > to || m.EndLineNumber < from {
			continue
		}
		found = true
		fmt.Fprintf(&b, "  +%-10s %s:%d-%d\n", id, m.Filepath, m.LineNumber+1, m.EndLineNumber)
		for _, sp := range specsOfMarker(s, id) {
			fmt.Fprintf(&b, "    :%s", sp)
			for _, c := range citedBy(s, sp) {
				fmt.Fprintf(&b, "   cited by :%s", c)
				cited[c] = true
			}
			b.WriteString("\n")
		}
	}
	if !found {
		fmt.Fprintf(&b, "No marker contains %s:%d", r.Path, r.Line)
		if r.Kind == ref.FileRange {
			fmt.Fprintf(&b, "-%d", r.End)
		}
		b.WriteString("\nNext: drift inspect\n")
		return b.String()
	}
	b.WriteString("Next: drift inspect\n")
	return b.String()
}

// d~end(+opinspect)

// d~start(+otree, :cli.tree_command)
// Tree renders `drift tree`: the drawn citation tree and the next command.
func (p PlainPresenter) Tree(r TreeResult) string {
	var b strings.Builder
	b.WriteString(treeLine(r, r.Root) + "\n")
	drawTreeChildren(&b, r, r.Root, "")
	nodes, depth := countTree(r.Root)
	fmt.Fprintf(&b, "%s, %s, depth %d\n", countNoun(nodes, "node"), countNoun(len(r.Edges), "edge"), depth)
	if r.IsHash {
		b.WriteString("Next: drift status " + r.Arg + "\n")
	} else {
		b.WriteString("Next: drift inspect " + r.Arg + "\n")
	}
	return b.String()
}

// countNoun renders a count with its noun, singular when the count is 1.
func countNoun(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// countTree returns the number of unique drawn nodes and the depth of the
// tree. A node drawn again as a repeat leaf counts once. The root is at depth
// 0, so a single node has depth 0.
func countTree(n *TreeNode) (int, int) {
	seen := map[string]bool{}
	var walk func(*TreeNode) int
	walk = func(x *TreeNode) int {
		seen[x.Ref] = true
		deepest := 0
		for _, c := range x.Children {
			if d := walk(c) + 1; d > deepest {
				deepest = d
			}
		}
		return deepest
	}
	depth := walk(n)
	return len(seen), depth
}

// drawTreeChildren draws each child of n with the box-drawing connector, then
// recurses. prefix is the connector column of the ancestors.
func drawTreeChildren(b *strings.Builder, r TreeResult, n *TreeNode, prefix string) {
	for i, c := range n.Children {
		last := i == len(n.Children)-1
		branch, childPrefix := "├─ ", prefix+"│  "
		if last {
			branch, childPrefix = "└─ ", prefix+"   "
		}
		b.WriteString(prefix + branch + treeLine(r, c) + "\n")
		drawTreeChildren(b, r, c, childPrefix)
	}
}

// treeLine renders one node: the ref, the open closures at -vv, and the
// location at -vvv.
func treeLine(r TreeResult, n *TreeNode) string {
	if n.Repeat {
		// The node and its subtree are printed at the node's first position.
		// This leaf marks that the branch continues there (cli.tree_command).
		return "..."
	}
	line := n.Ref
	if r.Verbosity >= 2 {
		list := strings.Join(n.Closures, ", ")
		if list == "" {
			list = "-"
		}
		line += "  " + list
	}
	if r.Verbosity >= 3 && n.Location != "" {
		line += "  " + n.Location
	}
	return line
}

// d~end(+otree)

// d~start(+ocompp, :cli.complete_command)
// Complete renders `drift complete`: one candidate per line. An empty list
// renders nothing, so a shell shows no noise.
func (p PlainPresenter) Complete(r CompleteResult) string {
	var b strings.Builder
	for _, c := range r.Candidates {
		b.WriteString(c + "\n")
	}
	return b.String()
}

// d~end(+ocompp)
