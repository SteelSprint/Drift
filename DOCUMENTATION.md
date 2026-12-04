# Drift — Documentation

## What is Drift?

Drift finds divergence between specs and code. A **spec** is a rule or a
requirement in plain English, in a `*.drift.md` file. A **marker** is a
start declaration above the code and an end declaration below it. The
declarations wrap the lines that implement one spec.

Drift hashes the content of each spec and each marker, and it keeps the
hashes in `.drift/state.xml`. When a hash changes, Drift derives
**closures** (drift sets, one per seed) for a human or an LLM agent to
review. The review sets the baseline again.

A spec can also cite another spec with a Markdown link. Drift tracks each
citation as an edge in a directed graph. When a spec changes, every spec
that cites it, directly or through another spec, is flagged for review.
This is provenance propagation.

## The citation graph

There are two kinds of edge:

- **Link edge** (`marker → spec`): a link parameter in the marker start
  declaration. The marker stores the edge to the spec that it implements.
- **Spec edge** (`spec → spec`): a Markdown link in the spec text. The
  source spec stores the edge to the target spec.

Both kinds share one `<edges>` section in `state.xml`. The direction records
who cites whom. It is used for cycle detection. Drift propagates along the
citer chain (cited → citer) to a fixed point.

## Closures

A **closure** is the unit of review. Drift derives each closure from one
seed (the node that drifted). The members are the seed, the citers of the
seed, and the citers of those citers. For a marker seed, the members also
include the linked specs. The closure identity is the first eight
hexadecimal characters of `SHA1(sorted node IDs + sorted undirected edge
keys)`. The identity is stable while the members do not change.

Properties:

- **One seed**: each closure has one seed. An accept syncs only the events
  of the seed.
- **Disjoint**: two seeds make two closures, even when they share non-seed
  citers.
- **Ephemeral**: closures exist for one `drift status` run. Drift does not
  store them in `state.xml`.
- **A broken edge stays**: a closure with a broken-edge event survives an
  accept, because the event is a no-op. The user must fix the scan.

## Commands

| Command | Description |
|---|---|
| `drift init` | Create `.drift/`, a starter `main.drift.md`, and `drift.jsonc`. The command is idempotent. |
| `drift status` | Show open closures, unlinked markers, orphan specs, and structural problems, one line each. Exit 0 when it can read the project. |
| `drift status <hash>` | Show one closure: the members, the question, and the next command. Add `-vv` for the diff. |
| `drift status -vvv` | Show the diff of every closure in one pass. |
| `drift check` | The gate: `PASS` and exit 0 when clean, or `FAIL` with one line per reason and exit 1. |
| `drift inspect` | List every module, spec, marker, and edge. |
| `drift inspect :module.spec` | Show one spec: its text, its markers, and its citers. Add `-vv` for the content. |
| `drift inspect +marker` | Show one marker: its code and its specs. Add `-vv` for the content. |
| `drift inspect path:line` | Show the markers that span a line, and their specs. |
| `drift mark +marker :spec... file:start-end` | Write the marker lines, with their links, around a range. |
| `drift rename <old> <new>` | Rename a module, a spec, or a marker. |
| `drift accept <hash>` | Mark a closure as reviewed. The command syncs the seed events into the baseline. |
| `drift docs [section]` | Print the user documentation, by section. |
| `drift help` | Show the command reference. |
| `drift skill` | Print the guide for LLM agents. |
| `drift version` | Show the version. |

### Global flags

- `--json` — structured JSON output.
- `--dry-run` — write nothing. A writer exits 3. A reader runs as normal.
- `-v`, `-vv`, `-vvv` — verbosity: the default, the events, or the diffs
  and content.
- `--help, -h` — show the command help.

### Accept semantics

`drift accept <hash>` derives the closures again, finds the closure with the
hash, and applies each event:

| Event | Action |
|---|---|
| `NODE_CHANGED` | baseline hash → scan hash |
| `NODE_ADDED` | the node is in the reconciled baseline with an empty hash; the accept sets the hash |
| `NODE_REMOVED` | remove the node from the baseline; filter its edges |
| `EDGE_ADDED` | add the edge to the baseline |
| `EDGE_REMOVED` | remove the edge from the baseline |
| `EDGE_BROKEN` | no-op; the user must fix the scan |

Drift refuses a closure that contains only broken-edge events.

## Drift events

Every closure holds one or more drift events:

| Event | Trigger |
|---|---|
| `NODE_CHANGED` | the baseline hash of the node differs from the scan hash |
| `NODE_ADDED` | a new node in the scan, not in the baseline |
| `NODE_REMOVED` | a baseline node is not in the scan |
| `EDGE_ADDED` | a new edge in the scan (a spec link, or a link in a start declaration) |
| `EDGE_REMOVED` | an edge in the baseline, not in the scan |
| `EDGE_BROKEN` | a scan edge whose target does not exist |

## Provenance propagation

When a node drifts, Drift walks the citer chain (cited → citer) to derive
the closure. Examples:

- `$2 → $1`, and `$1` drifts: `$2` is in the closure (a citer of `$1`).
- `$2 → $1`, and `$2` drifts: `$1` is not in the closure through the citer
  walk, because the text of `$1` did not change.
- `#A → $1`, and `$1` drifts: `#A` is in the closure (a citer of `$1`).
- `#A → $1`, and `#A` drifts: the closure holds `#A` and its target `$1`,
  so a reviewer can check that the marker still implements the spec. Drift
  then walks the citers of `$1`.

A marker cannot be cited. Drift through a marker stops there. This is the
one difference between specs and markers.

## State.xml v4

`.drift/state.xml` is the shared baseline. Version 4 is the
provenance-closure format:

```xml
<drift version="4">
  <specs>
    <spec id="..." hash="..." filepath="..." line="..." />
  </specs>
  <markers>
    <marker id="..." hash="..." filepath="..." line="..." endline="..." />
  </markers>
  <edges>
    <edge from="..." to="..." />
  </edges>
</drift>
```

Drift refuses a file before version 4 with a clear error that tells the
user to run `drift init` again. There is no migration path.

The old `<edgeResolutions>` section is gone. An accept syncs the baseline to
the scan for the seed events of the closure. There is no partial accept.
Drift accepts a closure as one unit.

## The `.drift/` directory

- `state.xml` — the baseline (v4). Drift manages it. Commit it to git.
- `baselines.bin` — a gob packfile of content snapshots, one per spec and
  marker hash. Commit it to git.
- `drift-session.lock` — the runtime lock. Do NOT commit it (gitignored).
- `friction.json` — the rate-limit telemetry. Do NOT commit it (gitignored).
- `drift.jsonc` lives at the project root, not in `.drift/`.

## Output modes

Every command has three modes:

- **Plain** (the default in a pipe) — stable text, no ANSI.
- **Color** (the default in a terminal) — one fixed palette (red, green,
  magenta, and bold) and syntax highlighting.
- **JSON** (`--json`) — structured output. It never holds ANSI codes.

## Why no bulk accept?

`drift accept <hash>` accepts exactly one closure per call. There is no
`--all`, no glob, and no multi-argument form. This friction is on purpose. A
bulk accept would let an LLM mark everything as reviewed without a review.
The workflow is:

1. `drift status` — see which closures drifted.
2. `drift status -vvv` — review the changes of every closure in one pass.
3. `drift accept <hash>` — accept one closure at a time, after a review.

The one-closure-at-a-time accept is the enforcement point. See
`principles.friction`.

## Decision tree (cheat sheet)

Drift is a deterministic signal. It reports that a hash changed. It does not
judge whether the change agrees with the spec. Use this table before an
accept:

| Event | Question | If yes | If no |
|---|---|---|---|
| `NODE_CHANGED` on a marker | Does the code still implement the spec? | Accept the closure. | Fix the code, then accept. |
| `NODE_CHANGED` on a spec | Does the spec still describe the code? | Accept the closure. | Fix the spec or the code, then accept. |
| `NODE_ADDED` | Must Drift track this node? | Accept the closure. | Delete the file or node, then accept. |
| `NODE_REMOVED` | Is the deletion intended? | Accept the closure. | Restore the file, then accept. |
| `EDGE_ADDED` | Is the new link intended? | Accept the closure. | Remove the link, then accept. |
| `EDGE_REMOVED` | Is the removal intended? | Accept the closure. | Restore the link, then accept. |
| `EDGE_BROKEN` | (always) | Fix the scan: add the spec, or remove the link. | — |

## Marker placement during a refactor

When you extract a helper or move code across a marker boundary, keep the
marker on the public entry-point function that the spec describes. A helper
stays outside the marker, unless the helper has its own spec and marker.
Drift is content-addressed: a marker reports a change to the bytes inside
its range. A refactor that moves code across a marker boundary makes a
`NODE_CHANGED` event, even when the behavior does not change. There is no
"this was only a refactor" mark. The reviewer confirms that the move did not
change the behavior, then accepts.

## Dry-run and change summaries

`drift init`, `drift accept`, `drift mark`, `drift rename`, and
`drift doctor` accept `--dry-run`. The dry-run prints the same change
summary as the real run (node hash changes shortened to eight characters,
edge add and remove), with a `Preview — no changes written` banner. It exits
with code 3, not 0, so an LLM consumer can tell a preview from a real
change. The real run prints the same summary without the banner and exits 0.
JSON mode holds a `preview: true` flag and a structured `summary` field. All
presenters shorten a hash to eight characters.

## Build gate

`make build` runs `drift check` before it reports that the build is done.
The build fails when any item is open. After each good build, Drift moves
the old binary to `bak/drift-<UTC-timestamp>` (gitignored). To roll back,
run `cp bak/drift-<ts> drift`.

## Self-hosting

Drift tracks its own specs and markers. `drift check` must pass before any
commit. This is a hard gate. The project is its own first test case: if
Drift cannot track itself, it cannot track anything.

## See also

- `drift skill` — the full guide for LLM agents.
- `AGENTS.md` — the agent workflow summary.
- `PLAN.md` — the design history for the closure model.
