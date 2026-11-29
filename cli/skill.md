# Drift Skill — LLM Agent Guide

Drift is a spec-drift detection tool. Specs describe behavior in plain English. Markers wrap the code that implements each spec. When the code, the spec, or the citation graph changes, drift derives **closures** so the agent can verify alignment before resolving.

## Mental model

- **Specs** — `*.drift.xml` files with `<spec id="localid">` elements under `<main>` or `<module name="...">` roots. Only files reachable from `main.drift.xml` via `<import path="..."/>` are scanned — see "Imports" below.
- **Markers** — `// D! id=<shortcode> range-start` and `// D! id=<shortcode> range-end` comment pairs in code files, wrapping the lines that implement a spec.
- **Edges** — `marker → spec` (link, user-declared via `drift link`) or `spec → spec` (ref, auto-parsed from `<ref>` tags).
- **Closures** — per-seed drift sets. The unit of review. Each closure has an 8-character hash.

Specs and markers are symmetric nodes in a directed citation graph. Both can drift. Drift propagates along the citer chain (cited → citer), transitive to fixpoint. Markers cannot be cited, so drift through a marker stops there — the single retained asymmetry.

## The workflow (always follow this)

1. **`drift todo`** — see which closures drifted (each with an 8-character hash).
2. **`drift diff --all`** — the better starting point: review every closure in one pass. Use `drift diff <hash>` for a single closure.
3. **For each closure:** decide whether the *code* is wrong (fix the code), the *spec* is wrong (update the spec), or the *citation* is wrong (fix the `<ref>` target).
4. **`drift reset <hash>`** — resolve ONE closure at a time, only after reviewing it.

**NEVER batch-reset — the rule is one closure per REVIEW, not one invocation per command.** There is no `drift reset --all`, but there is also no scripted way to reset. Do not loop, script, or pipe `drift reset`. Do not collect closure hashes up front and resolve them in sequence. Each closure must be individually reviewed (read the diff) before its reset. What this looks like when done wrong:

```powershell
# WRONG — every invocation resets exactly one closure, no --all exists,
# and yet not one closure was reviewed:
for ($i=0; $i -lt 8; $i++) {
  $h = (drift todo | Select-String 'Closure (\w{8})').Matches.Groups[1].Value
  drift reset $h
}
```

A rate limit blocks the 4th reset within any 30-second window. That limit exists because agents have tried the above; treat hitting it as a signal to stop and actually review.

**Review your own closures.** A closure raised by your own edit in this same session still requires reading the diff before reset. The question is not "did I intend this change" but "are the code, the tests, and the spec still consistent with each other after it". Reviewing self-created closures is what catches deleted `<ref>` targets, contradicted counts, and spec-vs-marker disagreements that hash comparison alone cannot see.

**`drift todo` exit 1 means unfinished work.** Exit 0 requires both (a) all markers linked and (b) no closures derived.

## Writing specs

A spec is plain English inside an XML element:

```xml
<module name="auth">
<spec id="login">The login endpoint must reject empty username or password with HTTP 400.</spec>
</module>
```

