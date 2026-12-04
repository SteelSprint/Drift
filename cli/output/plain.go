package output

import (
	"fmt"
	"sort"
	"strings"

	"drift/core"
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
	if isSpecIDOutput(id) {
		return "spec"
	}
	return "marker"
}

// isSpecIDOutput reports whether id has exactly one dot, as a spec ID has.
func isSpecIDOutput(id string) bool {
	first := strings.Index(id, ".")
	if first < 0 {
		return false
	}
	return strings.Index(id[first+1:], ".") < 0
}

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
		return "1 unlinked marker found — run `drift list` to review."
	}
	return fmt.Sprintf("%d unlinked markers found — run `drift list` to review.", unlinked)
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

// d~start(+ofmtl, :cli.list_format)
func (p PlainPresenter) List(r ListResult) string {
	state := r.State
	if len(state.Specs) == 0 && len(state.Markers) == 0 {
		return "No specs or markers registered.\nRun `drift init` to get started, then create spec files (*.drift.md) and mark your code with " + markerSyntax + " comments."
	}

	driftedNodes := make(map[string]bool)
	for _, c := range state.Closures {
		for _, n := range c.Nodes {
			driftedNodes[n.ID] = true
		}
	}

	linkedSpecs := make(map[string]bool)
	linkedMarkers := make(map[string]bool)
	for _, e := range state.LinkEdges {
		linkedMarkers[e.From] = true
		linkedSpecs[e.To] = true
	}

	var sb strings.Builder

	sortedSpecs := make([]core.Spec, len(state.Specs))
	copy(sortedSpecs, state.Specs)
	sortSpecsByID(sortedSpecs)

	sb.WriteString(fmt.Sprintf("Specs (%d):\n", len(sortedSpecs)))
	for _, spec := range sortedSpecs {
		linkFlag := ""
		if spec.Deleted {
			linkFlag = " [deleted]"
		} else if !linkedSpecs[spec.ID] {
			linkFlag = " [unlinked]"
		}
		if driftedNodes[spec.ID] {
			linkFlag += " [DRIFTED]"
		}
		sb.WriteString(fmt.Sprintf("  %-30s %s%s\n", spec.ID, spec.Filepath, linkFlag))
		if r.Verbose && !spec.Deleted {
			if content, ok := r.SpecContents[spec.ID]; ok && len(content) > 0 {
				preview := content
				if len(preview) > 80 {
					preview = string([]rune(preview)[:80]) + "..."
				}
				sb.WriteString(fmt.Sprintf("    %s\n", preview))
			}
		}
	}

	sortedMarkers := make([]core.Marker, len(state.Markers))
	copy(sortedMarkers, state.Markers)
	sortMarkersByID(sortedMarkers)

	sb.WriteString(fmt.Sprintf("\nMarkers (%d):\n", len(sortedMarkers)))
	for _, marker := range sortedMarkers {
		linkFlag := ""
		if marker.Deleted {
			linkFlag = " [deleted]"
		} else if !linkedMarkers[marker.ID] {
			linkFlag = " [unlinked]"
		}
		if driftedNodes[marker.ID] {
			linkFlag += " [DRIFTED]"
		}
		sb.WriteString(fmt.Sprintf("  %-30s %s:%d-%d%s\n", marker.ID, marker.Filepath, marker.LineNumber, marker.EndLineNumber, linkFlag))
		if r.Verbose && !marker.Deleted {
			if content, ok := r.MarkerContents[marker.ID]; ok && len(content) > 0 {
				firstLine := strings.Split(content, "\n")[0]
				if len(firstLine) > 80 {
					firstLine = string([]rune(firstLine)[:80]) + "..."
				}
				if firstLine != "" {
					sb.WriteString(fmt.Sprintf("    %s\n", firstLine))
				}
			}
		}
	}

	if len(state.Edges) > 0 {
		sortedEdges := append([]core.Edge(nil), state.Edges...)
		sortEdgesByFromTo(sortedEdges)
		sb.WriteString(fmt.Sprintf("\nEdges (%d):\n", len(sortedEdges)))
		for _, e := range sortedEdges {
			status := "[synced]"
			if driftedNodes[e.From] || driftedNodes[e.To] {
				status = "[DRIFTED]"
			}
			sb.WriteString(fmt.Sprintf("  %-30s → %-30s %s\n", e.From, e.To, status))
		}
	}

	// See cli.todo_unimported_warning: informational only, no exit-code effect.
	if warning := unimportedSpecFilesWarning(state.UnimportedSpecFiles); warning != "" {
		sb.WriteString("\n")
		sb.WriteString(warning + "\n")
	}

	return strings.TrimRight(sb.String(), "\n")
}

