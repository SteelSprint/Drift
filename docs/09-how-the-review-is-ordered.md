<!-- d~start(+docrdo, :docs.chapter_09_review_order) -->

# How the review is ordered

[&larr; How to remove a feature](08-how-to-remove-a-feature.md) | [Index](index.md) | [How to architect good specs &rarr;](10-how-to-architect-good-specs.md)

Some changes open more than one closure. The closures wait on each other.
A closure that adds a link into a spec that another closure adds must wait.
You accept the foundation first. Then the record stays valid at every step.


## Read the order

Make two changes at once. Add a new spec `app.done`, and make the existing
spec `app.delete_todo` cite it. Tell the agent to add the feature, then run
`drift status`.

`drift status` groups the closures by the order to accept them:

```
2 open closures

ready
a1b2c3d4  spec added       :app.done           1 citers, 1 markers

blocked by a closure in this review
e5f6a7b8  spec changed     :app.delete_todo    2 citers, 1 markers  after a1b2c3d4
```

- **ready** means the closure waits on no one. You can accept it now.
- **blocked by a closure in this review** means the closure adds a link
  into a node that another open closure adds. The `after` note names the
  closure to accept first, and that closure is in the same listing.

The headings appear only when a closure is blocked. When every closure is
ready, `drift status` prints one flat list, so the common case stays quiet.

## Accept the foundation first

The agent reviews and accepts the ready closure:

```
drift status a1b2c3d4 -vvv
drift accept a1b2c3d4 <token>
```

Then it reviews and accepts the closure that was blocked:

```
drift status e5f6a7b8 -vvv
drift accept e5f6a7b8 <token>
```

If you accept the blocked closure first, `drift accept` refuses it. The
refusal names the closure to accept first:

```
accept refused: this closure adds a link app.delete_todo → app.done, but
app.done is not accepted yet. Accept closure a1b2c3d4 first.
```

## Why the order matters

The record must never hold an edge into a node it does not have. If the
edge went in first, the record would point at a spec that is not there.
The order keeps the record valid at every step. A closure that waits on
no one is always ready, so the order never deadlocks.


## Try it yourself

<!-- d~start(+docrdo_ex, :docs.chapter_09_review_order) -->

**Goal:** Add a new spec and cite it from an existing spec in one change.
Ask the agent to run `drift status` and accept the closures in order.

**Check:** The first `drift status` puts one closure under the `blocked by
a closure in this review` heading, and its `after` note names the
prerequisite. The agent accepts the prerequisite first. A final
`drift check` prints `PASS`.

<!-- d~end(+docrdo_ex) -->

---

<!-- d~start(+docnav9, :docs.page_navigation) -->
[&larr; How to remove a feature](08-how-to-remove-a-feature.md) | [Index](index.md) | [How to architect good specs &rarr;](10-how-to-architect-good-specs.md)
<!-- d~end(+docnav9) -->


<!-- d~end(+docrdo) -->