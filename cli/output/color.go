package output

import (
	"fmt"
	"strings"

	"drift/core"
	"drift/internal/diff"
	"drift/orchestrator"
)

// d~start(+ocol, :output_impl.color_presenter)
// ColorPresenter formats Result data using a Theme.
type ColorPresenter struct {
	Theme Theme
}

var _ Presenter = ColorPresenter{Theme: DefaultTheme}

// colorizeCode applies syntax highlighting to a single line of code using the
// theme's code elements.
func (p ColorPresenter) colorizeCode(line string) string {
	t := p.Theme
	tokens := tokenizeLine(line)
	var sb strings.Builder
	for _, tok := range tokens {
		switch tok.Type {
		case "comment":
			sb.WriteString(t.CodeComment.Apply(tok.Text))
		case "string":
			sb.WriteString(t.CodeString.Apply(tok.Text))
		case "keyword":
			sb.WriteString(t.CodeKeyword.Apply(tok.Text))
		case "number":
			sb.WriteString(t.CodeNumber.Apply(tok.Text))
		default:
			sb.WriteString(tok.Text)
		}
	}
	return sb.String()
}

// colorizeCodeBlock applies syntax highlighting to multi-line content.
func (p ColorPresenter) colorizeCodeBlock(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = p.colorizeCode(line)
	}
	return strings.Join(lines, "\n")
}

// colorizePatch applies theme colors to unified diff lines.
func (p ColorPresenter) colorizePatch(patch string) string {
	t := p.Theme
	lines := strings.Split(patch, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"):
			lines[i] = t.DiffHunk.Apply(line)
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			content := p.colorizeCode(line[1:])
			lines[i] = t.DiffAdd.Apply("+" + content)
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			content := p.colorizeCode(line[1:])
			lines[i] = t.DiffRemove.Apply("-" + content)
		}
	}
	return strings.Join(lines, "\n")
}

// --- Todo ---

func (p ColorPresenter) formatClosureColor(c core.Closure, suggestions map[string]string) string {
	t := p.Theme
	var sb strings.Builder
	specNodes, markerNodes := 0, 0
	for _, n := range c.Nodes {
		if n.IsSpec {
			specNodes++
		} else {
			markerNodes++
		}
	}
	sb.WriteString(fmt.Sprintf("%s %s  (%d nodes: %d specs, %d markers; %d edges)\n",
		t.SectionHeader.Apply("Closure"),
		t.Hash.Apply(c.Hash),
		len(c.Nodes), specNodes, markerNodes, len(c.Edges)))
	sb.WriteString(fmt.Sprintf("  %s\n", t.SectionHeader.Apply("Events:")))
	for _, ev := range c.Events {
		sb.WriteString("    " + p.formatEventColor(ev, suggestions) + "\n")
	}
	if len(c.Nodes) > 0 {
		sb.WriteString(fmt.Sprintf("  %s\n", t.SectionHeader.Apply("Members:")))
		var specs, markers []string
		for _, n := range c.Nodes {
			if n.IsSpec {
				specs = append(specs, n.ID)
			} else {
				markers = append(markers, n.ID)
			}
		}
		if len(specs) > 0 {
			sb.WriteString(fmt.Sprintf("    %s %s\n", t.SectionHeader.Apply("specs:  "), t.SpecID.Apply(strings.Join(specs, ", "))))
		}
		if len(markers) > 0 {
			sb.WriteString(fmt.Sprintf("    %s %s\n", t.SectionHeader.Apply("markers:"), t.MarkerID.Apply(strings.Join(markers, ", "))))
		}
	}
	sb.WriteString(fmt.Sprintf("  %s %s\n", t.SectionHeader.Apply("Inspect:"), t.Command.Apply("drift status "+c.Hash)))
	sb.WriteString(fmt.Sprintf("  %s %s\n", t.SectionHeader.Apply("Accept:"), t.Command.Apply("drift accept "+c.Hash)))
	sb.WriteString("\n")
	return sb.String()
}