// d~start(+osorth, :output_impl.list_sort_helpers)
func sortSpecsByID(specs []core.Spec) {
	for i := 1; i < len(specs); i++ {
		for j := i; j > 0 && specs[j-1].ID > specs[j].ID; j-- {
			specs[j], specs[j-1] = specs[j-1], specs[j]
		}
	}
}

func sortMarkersByID(markers []core.Marker) {
	for i := 1; i < len(markers); i++ {
		for j := i; j > 0 && markers[j-1].ID > markers[j].ID; j-- {
			markers[j], markers[j-1] = markers[j-1], markers[j]
		}
	}
}

// d~end(+osorth)

// d~end(+ofmtl)

// d~start(+oshow, :output_impl.show_rendering)
func (p PlainPresenter) Show(r ShowResult) string {
	var sb strings.Builder

	// Locate seed node.
	var seed *ShowNode
	for i := range r.Nodes {
		if r.Nodes[i].ID == r.ID {
			seed = &r.Nodes[i]
			break
		}
	}
	if seed == nil {
		return fmt.Sprintf("%s %q not found", map[bool]string{true: "spec", false: "marker"}[r.IsSpec], r.ID)
	}

	// Classify specs as ancestors (transitively cite the seed), descendants
	// (transitively cited by the seed), or the seed itself. Markers are
	// printed in their own section.
	ancestors, descendants := classifyClosureSpecs(r, r.ID)

	sb.WriteString(fmt.Sprintf("=== Citation closure: %s ===\n", r.ID))
	sb.WriteString(fmt.Sprintf("Seed: %s (%s)\n", r.ID, seed.Filepath))
	if seed.Lines != "" {
		sb.WriteString(fmt.Sprintf("Lines: %s\n", seed.Lines))
	}
	sb.WriteString(fmt.Sprintf("Hash: %s\n", seed.Hash))
	if seed.Deleted {
		sb.WriteString("Status: deleted from disk\n")
	}

	// Summary header — mirror JSON's summary block.
	specCount, markerCount, contentBytes := 0, 0, 0
	for _, n := range r.Nodes {
		if n.Kind == "spec" {
			specCount++
		} else {
			markerCount++
		}
		contentBytes += len(n.Content)
	}
	sb.WriteString(fmt.Sprintf("Closure: %d nodes (%d specs, %d markers), %d edges, %d content bytes\n",
		len(r.Nodes), specCount, markerCount, len(r.Edges), contentBytes))

	if seed.Content != "" {
		sb.WriteString("\n--- Seed content ---\n")
		sb.WriteString(seed.Content)
	}

	if len(ancestors) > 0 {
		sb.WriteString(fmt.Sprintf("\n\n=== Ancestors (%d, specs that transitively cite %s) ===\n", len(ancestors), r.ID))
		for _, n := range ancestors {
			renderSpecSection(&sb, n)
		}
	}

	if len(descendants) > 0 {
		sb.WriteString(fmt.Sprintf("\n=== Descendants (%d, specs that %s transitively cites) ===\n", len(descendants), r.ID))
		for _, n := range descendants {
			renderSpecSection(&sb, n)
		}
	}

	// Markers in closure (excluding the seed when seed is itself a marker).
	var markers []ShowNode
	for _, n := range r.Nodes {
		if n.Kind != "marker" {
			continue
		}
		if n.ID == r.ID {
			continue
		}
		markers = append(markers, n)
	}
	if len(markers) > 0 {
		sb.WriteString(fmt.Sprintf("\n=== Markers in closure (%d) ===\n", len(markers)))
		for _, m := range markers {
			renderMarkerSection(&sb, m)
		}
	}

	if len(r.Edges) > 0 {
		sb.WriteString(fmt.Sprintf("\n=== Edges (%d total) ===\n", len(r.Edges)))
		for _, e := range r.Edges {
			sb.WriteString(fmt.Sprintf("%s → %s\n", e.From, e.To))
		}
	}

	return strings.TrimRight(sb.String(), "\n")
}

