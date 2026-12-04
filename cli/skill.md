# Drift Skill — LLM Agent Guide

Drift is a spec-drift detection tool. Specs describe behavior in plain English. Markers wrap the code that implements each spec. When the code, the spec, or the citation graph changes, drift derives **closures** so the agent can verify alignment before resolving.

## Mental model

- **Specs** — Markdown files (`*.drift.md`) with a level-one heading for the module name and one level-two section per spec. Only files reachable from `main.drift.md` through its `## Imports` section are scanned — see "Imports" below.
- **Markers** — declarations in code comments on the line above and below the code. The start declaration has the form that the "Placing markers" section shows, and it links the specs of the marker.
- **Edges** — `marker → spec` (a link in the `start` declaration of the marker) or `spec → spec` (a spec link in the spec text).
- **Closures** — per-seed drift sets. The unit of review. Each closure has an 8-character hash.

Specs and markers are symmetric nodes in a directed citation graph. Both can drift. Drift propagates along the citer chain (cited → citer), transitive to fixpoint. Markers cannot be cited, so drift through a marker stops there — the single retained asymmetry.

## The workflow (always follow this)

1. **`drift status`** — see which closures drifted (each with an 8-character hash), one line each.
2. **`drift status <hash>`** — review one closure: its members and the question.
3. **For each closure:** decide whether the *code* is wrong (fix the code), the *spec* is wrong (update the spec), or the *citation* is wrong (fix the link target).
4. **`drift accept <hash>`** — resolve ONE closure at a time, only after reviewing it.

**NEVER batch-accept — the rule is one closure per REVIEW, not one invocation per command.** There is no `drift accept --all`, but there is also no scripted way to accept. Do not loop, script, or pipe `drift accept`. Do not collect closure hashes up front and resolve them in sequence. Each closure must be individually reviewed (read the diff) before its accept. What this looks like when done wrong:

```powershell
# WRONG — every invocation accepts exactly one closure, no --all exists,
# and yet not one closure was reviewed:
for ($i=0; $i -lt 8; $i++) {
  $h = (drift status | Select-String 'Closure (\w{8})').Matches.Groups[1].Value
  drift accept $h
}
```

A rate limit blocks the 4th accept within any 30-second window. That limit exists because agents have tried the above; treat hitting it as a signal to stop and actually review.

**Review your own closures.** A closure raised by your own edit in this same session still requires reading the diff before accept. The question is not "did I intend this change" but "are the code, the tests, and the spec still consistent with each other after it". Reviewing self-created closures is what catches deleted link targets, contradicted counts, and spec-vs-marker disagreements that hash comparison alone cannot see.

**`drift check` is the gate.** Exit 1 means unfinished work. Exit 0 requires both (a) all markers linked and (b) no closures derived.

## Writing specs

A spec is a level-two section of a Markdown spec file:

```markdown
# auth

## login

The login endpoint must reject empty username or password with HTTP 400.
```

- The level-one heading is the module name. The entry file `main.drift.md` has the heading `main`.
- Spec IDs are module-qualified: `auth.login`. The local ID (the section heading) must not contain a dot.
- Specs can be any length, any language, any notation. The scanner hashes the section text. A spec link contributes only its label text to the hash, so renaming a linked spec ID does not change the linker's hash.

### Imports: only reachable files are scanned

The scanner starts at `main.drift.md` and follows the links in its `## Imports` section. A spec file that is not reachable from `main.drift.md` is **not scanned at all** — its specs are invisible to `drift status`, `drift inspect`, and `drift coverage`.

```markdown
# main

## Imports

- [auth](./auth.drift.md)
- [api](./api/api.drift.md)

## overview

Top-level spec, lives in module "main".
```

Rules:

- Paths are relative to the importing file. Imports nest (an imported module file may import further files). Diamond imports are deduplicated; import cycles are errors.
- Each module name must be unique across the whole import graph.
- `drift status` lists each unimported spec file, and `drift check` fails on it.
- If you create a new module spec file, add its link to the `## Imports` section of `main.drift.md` in the same change. A baseline taken before the import will not contain the file's specs — after importing, review and accept the resulting `NODE_ADDED` closures.

