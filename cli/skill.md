<!-- d~start(+cskilldoc, :cli.skill_no_bypass) -->
# Drift skill — guide for LLM agents

Drift keeps a Markdown spec and the code that implements it from disagreeing in
silence: every change to either side becomes a closure that a reviewer accepts.
A spec describes behavior in plain English. A marker
wraps the code that implements one spec. When the code, the spec, or the
link graph changes, Drift derives **closures**. The agent checks the
alignment before it accepts the closure.

## The model

- **Specs** — Markdown files (`*.drift.md`). The level-one heading is the
  module name. Each level-two section is one spec. Drift scans only the
  files that `main.drift.md` reaches through its `## Imports` section. See
  "Imports" below.
- **Markers** — declarations in code comments, one line above the code and
  one line below it. The start declaration has the form in the "Place
  markers" section. It links the specs of the marker.
- **Edges** — `marker → spec` (a link in the `start` declaration) or
  `spec → spec` (a spec link in the spec text).
- **Closures** — drift sets, one per seed. The unit of review. Each closure
  has an 8-character hash.

A spec and a marker are symmetric nodes in a directed graph. Both can drift.
Drift moves along the citer chain (cited → citer) to a fixed point. A marker
cannot be cited, so drift through a marker stops there. This is the one
difference between specs and markers.

## The review is the work

Drift exists so a human and an AI agree that the code still does what the spec
says. The unit of that agreement is the closure: a place where the code, the
spec, or the link between them moved. You review the closure, and only then do
you accept it.

1. **`drift status`** — list the open closures. Each one is a place where
   something moved, and each has an 8-character hash. A clean tree prints
   `Clean.`
2. **`drift status <hash> -vvv`** — read the closure: the diff, the seed, the
   content of the seed and its neighbours, and the question. Decide which side
   is wrong:
   - the *code* is wrong → fix the code
   - the *spec* is wrong → change the spec
   - the *link* is wrong → fix the link target
3. **`drift accept <hash> <token>`** — when the two sides agree, accept the
   closure. The token comes from the review, so the accept records that the
   closure was reviewed.

**Accept the foundation first.** `drift status` marks each closure `ready` or
`blocked: accept <hash> first`. A blocked closure adds a link into a node that
its prerequisite closure adds. Accept the prerequisite first, then review and
accept the blocked one. The order keeps the record valid at every step.

The review token is the record of the review. `drift status <hash> -vvv` prints it,
and `drift accept <hash> <token>` requires it. Drift trusts you to have read
the diff before you accept, and the whole value of the tool rests on that
trust: a closure accepted without a review hides the drift it was meant to
catch.

**Review one closure, then accept it, then the next.** Do not accept a
closure you have not read. Drift does not prescribe a workflow: a person in
the loop and a fully autonomous loop are both valid. A loop is a good way to
work, when each pass reads its closure first. A loop that accepts without a
review is the failure. A wrong example:

```powershell
# WRONG — no closure was reviewed:
for ($i=0; $i -lt 8; $i++) {
  $h = (drift status | Select-String 'Closure (\w{8})').Matches.Groups[1].Value
  drift accept $h
}
```

The good loop is the same shape with the review inside it: read the closure
with `drift status <hash> -vvv`, decide, fix the code or the spec if it is
wrong, then accept that one closure before the next pass.

**Review your own closures.** A closure from your own edit in this session
still needs a review of the diff before the accept. The question is not "did
I want this change". The question is "do the code, the tests, and the spec
still agree after it". A review of your own closures finds deleted link
targets, wrong counts, and spec-marker disagreements that a hash comparison
cannot see.

**`drift check` is the gate.** Exit 1 means unfinished work. Exit 0 needs
two things: every marker is linked, and no closure remains.

## Write specs

A spec is a level-two section of a Markdown spec file:

```markdown
# auth

## login

The login endpoint must reject an empty username or password with HTTP 400.
```

