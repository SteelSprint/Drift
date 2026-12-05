# Plan: closure review and structure

This plan makes a closure review required, affordable, and legible. It builds
the reading tools first, then the gate that requires them.

The order:

1. The status output (section 3): nodes and edges, and the word "seed".
2. The verbosity tiering (section 4): `-vvv` shows the seed's neighbourhood,
   `-vvvv` the whole closure.
3. The `drift tree` command (section 5): the citation tree, its own spec.
4. Cross-mode equivalence (section 6): JSON and Plain carry the same
   information, for every command at every level.
5. The accept review gate (section 7): an accept needs a token that only a
   review produces.

Steps 1 to 4 are the reading tools. Step 5 is enforcement. Each phase below
carries its own testing strategy. The phases are numbered in build order.

The Drift 2.0 implementation plan is `PLAN_DRIFT_20.md`. This file plans the
work that came after it.

## 1. The problem

An agent that accepts closures without reading them turns review into a
formality. The failure is not ignorance: `drift skill` says "do not accept in a
row", "read the diff", and "review your own closures". An agent can read all of
that and still batch, because the rule is an instruction, not a gate.

The current mechanism is the friction rate limit. It blocks the fourth accept in
a thirty-second window. It paces the loop; it does not forbid it. An agent can
accept three, wait, accept three more, and never read a diff.

The other half of the problem is cost. A closure can be large, and `-vvv` shows
the content of every member. Measured on the 14 open closures, the content
blocks total 242 KB, the largest single closure 21.5 KB (~8k tokens), mostly the
transitive citer tail — the blast radius, not the review's subject. Review is
expensive, so it is skipped.

## 2. The build order

The reading tools come first, because a gate you cannot satisfy cheaply is a gate
you learn to bypass. The tools make a review small; the gate then makes it
mandatory.

The parts are more independent than the order suggests:

- The token function (section 7) is a function over the closure's canonical
  provenance and diff, before any presenter. It does not depend on a format.
- The tiering (section 4) is a pure function plus presenter wiring.
- The status format (section 3) is a presenter change.
- `drift tree` (section 5) is a new command.
- Equivalence (section 6) is a test over every format, so it lands after them.
- The token's emission (section 7) prints inside the `-vvv` block, so it lands
  after the tiering.

The couplings to respect:

- **Section 3 before section 4.** Define the member-block grammar before you
  change which nodes carry content.
- **Section 4 before the token emission.** The token prints inside the `-vvv`
  block; do not emit into a block that is about to change.
- **Section 6 last, after the gate.** Equivalence asserts that JSON and Plain
  agree at every level, and the gate adds `acceptToken` to both. So the gate
  (section 7) lands first, then equivalence (section 6) closes the surface.
- **The gate before the open closures.** Otherwise the gate does not prove
  itself on the closures that motivated it.

## 3. The status output: nodes, edges, and the seed

`drift status <hash>` changes its member block to a `Nodes:` block and an
`Edges:` block, at every level. That is machine-parseable: a parser reads the
node list and the graph without depending on formatting. The level's detail
attaches to the nodes: the diff of a changed node, and the content of the
neighbourhood or the closure.

The plain output also starts to say **seed**. Today it says `spec` or `marker`
for the closure's seed and never uses the word; only the JSON field does. The
header and the seed's node line change to `seed`.

A closure usually has one seed. It has several when tightly-coupled seeds — a
spec and the markers that link it, changed together — produce the same closure
hash and merge. The header then says `seeds` and lists them, and every seed node
is labeled `seed`.

```
Closure 2b238538: seed :principles.specs_are_truth changed
Nodes:
  seed    :principles.specs_are_truth              principles.drift.md
  citer   +cval                                    core/core.go:161-202
  citer   :cli.argument_validation                 cli/cli.drift.md
  citer   +cargparse                               cli/commands/args.go:11-367
  citer   +cposargs                                cli/cli.go:196-219
Edges:
  +cval -> :principles.specs_are_truth
  :cli.argument_validation -> :principles.relationship_between_spec_and_code
  +cargparse -> :cli.argument_validation
```

A marker seed keeps its linked specs as `spec` in the node role, because they
are the marker's targets, not citers.

