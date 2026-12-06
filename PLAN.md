# PLAN.md — Accept, the baseline, and the closure DAG

This is a handoff document. It is written for a coding-agent LLM that has
**no prior context** on this work. Read it end to end before touching code.
It contains: the philosophy we settled on, the bugs we found, the reasoning
and tradeoffs, the decision, the plan, the current (red) tests, and a map of
the code. It deliberately contains more than a plan, because the plan only
makes sense with the reasoning behind it.

It supersedes the previous `PLAN.md` (shell completion and resolving the
principles/writing closures — both done). `PLAN_DRIFT_20.md` is the older 2.0
implementation plan; it is historical.

> **Before anything else:** run `drift skill` in this directory (the agent
> guide), and read `AGENTS.md`. Drift dogfoods itself; `drift check` is the
> build gate.

---

## 0. Status snapshot

- **Repo:** `Drift` (module `drift`, Go). Trunk is `main`. Version is `dev` on
  a plain build; releases are tags.
- **Done:** Finding 4 is fixed in `accept` and `rename`. `acceptClosureInner`
  saves the **accepted set** (baseline nodes + the closure's added nodes +
  accepted-edge endpoints), not the reconciled union; and `rename` saves the
  baseline, not the union. Specs `orch.accept_closure` and
  `cli.rename_command` state the rules. All tests are green and committed. See
  section 7.
  The **closure DAG has landed** (Phases A/E/F): `accept` enforces
  foundation-first order and refuses a link into a not-yet-accepted node
  (`checkAcceptOrder`); mutually waiting closures merge (`mergeDependentClosures`);
  the placeholder is gone; `drift status` marks each closure `ready` or
  `blocked`. Spec `core.acceptance_order` states the relation.
- **Done:** the display findings (section 4, Phase D): the structure views
  render the live scan, and the small bugs are fixed. See Phase D.
- **Still ahead:** the parked items (section 10) and marker coverage (target 80%).
- **The one-line problem (fixed in `accept`):** when you accepted one closure,
  drift wrote **unreviewed nodes** from other closures into
  `.drift/state.xml`, which later produced **phantom removal** closures.
  Underneath it is a missing definition of what a closure is and how closures
  order one another.

---

## 1. Drift in 60 seconds (minimum vocabulary)

- **Spec** — a section of a `*.drift.md` file. **Marker** — a declaration in a
  code comment that links code to one or more specs.
- **Edge** — `marker → spec` (a *link edge*) or `spec → spec` (a *ref edge*,
  a citation written in spec prose).
- **Baseline** — the last accepted state. Persisted in `.drift/state.xml`
  (v4) plus content snapshots in `.drift/baselines.bin`. This is **memory**.
- **Scan** — what the files say *right now*, computed fresh on every command.
  This is **reality**.
- **Closure** — a set of drift events grouped by their *seed*, the unit of
  review. Has an 8-hex hash.
- **Seed / citer / cited** — an edge `From → To` means `From` cites `To`.
  `To` is *cited*; `From` is a *citer*. Closures grow from a seed **toward
  citers** (the dependents).
