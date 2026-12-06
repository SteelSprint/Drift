<!-- d~start(+docrefac, :docs.chapter_06_refactor) -->

# How to refactor a module

[&larr; How to fix a bug](05-how-to-fix-a-bug.md) | [Index](index.md) | [How to change a spec &rarr;](07-how-to-change-a-spec.md)

Drift flags every content change inside a marker, including a refactor.
This chapter shows why.


## A refactor makes drift

Refactor the todo app. Suppose the agent moves the validation out of
`create_todo` into a helper:

<!-- d~ignoreStart() -->
```python
def validate_title(title):
    if not title:
        raise ValueError("title must not be empty")
    if len(title) < 3:
        raise ValueError("title must be at least 3 characters")

# d~start(+ctodo, :app.create_todo)
def create_todo(title, user_id):
    validate_title(title)
    todo = {"id": len(todos) + 1, "title": title, "owner": user_id}
    todos.append(todo)
    return todo
# d~end(+ctodo)
```
<!-- d~ignoreEnd() -->

The behavior is the same. But the content inside the `ctodo` marker
changed: the validation moved out. The agent runs `drift status`:

```bash
$ drift status
1 open closure
c4d5e6f7  marker changed     +ctodo               1 citers, 1 markers
```

Drift flagged the change. Why? The refactor did not change the behavior.

## Why Drift does not skip a refactor

Drift cannot tell a refactor from a behavior change. A hash change is a
hash change. Drift sees that the bytes inside the marker changed, nothing
more. It does not decide whether the change is structural or behavioral.

That design is correct. A refactor that changes behavior by accident is the
most dangerous bug. It looks safe in a diff, but it can add a hidden
regression. Drift flags every change, so the agent must check: "I moved
this code. Did I also change what it does?"

The agent reads the diff, confirms that the change is structural, and
accepts. The review takes a few seconds and gives a safety guarantee.

## Where to put a marker

You can reduce refactor noise. Put the marker on the **public entry-point
function**: the function that the spec describes, not on an internal
helper.

In the example, the marker wraps `create_todo`, not `validate_title`. When
the agent changes `validate_title` (more logic, a renamed variable) and the
call `validate_title(title)` stays inside the marker, the `ctodo` marker
does not change.

If you mark every internal helper, you mark too much. Use one marker per
spec, on the entry point. Keep the helpers outside.

## Move a marker to a new place

Sometimes a refactor moves the code to another file or function. Then:

1. The agent places the marker around the new location.
2. The agent removes the marker from the old location.
3. `drift status` reports NODE_REMOVED for the old marker and NODE_ADDED for
   the new one.
4. The agent links the new marker to the spec (if the marker ID changed) and
   accepts both closures.

The spec does not change. Only the marker moves.


## Try it yourself

<!-- d~start(+docrefac_ex, :docs.chapter_06_refactor) -->

**Goal:** Tell your agent to pick a function inside a marker and move two
or three lines into a helper outside the marker. Then tell the agent to
run `drift status` and read the diff. Confirm that the change is
structural.

**Check:** The diff shows the extraction. The spec still describes the
behavior of the function. The agent accepts the closure.

<!-- d~end(+docrefac_ex) -->

---

<!-- d~start(+docnav6, :docs.page_navigation) -->
[&larr; How to fix a bug](05-how-to-fix-a-bug.md) | [Index](index.md) | [How to change a spec &rarr;](07-how-to-change-a-spec.md)
<!-- d~end(+docnav6) -->


<!-- d~end(+docrefac) -->