### Phase 1. The format

**Testing strategy — presenter tests.**

- Sunny: every level prints `Nodes:` and `Edges:` in the same grammar.
- Sunny: the header and the seed line say `seed`.
- Edge: a closure with one node prints one node and no edges.
- Edge: a merged closure says `seeds` and labels every seed node `seed`.
- Edge: a marker seed lists its targets as `spec`.
- Edge: the edges block lists every edge of the closure, in a stable sorted
  order.
- Edge: the diff and content attach to the node lines, indented under them, and
  do not break the grammar.
- Edge: `-v`, `-vv`, `-vvv`, `-vvvv` all keep the same `Nodes:`/`Edges:` shape,
  differing only in the attached detail.
- Edge: JSON carries the same nodes and edges, so the text and JSON agree
  (guardrail).

## 4. The verbosity tiering

`-vvv` currently shows the content of **every** member, and a closure can be
large. So redefine the ladder:

| Level | Shows |
|---|---|
| `-vvv` | the content of the seed and its **immediate neighbours** |
| `-vvvv` | the content of **every member** |

`-v` and `-vv` do not change.

**The immediate neighbourhood** is the seed plus every member that shares an edge
with it in the closure, in either direction. It is one hop, not the transitive
tail, and it is computable from `Closure.Nodes` and `Closure.Edges`.

**Lands before the gate.** The token gate is written against `-vvv`, so the gate
itself does not change when the tiering lands. Only what `-vvv` contains changes.
The gate's token input is canonical, so it is the same at either ladder.

### Phase 2. The neighbourhood function

**Testing strategy — unit tests, beside the function.**

- Sunny: a seed with N direct neighbours yields the seed and exactly those N.
- Sunny: a marker seed yields the marker and its linked specs (its outgoing
  edges).
- Edge: a seed with no neighbours yields only the seed.
- Edge: a single-node closure yields only the seed.
- Edge: a member two hops away is excluded.
- Edge: a member adjacent only to a non-seed member is excluded.
- Edge: two edges between the seed and one neighbour list the neighbour once.
- Edge: a self-edge (rejected by validate) is not counted.

### Phase 3. Reaching the presenters

`cli.verbosity`, DESIGN section 6, the three presenters (`plain`, `color`,
`json`), and the verbosity tests. `PLAN_DRIFT_20.md` step 10 and `cli/skill.md`
name the levels and need the new ladder.

**Testing strategy — presenter tests, per level.**

- Sunny: `-vvv` shows the content of the seed and its neighbours only.
- Sunny: `-vvvv` shows the content of every member.
- Edge: `-vvv` excludes the content of a transitive member.
- Edge: `-vvvv` includes a transitive member that `-vvv` excludes.
- Edge: `-v` and `-vv` are byte-identical to before the change.
- Edge: JSON `-vvv` carries content for the neighbourhood only, and `-vvvv` for
  every member.
- Edge: Color `-vvv` equals Plain `-vvv` modulo ANSI codes.
- Edge: a closure that is a single node behaves at both levels.

**Regression.** The existing verbosity tests that pin the old `-vvv` meaning are
updated to `-vvvv`, and a new test pins `-vvv` as the neighbourhood. The guardrail
test (Color modulo ANSI equals Plain) covers both levels.

## 5. `drift tree` (own spec: `cli.tree_command`)

`drift tree <hash | :module | :module.spec | +marker>` draws the citation tree.
Its own spec, because it is a new command with its own contract.

- A **closure hash** roots the tree at that closure's seed; the tree is the
  closure.
- A **spec** roots at the spec; children are the nodes that cite it, recursively.
- A **marker** roots at the marker; children are the specs it links, then those
  specs' citers.

Plain output is drawn for a human. It has no kind column: the sigils `:` and `+`
already carry the kind. The levels add detail:

| Level | Adds |
|---|---|
| `-v` | nothing; the refs, drawn |
| `-vv` | the open closure hash(es) the node is in |
| `-vvv` | the file and line of the node |

