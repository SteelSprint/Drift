package statestore_test

import (
	"os"
	"path/filepath"
	"testing"

	"drift/core"
	"drift/statestore"
)

// TestSave_DeterministicOrder pins pinstore.save: the same state, saved from
// two different slice orders, produces the same bytes. Without this, a caller
// that gathers nodes from maps writes the file in a different order on every
// run, so a one-row change becomes a whole-file diff.
func TestSave_DeterministicOrder(t *testing.T) {
	specs := func(order []int) []core.Spec {
		all := []core.Spec{
			{ID: "m.a", Hash: "ha", Filepath: "m.md"},
			{ID: "m.b", Hash: "hb", Filepath: "m.md"},
			{ID: "m.c", Hash: "hc", Filepath: "m.md"},
		}
		out := make([]core.Spec, len(order))
		for i, idx := range order {
			out[i] = all[idx]
		}
		return out
	}
	markers := func(order []int) []core.Marker {
		all := []core.Marker{
			{ID: "ca", Hash: "ma", Filepath: "c.go", LineNumber: 1, EndLineNumber: 2},
			{ID: "cb", Hash: "mb", Filepath: "c.go", LineNumber: 4, EndLineNumber: 5},
		}
		out := make([]core.Marker, len(order))
		for i, idx := range order {
			out[i] = all[idx]
		}
		return out
	}
	edges := func(order []int) []core.Edge {
		all := []core.Edge{
			{From: "ca", To: "m.a"},
			{From: "cb", To: "m.b"},
			{From: "m.a", To: "m.b"},
		}
		out := make([]core.Edge, len(order))
		for i, idx := range order {
			out[i] = all[idx]
		}
		return out
	}

	save := func(order1, order2, order3 []int) string {
		dir := t.TempDir()
		sess := beginTestSession(t, dir)
		store := statestore.NewFileStateStore(dir)
		state := statestore.State{Specs: specs(order1), Markers: markers(order2), Edges: edges(order3)}
		if err := store.Save(sess, state); err != nil {
			t.Fatalf("Save: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, ".drift", "state.xml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	a := save([]int{0, 1, 2}, []int{0, 1}, []int{0, 1, 2})
	b := save([]int{2, 0, 1}, []int{1, 0}, []int{2, 1, 0})
	if a != b {
		t.Fatalf("state is not deterministic:\n--- order A ---\n%s\n--- order B ---\n%s", a, b)
	}
}
