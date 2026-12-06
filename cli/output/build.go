package output

import (
	"fmt"
	"path/filepath"
	"sort"

	"drift/core"
	"drift/ref"
	"drift/scanner"
)

// This file contains the dispatch-side helpers that construct Results from
// evaluated state plus file I/O. Presenters are pure (no I/O); all content
// resolution happens here so that every Presenter implementation — Plain,
// Color, JSON — formats from identical, fully-resolved data.

// d~start(+obldc, :cli.inspect_command)

// resolvePath joins dir with a relative path, or returns p unchanged if it
// is already absolute.
func resolvePath(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// readSpecContent reads the text of a spec from its spec file.
func readSpecContent(dir, specFilepath, specID string) (string, error) {
	return scanner.ReadSpecContent(resolvePath(dir, specFilepath), specID)
}

// readMarkerContent reads the lines of a marker region from its file.
func readMarkerContent(dir, markerFilepath string, startLine, endLine int) (string, error) {
	return scanner.ReadMarkerContent(resolvePath(dir, markerFilepath), startLine, endLine)
}

// d~end(+obldc)

// d~start(+oblde, :build.edge_predicates)

// EntityExists reports whether the given ID exists in state as a spec or
// marker. Used by the dispatch to set the exit code for a reference lookup.
func EntityExists(state core.EvaluatedState, id string) bool {
	if isSpecID(id) {
		for _, s := range state.Specs {
			if s.ID == id {
				return true
			}
		}
		return false
	}
	for _, m := range state.Markers {
		if m.ID == id {
			return true
		}
	}
	return false
}

// DiffEdgeExists reports whether a given marker/spec pair has a diff edge
// available (i.e., both exist in state).
func DiffEdgeExists(state core.EvaluatedState, markerID, specID string) bool {
	hasMarker := false
	for _, m := range state.Markers {
		if m.ID == markerID {
			hasMarker = true
			break
		}
	}
	if !hasMarker {
		return false
	}
	for _, s := range state.Specs {
		if s.ID == specID {
			return true
		}
	}
	return false
}

// d~end(+oblde)

// d~start(+obldi, :build.inspect_result, :cli.inspect_command)

// BuildInspectResult builds `drift inspect` for a parsed reference. The
// content of the item is read from disk; an item that is not on disk has no
// content.
func BuildInspectResult(state core.EvaluatedState, dir string, r ref.Ref) (InspectResult, error) {
	res := InspectResult{State: state, Ref: r}
	switch r.Kind {
	case ref.Spec:
		s, ok := specByID(state, r.Spec)
		if !ok {
			return res, fmt.Errorf("spec :%s not found. Run `drift inspect` to list the specs.", r.Spec)
		}
		res.Content, _ = readSpecContent(dir, s.Filepath, s.ID)
	case ref.Marker:
		m, ok := markerByID(state, r.Marker)
		if !ok {
			return res, fmt.Errorf("marker +%s not found. Run `drift inspect` to list the markers.", r.Marker)
		}
		res.Content, _ = readMarkerContent(dir, m.Filepath, m.LineNumber+1, m.EndLineNumber)
	case ref.Module:
		if !moduleExists(state, r.Module) {
			return res, fmt.Errorf("module :%s not found. Run `drift inspect` to list the modules.", r.Module)
		}
	}
	return res, nil
}

func specByID(state core.EvaluatedState, id string) (core.Spec, bool) {
	for _, s := range state.Specs {
		if s.ID == id {
			return s, true
		}
	}
	return core.Spec{}, false
}

func markerByID(state core.EvaluatedState, id string) (core.Marker, bool) {
	for _, m := range state.Markers {
		if m.ID == id {
			return m, true
		}
	}
	return core.Marker{}, false
}

func moduleExists(state core.EvaluatedState, module string) bool {
	for _, s := range state.Specs {
		if s.Module == module {
			return true
		}
	}
	return false
}

// d~end(+obldi)

// BuildNeighborContents reads the content of the immediate neighbors of the
// inspected item: the markers of a spec, or the specs of a marker. For
// `drift inspect <ref> -vvv` (cli.verbosity). A read that fails is skipped.
func BuildNeighborContents(state core.EvaluatedState, dir string, r ref.Ref) map[string]string {
	out := map[string]string{}
	switch r.Kind {
	case ref.Spec:
		for _, id := range markersOfSpec(state, r.Spec) {
			m, ok := markerByID(state, id)
			if !ok {
				continue
			}
			if c, err := readMarkerContent(dir, m.Filepath, m.LineNumber+1, m.EndLineNumber); err == nil {
				out["+"+id] = c
			}
		}
	case ref.Marker:
		for _, id := range specsOfMarker(state, r.Marker) {
			sp, ok := specByID(state, id)
			if !ok {
				continue
			}
			if c, err := readSpecContent(dir, sp.Filepath, sp.ID); err == nil {
				out[":"+id] = c
			}
		}
	}
	return out
}

// d~start(+otreebuild, :cli.tree_command)
// BuildTree builds the citation tree of `drift tree`: with a hash, the closure
// rooted at its seed; otherwise the graph rooted at the reference. The
// direction is toward the citer, so the tree is the blast radius of the root.
func BuildTree(state core.EvaluatedState, hash string, r ref.Ref, verbosity, depth int) (*TreeNode, []core.Edge, error) {
	seen := map[string]bool{}
	var root *TreeNode
	var edges []core.Edge
	if hash != "" {
		var closure *core.Closure
		for i := range state.Closures {
			if state.Closures[i].Hash == hash {
				closure = &state.Closures[i]
				break
			}
		}
		if closure == nil {
			return nil, nil, fmt.Errorf("Closure %s not found. Run `drift status` to list the open closures.", hash)
		}
		allowed := make(map[string]bool, len(closure.Nodes))
		for _, n := range closure.Nodes {
			allowed[n.ID] = true
		}
		edges = closure.Edges
		root = buildTreeNode(state, closure.Events[0].Seed, edges, allowed, seen, verbosity, depth, true)
	} else {
		edges = state.Edges
		// An unknown reference is an error (cli.tree_command). Never draw a
		// phantom node for a name that is not in the state.
		switch r.Kind {
		case ref.Spec:
			if !nodeExists(state, r.Spec) {
				return nil, nil, fmt.Errorf("spec :%s not found", r.Spec)
			}
			root = buildTreeNode(state, r.Spec, edges, nil, seen, verbosity, depth, true)
		case ref.Marker:
			if !nodeExists(state, r.Marker) {
				return nil, nil, fmt.Errorf("marker +%s not found", r.Marker)
			}
			root = buildTreeNode(state, r.Marker, edges, nil, seen, verbosity, depth, true)
		case ref.Module:
			if !moduleNameExists(state, r.Module) {
				return nil, nil, fmt.Errorf("module :%s not found", r.Module)
			}
			root = buildModuleTree(state, r.Module, verbosity, depth, seen)
		default:
			return nil, nil, fmt.Errorf("a tree needs a closure hash, a module, a spec, or a marker")
		}
	}
	// Keep the edges among the drawn nodes, so a cross-edge the spanning tree
	// hides is still present (cli.tree_command).
	var kept []core.Edge
	for _, e := range edges {
		if seen[e.From] && seen[e.To] {
			kept = append(kept, e)
		}
	}
	return root, kept, nil
}

// nodeExists reports whether id is a spec or a marker in the state.
func nodeExists(state core.EvaluatedState, id string) bool {
	for _, s := range state.Specs {
		if s.ID == id {
			return true
		}
	}
	for _, m := range state.Markers {
		if m.ID == id {
			return true
		}
	}
	return false
}

// moduleNameExists reports whether any spec belongs to the module.
func moduleNameExists(state core.EvaluatedState, module string) bool {
	for _, s := range state.Specs {
		if s.Module == module {
			return true
		}
	}
	return false
}

// buildTreeNode builds one node and its subtree. remaining is the depth left:
// -1 is unlimited, and 0 stops at this node. A node already seen becomes a leaf
// marked Repeat, so the tree stays finite on a DAG. isRoot marks the tree root,
// the only node that expands a marker to the specs it links; a marker elsewhere
// is a leaf, because a marker cannot be cited.
func buildTreeNode(state core.EvaluatedState, id string, edges []core.Edge, allowed, seen map[string]bool, verbosity, remaining int, isRoot bool) *TreeNode {
	n := &TreeNode{Ref: refOf(id), Location: nodeLocation(state, id)}
	if verbosity >= 2 {
		n.Closures = closuresContaining(state, id)
	}
	if seen[id] {
		n.Repeat = true
		return n
	}
	seen[id] = true
	if remaining == 0 {
		return n
	}
	next := remaining
	if next > 0 {
		next--
	}
	for _, c := range treeChildren(id, edges, allowed, isRoot) {
		n.Children = append(n.Children, buildTreeNode(state, c, edges, allowed, seen, verbosity, next, false))
	}
	return n
}

// treeChildren returns the child node IDs of id in the tree direction. A
// marker root expands to the specs it links; every other node expands to its
// citers. allowed, when non-nil, limits the children to a closure's members.
func treeChildren(id string, edges []core.Edge, allowed map[string]bool, isRoot bool) []string {
	set := map[string]bool{}
	if isRoot && isMarkerID(id) {
		for _, e := range edges {
			if e.From == id {
				set[e.To] = true
			}
		}
	} else {
		for _, e := range edges {
			if e.To == id {
				set[e.From] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		if allowed != nil && !allowed[c] {
			continue
		}
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// closuresContaining returns the open closure hashes whose members include id.
func closuresContaining(state core.EvaluatedState, id string) []string {
	var out []string
	for _, c := range state.Closures {
		for _, n := range c.Nodes {
			if n.ID == id {
				out = append(out, c.Hash)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// nodeLocation returns the spec file of a spec, or file:first-last of a marker.
func nodeLocation(state core.EvaluatedState, id string) string {
	if isMarkerID(id) {
		return markerLocation(state, id)
	}
	return specLocation(state, id)
}

// buildModuleTree roots a tree at a module and expands each of its specs.
func buildModuleTree(state core.EvaluatedState, module string, verbosity, depth int, seen map[string]bool) *TreeNode {
	n := &TreeNode{Ref: ":" + module, Location: moduleFile(state, module)}
	if depth == 0 {
		return n
	}
	var specs []string
	for _, s := range state.Specs {
		if s.Module == module {
			specs = append(specs, s.ID)
		}
	}
	sort.Strings(specs)
	next := depth
	if next > 0 {
		next--
	}
	for _, id := range specs {
		n.Children = append(n.Children, buildTreeNode(state, id, state.Edges, nil, seen, verbosity, next, false))
	}
	return n
}

// d~end(+otreebuild)
