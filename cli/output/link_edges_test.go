package output

// Unit tests that pin the source of "linked" in every presenter: the scanned
// links in EvaluatedState.LinkEdges, not the baseline edges (PLAN.md step 2).
// Each state below has a baseline that disagrees with the scan on purpose.

import (
	"strings"
	"testing"

	"drift/core"
)

func linkStates() (scannedOnly, baselineOnly core.EvaluatedState) {
	specs := []core.Spec{{ID: "m.a", Hash: "h", Filepath: "a.drift.md"}}
	markers := []core.Marker{{ID: "cval", Hash: "h", Filepath: "a.go", LineNumber: 1, EndLineNumber: 3}}
	link := core.Edge{From: "cval", To: "m.a"}
	scannedOnly = core.EvaluatedState{Specs: specs, Markers: markers, LinkEdges: []core.Edge{link}}
	baselineOnly = core.EvaluatedState{Specs: specs, Markers: markers, Edges: []core.Edge{link}, Orphans: []string{"m.a"}}
	return
}

// TestLinkEdges_StatusLines pins that the status lines and the check reasons
// count unlinked markers from the scanned links (LinkEdges), not from the
// baseline edges.
func TestLinkEdges_StatusLines(t *testing.T) {
	scanned, baseline := linkStates()
	for _, p := range []Presenter{PlainPresenter{}, ColorPresenter{Theme: DefaultTheme}} {
		if out := Render(p, StatusResult{State: scanned}); strings.Contains(out, "unlinked marker") {
			t.Fatalf("%T: scanned link ignored:\n%s", p, out)
		}
		if out := Render(p, StatusResult{State: baseline}); !strings.Contains(out, "1 unlinked marker") {
			t.Fatalf("%T: baseline-only link counted:\n%s", p, out)
		}
	}
	if out := Render(JSONPresenter{}, StatusResult{State: scanned}); !strings.Contains(out, `"unlinked_markers":0`) {
		t.Fatalf("json: scanned link ignored:\n%s", out)
	}
	if out := Render(JSONPresenter{}, StatusResult{State: baseline}); !strings.Contains(out, `"unlinked_markers":1`) {
		t.Fatalf("json: baseline-only link counted:\n%s", out)
	}
}

// TestLinkEdges_Inspect pins that the inspect tags in Plain, Color, and
// JSON use LinkEdges: a marker with only a stored link is unlinked, and
// its spec is an orphan.
func TestLinkEdges_Inspect(t *testing.T) {
	scanned, baseline := linkStates()
	for _, p := range []Presenter{PlainPresenter{}, ColorPresenter{Theme: DefaultTheme}} {
		if out := stripANSI(Render(p, InspectResult{State: scanned})); strings.Contains(out, "[unlinked]") || strings.Contains(out, "[orphan]") {
			t.Fatalf("%T: scanned link ignored:\n%s", p, out)
		}
		if out := stripANSI(Render(p, InspectResult{State: baseline})); !strings.Contains(out, "[unlinked]") || !strings.Contains(out, "[orphan]") {
			t.Fatalf("%T: want spec orphan and marker unlinked:\n%s", p, out)
		}
	}
	if out := Render(JSONPresenter{}, InspectResult{State: scanned}); strings.Contains(out, `"unlinked":true`) {
		t.Fatalf("json: scanned link ignored:\n%s", out)
	}
	if out := Render(JSONPresenter{}, InspectResult{State: baseline}); strings.Count(out, `"unlinked":true`) != 1 {
		t.Fatalf("json: want marker unlinked:\n%s", out)
	}
}
