<!-- d~start(+docindex, :docs.index) -->
# Drift documentation

[Getting started &rarr;](01-why-drift-exists.md)

Drift keeps your specs and your code aligned. Your agent writes both.
Drift compares them.

First time? Start with [Why drift exists](01-why-drift-exists.md).

## Chapters

1. **[Why drift exists](01-why-drift-exists.md)**: the problem. Intent
   drifts from code at agent speed. Sync makes agents stronger.

2. **[Getting started](02-getting-started.md)**: install Drift, give it to
   your agent, and watch it work.

3. **[How to add Drift to a project](03-how-to-add-drift-to-a-project.md)**:
   the agent reads the existing code, writes specs for it, places markers,
   and resolves the closures.

4. **[How to add a feature](04-how-to-add-a-feature.md)**: you prompt the
   agent. It writes the spec, the code, and the marker, then checks the
   alignment.

5. **[How to fix a bug](05-how-to-fix-a-bug.md)**: the repair loop. Drift
   finds the misalignment. The agent reads the diff, decides what is wrong,
   and fixes it.

6. **[How to refactor a module](06-how-to-refactor-a-module.md)**: why Drift
   flags a refactor, where to put the marker, and how to move a marker
   across files.

7. **[How to change a spec](07-how-to-change-a-spec.md)**: edit a spec.
   Drift propagates the change along the link graph. The agent updates the
   affected code.

8. **[How to remove a feature](08-how-to-remove-a-feature.md)**: a clean
   removal. Delete the spec, remove the marker, remove the link, and accept
   the closure.

9. **[How the review is ordered](09-how-the-review-is-ordered.md)**: some
   changes open closures that wait on each other. `drift status` marks each
   one ready or blocked, and you accept the foundation first.

10. **[How to architect good specs](10-how-to-architect-good-specs.md)**:
    layer specs from intent to implementation, split prose from requirements,
    keep the graph acyclic, and use exact terms and descriptive IDs.

## Guides in the CLI

- **`drift skill`**: the full agent guide (what your LLM reads)
- **`drift help`**: the command reference
- **`drift docs <section>`**: the same chapter text, in the terminal

---

<!-- d~start(+docnavs, :docs.page_navigation) -->
[Index](index.md) | [Getting started &rarr;](01-why-drift-exists.md)
<!-- d~end(+docnavs) -->
<!-- d~end(+docindex) -->
