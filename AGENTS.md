# Drift — agent guide

## Session start (MUST)

Run `drift skill` at the start of every session, before you touch code. The
guide holds the current workflow, the marker rules, the decision tree, the
spec rules, the exit codes, the closure properties, and the command
reference. Do not use memory of this file alone. The skill guide is the live
contract. This file holds only what is special to this repo. The shared
engineering rules come from the workspace root `AGENTS.md`.

## Development discipline (MUST follow)

The shared root `AGENTS.md` holds the standing rules: a red test before the
fix, one closure per review, a spec for every change, coverage discipline,
verify before commit, format only the touched files, and no tracker files.
This repo applies them as follows:

- **A red test goes through `cli.RunWithRender` or the orchestrator.** An
  integration test uses `cli.RunWithRender` (a real temp project) or the
  orchestrator, whichever matches the behavior. A unit test alone (for
  example in the core package, with in-memory data) is not enough. A bug
  such as state-file corruption appears only through the real file paths.
  Add unit tests as well, not instead.
- **The build gate checks `drift check` cleanliness.** `make build` runs
  `./drift check` as the spec-drift gate. The build fails when any item is
  open. The daily loop is `drift status` → `drift status <hash>` →
  `drift accept <hash>`, one closure per review.
- **Coverage baseline (2026-09-19): 63.0%.** The repo-wide target is 65% or
  more of the walked lines covered by linked markers. The target is a
  ratchet in `drift.jsonc`. Raise it as coverage grows. Close the gap with
  normal spec work, not bulk marking.

## Critical rules

The full mechanics — the marker format, the link rules, the closure identity
and properties, the accept events, and the state-file rules — are in
`drift skill`. The rules below are the ones that sessions get wrong in this
repo.

- **Commit `.drift/state.xml` and `.drift/baselines.bin` to git.** They are
  shared baselines, not local files. Do NOT commit
  `.drift/drift-session.lock` or `.drift/friction.json` (both are
  gitignored).
- **Run `GOOS=windows go build ./...` and `go vet` on all packages** before
  a release. The release builds every target. A Windows break in the CLI or
  the orchestrator must appear here, not in CI.
- **Two external dependencies, pinned:** `golang.org/x/sys` (file locking on
  each platform) and `github.com/yuin/goldmark/v2` (CommonMark parsing for
  Markdown specs). Each has an exact version in `go.mod` and a checksum in
  `go.sum`. Do not add, remove, or upgrade a dependency without the owner's
  approval. A marker on the `require` block links it to
  `principles.pinned_dependencies`.
- **The race test (`cli/race_test.go`) runs in every `go test ./...`.** It
  guards against concurrent state mutations. The test is not optional.
- **State.xml v4 only.** Drift refuses an older file with a clear error that
  tells the user to run `drift init` again.
- **`make build` saves the old binary** to `bak/drift-<UTC-timestamp>`
  (gitignored). To roll back, run `cp bak/drift-<ts> drift`.

## Build, test, and lint

```sh
make build                              # build + Drift gate (preferred)
go build -o drift ./cmd/drift           # build only, no gate
go test -race -count=1 ./...            # full suite with the race detector
GOOS=windows go build ./...             # check that Windows compiles
GOOS=windows go vet ./...               # same scope for vet
```

- The module path is `drift`. The Go version is 1.26.
- Two external dependencies, pinned: see Critical rules.
- `make build` runs `./drift check` as the spec-drift gate.

## Repo layout

```
cmd/drift/       # main() entry point
cli/             # dispatch, command structs, output layer (Plain/Color/JSON)
  commands/      # one struct per subcommand (init, status, check, inspect, mark,
                 #   rename, accept, docs, …)
  output/        # presenters, palette, tokenizer, build helpers
core/            # core algorithm (Closure, DriftEvent, DeriveClosures, EvaluateState)
scanner/         # file scanner — specs and links from *.drift.md, markers from code
statestore/      # FileStateStore (state.xml v4), BaselineStore (baselines.bin)
orchestrator/    # wires scanner + statestore + core; a mutating method gets a
                 #   fileio.Session from the caller
eval/            # eval harness (runs an LLM on a fixture, then judges the result)
internal/        # diff, comment, settings, testutil
business/        # product spec hierarchy (goals → modules → intent → impl)
model.drift.md   # CONCEPTUAL SPEC — model.provenance (above every implementation)
```

## Specs in this repo

Drift tracks its own specs. A spec lives in a `*.drift.md` file next to the
code that it describes:

- `model.drift.md` — `model.provenance`: the notation, the axioms, the algorithm
- `cli/cli.drift.md` — the CLI command contracts
- `core/core.drift.md` — the core contracts (validate, accept_action,
  scan_coverage, provenance_closure, links)
- `orchestrator/orchestrator.drift.md` — the orchestrator method contracts
- `cli/output/output.drift.md` and `output_impl.drift.md` — the output layer
- `statestore/statestore.drift.md` — state.xml v4 and the baseline store
- `business/` — the product goal hierarchy

Current state: `drift check` passes on a resting tree (about 260 specs, 200
markers, and 400 edges).

The daily workflow (edit code inside a marker, edit a spec, add a spec, cite
a spec) is the standard loop from `drift skill`. This repo follows it
without a change. A marker ID in this repo matches its module (see the spec
list above).

## Eval harness

`eval/` runs an LLM (the "subject") on a Drift fixture workspace. A second
LLM (the "judge") scores the result. The harness checks that an agent can
use Drift correctly and that Drift has no traps for the user.

```sh
go run ./eval --battery --repeat 10 --subject <model> --judge <model>
```

A `<name>-subject.md` or `<name>-judge.md` file next to `<name>.md` changes
one prompt. The `--repeat N` flag runs the same prompt N times in parallel
for a statistical baseline.

For the output modes and the full command reference, see `drift skill`.