- **Accept** — apply one closure's events to the baseline. `accept <hash>
  <token>`; the token is printed by `status <hash> -vvv`.
- **Review token** — a checksum of the closure; required to accept, plus a
  500ms minimum delay after the review. See `cli.accept_review_gate`.
- **Reconciled union** — the in-memory merge of the baseline node set and the
  scan node set, used by the closure engine. See section 5.

The loop: `drift status` → `drift status <hash> -vvv` (read the diff) →
`drift accept <hash> <token>`. One closure per review. No bulk accept.

---

## 2. The intent — the philosophy we settled on

This is the part that decides everything else. If you keep only one idea, keep
this:

> **Drift is a reconciliation ledger for intent. It always shows the current
> reality. The baseline is memory. The open items (closures) are reality too —
> they are real work that still needs a decision.**

Explanations that follow from it:

1. **The scan is the truth.** Every command that shows what *is* reads the
   scan. The baseline never appears as structure; it appears only as the far
   side of a labelled diff, or as the subject of an open difference.
2. **The open items are real.** A pending deletion is not noise; it is a real
   unreconciled fact. So a deleted node can appear (flagged), because it is the
   subject of an open removal. Memory may appear **as the subject of an open
   difference**, never as the structure.
3. **The review is the point.** The tool exists so a human and an AI agree the
   code still does what the spec says. A tool that hides reality, or that
   over-applies a review, defeats itself.
4. **State the goal, not the guard.** Guards (the rate limit, the review delay)
   are backstops. The guide states the review, not the guards. See
   `principles.state_the_goal`.
5. **Closures form a DAG with a natural order.** Not all closures are
   independent. A link depends on its far end, so a closure that adds a link
   depends on the closure that adds the far-end node. This gives a
   foundation-first review order (section 6).

The two workstreams below are consequences of (1), (2), and (5):

- **A (correctness):** accept and rename must write only the accepted set, not
  the reconciled union. This is Finding 4.
- **B (display):** `inspect`, `tree`, and `status <hash>` must show the live
  graph, not the baseline graph. This is Findings 1–3.

---

## 3. The bug — Finding 4 (breaking)

### What happens

`accept <hash>` saves the **reconciled union** (baseline nodes + every node in
the scan) as the new baseline, instead of only the accepted closure's effects.
So every currently-present *unreviewed* node is written to `.drift/state.xml`
with the sentinel `hash=""`. Later, if that unreviewed addition is abandoned
(removed from the scan), drift reports a **removal of something that was never
added** — a phantom closure — and the gate fails on phantom work.

### Reproduction (one command per line)

```sh
mkdir -p /tmp/f4 && cd /tmp/f4
printf '# main\n\n## Imports\n\n- [m](./m.drift.md)\n' > main.drift.md
printf '# m\n\n## a\n\nAlpha spec.\n\n## b\n\nBravo spec.\n' > m.drift.md
printf 'package main\n\n// d~start(+ma, :m.a)\nfunc a() {}\n// d~end(+ma)\n\n// d~start(+mb, :m.b)\nfunc b() {}\n// d~end(+mb)\n' > main.go
drift init
# accept the baseline so the tree is clean
for h in $(drift status | awk '/^[0-9a-f][0-9a-f]*  /{print $1}'); do t=$(drift status $h -vvv | sed -n "s/.*drift accept $h \([0-9a-f]*-[0-9a-f]*\).*/\1/p" | head -1); sleep 0.6; drift accept --dangerously-override-friction $h "$t" >/dev/null; done
drift status                       # Clean. 2 specs, 2 markers, 2 edges.
# two unrelated changes: edit :m.a, and add a new spec :m.c with marker +mc
sed -i 's/Alpha spec./Alpha spec changed./' m.drift.md
printf '\n## c\n\nCharlie spec.\n' >> m.drift.md
printf '\n// d~start(+mc, :m.c)\nfunc c() {}\n// d~end(+mc)\n' >> main.go
drift status                       # 2 open closures: :m.c added, :m.a changed
# accept ONLY the :m.a closure
h=$(drift status | awk '/:m.a /{print $1; exit}')
t=$(drift status $h -vvv | sed -n "s/.*drift accept $h \([0-9a-f]*-[0-9a-f]*\).*/\1/p" | head -1)
sleep 1
drift accept --dangerously-override-friction $h "$t"
#   -> printed: added m.c ; added mc      <-- never reviewed
grep -E 'id="m.c"|id="mc"' .drift/state.xml
#   -> <spec id="m.c" hash="">  <marker id="mc" hash="">   <-- written to the record
# abandon the addition
sed -i '/^## c$/d; /^Charlie spec\.$/d' m.drift.md
sed -i '/d~start(+mc/,/d~end(+mc)/d' main.go
drift status
#   ACTUAL:   2 open closures: spec removed :m.c ; marker removed +mc   (PHANTOM)
#   EXPECTED: Clean. (c was never accepted and is now gone)
drift check                        # FAIL on phantom work
```

### Root cause (the exact code)

`orchestrator/orchestrator.go`, `acceptClosureInner`:

```go
afterState := statestore.State{
    Specs:   evaluated.Specs,    // <- the reconciled union
    Markers: evaluated.Markers,  // <- the reconciled union
    Edges:   evaluated.Edges,    // <- baseline + accepted edge events
}
```

`evaluated` comes from `core.evaluateAcceptClosureAction`, which returns
`Specs: specsFromMutableMap(specsByID)` where `specsByID` is the reconciled
union built by `reconcileSpecs`/`reconcileMarkers`. Those set `Hash=""` for a
scan-only node (a pending addition) and `Deleted=true` for a baseline-only node
(a pending removal). So the union is the right **engine input** but the wrong
**save set**.

- Events are scoped correctly (only the target closure's events are applied).
- Edges are scoped correctly (only the target closure's edge events are saved).
- **Nodes are not scoped**: every scan node is saved.

### The same bug in `rename`

`cli/commands/rename.go`, `renameState`, builds the saved state from
`state.Specs/Markers/Edges` (the same union) and saves it. So `rename` also
writes unreviewed nodes into the baseline. Verified:

```sh
# with an unaccepted new spec :m.d + marker +cd present:
drift rename :m.a :m.z
grep -E 'id="m.d"|id="cd"' .drift/state.xml   # both present with hash=""
```

### Why it is breaking (and what it is not)

- It **is** breaking: it writes unreviewed nodes into the record and fabricates
  work. It is node-only (edges do not leak).
- It is **self-healing**: accepting the phantom removals returns the tree to
  clean. It does not lose or corrupt *accepted* data.
- `Deleted` is not persisted (no XML attribute), so the reconciliation flag is
  not the problem.

`--dangerously-override-friction` and the `sleep` in the repro are only there
to avoid the rate limit and the 500ms review delay; they do not affect the bug.

### Status

Both halves are **fixed**: `acceptClosureInner` narrows the saved state to the
accepted set (new helper `acceptedNodeIDs`), and `rename` saves the baseline
instead of the union. The fixes are deliberately **bounded**: the `accept` one
keeps the placeholder for a still-pending accepted-edge endpoint, because the
closure-DAG decision (sections 5–6) has not landed yet. When the DAG lands,
that placeholder disappears and `acceptedNodeIDs` simplifies to
"baseline + NODE_ADDED".

---

## 4. The other findings (display, lower priority)

These are not state-corrupting, but they break the documented contract and the
"show reality" intent. They are Finding 1–3 and 5 from the discussion.

**Finding 1 — `inspect` renders two graphs in one table.**
`inspect` reads live marker edges (`markersOfSpec` uses `state.LinkEdges`) but
**baseline** ref edges and counts (`cites`/`citedBy` and the `Edges:` block use
`state.Edges`). On a dirty tree, `:m.d` shows its live marker `+md` in the
marker column while the `Edges:` block omits `+md → :m.d` and still lists a
removed edge. The header count is the baseline count, not reality.

**Finding 2 — `tree :ref` contradicts `status <hash>`.**
`tree :spec|:module` uses `state.Edges` (baseline); `tree <hash>` uses the
closure's edges. So `drift tree :m.d` prints `1 node, 0 edges` for a spec that
has a live linked marker, while `drift status <that closure>` shows
`+md -> :m.d`.

**Finding 3 — `status <hash>` hides an edge the accept applies.**
The single-closure `Edges:` block keeps only edges whose **both ends are
members**. An `EDGE_ADDED` to a *cited* node (not a citer) is filtered out, so
the review can omit the very edge the accept writes. The event is visible only
in `drift status -vv` (all closures).
*Engineering note (LLM should check):* widening `Closure.Edges` itself to
include non-member endpoints may change 8-char closure hashes (`closureHash`
hashes `Closure.Edges`), pull non-members into `core.Neighbourhood` (`-vvv`),
and diverge from `tree <hash>`. Check whether the cleaner path is to keep
`Closure.Edges` scoped to closure members and have `status <hash>` render the
closure's `Events` (added/removed/broken edges and node changes) in Plain,
Color, and JSON.

**Finding 5 — small display bugs.** `inspect` prints an empty module `:` when a
deleted spec is present, and a deleted marker prints `[unlinked] [deleted]`
while a new marker can share its old line numbers.
*Engineering note (LLM should check):* the empty `:` module may come from
`statestore/pin_file.go` (`FileStateStore.Load`), which does not store or
populate `Spec.Module`, leaving `Module == ""` on baseline-only (`Deleted`)
specs in `reconcileSpecs` (which would also hide deleted specs from
`inspect :module` and `tree :module`). And `[unlinked]` on deleted markers in
Plain may just be a missing `&& !m.Deleted` check in `cli/output/plain.go`
(compare `cli/output/json.go`, which already checks `!m.Deleted`). Verify both
in code before fixing.

**The contracts already say "reality".** `drift help inspect` says "List
**every** module, spec, marker, and edge"; the menu says "List everything";
`cli.inspect_command` says "**every** spec (… the specs it cites …), then
**every** marker …, then **every** edge." So this is a contract violation, not
a preference. `tree_command` says a spec's children are "the nodes that cite
it" — also violated on a dirty tree.

---

## 5. The model discussion (reasoned, for the record)

### World vs record

- **World** = the scan = the files now.
- **Record** = the baseline = the last accepted state = memory.
- **Open items** = closures = the real, unresolved differences.

The question each command answers: **which view of reality am I showing?**
Not "which tree." A clean tree and a dirty tree are the same code path; only
the values differ. The baseline must never be rendered as structure.

### The reconciled union and the empty-hash sentinel

`reconcileSpecs`/`reconcileMarkers` merge baseline and scan by ID:

- in both → baseline hash, live location;
- scan-only → `Hash=""` (sentinel), not deleted;
- baseline-only → baseline hash, `Deleted=true`.

The engine needs this union (to derive `NODE_ADDED`, `NODE_REMOVED`,
`NODE_CHANGED`). `core.evaluateTodoAction` returns `Edges: ctx.Edges` (the
**baseline** edges) — that is the mix behind Findings 1–2.

### The placeholder

An accepted `EDGE_ADDED` needs both endpoints in the baseline. If the far end
is itself a pending addition, the baseline needs that node. Today the union
save leaves it there as a placeholder (`hash=""`). The placeholder carries no
information of its own — it means only "present so an accepted edge resolves."
It is a consequence of a design choice, and it is why an empty hash can be
legitimate.

### The closure definition gap

We do not have a clear *semantic* definition of a closure — only a mechanical
one (seed, BFS up citers, merge same-hash, sort). Open questions:

- Is a closure one seed or a set (it is sometimes several)?
- A closure **contains nodes** (the review surface) and **carries events** (the
  things an accept applies). `status <hash>` shows nodes; `accept` applies only
  the **seed** events. The word means two things.
- Propagation goes **toward citers** (dependents), an asymmetry not stated.
- An edge and the node it points at can fall into **different closures**.

### Option 3 and the closure DAG

To remove the placeholder, refuse to accept a closure whose added link points
at a node that is not yet in the baseline, and tell the user which closure to
accept first. This introduces a **closure-to-closure precedence relation**:

> `closure(From)` must be accepted after `closure(To)` for an added link
> `From → To` whose `To` is a pending addition.

Analysis:

- The precedence follows the citation edges. Drift already rejects a directed
  cycle in the citation graph (`core.DetectEdgeCycle`). A subgraph of a DAG is
  a DAG, so the precedence graph is a DAG: **no deadlock**, and a valid order
  exists.
- The order is **foundations first**: a cited node is accepted before its
  citer. Extremities (leaves of the citation graph) go first, and acceptance
  climbs toward the top-level specs. This matches the review view, because the
  closure of a foundation already pulls in its citers.
- It is a **partial order**, not a total order: closures not connected by a
  pending link stay independent.
- **Merged closures caveat (important — LLM must verify):** the node→closure
  map is not injective when closures merge (same hash). A quotient of a DAG
  can cycle, and a quick check on the standard 2-spec fixture (`:m.a` cites
  `:m.b`, marker `+ca` links both `:m.a` and `:m.b`, all newly added) suggests
  it **does** deadlock under naive merging: `:m.b` and `+ca` share the 3-node
  review set `{:m.b, :m.a, +ca}` and merge into one closure (carrying
  `+ca → :m.a`), while `:m.a` stays in a second closure (carrying
  `:m.a → :m.b`), so each closure waits on the other's node. In plain terms,
  merging glued the bottom rung (`:m.b`) to the top rung (`+ca`) across the
  unmerged middle rung (`:m.a`). Suggested paths for the LLM to check:
  (a) restrict marker-into-spec merging so a marker seed only merges with a
  spec seed when nothing unmerged sits between them (e.g. every spec the marker
  links to is either in the baseline or a seed of that same closure — keeping
  the 1-spec + 1-marker single-accept case `TestStatus_MergedSeeds` working);
  or (b) merge mutually-dependent closures into one combined closure. Verify
  both against existing tests and specs before choosing.
- **Removals** (`NODE_REMOVED` / `EDGE_REMOVED`): check whether removals need
  any precedence rule at all. Accepting `NODE_REMOVED` already deletes the
  node and drops touching baseline edges without placeholders (see
  `TestOrchestrator_AcceptClosure_SpecRemoved_DropsInboundEdges`), and any
  live link left behind surfaces as `EDGE_BROKEN`. Verify whether precedence
  only needs to apply to `EDGE_ADDED`.
- **Markers:** a marker's link edge makes `closure(marker)` depend on
  `closure(spec)` — spec accepted before marker (when not merged into one
  1-spec + 1-marker closure). Likely correct (intent before implementation),
  but should be stated.

### The tradeoff

| | Any accept order | Baseline | Phantom nodes |
|---|---|---|---|
| Placeholder (today) | yes | may hold placeholders (`hash=""`) | yes |
| Closure DAG (proposed) | constrained order | only accepted nodes/edges | no |

The current specs claim closures are "independently acceptable"
(`core/core.go`, `core/core.drift.md`). Adopting the DAG **replaces** that with
a partial order. This is intentional.

---

## 6. The decision

1. **Adopt the closure DAG.** Closures are nodes in a precedence DAG derived
   from pending links. Foundation-first acceptance. Replace the
   "independently acceptable" property with this partial order.
2. **Remove the placeholder.** An accept that would add a link to a node not in
   the baseline is **refused** with the prerequisite closure named. The
   baseline then holds only accepted nodes and accepted links.
3. **Fix the save set** in `accept` and `rename`: save the accepted set, not
   the reconciled union.
4. **All display commands show the scan.** `inspect`, ref-rooted `tree`, and
   `status <hash>` (including edges to non-members) show reality. The baseline
   is engine-only.
5. **Writers read the record.** `accept` and `rename` operate on the baseline.

---

## 7. The plan (red before green)

Do the phases in order. Each behavior change starts with a failing test at the
integration level (`cli.RunWithRender` or the orchestrator), then the fix, then
unit tests for boundaries. Keep `drift check` green at each commit (which means
resolving the drift closures the changes create).

*Engineering note on phase order (LLM should check):* `AGENTS.md` ("One change,
one unit") and `writing.specs_describe_current_state` require specs to match the
code in the same commit. Rather than landing all of Phase A's specs ahead of the
code (which would temporarily describe unbuilt behavior), consider folding each
spec update into the commit that implements its behavior — e.g. land Phase D
(with its spec updates) as one self-contained unit, then land the Closure-DAG
specs + code + UX (Phases A, E, F) together so every commit stays truthful.

### Already done — the `accept` save set (the core of Finding 4)

`acceptClosureInner` now saves the **accepted set** instead of the reconciled
union: the baseline nodes, plus the closure's `NODE_ADDED` nodes, plus the
endpoints of its `EDGE_ADDED` edges (a still-pending far end stays as a
placeholder so the edge resolves). New helper `acceptedNodeIDs`. The spec
`orch.accept_closure` states the rule. The three former red tests are green.

This is a **bounded** fix: it keeps the placeholder for the accepted-edge
endpoint case, because the closure-DAG decision has not landed yet. Phase F
below replaces that placeholder with a refusal; `acceptedNodeIDs` then
simplifies to "baseline + NODE_ADDED".

### Phase A — Specs (no code yet)

- **Closure definition.** Add a semantic definition to `core.provenance_closure`
  and `model.provenance`: a closure is *the nodes whose correctness depends on
  one change*, seeded by an event, grown toward citers; it **contains nodes**
  (the review surface) and **carries events** (what an accept applies); an
  accept applies exactly its seed events.
- **Precedence relation.** New spec (suggest `core.acceptance_order`): the
  foundation-first relation above; state that it is a DAG derived from pending
  links; state the refusal.
- **Save-set rule.** State in `orch.accept_closure` (and `cli.rename_command`)
  that the saved state is the **accepted set** — baseline plus the resolved
  closure's events — never the reconciled union.
- **Live-display rule.** State in `cli.inspect_command`, `cli.tree_command`,
  `cli.status_and_check` that structure comes from the scan.
- Update the "independently acceptable" text in `core/core.drift.md`.

### Phase B — Fix `accept` (Finding 4) — DONE

Implemented as in "Already done" above. The one sub-item that remains is the
**precedence refusal** (an accepted `EDGE_ADDED` whose far end is a pending
addition), which belongs to the closure-DAG work (Phase F).

### Phase C — Fix `rename` — DONE

`RenameCommand.Run` loads the baseline and passes it to `renameState`, which
now takes a `statestore.State` (the baseline), not the evaluated union. Spec
`cli.rename_command` states the rule. New test
`TestRename_DoesNotBaselineOtherClosuresNodes` (was red).

*Follow-up note (LLM should check):* `planSpec` and `planModule` in
`cli/commands/rename.go` iterate over `state.Specs` / `state.Markers` and call
`os.ReadFile` without checking `Deleted`, which might fail with `ENOENT` if an
unrelated file was removed on disk. **Resolved (found by the stress test):** a
rename onto an existing ID now refuses with exit 2 before any file edit
(`renameCollision`), so no duplicate section is written. Spec
`cli.rename_command`; tests `TestRename_CollisionRefused` and
`TestRename_MarkerCollisionRefused`.

### Phase D — Display shows reality (Findings 1–3, 5) — DONE

`evaluateTodoAction` now returns `Edges` from the scan, filtered to known
nodes (`core.LiveEdges`); `DiffAll` uses the same helper. `inspect`, ref-rooted
`tree`, and the counts are live. A deleted spec derives its module from its ID
(`specModule`), so no empty `:` module. A deleted marker shows `[deleted]`, not
`[unlinked]`. `status <hash>` renders an `Events:` block (and JSON `events`),
so the review shows every edge the accept applies, including one to a
non-member. Tests: `cli/display_live_test.go`. Specs `core.todo_action`,
`cli.inspect_command`, `cli.status_and_check`, `orch.reconcile_specs` updated.

Also fixed from the stress test: `drift tree <unknown-ref>` now refuses with
exit 2 instead of drawing a phantom node (`cli.tree_command`;
`TestTree_Unknown`). Filed, not fixed: (3) `status --json` closure-node `line`
is 0-based and `omitempty` drops line 0, while `inspect --json` gives a 1-based
`lines` range, so the two JSON views disagree; (4) `inspect +marker` shows a
broken link target (e.g. `:m.zzz`) under `Specs:` with no `[broken]` mark, and
its `Next:` line points at a command that then errors.

A second stress run held up the fixes above, then fixed five more: the
`inspect +marker` single view no longer calls a deleted marker `[unlinked]`;
the `inspect :spec` single view shows `[deleted]`; `waits_on` is always
present in JSON (an empty array when ready); a blocked closure's Next block
labels its accept `(blocked: accept <hash> first)` instead of `(the code and
the spec agree)`; and the skill's "No directed cycles" section now matches the
code (the merged graph is rejected at `status`, not derived then refused at
`accept`). Filed, not fixed: backup files (`.bak`) are scanned by default and
cause `duplicate marker shortcode` errors.
The broken-ref trap is closed: `LiveEdges` drops an edge whose endpoint is not
a known node, so the views never draw a nonexistent node; `status` and `check`
still report `EventEdgeBroken`, and `LinkEdges` (unfiltered) keeps a typo
marker linked, so it is not double-reported as unlinked. The `rename` guards
noted in Phase C remain parked (section 10).

### Phase E — Present the order and teach it — DONE

`DeriveClosures` records `Closure.WaitsOn`; `drift status` marks each closure
`ready`, or `blocked: accept <hash> first` (naming the prerequisite), in the
listing, the detail view, and JSON (`waits_on`). `cli/skill.md` teaches
foundation-first order. Specs `core.acceptance_order` and
`cli.status_and_check` state it. Test `TestStatus_ShowsAcceptOrder`.

### Phase F — Remove the placeholder, verify — DONE

`acceptedNodeIDs` keeps only the baseline nodes plus the closure's
`NODE_ADDED` nodes; no persisted `hash=""` remains. `checkAcceptOrder`
guarantees every accepted edge's endpoints are recorded. Full battery green;
the drift closures resolved.

---

## 8. The tests (current state)

These tests are **green and committed**. `EdgeAddedToPendingNode` now pins the
DAG refusal (was the placeholder boundary).

### `orchestrator/orchestrator_test.go`

Helpers added: `specPresent`, `markerPresent`, `findSpecHash`,
`findMarkerHash`, `assertNoEmptySpecHashes`, `assertNoEmptyMarkerHashes`.

| Test | Today | Assertion |
|---|---|---|
| `TestOrchestrator_AcceptClosure_PreservesPendingNodeAdded` | green | accepting A must not baseline B's new spec (`m.s4`) |
| `TestOrchestrator_AcceptClosure_PreservesPendingMarkerAdded` | green | same, for a marker (`c2`) |
| `TestOrchestrator_AcceptClosure_EdgeAddedToPendingNode` | green now | **boundary.** Accepting an edge `m.s2 → m.s3` while `m.s3` is pending: under today's code `m.s3` stays as a placeholder and the edge resolves; **under the DAG decision this becomes a refusal** — update the expectation accordingly |
| `TestOrchestrator_AcceptClosure_PreservesPendingNodeRemoved` | green | accepting A must not resolve B's pending removal |
| `TestOrchestrator_AcceptClosure_DoesNotSyncOtherNodeHashes` | green | accepting A leaves B's hash at its baseline value |
| `TestOrchestrator_AcceptClosure_MarkerAdded` | green | accepting a NODE_ADDED marker sets its hash |
| `TestOrchestrator_AcceptClosure_EdgeRemoved` | green | an EDGE_REMOVED accept removes the edge |

### `cli/accept_baseline_test.go` (new)

| Test | Today | Assertion |
|---|---|---|
| `TestAccept_DoesNotBaselineOtherClosuresNodes` | green | after accepting `:m.a`, `.drift/state.xml` must not contain the unaccepted `:m.d`/`+cd`; the summary must not name them; abandoning them must leave `drift check` clean |

**Note on a real trap:** a closure that *contains* a node is not the closure
*seeded* at it. An edge `X → Y` makes `X` a citer, so `X` also appears inside
`Y`'s closure. Select closures by **seed**, not by mere membership. (The
existing `testutil.FindClosureContainingNode` does membership; the boundary
test selects by seed.)

---

## 9. Open questions / risks (LLM should verify)

1. **Merged closures & deadlock (critical):** As noted in §5, merging `:m.b`
   and `+ca` across an unmerged `:m.a` (`:m.a → :m.b`, `+ca → :m.a, :m.b`)
   appears to create a 2-closure cycle on `statusProject` right after `init`.
   Verify this case first and test the chosen merge/DAG rule against it.
2. **Removals:** Verify that `NODE_REMOVED` and `EDGE_REMOVED` need no
   precedence restrictions (since `NODE_REMOVED` drops touching baseline edges
   cleanly; see `TestOrchestrator_AcceptClosure_SpecRemoved_DropsInboundEdges`).
3. **Marker ordering:** Confirm spec-before-marker is the intended order when
   they do not merge into a single 1-spec + 1-marker closure.
4. **Refusal UX & framing:** Decide what the refusal message says and how
   `status` shows ready vs blocked — keeping `principles.state_the_goal` in
   mind when updating `skill.md` (frame foundation-first review as the natural
   way to read intent before dependents, not as a guard to game).
5. **Broken-ref display & `LinkEdges`:** Verify the Phase D edge-filtering
   traps (`tree +marker`, dotless `refOf`, `unlinked` vs `broken ref`).
6. **`Finding 3` representation:** Verify whether `status <hash>` should render
   `Closure.Events` rather than adding non-member nodes' edges to
   `Closure.Edges` (protecting `closureHash` and `Neighbourhood`).
7. **Placeholder summary & empty-hash invariant:** Note that while the
   temporary placeholder still exists (pre-Phase F), `computeChangeSummary` may
   still list a placeholder node as `added <id> →` with an empty hash; once
   Phase F removes placeholders, check that no `hash=""` can be written to
   `state.xml`.
8. **Coverage side effect:** Marking docs (`+cskilldoc`) already moved the
   measured coverage number on prose; be aware when touching coverage.

---

## 10. Code map (where things are)

**Engine**

- `orchestrator/orchestrator.go`
  - `Todo` — builds reconciled specs/markers + scan, calls `core.EvaluateState`.
  - `DiffAll` — builds its own `EvaluatedState` manually (`Edges: state.Edges`);
    check in Phase D.
  - `acceptClosureInner` / `acceptedNodeIDs` — narrowed save set (Phase B).
  - `reconcileSpecs` / `reconcileMarkers` — build the reconciled union
    (`Hash=""` for scan-only, `Deleted=true` for baseline-only).
  - `buildScan`, `scanEdges` — the live scan (`Scan.Edges` is the scan edges).
  - `computeChangeSummary` — the accept summary (compares baseline before/after).
- `core/core.go`
  - `EvaluatedState` — `Specs, Markers, Edges, Closures, Orphans, LinkEdges,
    UnimportedSpecFiles`.
  - `evaluateTodoAction` — returns `Edges: ctx.Edges` (baseline) — the mix
    behind Findings 1–2.
  - `evaluateAcceptClosureAction` — applies events; returns the union as
    `Specs` — the bug source.
  - `DeriveClosures` — seed + BFS up citers; the closure algorithm.
  - `DetectEdgeCycle` — the citation cycle guard.
  - `Neighbourhood` — seed + one hop.

**CLI**

- `cli/commands/accept.go` — `AcceptCommand.Run`, `checkReviewToken`.
- `cli/commands/rename.go` — `RenameCommand.Run`, `renameState` (fixed in
  Phase C; check `Deleted` / collision edge cases).
- `cli/commands/inspect.go`, `status.go`, `tree.go`.
- `cli/output/build.go` — `BuildInspectResult`, tree builder (ref-rooted uses
  `state.Edges`).
- `cli/output/plain.go` — `inspectInventory`, `cites`, `citedBy`, `specEdges`,
  `markersOfSpec`.
- `cli/output/json.go`.

**Store**

- `statestore/pin_file.go` — `stateFileXML`, `specXML`, `markerXML`, `edgeXML`.
  `Deleted` is **not** serialized; `hash=""` **is** persisted (the bug's
  fingerprint).

**Specs to update**

- `core/core.drift.md` — `provenance_closure`, `todo_action`, `accept_action`.
- `core/links.drift.md` — link edges; baseline vs scan ("The baseline edges
  stay the accepted graph, used for closure membership, edge counts, the list
  edge block, and `show`").
- `cli/cli.drift.md` — `inspect_command`, `tree_command`, `status_and_check`,
  `accept_format`.
- `model.drift.md` — `provenance`.
- `principles.drift.md` — `friction`, `state_the_goal`, `specs_are_truth`.

**`drift.ignore`** already excludes `PLAN.md`, `DESIGN.md`, `PLAN_DRIFT_20.md`,
examples, eval, and test files — so editing this document does not affect the
drift graph.

---

## 11. Build and verify

```sh
cd Drift
go build -o drift ./cmd/drift         # build only
make build                            # build + drift check gate (preferred)
go test -race -count=1 ./...          # full suite with the race detector
go vet ./...                          # all packages
GOOS=windows go build ./...           # cross-platform build (ALL packages)
GOOS=windows go vet ./...             # cross-platform vet
drift check                           # the gate: exit 0 == clean
drift status                          # open closures
drift status <hash> -vv               # read the diff
drift status <hash> -vvv              # read the diff + token
drift accept <hash> <token>           # accept one closure
```

Discipline (from `AGENTS.md`):

- **Red before green at the integration level.** The failing test comes first.
- **Drift-spec everything.** Behavior changes update spec text in the same
  commit. `drift check` must be clean before commit.
- **One closure per review.** Never blind-accept; read the diff.
- **Format only touched files.** No dependency changes without approval.

After the work lands, update the workspace root pin (`/workspaces/steelsprint-root`)
so the recorded Drift commit matches.

---

## 12. Appendix — the shortest version

- **Bug:** `accept` and `rename` saved the reconciled union, so unreviewed
  nodes entered `.drift/state.xml` (`hash=""`); abandoning them yielded
  phantom removals. **Fixed in both** (Phase B for `accept`, Phase C for
  `rename`).
- **Model:** the scan is reality; the baseline is memory; open items are
  reality; every command shows reality; the baseline appears only in diffs.
- **Design:** closures form a DAG; accept foundations before citers; a link to
  a not-yet-accepted node is refused, so no placeholders.
- **Also:** `inspect`, `tree :ref`, and `status <hash>` currently show the
  baseline, contradicting their own documented contracts ("every edge", "the
  nodes that cite it").
- **Start here:** the `accept` and `rename` save-set fixes have landed and
  their tests are green. Next is Phase D (make `inspect`/`tree`/`status` show
  the scan), then the closure-DAG work (Phases A/E/F).