// d~end(+oshow)

// d~start(+oclas, :output_impl.closure_classification)
// classifyClosureSpecs walks the closure edges from the seed in both directions
// to identify which specs are ancestors (can reach the seed via outgoing edges)
// and which are descendants (reachable from the seed via outgoing edges).
// Returns ancestor and descendant node lists, sorted by ID, excluding the seed.
func classifyClosureSpecs(r ShowResult, seedID string) (ancestors, descendants []ShowNode) {
	outgoing := map[string]map[string]bool{}
	incoming := map[string]map[string]bool{}
	for _, e := range r.Edges {
		if outgoing[e.From] == nil {
			outgoing[e.From] = map[string]bool{}
		}
		outgoing[e.From][e.To] = true
		if incoming[e.To] == nil {
			incoming[e.To] = map[string]bool{}
		}
		incoming[e.To][e.From] = true
	}

	// Descendants: BFS from seed over outgoing edges.
	desc := map[string]bool{}
	queue := []string{seedID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for next := range outgoing[curr] {
			if !desc[next] && next != seedID {
				desc[next] = true
				queue = append(queue, next)
			}
		}
	}
	// Ancestors: BFS from seed over incoming edges.
	anc := map[string]bool{}
	queue = []string{seedID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for next := range incoming[curr] {
			if !anc[next] && next != seedID {
				anc[next] = true
				queue = append(queue, next)
			}
		}
	}

	nodeByID := map[string]ShowNode{}
	for _, n := range r.Nodes {
		if n.Kind == "spec" {
			nodeByID[n.ID] = n
		}
	}
	for id := range anc {
		if n, ok := nodeByID[id]; ok {
			ancestors = append(ancestors, n)
		}
	}
	for id := range desc {
		if n, ok := nodeByID[id]; ok {
			descendants = append(descendants, n)
		}
	}
	sort.Slice(ancestors, func(i, j int) bool { return ancestors[i].ID < ancestors[j].ID })
	sort.Slice(descendants, func(i, j int) bool { return descendants[i].ID < descendants[j].ID })
	return ancestors, descendants
}

// d~end(+oclas)

// d~start(+osec, :output_impl.section_rendering)
func renderSpecSection(sb *strings.Builder, n ShowNode) {
	sb.WriteString(fmt.Sprintf("\n%s (%s)\n", n.ID, n.Filepath))
	sb.WriteString(fmt.Sprintf("Hash: %s\n", n.Hash))
	if n.Deleted {
		sb.WriteString("Status: deleted from disk\n")
		return
	}
	if n.Content == "" {
		return
	}
	sb.WriteString("--- content ---\n")
	sb.WriteString(n.Content)
	sb.WriteString("\n")
}

func renderMarkerSection(sb *strings.Builder, n ShowNode) {
	sb.WriteString(fmt.Sprintf("\n%s (%s:%s)\n", n.ID, n.Filepath, n.Lines))
	sb.WriteString(fmt.Sprintf("Hash: %s\n", n.Hash))
	if n.Deleted {
		sb.WriteString("Status: deleted from disk\n")
		return
	}
	if n.Content == "" {
		return
	}
	sb.WriteString("--- content ---\n")
	sb.WriteString(n.Content)
	sb.WriteString("\n")
}