- The level-one heading is the module name. The entry file `main.drift.md`
  has the heading `main`.
- A spec ID is module-qualified: `auth.login`. The local ID (the section
  heading) has no dot.
- A spec can have any length, any language, and any notation. The scanner
  hashes the section text. A spec link adds only its label text to the hash,
  so a renamed link target does not change the hash of the linker.

### Imports: Drift scans only the reachable files

The scanner starts at `main.drift.md` and follows the links in its
`## Imports` section. Drift does **not scan** a spec file that
`main.drift.md` cannot reach. Its specs are invisible to `drift status`,
`drift inspect`, and `drift coverage`.

```markdown
# main

## Imports

- [auth](./auth.drift.md)
- [api](./api/api.drift.md)

## overview

A top-level spec in the "main" module.
```

Rules:

- A path is relative to the importing file. An import can nest. Drift
  removes a diamond import twice. An import cycle is an error.
- Each module name is unique in the import graph.
- `drift status` lists each unimported spec file, and `drift check` fails
  on it.
- When you add a module spec file, add its link to the `## Imports` section
  of `main.drift.md` in the same change. A baseline from before the import
  does not hold the specs of the new file. After the import, review and
  accept the `NODE_ADDED` closures.

<!-- d~start(+skill_architect_specs,
     d~      :writing.spec_writing,
     d~      :writing.spec_writing_style,
     d~      :writing.specs_are_consistent,
     d~      :writing.specs_describe_current_state,
     d~      :writing.glossary_convention,
     d~      :writing.labels_describe_content) -->
## Architect good specs

A good spec holds rigor and readability together. Pouring every rule into one
flat document is precise and unreadable at the same time.

**Layer from intent to implementation.** Organize specs in layers — goals and
principles at the top, domain concepts and contracts in the middle, module
behavior and implementation details at the bottom. Each layer is complete at
its own level of abstraction, so a reader stops at the layer that answers
their question and descends only for detail. Links point upward (implementation
cites contract, contract cites intent), forming a DAG.

**Split prose from requirements.** Inside one spec, open with prose that
states the problem, the chosen design, and the rejected alternative. Then
define any terms the reader needs. Then state the requirements exhaustively,
one checkable clause at a time. Prose carries the *why*; requirements carry
the *precision*.

**Keep specs consistent and acyclic.** Two specs that touch the same behavior
must say the same thing, and adjacent specs must have crisp boundaries so a
reader knows which one governs. Never repeat a rule across layers — cite the
authoritative spec in prose instead. If a back-reference seems necessary, the
model is wrong; fix the structure by extracting the shared rule into a higher
spec both cite, merging the two specs, or moving the rule upward.

**Describe the current state.** Write in the active voice and present tense.
A spec describes the system as it stands, not its history — do not write
"previously", "until now", or "used to". State the problem a rule solves as a
present property of the design.

**Use exact terms, descriptive IDs, and predictive labels.** One term names
one concept, defined once in the project's glossary or on first use. Replace
vague words ("a short while", "fast") with figures. Give specs and markers
descriptive, namespaced IDs (for example `+auth_login_handler` instead of
`+alh`, `:auth.session_expiry` instead of `:auth.exp`) — terse abbreviations
save a few characters and cost clarity on every review. Every heading and
lead-in must name the content it introduces, not an activity or a time.
<!-- d~end(+skill_architect_specs) -->

## Place markers

A marker wraps the code that implements a spec:

```go
// d~start(+auth_login, :cli.marker_example)
func login(w http.ResponseWriter, r *http.Request) {
    username := r.FormValue("username")
    password := r.FormValue("password")
    if username == "" || password == "" {
        http.Error(w, "missing credentials", http.StatusBadRequest)
        return
    }
    // ...
}
// d~end(+auth_login)
```

- A marker ID has no dot and uses lowercase: letters, digits, `_`, and `-`.
- A `start` declaration links one or more specs. A marker with no spec is an
  unlinked marker, so `drift check` fails until you link it.