```
:principles.specs_are_truth                        principles.drift.md   2b238538
├─ :principles.relationship_between_spec_and_code  principles.drift.md   2b238538
│  └─ :cli.argument_validation                     cli/cli.drift.md      2b238538, c4d9e0a1
│     ├─ +cargparse                                cli/commands/args.go:11-367  2b238538
│     └─ +cposargs                                 cli/cli.go:196-219           2b238538
└─ +cval                                           core/core.go:161-202         2b238538
```

A node can be in several open closures, so the column is a list; a node in none
shows `-`.

### Phase 4. The contract

**Testing strategy — integration tests, through `cli.RunWithRender`.**

- Sunny: `tree <hash>` draws the closure, rooted at its seed.
- Sunny: `tree :spec` fans out to the specs and markers that cite it, then their
  citers.
- Sunny: `tree +marker` roots at the marker and lists its linked specs, then
  their citers.
- Edge: an unknown hash or reference exits 2.
- Edge: a leaf node (no citers) prints one line.
- Edge: `-v` shows refs only; `-vv` adds closure hashes; `-vvv` adds location.
- Edge: a node in no open closure shows `-` in the closure column.
- Edge: the drawn tree and the JSON tree agree (guardrail).

### Phase 5. The machine path and bounds

The additions for an agent reader:

- **`--json`**: a nested tree with `children`, plus the full `edges` list, so
  cross-edges survive the spanning tree.
- **`--depth N`**: cap the tree, so a widely-cited spec cannot flood a reader.
- **Deterministic order**: children sorted by reference, so the output is stable
  and diffable.
- **A summary footer**: `N nodes, M edges, depth D`, then a `Next:` line.

**Testing strategy — unit and integration.**

- Sunny: `--json` carries `children` and `edges`.
- Sunny: `--depth 1` prints the root and its direct children only.
- Sunny: children are sorted by reference on every run.
- Sunny: the footer reports the node count, edge count, and depth.
- Edge: `--depth 0` prints the root only.
- Edge: a DAG node with two parents appears once, and the second parent is marked
  (the collapse rule).
- Edge: `--json` on a single-node tree carries no children and no edges.

### The DAG

A node can cite two parents, so it is reachable by two paths. The drawn tree
shows it **once**, under its first parent in sorted order, and marks the second
parent. Repetition would inflate exactly the large closures the tiering shrinks.
`--json` keeps the full edge list, so nothing is lost.

## 6. Cross-mode equivalence at every level

Every output has three modes: Plain, Color, and JSON. Plain and Color must stay
byte-identical modulo ANSI codes, which `output.guardrail_property` already
enforces. This section adds the second half: **JSON and Plain must carry the
same information at every verbosity level.**

`output_intent.explicit_contract` already says the modes are one contract. Today
the guardrail covers Color against Plain; it does not cover JSON against Plain,
so a field can exist in one mode and not the other. This section closes that.

### The rule

For every command and every level, the JSON output carries exactly what the
Plain output carries: no field that Plain does not show, and no item that JSON
does not expose. "Equivalence" is about information, not bytes:

- Each node the Plain `Nodes:` block lists is one JSON node.
- Each edge the Plain `Edges:` block lists is one JSON edge.
- A diff shown in Plain is the same diff in JSON.
- Content shown in Plain appears in JSON, for the same nodes and no others.
- The `acceptToken` shown in Plain appears in JSON, at the same levels.
- The `Next:` line in Plain matches the JSON `next` field.
- The closure hashes and locations in `tree` appear in both.

### Per level

| Level | Plain and JSON both carry |
|---|---|
| `-v` | nodes, edges, the question, `next` |
| `-vv` | the above, plus the diff of each changed node |
| `-vvv` | the above, plus the neighbourhood's content, plus `acceptToken` |
| `-vvvv` | the above, plus every member's content |

No mode may add detail the other lacks at a level. If JSON adds a field, Plain
must show its value; if Plain shows a value, JSON must carry it.

### Commands in scope

**Every command in the registry**, not a chosen list. The rule is the same for
all of them: the JSON and the Plain output of one invocation carry the same
information.

- A command with verbosity levels (`status`, `status <hash>`, `inspect`,
  `check`, `tree`) is tested at each level it supports.
- A command without verbosity (`accept`, `mark`, `rename`, `coverage`, `init`,
  `skill`, `version`, `help`, `doctor`, `docs`) is tested at its single output.