// d~end(+osec)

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

// ref formats a node ID as a 2.0 reference: +marker or :module.spec.
func ref(id string) string {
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
	}
	return strings.Join(refs[:len(refs)-1], ", ") + " and " + refs[len(refs)-1]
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
	for _, c := range r.State.Closures {
		id := seedOf(&c)
		fmt.Fprintf(&b, "%s  %s %-11s %-20s %d citers, %d markers\n", c.Hash, kindWord(id), eventWord(c.Events[0].Kind), ref(id), len(c.Nodes)-1, countMarkers(c))
	}
	for _, id := range unlinkedMarkerIDs(r.State) {
		fmt.Fprintf(&b, "          unlinked marker  +%-20s %s\n", id, markerLocation(r.State, id))
	}
	for _, id := range r.State.Orphans {
		fmt.Fprintf(&b, "          orphan spec      :%-20s %s\n", id, specLocation(r.State, id))
	}
	for _, id := range brokenTargets(r.State) {
		fmt.Fprintf(&b, "          broken ref       %s%s\n", id, brokenHint(r.State, id))
	}
	for _, f := range r.State.UnimportedSpecFiles {
		fmt.Fprintf(&b, "          unimported spec file  %s\n", f)
	}
	b.WriteString("Next: drift status\n")
	return b.String()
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
	seed := seedOf(c)
	kind := eventWord(c.Events[0].Kind)
	var b strings.Builder
	fmt.Fprintf(&b, "Closure %s: %s %s %s\n", c.Hash, kindWord(seed), ref(seed), kind)
	seeds := map[string]bool{}
	for _, id := range c.Seeds {
		seeds[id] = true
	}
	linked := map[string]bool{}
	if isMarkerID(seed) {
		for _, id := range linkedSpecs(s, seed) {
			linked[id] = true
		}
	}
	for _, n := range c.Nodes {
		word, loc := "citer", ""
		if seeds[n.ID] || linked[n.ID] {
			word = kindWord(n.ID)
		}
		if n.IsSpec {
			loc = specLocation(s, n.ID)
		} else {
			loc = markerLocation(s, n.ID)
		}
		fmt.Fprintf(&b, "  %-7s %-10s %s\n", word, ref(n.ID), loc)
	}
	switch {
	case isMarkerID(seed):
		fmt.Fprintf(&b, "Question: does the code in %s still do what %s say?\n", ref(seed), joinRefs(linkedSpecs(s, seed)))
	default:
		fmt.Fprintf(&b, "Question: does %s still describe what %s does?\n", ref(seed), joinMarkerRefs(s, seed))
	}
	fmt.Fprintf(&b, "  yes → drift accept %s\n", c.Hash)
	fmt.Fprintf(&b, "  no  → fix the code, then drift accept %s\n", c.Hash)
	b.WriteString("Next: drift status " + r.Hash + " -vv   (show the diff)\n")
	return b.String()
}

// Check renders `drift check`: PASS, or FAIL with one line per reason and the
// next command.
func (p PlainPresenter) Check(r CheckResult) string {
	reasons := checkReasons(r.State)
	if len(reasons) == 0 {
		return "PASS\n"
	}
	var b strings.Builder
	b.WriteString("FAIL\n")
	for _, l := range reasons {
		b.WriteString("  " + l + "\n")
	}
	b.WriteString("Next: drift status\n")
	return b.String()
}

// checkReasons returns the failure reasons of the state, in the order of
// cli.status_and_check.
func checkReasons(s core.EvaluatedState) []string {
	var out []string
	if n := len(s.Closures); n > 0 {
		var hashes []string
		for _, c := range s.Closures {
			hashes = append(hashes, c.Hash)
		}
		sort.Strings(hashes)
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
	}
	return strings.Join(refs, ", ")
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