- A comma separates the parameters. Whitespace has no meaning. A declaration
  with many parameters can span lines. Then every line has the sigil:

<!-- d~ignoreStart() -->
```go
// d~start(+auth_login,
// d~      :auth.login,
// d~      :auth.errors)
func login() { ... }
// d~end(+auth_login)
```
<!-- d~ignoreEnd() -->

- Markers can nest and overlap. On each line of a declaration inside a
  region, the scanner removes the text from the sigil to the end of the
  line. The inner declarations do not interfere.
- The comment style (`//`, `#`, `--`, `<!-- -->`, and others) is your
  choice. Drift reads the declaration in any text file.
- The text after the `)` of a declaration is ignored, so you can add a note
  on the same line.

### Ignore spans

Documentation about Drift (tutorials, reference pages, and this guide) shows
example declarations. Without protection, the scanner reads an example as a
real marker and makes a duplicate or a false marker. An ignore span stops
declaration detection in a region.

The example declarations in this guide are inside an ignore span, so Drift
does not read them as real markers. Open the span with `ignoreStart()` and
close it with `ignoreEnd()`, each with the sigil in front, in the comment
style of the file.

Drift does not scan the lines between `ignoreStart()` and its `ignoreEnd()`
for declarations. The two must be paired in one file, and nesting is not
allowed. See lines.ignore_spans.

### Marker placement (refactors)

<!-- d~start(+skillmp, :cli.skill_marker_placement) -->

When you move code or extract a helper:

- **Keep the marker on the public entry-point function** that the spec
  describes. If a spec describes `Validate`, the marker wraps `Validate`,
  not the helper that it calls.
- A helper stays outside the marker, unless the helper has its own spec and
  its own marker.
- A nested marker is possible, but it makes a noisy diff. Use one marker per
  spec.
- Drift is content-addressed. A marker reports a change to the bytes inside
  its range. A refactor that moves code across a marker boundary makes a
  NODE_CHANGED event, even when the behavior does not change. There is no
  "this was only a refactor" mark. The reviewer confirms that the move did
  not change the behavior, then accepts.

<!-- d~end(+skillmp) -->

## Link a marker to a spec

A link is a parameter of the `start` declaration:

<!-- d~ignoreStart() -->
```go
// d~start(+auth_login, :auth.login)
```
<!-- d~ignoreEnd() -->

- To link a marker to a second spec, add a `:module.spec` parameter.
- To remove a link, remove the parameter. `drift status` then shows an
  `EDGE_REMOVED` closure. Review it and accept it.
- A new marker and a new spec make `NODE_ADDED` closures. Review and accept
  them to set the baseline.

## Cite another spec

In the spec text, add a link to another spec:

```markdown
## login

The login endpoint must reject empty credentials.
See [hash_password](./auth.drift.md#hash_password) for the hashing rule.
```

- The link target is a relative path to the spec file and the local spec ID:
  `./auth.drift.md#hash_password`. A spec in the same file is
  `#hash_password`.
- Drift replaces a spec link with its label text before hashing. Only the
  label text counts.
- The first time you add a link, `drift status` derives a closure with an
  `EDGE_ADDED` event. Review it and run `drift accept <hash>`.
- A later change to the *cited* spec moves along the citer chain. Every
  transitively citing spec appears in the closure, plus every marker that
  links to those specs.

### No directed cycles

The spec link graph must stay acyclic. If A cites B and B cites A, directly
or through a chain, the graph is invalid. Drift checks the merged baseline +
scan graph, so a cycle that exists only in
the scan is caught at once. Every command that reads the graph (status, check,
inspect, tree) fails with exit 2 and a message that names the cycle:

```
edge graph contains a directed cycle: m.a → m.b → m.a
```

