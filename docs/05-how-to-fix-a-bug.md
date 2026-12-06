<!-- d~start(+docfix, :docs.chapter_05_fix_bug) -->

# How to fix a bug

[&larr; How to add a feature](04-how-to-add-a-feature.md) | [Index](index.md) | [How to refactor a module &rarr;](06-how-to-refactor-a-module.md)

This chapter shows what happens when the agent changes existing code. Here
Drift earns its value: the agent finds its own mistakes before you see
them. We add a change that drifts from the spec, watch Drift catch it, and
walk through the repair.


## The setup

Recall the `create_todo` spec: "The title must not be empty." Now suppose
the agent fixes a bug and also adds a minimum title length. The change is
reasonable, but the spec did not ask for it:

<!-- d~ignoreStart() -->
```python
# d~start(+ctodo, :app.create_todo)
def create_todo(title, user_id):
    if not title:
        raise ValueError("title must not be empty")
    if len(title) < 3:                              # <- new
        raise ValueError("title must be at least 3 characters")
    todo = {"id": len(todos) + 1, "title": title, "owner": user_id}
    todos.append(todo)
    return todo
# d~end(+ctodo)
```
<!-- d~ignoreEnd() -->

The agent added a rule: a title must have at least three characters. The
rule is good, but the spec says only "must not be empty". The two do not
match.

## Drift catches it

The agent runs `drift status`. Drift reports the mismatch:

```bash
$ drift status
1 open closure
a3f7b2c1  marker changed     +ctodo               1 citers, 1 markers
```

Drift caught it. The closure shows that `ctodo` changed. The spec
`app.create_todo` is in the closure too, because the marker links to it.
If other specs cited `app.create_todo` with a link, they would also
appear. Drift moves along the link graph. Chapter 7 shows this.

## Read the diff

The agent runs `drift status a3f7b2c1 -vv` to see the change:

```bash
$ drift status a3f7b2c1 -vv
```

The diff shows the baseline code (the old code) and the current code inside
the marker. You see the two new lines: the minimum-length check. The spec
says "must not be empty". The code now also says "must be at least 3
characters". That is a new rule.

## Decide: is the spec wrong, the code wrong, or the change intended?

This is the center of the repair loop. The agent reads the diff and
decides.

**If the new rule is correct**, the agent updates the spec:

<!-- d~ignoreStart() -->
```markdown
## create_todo

Create a new todo item. The title must not be empty and must have at
least three characters. Return the new todo with an auto-incremented id.
```
<!-- d~ignoreEnd() -->

Then the agent accepts the closure with `drift accept a3f7b2c1`.

**If the new rule is wrong**, the agent removes the check from the code,
then accepts.

**If the change was only structural** (the code and the spec already
agree, and the hash changed for another reason), the agent accepts without
a change.

In all three cases, the agent does not accept on blind trust. It reads the
diff, checks the spec, and decides which side is wrong. That decision,
made before the agent reports done, is what makes the agent more accurate.

## The six drift event types

You meet six types of drift event. Each one means this:

A **NODE_CHANGED** event fires when the hash of a spec or a marker differs
from the baseline. The content changed. This event is the most common.

A **NODE_ADDED** event fires when a new spec or marker appears in the scan
and not in the baseline. This event happens when the agent adds a feature
(chapter 4) or starts Drift on an existing codebase (chapter 3).

A **NODE_REMOVED** event fires when a baseline spec or marker is missing
from the scan. This event happens when you delete a feature (chapter 8).

An **EDGE_ADDED** event fires when a new spec-to-spec link appears. An
**EDGE_REMOVED** event fires when a link disappears from the scan.

An **EDGE_BROKEN** event fires when a link points to a spec that does not
exist. This is usually a typo in the link target, or a deleted target that
a referrer still names.

Each event makes a closure. The agent treats them all the same way: read
the diff, decide what is wrong, fix it, and accept.


## Try it yourself

<!-- d~start(+docfix_ex, :docs.chapter_05_fix_bug) -->

**Goal:** Tell your agent to edit a function inside a marker: add a check,
change a condition, or rename a variable. Then tell the agent to run
`drift status` and read the closure diff with `drift status <hash> -vv`.
Does the code still match the spec?

**Check:** If the code matches the spec, the agent accepts the closure with
`drift accept <hash>`. If the code does not match, the agent fixes the code
or the spec first, then accepts. The agent's `drift check` prints `PASS`
after the accept.

<!-- d~end(+docfix_ex) -->

---

<!-- d~start(+docnav5, :docs.page_navigation) -->
[&larr; How to add a feature](04-how-to-add-a-feature.md) | [Index](index.md) | [How to refactor a module &rarr;](06-how-to-refactor-a-module.md)
<!-- d~end(+docnav5) -->


<!-- d~end(+docfix) -->