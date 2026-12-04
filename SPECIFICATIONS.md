# Drift specifications

This document gives the rules for Drift's own specs. Every new spec and
every spec edit should follow these rules.

## Format

Every implementation spec (one that describes a code region) has this shape:

```
## localid

Overview: one paragraph that summarizes the spec.

Defined terms:
  Term — a definition, linked to a glossary entry where possible

Requirements:
  R1. <MUST|SHOULD|MAY> ...
  R2. ...

Platform behavior:   (optional, only when the behavior differs by OS)
  Unix:    ...
  Windows: ...

Examples:            (optional, only when the behavior is not clear)
  ...

See also: related.spec.ids, glossary.entries.
```

An intent, contract, or conceptual spec (no marker, cited by a link) has the
same shape, but usually has no platform behavior and no examples. A glossary
entry (`glossary.*`) is a pure definition, so it does not follow this shape.

## Capitalized keywords (RFC 2119)

The keywords **MUST**, **MUST NOT**, **SHOULD**, **SHOULD NOT**, **MAY**,
and **REQUIRED** have the meanings in RFC 2119:

- **MUST** — an absolute requirement. A violation is a bug.
- **MUST NOT** — an absolute prohibition.
- **SHOULD** — a recommendation. A deviation needs a written reason.
- **SHOULD NOT** — not recommended. The same rule applies.
- **MAY** — optional, at the discretion of the implementer.

Use the capital form for a keyword. The lowercase form ("must", "should") is
correct in prose that does not state a requirement.

## Requirement numbering

Number each requirement in a spec `R1`, `R2`, and so on. Start at `R1` in
each spec. The numbers are stable. When you insert a requirement between R3
and R4, R4 becomes R5, and R5 becomes R6. The spec text then changes, and a
spec-text drift is expected.

A cross-reference to one requirement uses `<spec-id>.R<n>`, for example
`fileio.session.R3` or `pinstore.baselines.R2`.

## Defined terms

When a spec uses jargon, define it in a `Defined terms:` block at the top.
A term that `glossary.drift.md` already defines should be linked, not
defined again.

The glossary is the single source of truth for shared terms (Spec, Marker,
Edge, Closure, Seed, Citer, and more). A term that belongs to one spec may
be defined in that spec.

## Marker placement

A marker wraps the code region that implements the spec:

<!-- d~ignoreStart() -->
```go
// d~start(+<shortcode>, :<module.spec>)
func Foo() { ... }
// d~end(+<shortcode>)
```
<!-- d~ignoreEnd() -->

Rules:

- A marker ID has no dot (the dot is for the spec ID) and uses lowercase.
- One spec, one marker. Do not split one spec across two markers, unless the
  code truly has two separate regions.
- One code file can hold several markers, one for each spec.
- Markers may be nested. The scanner removes the inner declaration lines
  before it hashes a region, so the nesting is safe.
- Wrap the smallest region that fully implements the spec. If you wrap a
  whole file when only one function matters, Drift reports noise on
  unrelated changes.

## Intent specs and implementation specs

An **implementation spec** describes one code region. It has a marker, and
Drift tracks the drift of that code.

An **intent spec** describes a shared contract, a requirement, or a concept.
It has no marker, and one or more implementation specs cite it.

Both kinds live in `*.drift.md` files. The difference is the marker. The
Drift warning for an unlinked marker applies to a marker with no spec. A spec
with no marker is a normal intent spec, not a gap.

## Conceptual specs

`thesis.drift.md`, `model.drift.md`, `principles.drift.md`, and the
`business/` specs describe the mission, the model, and the product
hierarchy. These specs have no marker on purpose. They sit above every
implementation spec, and other specs cite them. A change in one has a wide
effect.

## Spec ID rules

- A spec ID has exactly one dot: `<module>.<localid>`.
- The module name matches the package or the directory (for example
  `fileio`, `scanner`, `cli`).
- The local ID uses `snake_case` (for example `closure_event_ordering`, not
  `ClosureEventOrdering`).
- The local ID has no dot.

## When to add a spec

Add a spec when:

1. You add a code file with new behavior that no spec covers.
2. You add a contract that spans several code regions and no spec holds it.
3. You find a real failure (in an eval run, in production, or in a test)
   that no spec prevents.

Do not add a spec when:

1. An existing spec covers the behavior. Extend that spec.
2. The behavior is an implementation detail with no contract, such as a
   refactor with no change in output.
3. The behavior is a one-off test case or a temporary workaround.

## Review a closure

When `drift status` reports a closure:

1. Run `drift status <hash> -vv`. Read the spec diff and the code diff
   together.
2. Decide: does the new code still satisfy the requirements R1..Rn?
3. If yes, run `drift accept <hash>`.
4. If no, fix the code, or change the spec text, or fix the link.

The reviewer checks R1..Rn. The reviewer does not rubber-stamp. A green
`drift check` confirms content alignment only. See
`cli.todo_alignment_vs_correctness`.