- Spec IDs are module-qualified: `auth.login`. The local ID (after the dot) must NOT contain a dot.
- Specs can be any length, any language, any notation. The scanner hashes the spec text (with `<ref>` tags stripped before hashing — renaming a referenced spec ID does NOT invalidate the referrer's hash).

### Imports: only reachable files are scanned

The scanner starts at `main.drift.xml` and follows `<import path="..."/>` elements. A spec file that is not reachable from `main.drift.xml` is **not scanned at all** — its specs are invisible to `drift todo`, `drift list`, and `drift coverage`.

```xml
<main>
  <spec id="overview">Top-level spec, lives in module "main".</spec>
  <import path="./auth.drift.xml" />
  <import path="./api/api.drift.xml" />
</main>
```

Rules:

- Paths are relative to the importing file. Imports nest (an imported module file may import further files). Diamond imports are deduplicated; import cycles are errors.
- Each module name must be unique across the whole import graph.
- `drift todo` and `drift list` print one warning line per spec file that exists on disk but was not imported, with the exact `<import>` line to add. `drift todo --json` reports them under `unimported_spec_files`.
- If you create a new module spec file, add its `<import>` to `main.drift.xml` in the same change. A baseline taken before the import will not contain the file's specs — after importing, review and reset the resulting `NODE_ADDED` closures.

## Placing markers

Markers wrap the code that implements a spec:

```go
// D! id=auth_login range-start
func login(w http.ResponseWriter, r *http.Request) {
    username := r.FormValue("username")
    password := r.FormValue("password")
    if username == "" || password == "" {
        http.Error(w, "missing credentials", http.StatusBadRequest)
        return
    }
    // ...
}
// D! id=auth_login range-end
```

- Marker IDs (shortcodes) contain NO dot.
- Markers can be nested and overlapping — the scanner blank inner-marker declarations before hashing, so they don't interfere.
- Marker syntax (`//`, `#`, `--`, etc.) works in any comment style across any text file.

### Ignore-span directives

Documentation about drift (tutorials, reference docs, this very guide) often shows example marker syntax. Without protection, the scanner treats example markers as real markers — producing duplicates or false positives. Ignore-span directives suppress marker detection for a contiguous region:

The directive uses the `D!` prefix followed by `instruction=ignore-span-start` (open) or `instruction=ignore-span-end` (close). Lines between an open and its matching close are not scanned for markers. Directives must be properly paired; nesting is not allowed. See scanner.ignore_span.

### Marker placement (refactors)

<!-- D! id=skillmp range-start -->

When you extract helpers or move code across a marker boundary:

- **Keep the marker on the public entry-point function** that the spec describes. If a spec describes what `Validate` does, the marker wraps `Validate` — not the helpers it now calls.
- Helpers stay outside the marked range unless they warrant their own spec + marker.
- Nested markers are supported but produce noisier diffs and are not preferred — prefer one marker per spec.
- Drift is content-addressed. A marker reports changes to the bytes inside its range. Refactors that move code across a marker boundary without changing behavior still produce NODE_CHANGED events (intentional). There is no "this was just a refactor" annotation — the reviewer's job is to confirm the move didn't change semantics, then reset.

<!-- D! id=skillmp range-end -->

## Linking

`drift link <marker> <module.spec>` connects a marker to a spec.

```sh
drift link auth_login auth.login
```

What link writes — and nothing more:

- The `marker → spec` edge, appended to the existing baseline edges.
- The **new** marker's registration (baseline hash + content snapshot), if the marker is not yet tracked.

Link NEVER baselines spec content. A pending, un-reviewed edit to the target spec (or to any other spec) survives the link and still appears in `drift todo`. A newly linked spec therefore shows up as a `NODE_ADDED` closure — review it (`drift diff`) and reset it to establish the baseline.

Ordering rule: link the marker **before** editing the spec text it points at, or review and resolve the spec's pending closure first. Prefer `drift link --dry-run <marker> <spec>` first and read the change summary — it exits 3 and writes nothing.

## Citing other specs

Inside a `<spec>` element, add a ref to declare a spec-spec edge:

```xml
<spec id="login">The login endpoint must reject empty credentials.
See <ref spec="auth.hash_password">hash_password</ref> for the canonical hashing rule.</spec>
```

- Refs are stripped from spec content before hashing. Only the label text contributes to the hash.
- First time you add a ref, `drift todo` derives a closure with an `EDGE_ADDED` event. Review and `drift reset <hash>` to baseline it.
- Future changes to the *cited* spec propagate along the citer chain: every transitively-citing spec appears in the closure, plus every marker linked to those specs.

### No directed cycles

The spec-spec ref graph must stay acyclic. If A cites B and B cites A (directly or through a chain), the baseline edge graph becomes invalid. Behavior:

- While the cycle exists only in the SCAN (edge not yet baselined), `drift todo` still derives the `EDGE_ADDED` closure normally. But `drift reset <hash>` REFUSES to write it: the post-reset baseline graph must stay acyclic. The refusal reads:

```
reset refused: syncing this closure would create a directed cycle in the baseline (edge graph contains a directed cycle: m.a → m.b → m.a). Fix the scan instead: remove the <ref> from the spec text, then re-run drift todo.
```

  This guard exists because a cycle in the baseline graph deadlocks every mutating command (todo, reset, and list all validate the baseline before acting, and closures are derived from it).
- Cross-referencing two related specs in both directions reads like good technical writing but creates exactly this failure, and LLM agents do it by default. Discipline that works:
- Assign specs to layers and let refs point in one direction only (implementation cites requirement cites intent).
- For a genuine back-reference, name the other spec in **plain text** instead of a `<ref>` tag — readability is preserved and the graph stays acyclic.
- When the reset refusal appears, remove one ref from the cycle in the spec text, then re-run `drift todo`. The tree returns to sync without any state surgery. A baseline cycle can only exist through legacy corruption or hand-editing of state.xml; the recovery is to delete the offending `<edge .../>` line from `.drift/state.xml` by hand, then run the normal todo → diff → reset workflow.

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
| `drift init` | Initialize `.drift/` and a starter `main.drift.xml`. |
| `drift todo` | Derive closures; report drift. Exit 0 clean, 1 drift, 2 error. |
| `drift todo --json` | JSON output (closure hash, nodes, edges, events). |
| `drift list [--verbose]` | List specs, markers, edges, sync state. |
| `drift show <marker\|spec>` | Show full citation closure of a spec or marker — ancestors, descendants, linked markers, all edges, all content. Add `--no-content` for a graph overview without the content bytes. |
| `drift coverage` | Read-only spec coverage report: lines covered by marker ranges, spec-enforced vs unenforced, plus the size of the spec layer. Exits 0 on every successful run (drift status is `drift todo`'s job); exit 1 on error. `--json` for build tools. |
| `drift coverage --check` | Build gate: with `.drift/coverage.xml` configured, exits 1 while any path group is below its target. The file is optional, committed, hand-written: `<coverage><target lines="80"/><path pattern="cmd/" target="90"/></coverage>`. |
| `drift diff <hash>` | Show unified diffs for every node in the closure. |
| `drift diff --all` | Show diffs for all closures. |
| `drift link <marker> <module.spec>` | Create a link edge. |
| `drift unlink <marker> <module.spec>` | Remove a link edge. |
| `drift reset <hash>` | Resolve a closure. |
| `drift reset --dangerously-override-friction <hash>` | Resolve a closure, bypassing the rate-limit block (see cli.reset_friction_block). Intended for tests and CI. |
| `drift apply` | Patch drifted regions, then require a green build and test. Reads `drift.json` (`patcher`, `build`, `test`). A clean tree is a no-op. A red build or test resolves nothing. |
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
| `EDGE_ADDED` | new spec-spec edge in scan (link edges are user-curated) |
| `EDGE_REMOVED` | spec-spec edge in baseline but not scan |
| `EDGE_BROKEN` | scan edge whose To endpoint doesn't exist (typo, or target was deleted) |

## Closure properties

- **Identity**: 8-character hash of sorted node IDs + sorted undirected edge keys. Stable across drift-state changes within the same membership; changes only when nodes/edges are added or removed.
- **Ephemeral**: closures exist for the current `drift todo` run; not stored in state.xml.
- **Per-seed**: each closure has one seed (the citer-side party of the change). Reset syncs only the seed's events. Non-seed citers' state is untouched.
- **Strictly disjoint**: two seeds produce two closures, even when sharing non-seed citers. Resetting one closure never affects another.
- **Broken edges persist**: closures with broken-edge events survive reset (the broken edge event is a no-op on reset). The user must fix the scan to clear the broken edge.

## Decision tree

<!-- D! id=skilldt range-start -->

Drift is a deterministic signal — it reports that a hash changed but does not judge whether the change is semantically consistent with the spec. The decision tree is the rubric you (human or LLM) apply to decide what to fix before resetting.

For each event in the closure, ask the question in the right column and act:

| Event kind                | Question to ask                                                       | If yes                                   | If no                                              |
| ------------------------- | -------------------------------------------------------------------- | ---------------------------------------- | -------------------------------------------------- |
| `NODE_CHANGED` on marker  | Does the code still implement the spec?                              | Reset the closure                        | Fix the code so it does, then reset              |
| `NODE_CHANGED` on spec    | Does the spec still describe what the code does?                      | Reset the closure                        | Fix the spec text (or the code, whichever is wrong), then reset |
| `NODE_ADDED`              | Is this node supposed to be tracked here?                             | Reset the closure                        | Delete or relink the file/entity, then reset      |
| `NODE_REMOVED`            | Was this deletion intentional?                                       | Reset the closure                        | Restore the file, then reset                      |
| `EDGE_ADDED`              | Is the new ref intentional?                                          | Reset the closure                        | Remove the ref from the spec text, then reset     |
| `EDGE_REMOVED`            | Was the removal intentional?                                         | Reset the closure                        | Restore the ref in the spec text, then reset      |
| `EDGE_BROKEN`             | (always — drift can't auto-fix)                                       | Fix the scan: add the missing spec, or remove the ref | — |

When two events live in the same closure (e.g. spec text changed AND the linked marker hash changed), the closure's hash stays the same; reset syncs the seed's events, which includes both.

<!-- D! id=skilldt range-end -->

## Output modes

Every command supports three modes:

- **Plain** (default when piped) — stable text, no ANSI.
- **Color** (default in TTY) — themed ANSI + syntax highlighting.
- **JSON** (`--json`) — structured output.

JSON guidance for agents: use `--json` where you want structure to parse — `drift todo --json` for closure hashes, `drift list --json` for inventory, `drift coverage --json` for coverage numbers in build tools (raw counts only, no presentation fields). Do NOT default to it for `drift diff`: the human-readable unified diff is the review artifact, and reading it is the review step. Parsing the diff as JSON to skip reading it defeats the point.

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
- `coverage.xml` — optional project coverage policy (global + per-path targets; `drift coverage --check` enforces). Commit to git.
- `user-settings.xml` — per-user theme preference. Do NOT commit (gitignored).
- `state.lock` — runtime lock acquired by `fileio.Begin` for the duration of each CLI invocation. Do NOT commit (gitignored).
- `friction.json` — rate-limit telemetry: Unix-second timestamps of recent successful non-dry-run resets, used to block rapid batch dismissal (see cli.reset_friction_block). Do NOT commit (gitignored).

## Ignoring files

The scanner auto-detects text files and scans them for markers. To exclude files from scanning (e.g. generated code, vendored dependencies), create a `drift.ignore` file at the project root with one pattern per line. Patterns use `.gitignore` syntax.

## Line endings

All hashing is content-addressed — the exact bytes matter. A CRLF↔LF conversion rewrites many hashes at once and produces phantom `NODE_CHANGED` closures with no semantic change behind them (~20 phantom events from one bad checkout is typical). Pin line endings for drift-tracked files in `.gitattributes` at the project root:

```
*.drift.xml text eol=lf
```

Apply the same pinning to marker-bearing source files per your language's convention. This matters most on mixed teams — a tool developed on Linux and consumed on Windows will otherwise churn.

## Why no bulk reset?

`drift reset <hash>` accepts exactly ONE closure per invocation. There is no `--all`, no glob, no multi-arg form. This friction is the point: a bulk reset would let an LLM blindly mark everything as reviewed without actually reviewing the changes. The intended workflow is todo → diff --all → reset one closure at a time.

A runtime rate-limit layer additionally blocks the 4th reset within any 30-second window. The block enforces per-closure review pacing on top of the one-at-a-time structural rule. `--dangerously-override-friction` bypasses the block (emits a stderr squawk and a `warning` field in JSON output); the flag exists for tests and CI but is not advertised in the block's error message.

## Edge cases

- **`drift config theme` requires an initialized project**: since the no-read-side-effects change (v1.4.1), state commands — including `drift config` — fail with "project not initialized here. Run 'drift init' first." (exit 2) in a folder without `.drift/state.xml`. Previously `drift config` would create `.drift/` to store the preference; it no longer creates anything outside `drift init`. Initialize first, then set the theme.
- **Unpaired markers**: a `range-start` without a matching `range-end` (or vice versa) is an error. The scanner reports all unpaired markers at once.
- **Nested/overlapping ranges**: supported. Inner marker declarations are blanked before hashing.
- **Deleted specs/markers**: kept in baseline with empty scan hash → NODE_REMOVED event. Reset removes from baseline.
- **Orphan specs/markers**: 1-node closures. Resolved with `drift reset <hash>` like any other closure.
- **Broken refs**: EDGE_BROKEN events. Closures containing only broken-edge events are refused on reset — fix the scan (add the missing spec or remove the ref). When the ref target is an unqualified local id that matches exactly one known spec, the event line includes a `did you mean "module.localid"?` hint.
- **`drift reset` semantics**: syncs the closure's seed events to baseline. Prints "Closure HASH resolved. Baseline updated." on success.
- **Exit codes**: `drift todo` exits 0 clean (all linked + no closures), 1 drift/unlinked markers, 2 error. `drift diff` exits 0 always (read-only). `drift reset` exits 0 on success, 2 on friction block, 3 on dry-run preview. All commands: exit 1 for usage errors.

## Examples

```sh
# Initialize a new project.
drift init

# Place a marker in code, then link.
drift link auth_login auth.login

# Check what drifted.
drift todo

# Review a closure.
drift diff a3f7b2c1

# Resolve the closure.
drift reset a3f7b2c1

# Use JSON for programmatic consumption.
drift todo --json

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

<!-- D! id=skillaudit range-start -->

### How to run a spec audit

`drift todo` reports hash drift — when a marker's bytes or a spec's canonical hash changed. It does NOT verify that the spec text actually describes the code. To catch semantic drift that hash-based detection can't see, run a periodic spec audit: a parallel pass where each spec is graded against its linked marker (or, for unlinked specs, against its citers).

The pattern below assumes a coding harness that can spawn subagents in parallel. A single human can run the same phases serially against slices of the spec list. Expected yield for a 150-spec project: ~80% of specs aligned, ~12% misaligned, ~4% violated, ~3% unclear. Partition roughly 15 subagents at ~10 specs each.

**Phase 0 — Build the audit index (once).**

The harness builds a compact index so each subagent starts with ground truth in hand, instead of re-discovering the citation graph.

```sh
# Full inventory of specs, markers, edges.
drift list --json

# For each spec id in the inventory, get the closure structure (no content bytes).
drift show <spec-id> --no-content --json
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

- For each assigned spec, fetch content with `drift show <id> --json` (use `--no-content` first for structure, then the full version for content).
- List each requirement R1, R2, … with RFC 2119 keywords (MUST, MUST NOT, SHOULD, MAY).
- For specs WITH a linked marker: per requirement, read the marker code region and grade `aligned` / `misaligned` / `unclear`. Cite `file:line` for every verdict.
- For specs WITHOUT a marker (intent/glossary/conceptual): check internal consistency and spot-check that the contract is reflected in citers. Verdict `holds` / `violated` / `unclear`.
- For specs sharing a marker (same `group_id` in the index): audit the code region ONCE, then split the verdict across the specs.
- Return a structured JSON table (not prose). Each finding has: `spec_id`, `overall`, `requirements` (map of R-id to `{verdict, evidence}`), `notes`.
- Do NOT propose fixes. Diagnose only. The separation is deliberate — a human reviews the audit before any code changes, and the audit pass itself MUST NOT auto-resolve the drift closures it may open by editing spec text or relocating markers.

Efficiency rules for subagents:

- Batch `drift show` calls and file reads — send multiple tool calls in one message.
- Use `--json` for all drift invocations; plain text output is verbose.
- Don't re-discover ground truth — the index has marker paths, line ranges, and citations.

**Phase 2 — Synthesize (once).**

After all subagents return, the harness runs a synthesis LLM pass over the K JSON verdict tables. The synthesis does four things:

- **Cross-spec contradictions**: scan every spec's R-text against every other spec's R-text. The parallel agents only catch contradictions that happen to fall within one agent's slice; the synthesis pass catches cross-slice contradictions (e.g. one spec says "14 elements", a cited spec says "18 elements").
- **Deduplicate**: cluster findings that point at the same code region or the same contradiction.
- **Triage by fix direction**:
  - Hard MUST violation → fix the code (or update the spec if the spec is wrong and code is right).
  - Spec-text staleness (spec behind code, no hash drift) → update the spec text.
  - Marker placement (marker wraps wrong region) → relocate the marker, re-link.
  - Unclear → flag for human review.

**After fixes land, close the loop with drift's normal workflow.** Each fix to spec text or marker placement is itself a drift event: run `drift todo` to see the new closure(s), `drift diff <hash>` to review the change, `drift reset <hash>` to baseline it. The audit doesn't replace `drift todo`; it runs alongside it to catch semantic drift that hash-based detection can't see.

<!-- D! id=skillaudit range-end -->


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
after a large change wave). Hash drift was all resolved (`drift todo` clean)
but specs may still be semantically stale — text that never changed while the
code under it moved. Hash comparison cannot see this; only reading can.

**Steps.**

1. **Inventory the closure graph (once, cheap).** `drift list --json` gives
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
   todo` → `drift diff <hash>` → `drift reset <hash>`. Findings land in a
   report file first; nothing is fixed inline.

**Expected yield.** On a 200-spec project: ~9 subagents in one parallel wave;
typically ~80% aligned, with a handful of misaligned or stale-but-stable
specs — text whose hash never changed while the code moved. That last class
is invisible to `drift todo` and is the audit's whole reason to exist.

**Pitfalls.**

- Splitting a closure across walkers loses cross-references; keep closures
  whole, or split only the giant closure by file area and rely on synthesis
  for cross-slice contradictions.
- Letting walkers "just fix it" destroys the review trail; findings only,
  then fix through the normal per-closure workflow.
- Partitioning by spec count instead of closures spreads a closure's specs
  across agents, so nobody reads the whole citation context.
