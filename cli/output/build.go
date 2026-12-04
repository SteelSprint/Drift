package output

import (
	"fmt"
	"path/filepath"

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
