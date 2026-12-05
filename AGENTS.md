# Drift — agent guide

This file holds the agentic loop and the behaviors that are specific to this
repo. The shared engineering rules come from the workspace root `AGENTS.md`.

## Session start (MUST)

Run `drift skill` before you touch code. It is the live contract: the drift
model, the marker rules, the workflow, the closure properties, the exit codes,
and the command reference. Do not work from memory of this file.

## The agentic loop

Do one small behavior at a time, end to end.

1. **Spec first.** Write or update the spec that describes the behavior. If the
   behavior is not in a spec, do not build it. The spec is a draft: when running
   the code falsifies it, correct the spec in the same change.
2. **Red before green.** Write a failing test at the level where the behavior
   lives. For a command or a state change, the test goes through the real entry
   point, not a unit mock. For a pure function, the unit level is right, but it
   is not enough on its own for a state or file path.
3. **The minimum fix.** Write the smallest code that makes the test pass.
4. **Boundary tests.** Add unit tests for the edges: empty input, a boundary
   value, a missing file, a malformed record.
5. **Link the change.** Put the new or changed behavior inside a marker that
   cites the spec. Unmarked new behavior fails the coverage check.
6. **Verify.** Run the repo's build, test, and drift checks. See "Repo rules".
7. **Review, then accept.** Review each closure before you accept it. Ask
   whether the code is wrong, the spec is wrong, or the link is wrong. Accept
   one closure per review. Never batch.
8. **Commit.** Commit the change and the drift state together.

## Behaviors

- **The spec is the source of truth.** The code implements it. Nothing exists
  outside the spec.
- **A clean drift state certifies alignment only.** It does not certify that the
  code runs, that it is correct, or that the task is complete.
- **Review your own closures.** The question is not "did I want this change".
  It is "do the code, the tests, and the spec still agree".
- **One change, one unit.** A spec change, a code change, and a link change
  belong in the same commit.
- **Verify on every target.** A change must compile and vet on every platform,
  not only the host.
- **Format only the touched files.** Never format the whole tree.
- **No per-task scratch files.** Work state lives in commits and the drift
  state, not in scratch files.

## Using drift

Drift keeps the specs and the code in sync. A spec describes a behavior. A
marker links the implementing code to the spec. Drift reports a **closure** when
the code, the spec, or the links change. The closure is the unit of review. Drift
reports what changed and where; it does not decide whether the change is right.
You do. The mechanics — markers, imports, closures, the decision tree, the exit
codes — are in `drift skill`.

## Repo rules

- Commit `.drift/state.xml` and `.drift/baselines.bin`: they are shared
  baselines, not local files. Do not commit the gitignored runtime files.
- The state file is v4 only.
- Two dependencies are pinned. Do not add, remove, or upgrade one without the
  owner's approval.
- The race test is part of the suite, not optional.
- The entry spec file reaches every scanned spec through its `Imports` section.
  A spec file that it cannot reach is invisible.