The guard exists because a cycle makes closure membership non-deterministic and
deadlocks every command that reads the graph.
- Two specs that cite each other in both directions read well, but they make
  this failure. LLM agents do it by default. This discipline works:
- Put the specs in layers. Let a link point in one direction only
  (implementation cites requirement, requirement cites intent).
- For a real back-reference, name the other spec in **plain text** in place
  of a link. The text stays readable and the graph stays acyclic.
- When the error appears, remove one link from the cycle in the spec text,
  then run `drift status` again. The tree is in sync again, with no work on
  the state. A baseline cycle comes only from old damage or from a hand
  edit of state.xml. To repair it, delete the bad `<edge .../>` line from
  `.drift/state.xml` by hand, then run the normal status → inspect → accept
  workflow.

## Closure derivation

When a node drifts, the closure algorithm runs:

1. **Seeds** — register the drift events (NODE_CHANGED, NODE_ADDED,
   NODE_REMOVED, EDGE_ADDED, EDGE_REMOVED, EDGE_BROKEN). Each event has a
   seed: the citer-side party of the change.
2. **One closure per seed** — walk from the seed over the incoming edges
   (the citer walk). The members are the seed and the transitive citers. A
   marker seed also includes its outgoing targets (the specs that it links
   to).
3. **Hash** — the first 8 hexadecimal characters of SHA1(sorted node IDs +
   sorted undirected edge keys). The hash is stable while the members do not
   change.
4. **Merge closures with the same hash** — rare. It makes one closure with
   the combined events.

Closures are strictly disjoint per seed. Two seeds make two closures, even
when they share non-seed citers.

## CLI command reference

| Command | Description |
|---|---|
| `drift init` | Create `.drift/`, a starter `main.drift.md`, and `drift.jsonc`. A new project passes `drift check`. |
| `drift status` | Show open closures, unlinked markers, orphan specs, and structural problems, one line each. Exit 0 when Drift can read the project. |
| `drift status <hash>` | Show one closure: nodes, edges, and the question. Add `-vv` for the diff, `-vvv` for the seed's neighbourhood and the review token, and `-vvvv` for every member. |
| `drift status --json` | JSON output (counts, closure nodes, edges, and events). |
| `drift check` | The gate. Exit 0 with `PASS`, or exit 1 with one line per reason. It also fails while coverage is below `coverage.target` in `drift.jsonc`. |
| `drift inspect` | List every module, spec, marker, and edge. |
| `drift inspect :module.spec` | Show one spec: its text, its markers, and its citers. |
| `drift inspect +marker` | Show one marker: its code and its specs. |
| `drift inspect path:line` | Show the markers that span a line (the start declaration, the region, or the end declaration), and their specs. |
| `drift coverage` | Read-only spec coverage report: the lines covered by marker ranges, the spec-enforced and unenforced counts, and the size of the spec layer. Exit 0 on a good run and 1 on an error. `--json` for build tools. |
| `drift mark file:start-end +marker :spec...` | Write the marker lines, with their links, around a range. The comment style comes from the file extension. |
| `drift rename <old> <new>` | Rename a module, a spec, or a marker. No content hash changes. |
| `drift accept <hash>` | Mark a closure as reviewed (the 1.x `reset`). |
| `drift skill` | Print this guide. |
| `drift docs [section]` | Print the user documentation, by section. `drift skill` is this guide; `drift docs` has more depth. |
| `drift help [command]` | Print the command reference, or one command. |
| `drift version` | Show the version. |

Global flags: `--json`, `--help`. Color is off when `NO_COLOR` is set, when
`options.noColor` is true, when `TERM` is `dumb`, or when the output is not a
terminal. There are no color flags.

## Drift events

Every closure holds one or more events:

| Event | Trigger |
|---|---|
| `NODE_CHANGED` | the baseline hash of a node differs from the scan hash |
| `NODE_ADDED` | a new node in the scan, not in the baseline |
| `NODE_REMOVED` | a baseline node is not in the scan |
| `EDGE_ADDED` | a new edge in the scan (a spec link, or a link in a `start` declaration) |
| `EDGE_REMOVED` | an edge in the baseline, not in the scan (a spec link or a marker link was removed) |
| `EDGE_BROKEN` | a scan edge whose target does not exist (a typo, or a deleted target) |

## Closure properties

- **Identity**: an 8-character hash of the sorted node IDs plus the sorted
  undirected edge keys. It is stable while the members do not change. It
  changes only when a node or an edge is added or removed.
- **Ephemeral**: a closure exists for one `drift status` run. Drift does not
  store it in state.xml.
- **One seed**: each closure has one seed (the citer-side party of the
  change). An accept syncs only the events of the seed. The state of a
  non-seed citer does not change.
- **Disjoint**: two seeds make two closures, even when they share non-seed
  citers. An accept of one closure never changes another.
- **A broken edge stays**: a closure with a broken-edge event survives an
  accept, because the event is a no-op. The user must fix the scan to clear
  the broken edge.

## Decision tree

<!-- d~start(+skilldt, :cli.skill_decision_tree) -->

Drift is a deterministic signal. It reports that a hash changed. It does not
judge whether the change agrees with the spec. Use this table to decide what
to fix before an accept.

For each event in the closure, ask the question and act:

| Event | Question | If yes | If no |
|---|---|---|---|
| `NODE_CHANGED` on a marker | Does the code still implement the spec? | Accept the closure. | Fix the code, then accept. |
| `NODE_CHANGED` on a spec | Does the spec still describe the code? | Accept the closure. | Fix the spec or the code, then accept. |
| `NODE_ADDED` | Must Drift track this node? | Accept the closure. | Delete the file or node, or link it, then accept. |
| `NODE_REMOVED` | Is the deletion intended? | Accept the closure. | Restore the file, then accept. |
| `EDGE_ADDED` | Is the new link intended? | Accept the closure. | Remove the link, then accept. |
| `EDGE_REMOVED` | Is the removal intended? | Accept the closure. | Restore the link, then accept. |
| `EDGE_BROKEN` | (always) | Fix the scan: add the spec, or remove the link. | — |

When two events share one closure (for example, the spec text changed and
the linked marker hash changed), the closure hash does not change. An accept
syncs the events of the seed, which includes both.

<!-- d~end(+skilldt) -->

## Verbosity and dry-run

Four verbosity levels: `-v` (the default), `-vv`, `-vvv`, and `-vvvv`. A
higher level adds detail, in text and in JSON.

- `drift status -v`: one line per item. `-vv`: the events of each closure.
  `-vvv`: the diff of every closure.
- `drift status <hash> -v`: the nodes, edges, and question. `-vv`: the diff of
  each changed node. `-vvv`: the content of the seed and its immediate
  neighbours, and the review token. `-vvvv`: the content of every member.
- `drift tree <ref>`: `-vv` adds the open closure hashes, `-vvv` the file and
  line.
- `drift inspect <ref> -v`: the graph, without content. `-vv`: the content of
  the item. `-vvv`: the content of its neighbors.
- `drift check -v`: one line per reason. `-vv`: the items behind each reason.

Every command accepts `--dry-run`. A command that reads (`status`, `check`,
`inspect`, `coverage`, `docs`, `help`, `skill`, `version`) ignores the flag
and keeps its normal exit code. So `drift check --dry-run` still fails on a
dirty tree. A command that writes (`init`, `accept`, `mark`, `rename`,
`doctor version-migrate`) prints what it would change, writes nothing, and
exits 3.

## Completion

Press Tab to complete a drift argument, so a prefix such as `2b` or `:core.`
fills in the exact token. Source the script for your shell once:

```sh
source <(drift completion bash)     # bash
source <(drift completion zsh)      # zsh
drift completion fish | source      # fish
drift completion powershell | Out-String | Invoke-Expression   # powershell
```

