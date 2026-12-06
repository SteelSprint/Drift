<!-- d~start(+docs_chapter_10_architect_specs, :docs.chapter_10_architect_specs) -->

# How to architect good specs

[&larr; How the review is ordered](09-how-the-review-is-ordered.md) | [Index](index.md)

A spec that pours every rule into one flat document is precise and unreadable
at the same time. Good specs hold rigor and readability together. This chapter
shows how to structure a spec layer so it stays clear, consistent, and acyclic
as a project grows.

## Layer from intent to implementation

Organize specs in layers:

- **Top:** goals, principles, and system-wide invariants.
- **Middle:** domain concepts, data models, and module contracts.
- **Bottom:** implementation details and edge-case behavior.

Each layer is complete at its own level of abstraction. A reader stops at the
layer that answers their question and descends only for detail. Links point
upward — implementation cites contract, contract cites intent — so the graph
is a DAG.

## Split prose from requirements

Inside a single spec, separate the *why* from the *what*:

1. **Opening prose:** state the problem, the chosen design, and the rejected
   alternative. A reader accepts a rule more readily when they see what it
   replaces.
2. **Defined terms:** define any domain words the reader needs.
3. **Requirements:** state the rules exhaustively, one checkable clause at a
   time.

Prose carries the reason; requirements carry the precision.

## Keep specs consistent and acyclic

Two specs that touch the same behavior must say the same thing. Never repeat a
rule across layers — cite the authoritative spec in prose instead.

If a back-reference seems necessary, the model is wrong. Fix the structure in
one of three ways:

1. **Extract** the shared statement into a higher spec that both cite.
2. **Merge** the two specs if they describe one concept.
3. **Move** the statement to the higher spec.

## Describe the current state

Write in the active voice and present tense. A spec describes the system as it
stands, not its history. Do not write "previously", "until now", or "used to".
State the problem a rule answers as a present property of the design.

## Use exact terms, descriptive IDs, and predictive labels

- **One term, one concept.** Define each domain word once in a glossary or on
  first use. Replace vague phrases ("a short while", "fast") with figures.
- **Descriptive, namespaced IDs.** Give specs and markers readable names
  (such as `+auth_login_handler` instead of `+alh`, and `:auth.session_expiry`
  instead of `:auth.exp`). Terse abbreviations save a few characters and cost
  clarity on every review.
- **Predictive labels.** Every heading and lead-in must name the content it
  introduces, not an activity or a time.

## Try it yourself

<!-- d~start(+docs_chapter_10_exercise, :docs.chapter_10_architect_specs) -->

**Goal:** Pick one feature in your project and split its specification into
two layers: a short contract spec (what the feature guarantees) and an
implementation spec (how it works) that cites the contract. Give the specs and
markers descriptive, namespaced IDs.

**Check:** `drift check` prints `PASS`, `drift tree` on the contract spec
shows the implementation spec citing it, and there are no cycles or duplicated
rules.

<!-- d~end(+docs_chapter_10_exercise) -->

---

<!-- d~start(+docs_nav_10, :docs.page_navigation) -->
[&larr; How the review is ordered](09-how-the-review-is-ordered.md) | [Index](index.md)
<!-- d~end(+docs_nav_10) -->

<!-- d~end(+docs_chapter_10_architect_specs) -->