func (p ColorPresenter) formatEventColor(ev core.DriftEvent, suggestions map[string]string) string {
	t := p.Theme
	kindLabel := eventKindLabel(ev.Kind)
	var labelStyled string
	switch ev.Kind {
	case core.EventEdgeBroken:
		labelStyled = t.StatusError.Apply("[" + kindLabel + "]")
	default:
		labelStyled = t.StatusWarn.Apply("[" + kindLabel + "]")
	}
	idStyled := t.MarkerID.Apply(fmt.Sprintf("%q", ev.NodeID))
	if isSpecID(ev.NodeID) {
		idStyled = t.SpecID.Apply(fmt.Sprintf("%q", ev.NodeID))
	}
	switch ev.Kind {
	case core.EventNodeChanged:
		return fmt.Sprintf("%s %s %s  baseline: %s → scan: %s",
			labelStyled, t.SectionHeader.Apply(nodeKindFor(ev.NodeID)), idStyled,
			t.Hash.Apply(shortHash(ev.OldHash)), t.Hash.Apply(shortHash(ev.NewHash)))
	case core.EventNodeAdded:
		return fmt.Sprintf("%s %s %s", labelStyled, t.SectionHeader.Apply(nodeKindFor(ev.NodeID)), idStyled)
	case core.EventNodeRemoved:
		return fmt.Sprintf("%s %s %s", labelStyled, t.SectionHeader.Apply(nodeKindFor(ev.NodeID)), idStyled)
	case core.EventEdgeAdded:
		if ev.Edge != nil {
			return fmt.Sprintf("%s new edge declared: %s → %s", labelStyled,
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.From)),
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.To)))
		}
	case core.EventEdgeRemoved:
		if ev.Edge != nil {
			return fmt.Sprintf("%s edge removed: %s → %s", labelStyled,
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.From)),
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.To)))
		}
	case core.EventEdgeBroken:
		if ev.Edge != nil {
			msg := fmt.Sprintf("%s edge to nonexistent node: %s → %s (fix scan: add missing spec or remove the ref)", labelStyled,
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.From)),
				t.SpecID.Apply(fmt.Sprintf("%q", ev.Edge.To)))
			// See cli.broken_edge_suggestion: an unqualified ref target that
			// matches a known spec's local id gets a did-you-mean hint.
			if !strings.Contains(ev.Edge.To, ".") {
				if qualified, ok := suggestions[ev.Edge.To]; ok {
					msg += fmt.Sprintf(" — did you mean %q?", qualified)
				}
			}
			return msg
		}
	}
	return fmt.Sprintf("%s unknown event", labelStyled)
}

// --- List ---

// --- Diff ---