The shell calls `drift complete` and inserts the full token, so the tool's own
arguments stay exact and a script never sees a pattern.

## Output modes

Every command has three modes:

- **Plain** (the default in a pipe) — stable text, no ANSI.
- **Color** (the default in a terminal) — one fixed palette and syntax
  highlighting.
- **JSON** (`--json`) — structured output.

Use `--json` where you need structure to parse: `drift status --json` for
closure hashes, `drift inspect --json` for the inventory, and
`drift coverage --json` for coverage numbers in a build tool (raw counts
only). Do NOT use it by default for `drift status <hash>`. The
human-readable diff is the review artifact, and reading it is the review
step. If you parse the diff as JSON to skip the reading, you skip the review.

## Color

Drift has one fixed palette, readable on a white or a black terminal. It uses
only the standard ANSI colors: red for removed, broken, and failed; green for
added, clean, and passed; magenta for changed; and bold for references and
the next command. Color never carries meaning alone. Color is off when
`NO_COLOR` is set, when `options.noColor` is true in `drift.jsonc`, when
`TERM` is `dumb`, or when the output is not a terminal. There are no themes
and no color flags.

## The `.drift/` directory

- `state.xml` — the baseline (v4). The specs, markers, and edges. No
  resolutions table. Commit it to git.
- `baselines.bin` — a gob packfile of content snapshots. Commit it to git.
- `drift.jsonc` — the optional project settings, at the project root and not
  in `.drift/`: `options.noColor` and the `coverage` policy that
  `drift check` enforces. Commit it to git.
- `drift-session.lock` — the runtime lock for one CLI call. Do NOT commit it
  (gitignored).

## Ignore files

The scanner finds text files and scans them for markers. To keep a file out
of the scan (for example generated code or a vendored dependency), create a
`drift.ignore` file at the project root. Write one pattern per line. The
patterns use the `.gitignore` syntax.

## Line endings

Drift hashes the exact bytes. A CRLF-to-LF change rewrites many hashes at
once and makes `NODE_CHANGED` closures with no real change behind them. One
bad checkout usually makes about 20 such events. Pin the line endings of the
Drift-tracked files in `.gitattributes` at the project root:

```
*.drift.md text eol=lf
```

Pin the marker-bearing source files in the same way, by the rule of your
language. This matters most on a mixed team. A tool that a developer writes
on Linux and a second developer uses on Windows will churn without the pin.

## One closure per review

`drift accept <hash>` accepts exactly one closure per call. There is no
`--all`, no glob, and no multi-argument form. This is on purpose. The review
is the value of the tool, and a bulk accept would let an LLM mark everything
as reviewed without a review. The workflow is `drift status` → `drift status
<hash> -vvv` → `drift accept <hash> <token>`, one closure at a time.

## Edge cases

- **A 1.x project**: Drift does not read a `*.drift.xml` spec file or a
  `D! id=` marker line. The scan fails on an XML spec file and names
  `drift doctor version-migrate`. Run that command to convert the project.
- **Unpaired declarations**: a `start` with no matching `end` (or the other
  way around) is an error. The error names the file and the line.
- **Nested and overlapping markers**: allowed. Drift cuts each declaration
  line inside a region at the sigil before it hashes.
- **Deleted specs and markers**: Drift keeps them in the baseline with an
  empty scan hash and makes a NODE_REMOVED event. An accept removes them from
  the baseline.
- **Orphan specs and markers**: one-node closures. Accept them with
  `drift accept <hash>` like any other closure.
- **Broken edges**: EDGE_BROKEN events. Drift refuses a closure with only
  broken-edge events. Fix the scan: add the missing spec or remove the link.
  When the target matches exactly one known spec, the event line adds a
  `did you mean "module.localid"?` hint.
- **`drift accept` semantics**: it syncs the seed events of the closure into
  the baseline. On success it prints "Closure HASH resolved."