## Placing markers

Markers wrap the code that implements a spec:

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

- Marker IDs contain NO dot and are lowercase: letters, digits, `_`, and `-`.
- A `start` declaration links one or more specs. A marker with no spec is an unlinked marker, so `drift check` fails until you link it.
- Commas separate the parameters. Whitespace has no meaning. A declaration with many parameters can span lines, and then every line has the sigil:

<!-- d~ignoreStart() -->
```go
// d~start(+auth_login,
// d~      :auth.login,
// d~      :auth.errors)
func login() { ... }
// d~end(+auth_login)
```
<!-- d~ignoreEnd() -->

- Markers can be nested and overlapping. On every line that holds a declaration inside a region, the scanner drops the text from the sigil to the end of the line before hashing, so the inner declarations do not interfere.
- The comment style (`//`, `#`, `--`, `<!-- -->`, etc.) is yours. Drift reads the declaration in any text file.
- The text after the `)` of a declaration is ignored, so you can add a note on the same line.

### Ignore spans

Documentation about drift (tutorials, reference docs, this very guide) often shows example declarations. Without protection, the scanner treats an example as a real marker — producing duplicates or false positives. An ignore span suppresses declaration detection for a contiguous region:

The example declarations in this guide are inside an ignore span, so Drift does not read them as real markers. Open the span with `ignoreStart()` and close it with `ignoreEnd()`, each with the sigil in front, in the comment style of the file.

Lines between `ignoreStart()` and its matching `ignoreEnd()` are not scanned for declarations. The two must be paired in the same file, and nesting is not allowed. See lines.ignore_spans.

### Marker placement (refactors)

<!-- d~start(+skillmp, :cli.skill_marker_placement) -->

When you extract helpers or move code across a marker boundary:

- **Keep the marker on the public entry-point function** that the spec describes. If a spec describes what `Validate` does, the marker wraps `Validate` — not the helpers it now calls.
- Helpers stay outside the marked range unless they warrant their own spec + marker.
- Nested markers are supported but produce noisier diffs and are not preferred — prefer one marker per spec.
- Drift is content-addressed. A marker reports changes to the bytes inside its range. Refactors that move code across a marker boundary without changing behavior still produce NODE_CHANGED events (intentional). There is no "this was just a refactor" annotation — the reviewer's job is to confirm the move didn't change semantics, then accept.

<!-- d~end(+skillmp) -->

## Linking

A link is a parameter of the `start` declaration:

<!-- d~ignoreStart() -->
```go
// d~start(+auth_login, :auth.login)
```
<!-- d~ignoreEnd() -->

- To link a marker to a second spec, add a `:module.spec` parameter.
- To remove a link, remove the parameter. `drift status` then shows an `EDGE_REMOVED` closure. Review and accept it.
- A new marker and a new spec appear as `NODE_ADDED` closures. Review and accept them to establish the baseline.

## Citing other specs

Inside the spec text, add a link to another spec to declare a spec-spec edge:

```markdown
## login

The login endpoint must reject empty credentials.
See [hash_password](./auth.drift.md#hash_password) for the canonical hashing rule.
```

- The link target is a relative path to the spec file and the local spec ID: `./auth.drift.md#hash_password`. A spec in the same file is `#hash_password`.
- Spec links are replaced by their label text before hashing. Only the label text contributes to the hash.
- First time you add a link, `drift status` derives a closure with an `EDGE_ADDED` event. Review and `drift accept <hash>` to baseline it.
- Future changes to the *cited* spec propagate along the citer chain: every transitively-citing spec appears in the closure, plus every marker linked to those specs.

### No directed cycles

The spec-spec ref graph must stay acyclic. If A cites B and B cites A (directly or through a chain), the baseline edge graph becomes invalid. Behavior:

- While the cycle exists only in the SCAN (edge not yet baselined), `drift status` still derives the `EDGE_ADDED` closure normally. But `drift accept <hash>` REFUSES to write it: the post-accept baseline graph must stay acyclic. The refusal reads:

```
accept refused: syncing this closure would create a directed cycle in the baseline (edge graph contains a directed cycle: m.a → m.b → m.a). Fix the scan instead: remove the spec link from the spec text, then re-run drift status.
```

  This guard exists because a cycle in the baseline graph deadlocks every mutating command (status, accept, and inspect all validate the baseline before acting, and closures are derived from it).
- Cross-referencing two related specs in both directions reads like good technical writing but creates exactly this failure, and LLM agents do it by default. Discipline that works:
- Assign specs to layers and let refs point in one direction only (implementation cites requirement cites intent).
- For a genuine back-reference, name the other spec in **plain text** instead of a link — readability is preserved and the graph stays acyclic.
- When the accept refusal appears, remove one ref from the cycle in the spec text, then re-run `drift status`. The tree returns to sync without any state surgery. A baseline cycle can only exist through legacy corruption or hand-editing of state.xml; the recovery is to delete the offending `<edge .../>` line from `.drift/state.xml` by hand, then run the normal status → inspect → accept workflow.

## Closure derivation

When something drifts, the closure algorithm runs:

1. **Seeds** — register drift events (NODE_CHANGED, NODE_ADDED, NODE_REMOVED, EDGE_ADDED, EDGE_REMOVED, EDGE_BROKEN). Each event has a seed = the citer-side party of the change.
2. **Closure per seed** — BFS from the seed over incoming edges (citer walk). Closure membership = seed + transitive citers. Marker seeds additionally include their outgoing-edge targets (the specs they link to).
3. **Hash** — first 8 hex chars of SHA1(sorted node IDs + sorted undirected edge keys). Stable across drift-state changes.
4. **Merge same-hash closures** — rare; produces one closure with combined events.

Closures are strictly disjoint across seeds. Two seeds produce two closures, even if they share non-seed citers.

## CLI command reference

| Command | Description |
|---|---|
| `drift init` | Initialize `.drift/` and a starter `main.drift.md`. |
| `drift status` | Show open closures, unlinked markers, orphan specs, and structural problems, one line each. Exit 0 when the project is read. |
| `drift status <hash>` | Show one closure: members, the question, and the next command. |
| `drift status --json` | JSON output (counts, closure nodes, edges, and events). |
| `drift check` | The gate. Exit 0 with `PASS`, or exit 1 with one line per reason. |
| `drift inspect` | List every module, spec, marker, and edge. |
| `drift inspect :module.spec` | Show one spec: its text, its markers, its citers. |
| `drift inspect +marker` | Show one marker: its code and its specs. |
| `drift inspect path:line` | Show the markers that contain a line, and their specs. |
| `drift coverage` | Read-only spec coverage report: lines covered by marker ranges, spec-enforced vs unenforced, plus the size of the spec layer. Exits 0 on every successful run; exit 1 on error. `--json` for build tools. |
| `drift coverage --check` | Build gate: with `.drift/coverage.xml` configured, exits 1 while any path group is below its target. The file is optional, committed, hand-written: `<coverage><target lines="80"/><path pattern="cmd/" target="90"/></coverage>`. |
| `drift accept <hash>` | Resolve a closure. |
| `drift accept --dangerously-override-friction <hash>` | Resolve a closure, bypassing the rate-limit block (see cli.accept_friction_block). Intended for tests and CI. |
| `drift config theme <name>` | Set theme. |
| `drift skill` | Print this guide. |
| `drift help` | Print command reference. |
| `drift version` | Show version. |

Global flags: `--json`, `--no-color`, `--color={auto,always,never}`, `--help`.

## Drift events

Every closure contains one or more events:

| Event | Trigger |
|---|---|
| `NODE_CHANGED` | baseline node's hash differs from scan hash |
| `NODE_ADDED` | new node in scan, not in baseline |
| `NODE_REMOVED` | baseline node not in scan |
| `EDGE_ADDED` | new edge in scan (a spec link, or a link in a `start` declaration) |
| `EDGE_REMOVED` | edge in baseline but not in the scan (a spec link or a marker link was removed) |
| `EDGE_BROKEN` | scan edge whose To endpoint doesn't exist (typo, or target was deleted) |