The test walks `Registry`, so a new command cannot skip the check: it either
passes equivalence or the test fails. This is the same shape as the argument
shape test, which walks the registry to require a declaration.

### Phase 6. The equivalence harness

**Testing strategy — a conformance test, per command and per level, driven by
the registry.** Walk `Registry`; for each command, render the same invocation in
Plain and in JSON at each level it supports, extract the information set from
each, and assert they are equal:

- Plain: parse the fixed grammar (member lines, `content:` blocks, diff hunks,
  `Next:`).
- JSON: parse the document.
- Compare the two sets: the same node ids, edge pairs, diff text, content per
  node, token presence, and `next`.

Sunny day: for each command and level, the two sets are equal. Edge cases:

- A level where JSON would naturally carry a field Plain does not (for example a
  structured `kind`) — either Plain shows it or JSON drops it; the test fails
  otherwise.
- A node with no content at `-vvv` appears in both, with no content in either.
- The token appears in both at `-vvv` and above, and in neither below.
- `-vvv` versus `-vvvv`: the content set differs by exactly the transitive
  members, in both modes.
- `tree`: the closure-hash column and the JSON closure list agree, node for node.
- Color: Color equals Plain modulo ANSI at every level (the existing guardrail),
  and JSON equals Plain at every level (this section), for every command.
  Together the three modes are one contract across the whole CLI.
- A command with no verbosity: its single Plain output and its single JSON
  output carry the same information.
- A new command added to the registry with no equivalence coverage fails the
  registry walk.

**Where it lives.** A table test beside the presenters, driven by the same
fixture as the verbosity tests. It fails when a presenter adds or drops
information in one mode, so the three modes cannot drift.

## 7. The accept review gate

### The change

A review produces a token, and an accept requires it.

`drift status <hash> -vvv` prints a short token: a checksum of that closure's
provenance and diff, keyed by the closure hash. `drift accept <hash> <token>`
recomputes the checksum from the current scan and baseline, and compares. A
match proceeds. A mismatch, or a missing token, is refused. The token is
**stateless**: nothing is written, and the checksum derives from current state.

### Contract

1. **Neighbourhood review.** The token appears only in output that carries the
   seed's immediate context: the closure's members, the content of the seed and
   its immediate neighbours, and the diff. That is `drift status <hash> -vvv`.
   `-v` shows the members without the diff, and `-vv` shows the members and the
   diff without any content, so neither prints a token. Section 4 narrows what
   `-vvv` contains; the level the token is read from does not change.
2. **Keyed on the closure hash.** The token is computed from the closure and its
   diff. Two closures cannot share a token.
3. **Checksum over the canonical review content.** The input is the closure's
   provenance and diff, before any presenter renders it, so Plain, Color, and
   JSON yield the same token.
4. **Stateless.** No file is written for a review. `accept` recomputes the
   checksum and compares.
5. **Deterministic across processes.** The status process and the accept process
   must render the same review content from the same state, so the token
   matches.
6. **Second positional on accept.** `accept <hash> <token>`. `accept`'s tuple
   grows to `[{Hash}, {Token}]`.
7. **Prescriptive refusal.** The refusal names the exact next command: "closure
   <hash> was not reviewed; run `drift status <hash> -vvv`, then accept." It
   follows `cli.prescriptive_error_contract`.
8. **Not bypassed by the friction override.** `--dangerously-override-friction`
   bypasses the rate limit, not this gate.
9. **Mutating accept only.** `drift accept --dry-run` writes nothing and needs
   no token.
10. **The review command has no rate limit.** `drift status <hash> -vvv` is a
    reader, so it is never blocked.

### Phase 7. Spec

Add `cli.accept_review_gate`: the review command, the token, the checksum input,
the second positional, the refusal, and the override rule. The JSON field that
carries the token is named `acceptToken`, and `cli.status_and_check` gains that
field in its `status <hash>` JSON shape. Cite `cli.accept_format`,
`cli.status_and_check`, and `cli.accept_friction_block`.

**Testing strategy — spec conformance.** The spec is the contract, so the test
for this phase is coverage: every numbered requirement maps to at least one test
name, and a short table in the spec lists them. Sunny day: each requirement has a
passing test. Edge: a requirement with no test fails the mapping check, so the
spec cannot outrun the tests.

