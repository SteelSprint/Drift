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
	baselineOnly = core.EvaluatedState{Specs: specs, Markers: markers, Edges: []core.Edge{link}}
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

// TestLinkEdges_List pins that the list flags in Plain, Color, and JSON use
// LinkEdges for markers and for specs.
func TestLinkEdges_List(t *testing.T) {
	scanned, baseline := linkStates()
	for _, p := range []Presenter{PlainPresenter{}, ColorPresenter{Theme: DefaultTheme}} {
		if out := stripANSI(Render(p, ListResult{State: scanned})); strings.Contains(out, "[unlinked]") {
			t.Fatalf("%T: scanned link ignored:\n%s", p, out)
		}
		if out := stripANSI(Render(p, ListResult{State: baseline})); strings.Count(out, "[unlinked]") != 2 {
			t.Fatalf("%T: want spec and marker unlinked:\n%s", p, out)
		}
	}
	if out := Render(JSONPresenter{}, ListResult{State: scanned}); strings.Contains(out, `"unlinked":true`) {
		t.Fatalf("json: scanned link ignored:\n%s", out)
	}
	if out := Render(JSONPresenter{}, ListResult{State: baseline}); strings.Count(out, `"unlinked":true`) != 2 {
		t.Fatalf("json: want spec and marker unlinked:\n%s", out)
	}
}