- **Exit codes**: `drift status` exits 0 when it can read the project, and 2
  on an error. `drift check` exits 0 when clean, 1 with one line per reason,
  and 2 on an error. `drift accept` exits 0 on success, 2 on a refused
  accept, and 3 on a dry-run preview. Exit 1 is for `drift check` only. Every
  usage or argument error is exit 2.

## Examples

```sh
# Start a new project.
drift init

# Mark the code: a start declaration with the specs above the code,
# and an end declaration below it.

# See what drifted.
drift status

# Review one closure.
drift status a3f7b2c1

# Accept the closure.
drift accept a3f7b2c1

# Use JSON for a program.
drift status --json

# See the spec coverage (read-only, exit 0 with no target).
drift coverage
drift coverage --json

# Enforce the coverage target from drift.jsonc (the build gate).
drift check
```

## Cookbook

Recipes for common agent tasks. A cookbook entry covers a periodic or a
large operation. The workflow sections above cover the daily per-closure
work.

<!-- d~start(+skillaudit, :cli.spec_audit_pattern) -->

### How to run a spec audit

`drift status` reports hash drift: a changed marker byte or a changed spec
hash. It does NOT check that the spec text still describes the code. To find
semantic drift that a hash cannot see, run a spec audit. An audit grades each
spec against its marker (or, for an intent spec, against its citers). Run an
audit now and then.

The pattern below needs a harness that can run subagents together. A person
can run the same phases one after another on parts of the spec list. For a
150-spec project, expect about 80% aligned, about 12% misaligned, about 4%
violated, and about 3% unclear. Use about 15 subagents with about 10 specs
each.

**Phase 0 — Build the audit index (one time).**

The harness builds a small index, so each subagent starts with the facts
instead of finding the link graph again.

```sh
# The full inventory of specs, markers, and edges.
drift inspect --json

# For each spec ID in the inventory, the closure structure (no content).
drift inspect :spec-id --json
```

From these two outputs, build an index with one entry per spec:

```json
{
  "spec_id": "diff.unified_format",
  "linked_marker": "dunif",
  "filepath": "internal/diff/diff.go",
  "line_range": "5-231",
  "cites": [],
  "cited_by": ["core.scan_coverage"],
  "group_id": "dunif"
}
```

For an unlinked spec, set `linked_marker`, `filepath`, and `line_range` to
null and set `group_id` to the spec ID. Specs that share a marker share a
`group_id` (the marker ID): read the code region one time and divide the
verdict across the specs. Give each subagent only the part of the index for
its specs.

**Phase 1 — Start the subagents (together).**

Divide the spec list across about 15 subagents with about 10 specs each. Give
each subagent its part of the index and this rubric:

- For each spec, get the content with `drift inspect :id --json`.
- List each requirement R1, R2, and so on with the RFC 2119 keywords (MUST,
  MUST NOT, SHOULD, MAY).
- For a spec WITH a marker: for each requirement, read the marker code and
  grade `aligned`, `misaligned`, or `unclear`. Cite `file:line` for each
  verdict.
- For a spec WITHOUT a marker (intent, glossary, or conceptual): check the
  internal consistency and spot-check that the citers hold the contract.
  Verdict `holds`, `violated`, or `unclear`.
- For specs that share a marker (the same `group_id`): read the code region
  ONCE, then divide the verdict across the specs.
- Return a JSON table (not prose). Each finding has `spec_id`, `overall`,
  `requirements` (a map from the R ID to `{verdict, evidence}`), and `notes`.
- Do NOT propose a fix. Diagnose only. A person reads the audit before any
  code change. The audit MUST NOT accept the closures that it opens by a
  spec-text edit or a marker move.

Rules for a subagent:

- Batch the `drift inspect` calls and the file reads: send several tool
  calls in one message.
- Use `--json` for every Drift call. The plain output is long.
- Do not find the facts again. The index holds the marker paths, the line
  ranges, and the links.

