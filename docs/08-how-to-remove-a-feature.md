<!-- d~start(+docrem, :docs.chapter_08_remove_feature) -->

# How to remove a feature

[&larr; How to change a spec](07-how-to-change-a-spec.md) | [Index](index.md) | [How the review is ordered &rarr;](09-how-the-review-is-ordered.md)

This chapter removes a feature cleanly. When you delete a feature, the spec
and the marker both go away. Drift reports NODE_REMOVED events, and the
agent accepts them. A wrong removal leaves orphan state. A correct removal
is clean.


## Remove the spec and the marker

Remove the `delete_todo` feature from chapter 4. Tell the agent:

```
Remove the delete_todo feature. Delete the spec, remove the marker,
and clean up the drift state.
```

The agent:

1. Deletes the spec from `app.drift.md`.
2. Removes the start and end declarations (the marker lines) from the code.
3. Removes the code, or leaves it unmarked if another feature uses it.

## Drift finds the removal

The spec and the marker are now gone from the scan. The agent runs
`drift status`:

```bash
$ drift status
2 open closures
b4c8d2e9  marker removed     +dtodo               0 citers, 0 markers
c5d9e3f0  spec removed       :app.delete_todo     0 citers, 0 markers
```

The marker and the spec are gone from the scan but still in the baseline.
The edge between them has no endpoint. The agent cleans this up.

## Remove the link and accept

The agent removes the link from the marker declaration and accepts both
closures:

```bash
$ drift accept b4c8d2e9
Closure b4c8d2e9 resolved.

$ drift accept c5d9e3f0
Closure c5d9e3f0 resolved.
```

The agent checks the result with `drift check`:

```bash
$ drift check
PASS
```

The feature is removed. No orphan state remains.

## Problems to avoid

Two problems can occur during a removal. If you remove only the spec, the
marker stays in the scan with no spec to link to, and the edge breaks. If
you remove only the marker, the spec has no code.

Always remove both sides: the spec from the `.drift.md` file and the marker
from the code. Also remove the link from the marker start declaration before
the accept, or the link stays in the baseline after both endpoints are gone.


## Try it yourself

<!-- d~start(+docrem_ex, :docs.chapter_08_remove_feature) -->

**Goal:** Remove a feature from your project. Tell the agent to delete the
spec, remove the marker, remove the link, and accept the closures.

**Check:** The agent's `drift check` prints `PASS`, and the spec and marker
counts are smaller. No orphan marker or spec remains.

<!-- d~end(+docrem_ex) -->

---

<!-- d~start(+docnav8, :docs.page_navigation) -->
[&larr; How to change a spec](07-how-to-change-a-spec.md) | [Index](index.md) | [How the review is ordered &rarr;](09-how-the-review-is-ordered.md)
<!-- d~end(+docnav8) -->


<!-- d~end(+docrem) -->