func (p ColorPresenter) formatDiffSide(label string, side orchestrator.DiffSide, isSeed bool) string {
	t := p.Theme
	var sb strings.Builder

	var labelID string
	if label == "Spec" {
		labelID = t.SpecID.Apply(side.ID)
	} else {
		labelID = t.MarkerID.Apply(side.ID)
	}
	roleLabel := "[citer]"
	roleStyled := t.SectionHeader.Apply(roleLabel)
	if isSeed {
		roleLabel = "[SEED]"
		roleStyled = t.StatusWarn.Apply(roleLabel)
	}
	sb.WriteString(fmt.Sprintf("%s: %s %s", label, labelID, roleStyled))
	if side.Filepath != "" {
		loc := side.Filepath
		if side.Lines != "" {
			loc += ":" + side.Lines
		}
		sb.WriteString(fmt.Sprintf(" (%s)", t.Filepath.Apply(loc)))
	}
	sb.WriteString("\n")

	if side.Deleted {
		sb.WriteString(t.StatusError.Apply("Status: deleted from disk") + "\n")
	} else if !side.HasBaseline {
		sb.WriteString(t.StatusWarn.Apply(fmt.Sprintf("Status: no baseline snapshot (hash %s)", side.BaselineHash)) + "\n")
	} else if side.BaselineHash == side.CurrentHash && side.CurrentHash != "" {
		sb.WriteString(t.StatusOK.Apply("Status: in sync") + "\n")
	} else {
		sb.WriteString(t.StatusWarn.Apply(fmt.Sprintf("Baseline: %s   Current: %s", t.Hash.Apply(side.BaselineHash), t.Hash.Apply(side.CurrentHash))) + "\n")
	}

	if !side.HasBaseline {
		return strings.TrimRight(sb.String(), "\n")
	}
	if side.Baseline == side.Current {
		return strings.TrimRight(sb.String(), "\n")
	}

	sb.WriteString("\n" + t.DiffRemove.Apply("--- baseline") + "\n" + t.DiffAdd.Apply("+++ current") + "\n")
	patch := diff.UnifiedDiff(side.Baseline, side.Current)
	if patch != "" {
		sb.WriteString(p.colorizePatch(patch))
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// d~start(+ccsum, :output.change_summary_format)
func (p ColorPresenter) ChangeSummary(r ChangeSummaryResult) string {
	t := p.Theme
	var sb strings.Builder
	if r.Warning != "" {
		sb.WriteString(t.StatusWarn.Apply("["+r.Warning+"]") + "\n")
	}
	if r.Preview {
		sb.WriteString(t.StatusWarn.Apply("Preview — no changes written") + "\n")
	}
	if r.Message != "" {
		sb.WriteString(r.Message + "\n")
	}
	sb.WriteString(fmt.Sprintf("  %s %s\n", t.SectionHeader.Apply("operation:"), r.Summary.Operation))
	for _, nc := range r.Summary.NodeChanges {
		old := shortHash(nc.OldHash)
		new := shortHash(nc.NewHash)
		// Pad the RAW kind before Apply — stripping must equal Plain's %-8s
		// column alignment (output.guardrail_property).
		switch nc.Kind {
		case "changed":
			sb.WriteString(fmt.Sprintf("  %s %s  %s → %s\n",
				t.StatusWarn.Apply(fmt.Sprintf("%-8s", nc.Kind)), t.SpecID.Apply(nc.ID), t.Hash.Apply(old), t.Hash.Apply(new)))
		case "added":
			sb.WriteString(fmt.Sprintf("  %s %s  → %s\n",
				t.StatusWarn.Apply(fmt.Sprintf("%-8s", nc.Kind)), t.SpecID.Apply(nc.ID), t.Hash.Apply(new)))
		case "removed":
			sb.WriteString(fmt.Sprintf("  %s %s  %s →\n",
				t.StatusError.Apply(fmt.Sprintf("%-8s", nc.Kind)), t.SpecID.Apply(nc.ID), t.Hash.Apply(old)))
		}
	}
	for _, ec := range r.Summary.EdgeChanges {
		sb.WriteString(fmt.Sprintf("  edge %s %s → %s\n",
			t.StatusWarn.Apply(fmt.Sprintf("%-8s", ec.Kind)), ec.From, ec.To))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// d~end(+ccsum)

// --- Ok / Error / Text / Version ---

func (p ColorPresenter) Ok(r OkResult) string {
	return r.Message
}

func (p ColorPresenter) Error(r ErrorResult) string {
	t := p.Theme
	if r.Hint != "" {
		return t.StatusError.Apply(r.Message) + "\n" + r.Hint
	}
	return t.StatusError.Apply(r.Message)
}

func (p ColorPresenter) Text(r TextResult) string {
	return r.Text
}

func (p ColorPresenter) Version(r VersionResult) string {
	return "drift version " + r.Version
}

// d~end(+ocol)

// d~start(+ocpcov, :cli.coverage_output)
func (p ColorPresenter) Coverage(r CoverageResult) string {
	t := p.Theme
	tot := r.Report.Totals
	if tot.FilesWalked == 0 {
		return "No files walked. Run `drift init` and create spec files first."
	}

	withMarkers, without := buildCoverageRows(r.Report.Files)

	var sb strings.Builder
	sb.WriteString(t.SectionHeader.Apply("Spec coverage") + "\n\n")

	pct := func(n, d int) string {
		if d == 0 {
			return "n/a"
		}
		return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(d))
	}
	unlinkedSpecs := tot.SpecsTotal - tot.SpecsLinked
	sb.WriteString(fmt.Sprintf("  Specs     %s", t.StatusOK.Apply(fmt.Sprintf("%d linked to a marker", tot.SpecsLinked))))
	if unlinkedSpecs > 0 {
		sb.WriteString(fmt.Sprintf(" · %s", t.StatusWarn.Apply(fmt.Sprintf("%d without a marker", unlinkedSpecs))))
	}
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("  Markers   %d total · %s\n", tot.MarkersTotal, t.StatusOK.Apply(fmt.Sprintf("%d", tot.MarkersLinked))))
	sb.WriteString(fmt.Sprintf("  Lines     %s of %s covered (%s) · %s linked (%s)\n",
		t.StatusOK.Apply(formatInt(tot.CoveredAny)), formatInt(tot.TotalLines), pct(tot.CoveredAny, tot.TotalLines),
		formatInt(tot.CoveredLinked), pct(tot.CoveredLinked, tot.TotalLines)))
	sb.WriteString(fmt.Sprintf("  Files     %d of %d contain markers · %d lines of spec text\n",
		tot.FilesWithMarkers, tot.FilesWalked, tot.SpecLines))

	sb.WriteString("\n" + t.Hint.Apply("  what this means:") + "\n")
	sb.WriteString(t.Hint.Apply("  covered — lines inside a marker range; drift detects edits to them") + "\n")
	sb.WriteString(t.Hint.Apply("  linked  — subset whose marker is tied to a spec; changes here open") + "\n")
	sb.WriteString(t.Hint.Apply("            closures that pull in the spec and its citers") + "\n")
	if unlinkedSpecs > 0 {
		sb.WriteString(t.Hint.Apply("  specs without markers are visible but unenforced — wrap their code") + "\n")
		sb.WriteString(t.Hint.Apply("  in a marker whose start declaration links the spec") + "\n")
	}

	sb.WriteString("\n" + t.SectionHeader.Apply("Covered files:") + "\n")
	for _, row := range withMarkers {
		sb.WriteString(fmt.Sprintf("  %s %s %s %s\n",
			t.StatusOK.Apply("✓"),
			t.Filepath.Apply(fmt.Sprintf("%-42s", row.label)),
			fmt.Sprintf("%10s", fmt.Sprintf("%d/%d", row.coveredAny, row.total)),
			fmt.Sprintf("%d marker%s", row.markers, plural(row.markers))))
	}
	if len(without) > 0 {
		sb.WriteString(t.StatusWarn.Apply("Without markers:") + "\n")
		for _, row := range without {
			sym := "✗"
			if row.collapsed {
				sym = "·"
			}
			sb.WriteString(fmt.Sprintf("  %s %s %s\n",
				t.StatusWarn.Apply(sym),
				t.Filepath.Apply(fmt.Sprintf("%-42s", row.label)),
				fmt.Sprintf("%d lines", row.total)))
		}
	}

	sb.WriteString(fmt.Sprintf("\nChecked %d files. %s of lines are under spec protection.\n",
		tot.FilesWalked, pct(tot.CoveredAny, tot.TotalLines)))
	if r.Check != nil {
		verb := t.StatusOK.Apply("PASS")
		if !r.Check.Passed() {
			verb = t.StatusError.Apply("FAIL")
		}
		sb.WriteString(fmt.Sprintf("\n%s\n", t.SectionHeader.Apply(fmt.Sprintf("Target: %d%% — %s", r.Check.Target, verb))))
		for _, f := range r.Check.Failures {
			sb.WriteString(fmt.Sprintf("  %s: %s vs %s\n",
				t.Filepath.Apply(f.Group),
				t.StatusError.Apply(fmt.Sprintf("%d%%", f.Actual)),
				fmt.Sprintf("target %d%%", f.Target)))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// d~end(+ocpcov)

// d~start(+ocolstatus, :cli.status_and_check)

// Status renders `drift status`. The layout is the Plain layout, with the
// summary line in the warning color when the project is not clean.
func (p ColorPresenter) Status(r StatusResult) string {
	body := PlainPresenter{}.Status(r)
	if r.Hash != "" {
		return body
	}
	line, rest, _ := strings.Cut(body, "\n")
	if strings.HasPrefix(line, "Clean.") {
		return p.Theme.StatusOK.Apply(line) + "\n" + rest
	}
	return p.Theme.StatusWarn.Apply(line) + "\n" + rest
}

// Check renders `drift check`: PASS in the ok color, FAIL in the error color.
func (p ColorPresenter) Check(r CheckResult) string {
	body := PlainPresenter{}.Check(r)
	line, rest, _ := strings.Cut(body, "\n")
	if line == "PASS" {
		return p.Theme.StatusOK.Apply(line) + "\n" + rest
	}
	return p.Theme.StatusError.Apply(line) + "\n" + rest
}

// d~end(+ocolstatus)

// d~start(+ocolinspect, :cli.inspect_command)

// Inspect renders `drift inspect`: the Plain layout, with the heading line
// of an item in the header color.
func (p ColorPresenter) Inspect(r InspectResult) string {
	body := PlainPresenter{}.Inspect(r)
	if !r.HasRef {
		return body
	}
	line, rest, _ := strings.Cut(body, "\n")
	return p.Theme.SectionHeader.Apply(line) + "\n" + rest
}

// d~end(+ocolinspect)

// d~start(+ocoltree, :cli.tree_command)
// Tree renders `drift tree`. The layout is the Plain layout.
func (p ColorPresenter) Tree(r TreeResult) string {
	return PlainPresenter{}.Tree(r)
}

// d~end(+ocoltree)

// d~start(+ocolcompp, :cli.complete_command)
// Complete renders `drift complete`. The layout is the Plain layout; the shell
// reads the raw tokens, so no color is added.
func (p ColorPresenter) Complete(r CompleteResult) string {
	return PlainPresenter{}.Complete(r)
}

// d~end(+ocolcompp)