**Phase 2 — Combine the results (one time).**

After the subagents return, the harness runs one LLM pass over the JSON
verdict tables. The pass does four things:

- **Cross-spec contradictions**: compare the requirement text of each spec
  with the requirement text of every other spec. A subagent sees only its
  own part. The pass finds a contradiction across two parts (for example,
  one spec says "14 elements" and a cited spec says "18 elements").
- **Deduplicate**: group the findings that name the same code region or the
  same contradiction.
- **Triage by fix direction**:
  - A hard MUST violation → fix the code (or the spec, if the spec is wrong
    and the code is right).
  - Stale spec text (the spec is behind the code, with no hash drift) →
    update the spec text.
  - Marker placement (the marker wraps the wrong region) → move the marker,
    and keep its `start` declaration with it.
  - Unclear → set it for a person to read.

**After the fixes land, close the loop with the normal workflow.** Each fix
to the spec text or to the marker placement is a drift event: run
`drift status` for the new closures, `drift status <hash>` for a review, and
`drift accept <hash>` for the baseline. An audit does not replace
`drift status`. It runs next to it to find the semantic drift that a hash
cannot see.

<!-- d~end(+skillaudit) -->

## Patterns

Repeatable workflows for a project that uses Drift. Each pattern gives the
case, the numbered steps, the expected result, and the traps. Do not delete a
pattern when you add a new one.

**Capture rule.** When a session finds a general Drift workflow (an audit, a
migration, a setup, or a review loop), record it here. Name it, write it in
the pattern shape, and keep it short. The first pattern is the parallel spec
audit.

### Pattern: parallel spec audit

**When to use.** Periodic work on a mature Drift project (each month, or
after a large change). The hash drift is gone (`drift status` is clean), but
a spec may be stale: the text did not change while the code moved. A hash
comparison cannot see this. Only a reading can.

**Steps.**

1. **Inventory the closure graph (one time, cheap).** `drift inspect --json`
   gives every spec, marker, and edge. Group the specs into link components
   (specs that cite each other). Expect a few large groups and many single
   specs. Never divide a group across agents: a reader must see the whole
   group.
2. **Build the audit index (one time).** One entry per spec: the spec ID, the
   spec file, the linked marker with its `file:line` region, and the cites
   and cited-by lists. Specs that share a marker share the region: read it
   once and divide the verdicts. Give each subagent only its part.
3. **Read the groups together.** One subagent per group (about 10 to 25
   specs; group the single specs by code area, so a marker region is read one
   time). Each reader takes the RFC 2119 requirements of each spec and grades
   them against the marker region (`aligned`, `misaligned`, `unclear`, with
   `file:line` evidence). For a spec with no marker, the reader checks the
   internal consistency and the citers (`holds`, `violated`, `unclear`).
   Diagnose only. No fix and no Drift change.
4. **Combine the groups (one time).** One pass over the verdict tables:
   contradictions across groups (a reader cannot see another part), group the
   same findings, and set the fix direction (fix the code, the spec, the
   marker, or a person reads it).
5. **Close the loop.** Each accepted fix is a normal drift event:
   `drift status` → `drift status <hash>` → `drift accept <hash>`. Write the
   findings to a report file first. Fix nothing in line.

**Expected result.** On a 200-spec project: about 9 subagents in one wave,
about 80% aligned, and a few misaligned or stale specs. The stale class has a
hash that did not change while the code moved. `drift status` cannot see it.
It is the reason for the audit.

**Traps.**

- A group that is split across readers loses a cross-reference. Keep a group
  together, or split only a very large group by file area and let the combine
  pass find the cross-part contradiction.
- A reader that "just fixes it" loses the review trail. Write the findings,
  then fix through the normal per-closure workflow.
- A split by spec count in place of groups puts the specs of one group on
  different agents, so nobody reads the whole link context.
<!-- d~end(+cskilldoc) -->