## Closure properties

- **Identity**: 8-character hash of sorted node IDs + sorted undirected edge keys. Stable across drift-state changes within the same membership; changes only when nodes/edges are added or removed.
- **Ephemeral**: closures exist for the current `drift status` run; not stored in state.xml.
- **Per-seed**: each closure has one seed (the citer-side party of the change). Accept syncs only the seed's events. Non-seed citers' state is untouched.
- **Strictly disjoint**: two seeds produce two closures, even when sharing non-seed citers. Accepting one closure never affects another.
- **Broken edges persist**: closures with broken-edge events survive accept (the broken edge event is a no-op on accept). The user must fix the scan to clear the broken edge.

## Decision tree

<!-- d~start(+skilldt, :cli.skill_decision_tree) -->

Drift is a deterministic signal — it reports that a hash changed but does not judge whether the change is semantically consistent with the spec. The decision tree is the rubric you (human or LLM) apply to decide what to fix before accepting.

For each event in the closure, ask the question in the right column and act:

| Event kind                | Question to ask                                                       | If yes                                   | If no                                              |
| ------------------------- | -------------------------------------------------------------------- | ---------------------------------------- | -------------------------------------------------- |
| `NODE_CHANGED` on marker  | Does the code still implement the spec?                              | Accept the closure                        | Fix the code so it does, then accept              |
| `NODE_CHANGED` on spec    | Does the spec still describe what the code does?                      | Accept the closure                        | Fix the spec text (or the code, whichever is wrong), then accept |
| `NODE_ADDED`              | Is this node supposed to be tracked here?                             | Accept the closure                        | Delete or relink the file/entity, then accept      |
| `NODE_REMOVED`            | Was this deletion intentional?                                       | Accept the closure                        | Restore the file, then accept                      |
| `EDGE_ADDED`              | Is the new ref intentional?                                          | Accept the closure                        | Remove the ref from the spec text, then accept     |
| `EDGE_REMOVED`            | Was the removal intentional?                                         | Accept the closure                        | Restore the ref in the spec text, then accept      |
| `EDGE_BROKEN`             | (always — drift can't auto-fix)                                       | Fix the scan: add the missing spec, or remove the ref | — |

When two events live in the same closure (e.g. spec text changed AND the linked marker hash changed), the closure's hash stays the same; accept syncs the seed's events, which includes both.

<!-- d~end(+skilldt) -->

## Verbosity and dry-run

Three verbosity levels: `-v` (the default), `-vv`, and `-vvv`. A higher level adds detail, in text and in JSON.

- `drift status -v`: one line per item. `-vv`: the events of each closure. `-vvv`: the diff of every closure.
- `drift status <hash> -v`: the members and the question. `-vv`: the diff of each changed node. `-vvv`: the content of each member.
- `drift inspect <ref> -v`: the graph, without content. `-vv`: the content of the item. `-vvv`: the content of its neighbors.
- `drift check -v`: one line per reason. `-vv`: the items behind each reason.

Every command accepts `--dry-run`. A command that reads (`status`, `check`, `inspect`, `coverage`, `help`, `skill`, `version`) ignores the flag and keeps its normal exit code, so `drift check --dry-run` still fails on a dirty tree. A command that writes (`init`, `accept`, `config`, `doctor version-migrate`) prints what it would change, writes nothing, and exits 3.

## Output modes

Every command supports three modes:

- **Plain** (default when piped) — stable text, no ANSI.
- **Color** (default in TTY) — themed ANSI + syntax highlighting.
- **JSON** (`--json`) — structured output.

JSON guidance for agents: use `--json` where you want structure to parse — `drift status --json` for closure hashes, `drift inspect --json` for inventory, `drift coverage --json` for coverage numbers in build tools (raw counts only, no presentation fields). Do NOT default to it for `drift status <hash>`: the human-readable unified diff is the review artifact, and reading it is the review step. Parsing the diff as JSON to skip reading it defeats the point.

## Theming

Drift ships 12 built-in themes: `default`, `minimal`, `monochrome`, `high-contrast`, `dark`, `light`, `protanopia`, `solarized-dark`, `solarized-light`, `gruvbox`, `nord`, `dracula`.

Theme resolution uses a 3-level precedence:

1. `.drift/theme.xml` — project-level full override (all 18 elements). Committed to git.
2. `.drift/user-settings.xml` — per-user built-in theme name. Not committed (gitignored).
3. `default` — the fallback when neither file exists.

```sh
drift config theme gruvbox      # set theme preference
drift config theme              # show current theme
```

## The `.drift/` directory

- `state.xml` — baseline (v4). Specs, markers, edges. No resolutions table. Commit to git.
- `baselines.bin` — gob-encoded packfile of content-addressed baseline snapshots. Commit to git.
- `theme.xml` — project-level custom theme. Commit to git.
- `coverage.xml` — optional project coverage policy (global + per-path targets; `drift coverage --check` enforces). Commit to git. In a migrated project the policy is in `drift.jsonc` at the project root.
- `user-settings.xml` — per-user theme preference. Do NOT commit (gitignored).
- `drift-session.lock` — runtime lock acquired for the duration of each CLI invocation. Do NOT commit (gitignored).
- `friction.json` — rate-limit telemetry: Unix-second timestamps of recent successful non-dry-run accepts, used to block rapid batch dismissal (see cli.accept_friction_block). Do NOT commit (gitignored).

## Ignoring files

The scanner auto-detects text files and scans them for markers. To exclude files from scanning (e.g. generated code, vendored dependencies), create a `drift.ignore` file at the project root with one pattern per line. Patterns use `.gitignore` syntax.

## Line endings

All hashing is content-addressed — the exact bytes matter. A CRLF↔LF conversion rewrites many hashes at once and produces phantom `NODE_CHANGED` closures with no semantic change behind them (~20 phantom events from one bad checkout is typical). Pin line endings for drift-tracked files in `.gitattributes` at the project root:

```
*.drift.md text eol=lf
```

Apply the same pinning to marker-bearing source files per your language's convention. This matters most on mixed teams — a tool developed on Linux and consumed on Windows will otherwise churn.

## Why no bulk accept?

`drift accept <hash>` accepts exactly ONE closure per invocation. There is no `--all`, no glob, no multi-arg form. This friction is the point: a bulk accept would let an LLM blindly mark everything as reviewed without actually reviewing the changes. The intended workflow is todo → diff --all → accept one closure at a time.

A runtime rate-limit layer additionally blocks the 4th accept within any 30-second window. The block enforces per-closure review pacing on top of the one-at-a-time structural rule. `--dangerously-override-friction` bypasses the block (emits a stderr squawk and a `warning` field in JSON output); the flag exists for tests and CI but is not advertised in the block's error message.

## Edge cases

- **`drift config theme` requires an initialized project**: since the no-read-side-effects change (v1.4.1), state commands — including `drift config` — fail with "project not initialized here. Run 'drift init' first." (exit 2) in a folder without `.drift/state.xml`. Previously `drift config` would create `.drift/` to store the preference; it no longer creates anything outside `drift init`. Initialize first, then set the theme.
- **A 1.x project**: a `*.drift.xml` spec file or a `D! id=` marker line is not read. The scan fails on an XML spec file and names `drift doctor version-migrate`. Run that command to convert the project.
- **Unpaired declarations**: a `start` without a matching `end` (or vice versa) is an error. The error names the file and the line.
- **Nested/overlapping markers**: supported. Declaration lines inside a region are cut at the sigil before hashing.
- **Deleted specs/markers**: kept in baseline with empty scan hash → NODE_REMOVED event. Accept removes from baseline.
- **Orphan specs/markers**: 1-node closures. Accepted with `drift accept <hash>` like any other closure.
- **Broken edges**: EDGE_BROKEN events. Closures containing only broken-edge events are refused on accept — fix the scan (add the missing spec or remove the link). When the target matches exactly one known spec, the event line includes a `did you mean "module.localid"?` hint.
- **`drift accept` semantics**: syncs the closure's seed events to baseline. Prints "Closure HASH resolved. Baseline updated." on success.
- **Exit codes**: `drift status` exits 0 when it can read the project, and 2 on an error. `drift check` exits 0 clean, 1 with one line per reason, and 2 on an error. `drift accept` exits 0 on success, 2 on a friction block, and 3 on a dry-run preview. All commands: exit 1 for usage errors.

## Examples

```sh
# Initialize a new project.
drift init

# Place markers in code: a start declaration with the specs above the code,
# and an end declaration below it.

# Check what drifted.
drift status

# Review a closure.
drift status a3f7b2c1

# Resolve the closure.
drift accept a3f7b2c1

# Use JSON for programmatic consumption.
drift status --json

# Set theme.
drift config theme gruvbox

# Check spec coverage (read-only, exit 0 without a policy file).
drift coverage
drift coverage --json

# Enforce a coverage target (build-gate; requires .drift/coverage.xml).
drift coverage --check
```

## Cookbook

How-to recipes for common agent tasks. Cookbook entries cover periodic or large-scale operations; the main workflow sections above cover daily per-closure work.

<!-- d~start(+skillaudit, :cli.spec_audit_pattern) -->

### How to run a spec audit

`drift status` reports hash drift — when a marker's bytes or a spec's canonical hash changed. It does NOT verify that the spec text actually describes the code. To catch semantic drift that hash-based detection can't see, run a periodic spec audit: a parallel pass where each spec is graded against its linked marker (or, for unlinked specs, against its citers).

The pattern below assumes a coding harness that can spawn subagents in parallel. A single human can run the same phases serially against slices of the spec list. Expected yield for a 150-spec project: ~80% of specs aligned, ~12% misaligned, ~4% violated, ~3% unclear. Partition roughly 15 subagents at ~10 specs each.

**Phase 0 — Build the audit index (once).**

The harness builds a compact index so each subagent starts with ground truth in hand, instead of re-discovering the citation graph.

```sh
# Full inventory of specs, markers, edges.
drift inspect --json

# For each spec id in the inventory, get the closure structure (no content bytes).
drift inspect :spec-id --json
```

From these two outputs, build an index with one entry per spec. Example entry shape:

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

For unlinked specs, set `linked_marker`, `filepath`, and `line_range` to null and `group_id` to the spec_id itself. Specs sharing a marker share a `group_id` (the marker id) — audit the code region once, split the verdict across the specs. Pass each subagent only the slice of the index covering their assigned specs.

**Phase 1 — Spawn subagents (parallel).**

Partition the spec list across ~15 subagents at ~10 specs each. Each subagent receives its slice of the index plus this rubric:

- For each assigned spec, fetch content with `drift inspect :id --json`.
- List each requirement R1, R2, … with RFC 2119 keywords (MUST, MUST NOT, SHOULD, MAY).
- For specs WITH a linked marker: per requirement, read the marker code region and grade `aligned` / `misaligned` / `unclear`. Cite `file:line` for every verdict.
- For specs WITHOUT a marker (intent/glossary/conceptual): check internal consistency and spot-check that the contract is reflected in citers. Verdict `holds` / `violated` / `unclear`.
- For specs sharing a marker (same `group_id` in the index): audit the code region ONCE, then split the verdict across the specs.
- Return a structured JSON table (not prose). Each finding has: `spec_id`, `overall`, `requirements` (map of R-id to `{verdict, evidence}`), `notes`.
- Do NOT propose fixes. Diagnose only. The separation is deliberate — a human reviews the audit before any code changes, and the audit pass itself MUST NOT auto-resolve the drift closures it may open by editing spec text or relocating markers.

Efficiency rules for subagents:

- Batch `drift inspect` calls and file reads — send multiple tool calls in one message.
- Use `--json` for all drift invocations; plain text output is verbose.
- Don't re-discover ground truth — the index has marker paths, line ranges, and citations.

**Phase 2 — Synthesize (once).**

After all subagents return, the harness runs a synthesis LLM pass over the K JSON verdict tables. The synthesis does four things:

- **Cross-spec contradictions**: scan every spec's R-text against every other spec's R-text. The parallel agents only catch contradictions that happen to fall within one agent's slice; the synthesis pass catches cross-slice contradictions (e.g. one spec says "14 elements", a cited spec says "18 elements").
- **Deduplicate**: cluster findings that point at the same code region or the same contradiction.
- **Triage by fix direction**:
  - Hard MUST violation → fix the code (or update the spec if the spec is wrong and code is right).
  - Spec-text staleness (spec behind code, no hash drift) → update the spec text.
  - Marker placement (marker wraps wrong region) → relocate the marker, and keep its `start` declaration with it.
  - Unclear → flag for human review.

**After fixes land, close the loop with drift's normal workflow.** Each fix to spec text or marker placement is itself a drift event: run `drift status` to see the new closure(s), `drift status <hash>` to review the change, `drift accept <hash>` to baseline it. The audit doesn't replace `drift status`; it runs alongside it to catch semantic drift that hash-based detection can't see.

<!-- d~end(+skillaudit) -->


## Design patterns

Repeatable workflows for building with drift and using drift with LLM coding
agents. This section is the interim home for patterns; they graduate to the
drift book later. Each pattern: when to use, numbered steps, expected yield,
pitfalls. Do not delete existing patterns when adding new ones.

**Capture rule.** When a session discovers or successfully applies a
generalized drift workflow (an audit, a migration, an onboarding, a review
loop), record it here: name it, write it in the pattern shape above, keep it
short and procedural, one pattern per section. The first recorded pattern is
the parallelized spec audit, below.

### Pattern: parallelized spec audit

**When to use.** Periodic maintenance on a mature drift project (monthly, or
after a large change wave). Hash drift was all resolved (`drift status` clean)
but specs may still be semantically stale — text that never changed while the
code under it moved. Hash comparison cannot see this; only reading can.

**Steps.**

1. **Inventory the closure graph (once, cheap).** `drift inspect --json` gives
   every spec, marker, and edge. Run union-find over the edges to partition
   specs into citation-closure components (groups of specs that transitively
   cite each other). Expect a power-law: a few big closures, many singletons.
   Never split a closure across agents; a walker must see its whole closure.
2. **Build the audit index (once).** One entry per spec: spec id, spec file,
   linked marker with file:line region, cited-by/cites lists. Specs sharing a
   marker share the region — audit it once, split the verdicts. Pass each
   subagent only its slice of the index.
3. **Walk closures in parallel.** One subagent per bundle (target ~10-25
   specs, singletons bundled by code area so marker regions are read once).
   Each walker: extracts RFC 2119 requirements per spec, grades against the
   marker region (`aligned` / `misaligned` / `unclear` with file:line
   evidence) or, for no-marker conceptual specs, checks internal consistency
   and citers (`holds` / `violated` / `unclear`). Diagnose only — no fixes,
   no drift mutations.
4. **Synthesize across closures (once).** One pass over all verdict tables:
   cross-closure contradictions (the parallel walkers cannot see each
   other's slices), dedupe, triage by fix direction (fix code / fix spec /
   fix marker placement / human review).
5. **Close the loop.** Every accepted fix is a normal drift event: `drift
   todo` → `drift status <hash>` → `drift accept <hash>`. Findings land in a
   report file first; nothing is fixed inline.

**Expected yield.** On a 200-spec project: ~9 subagents in one parallel wave;
typically ~80% aligned, with a handful of misaligned or stale-but-stable
specs — text whose hash never changed while the code moved. That last class
is invisible to `drift status` and is the audit's whole reason to exist.

**Pitfalls.**

- Splitting a closure across walkers loses cross-references; keep closures
  whole, or split only the giant closure by file area and rely on synthesis
  for cross-slice contradictions.
- Letting walkers "just fix it" destroys the review trail; findings only,
  then fix through the normal per-closure workflow.
- Partitioning by spec count instead of closures spreads a closure's specs
  across agents, so nobody reads the whole citation context.
