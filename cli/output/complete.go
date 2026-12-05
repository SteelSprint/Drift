package output

import (
	"sort"
	"strings"

	"drift/core"
)

// d~start(+ocomp, :cli.complete_command)
// CompleteCandidates returns the tokens that fit the last word of a command
// line, for shell completion (cli.complete_command). words is the command line
// before the cursor, so the last entry is the partial to filter by. The words
// before it decide the position.
//
// The function never errors: an unknown command, a position with no
// candidates, or a partial that matches nothing yields an empty list, so the
// shell shows no noise. It is pure.
func CompleteCandidates(state core.EvaluatedState, words []string) []string {
	// Drop the leading `drift`, when present, so both `drift status x` and
	// `status x` work.
	if len(words) > 0 && (words[0] == "drift" || strings.HasSuffix(words[0], "/drift")) {
		words = words[1:]
	}
	if len(words) == 0 {
		return nil
	}

	cmd := words[0]
	args := words[1:]
	partial := ""
	if len(args) > 0 {
		partial = args[len(args)-1]
	}

	var candidates []string
	switch cmd {
	case "status", "s", "accept", "a":
		// A closure hash, or nothing once an exact hash is present.
		candidates = closureHashes(state)
	case "inspect", "i", "tree":
		candidates = refCandidates(state, true, true)
	case "mark":
		candidates = refCandidates(state, true, false)
	default:
		return nil
	}
	return filterPrefix(candidates, partial)
}

// closureHashes returns the open closure hashes, sorted.
func closureHashes(state core.EvaluatedState) []string {
	out := make([]string, 0, len(state.Closures))
	for _, c := range state.Closures {
		out = append(out, c.Hash)
	}
	sort.Strings(out)
	return out
}

// refCandidates returns the reference tokens: module and spec forms when
// withSpecs, marker forms when withMarkers. A spec contributes `:module.spec`,
// a module `:module`, and a marker `+marker`.
func refCandidates(state core.EvaluatedState, withSpecs, withMarkers bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if withSpecs {
		for _, sp := range state.Specs {
			if sp.Deleted {
				continue
			}
			add(":" + sp.Module)
			add(":" + sp.ID)
		}
	}
	if withMarkers {
		for _, m := range state.Markers {
			if m.Deleted {
				continue
			}
			add("+" + m.ID)
		}
	}
	sort.Strings(out)
	return out
}

// filterPrefix keeps the candidates that start with the partial. An empty
// partial keeps them all.
func filterPrefix(candidates []string, partial string) []string {
	if partial == "" {
		return candidates
	}
	var out []string
	for _, c := range candidates {
		if strings.HasPrefix(c, partial) {
			out = append(out, c)
		}
	}
	return out
}

// d~end(+ocomp)