### Phase 8. The token function

A function over the closure's provenance and diff. `status` prints it; `accept`
recomputes it. Both call the same function, so the token is one computation with
two uses.

**Testing strategy — unit tests, beside the function.**

- Sunny: the same closure and the same state produce the same token across calls.
- Sunny: `status` and `accept` compute the same token from the same state.
- Edge: a one-byte change in a member's content changes the token.
- Edge: a one-byte change in the diff changes the token.
- Edge: a change in the closure's edges, with unchanged node content, changes the
  token.
- Edge: Plain, Color, and JSON renderings yield the same token (the input is
  canonical, before formatting).
- Edge: two different closures never share a token.
- Edge: a closure whose seed is an added node (the diff is the whole content)
  produces a token.
- Edge: a single-node closure produces a token.
- Edge: the token is short and stable in length.

### Phase 9. Emit the token

In `status <hash>`, at `-vvv`, print the token with the command that uses it, the
way the block already prints a `Next:` line.

**Testing strategy — integration tests, through `cli.RunWithRender`.**

- Sunny: `status <hash> -vvv` prints exactly one token, in a line a reader can
  copy.
- Sunny: the printed command embeds the closure hash and the token.
- Edge: `status <hash> -v` prints no token.
- Edge: `status <hash> -vv` prints no token.
- Edge: `status` with no hash prints no token.
- Sunny: `status <hash> -vvv --json` carries the token as the `acceptToken`
  field.
- Edge: at `-v` and `-vv`, the JSON has no `acceptToken` field, or it is empty.
- Edge: the token line does not appear in the diff content (a diff that happens
  to contain the word "token" does not confuse the parser).

### Phase 10. Check the gate

In `accept`, before the friction check, refuse when the token is absent or does
not match.

**Testing strategy — integration tests, through `cli.RunWithRender`.**

- Sunny: after `status <hash> -vvv`, `accept <hash> <token>` exits 0.
- Sunny: the accepted closure leaves no closure behind.
- Edge: `accept <hash>` with no token exits 2 with the prescriptive message.
- Edge: `accept <hash> <wrong-token>` exits 2.
- Edge: an empty token (`accept <hash> ""`) exits 2.
- Edge: a token from a different closure exits 2.
- Edge: the diff changes between the review and the accept, so the token no
  longer matches, and the accept exits 2.
- Edge: `accept --dry-run <hash>` needs no token and exits 3.
- Edge: `accept --dangerously-override-friction <hash>` without a token still
  exits 2 (the override does not pass the gate).
- Edge: `accept --dangerously-override-friction <hash> <token>` passes the gate
  but still bypasses the rate limit.
- Edge: a closure containing only broken-edge events is refused as before, before
  the token check.

### Phase 11. Docs

`cli skill`: name the gate and the token in the workflow, so the refusal is
expected. `cli.accept_format` usage text: add the token.

**Testing strategy — doc conformance.** A test asserts the skill guide names the
review command and the token, and that `accept --help` mentions the token, so the
docs cannot drift from the gate.

## 8. Overrides

**No new flag.** The gate has no override. A second dangerous flag is a second
bypass an agent could learn.

**The friction override does not bypass the gate.**
`--dangerously-override-friction` bypasses the rate limit only.

**Tests compute the token.** A test that must accept computes the token the way
`status` would, or reads it from a `status -vvv` run. The accept path carries no
second bypass, and no production flag exists for the gate.

## 9. The honest limit

The gate is gameable. The agent can run `status <hash> -vvv` for every closure,
harvest the tokens, then accept each. The token proves the review command ran; it
does not prove the diff was read. The rate limit still paces the accepts. A CLI
cannot prove that a mind read the output.

## 10. What this does not change

The rate limit stays. The gate requires a token to exist and to match the current
content; the limit forces the accepts to be paced. The tiering changes only what
`-vvv` contains, not the ladder below it or the token's input.

## 11. Resolve the open closures last

Fourteen closures are open on the resting tree, from the argument-validation
change. The new work creates more. Resolve them with the tools, under the gate,
one review at a time. Each accept then requires a token, so each forces one
review. Do not batch.
