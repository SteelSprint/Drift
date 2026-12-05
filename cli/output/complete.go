package output

import (
	"sort"
	"strings"

	"drift/core"
)

// Completions is the data the completer needs from the cli layer: the command
// names and, per command, the flags it accepts. output cannot import cli, so
// the caller supplies it. See cli.complete_command.
type Completions struct {
	Commands []string
	Flags    map[string][]string // command name -> its flags
	Globals  []string            // flags valid on every command
}

// d~start(+ocomp, :cli.complete_command)
// CompleteCandidates returns the tokens that fit the last word of a command
// line, for shell completion (cli.complete_command). words is the command line
// before the cursor, so the last entry is the partial to filter by. The words
// before it decide the position: the first word is a command name; a later
// word that starts with `-` is a flag; every other word is the positional kind
// of the target command.
//
// The function never errors: an unknown command, a position with no
// candidates, or a partial that matches nothing yields an empty list, so the
// shell shows no noise. It is pure.
func CompleteCandidates(state core.EvaluatedState, c Completions, words []string) []string {
	// Drop the leading `drift`, when present, so both `drift status x` and
	// `status x` work.
	if len(words) > 0 && (words[0] == "drift" || strings.HasSuffix(words[0], "/drift")) {
		words = words[1:]
	}

	if len(words) == 0 {
		return c.Commands
	}

	cmd := words[0]
	args := words[1:]

	// No command chosen yet: the word being typed is a command name. A command
	// is a known name, so a typo (or a flag) still gets command candidates.
	if !knownCommand(c.Commands, cmd) {
		return filterPrefix(c.Commands, cmd)
	}

	// An empty next word means a new positional token, with an empty partial.
	partial := ""
	if len(args) > 0 {
		partial = args[len(args)-1]
	}

	// A partial that starts with `-` wants a flag: the command's own flags,
	// the verbosity flags, and the globals.
	if strings.HasPrefix(partial, "-") {
		flags := append([]string{}, c.Flags[cmd]...)
		flags = append(flags, c.Globals...)
		return filterPrefix(flags, partial)
	}

	var candidates []string
	switch cmd {
	case "status", "s", "accept", "a":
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

// knownCommand reports whether name is a registered command.
func knownCommand(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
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
