# Plan: remaining work

This plan holds the work that is not yet built. The earlier plan, for closure
review and structure, is done: the status format, the verbosity tiering, the
`drift tree` command, cross-mode equivalence, and the accept review gate all
landed in v2.1.0. The Drift 2.0 implementation plan is `PLAN_DRIFT_20.md`.

The order:

1. Shell completion (section 1), so a human can type a token with a prefix and
   the shell fills in the exact one.
2. Resolve the open closures (section 2), under the review gate.

## 1. Shell completion

A human types long tokens — a closure hash, `:module.spec`, `+marker`. A prefix
match would let the tool guess, but a guess can be silently wrong: a hash prefix
that is unique today may point at a different closure after the next edit. Shell
completion avoids the guess. The shell fills in the exact token before the human
presses Enter, so the tool's arguments never change and a script never sees a
pattern.

Completion is a shell feature. The shell owns Tab, and it asks a helper for the
candidate list. So the work has two halves: a helper that prints candidates for
a partial command line, and a small adapter per shell that calls the helper and
gives the shell the list.

### Phase 1. The candidate helper

`drift complete -- <words...>` is a hidden, read-only, fast command. It reads the
same evaluated state that `status` and `inspect` read, takes the command line
words before the cursor plus the partial word, and prints one candidate per
line. It never guesses and never errors on a partial: it lists what fits the
position.

- The position decides the kind: a closure hash after `status` or `accept`; a
  `:` reference after `inspect` or `tree`; a `+marker` or `:spec` after `mark`.
- The candidate sources already exist: spec IDs, marker IDs, and module names
  from the evaluated state; open closure hashes from `state.Closures`.
- A partial word filters the list by prefix. An empty partial lists every
  candidate for the position, so `drift status <Tab>` shows all open hashes.
- The command takes no lock and writes nothing, so Tab stays instant.

**Testing strategy — unit and integration.**

- Sunny: `complete -- drift status <partial>` lists the open hashes with the
  prefix.
- Sunny: `complete -- drift status` (empty partial) lists every open hash.
- Sunny: `complete -- drift inspect :core.` lists the specs of the module.
- Sunny: `complete -- drift inspect +cv` lists the markers with the prefix.
- Sunny: `complete -- drift tree` lists the module, spec, and marker forms.
- Edge: an unknown command, or a position that takes no reference, prints
  nothing.
- Edge: a partial that matches nothing prints nothing and exits 0, so the shell
  shows no noise.
- Edge: the command writes nothing and takes no lock (the read-only rule).

### Phase 2. The shell adapters

`drift completion <bash|zsh|fish|powershell>` prints the registration script for
that shell. The script registers one function that calls `drift complete` with
the words on the line and writes the result into the shell's candidate variable.
`cmd.exe` has no completion, so it is not offered.

**Testing strategy — integration, per shell.**

- Sunny: `completion bash` prints a `complete -F` registration that names
  `drift complete`.
- Sunny: `completion zsh` prints a `compdef` block.
- Sunny: `completion fish` prints a `complete -c drift` line.
- Sunny: `completion powershell` prints a `Register-ArgumentCompleter` block.
- Edge: an unknown shell, or no shell, exits 2 with the list of shells.
- Edge: each script, when sourced in that shell if the shell is installed,
  completes `drift status <prefix>` to a full hash. The test skips a shell that
  is not installed.

### Phase 3. Docs

`drift skill` gains a short "Completion" section: the one-line install per
shell, and the note that the tool's own arguments stay exact.

**Testing strategy — doc conformance.** A test asserts the skill guide names
`drift completion` and at least two shells.

## 2. Resolve the open closures

Fourteen closures are open on the resting tree, from the earlier principles and
writing work. Resolve them with the review tools, under the gate, one review at
a time: `drift status <hash> -vvv` to review, then `drift accept <hash> <token>`.
Do not batch. After they clear, `make build` is clean and a release can be cut.

## 3. After the closures are resolved

Marker coverage. 86 specs have no marker, so a change to their code is not
enforced. Walk the list, decide per spec whether a marker belongs, and link it.
The repo target is 80% of walked lines under linked markers; the current figure
is 72.7%, so the gate passes. This follows the closures, because resolving them
changes the list.

## 4. Not in this plan

- Stable state files (named in `PLAN_DRIFT_20.md` section 8). To be designed
  later.
- Partial argument matching. Completion makes it unnecessary for a human: the
  shell fills in the exact token. A partial match in the tool would be a
  separate decision.
