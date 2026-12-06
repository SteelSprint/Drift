<!-- d~start(+docfeat, :docs.chapter_04_add_feature) -->

# How to add a feature

[&larr; How to add drift to a project](03-how-to-add-drift-to-a-project.md) | [Index](index.md) | [How to fix a bug &rarr;](05-how-to-fix-a-bug.md)

This chapter adds a feature to the todo app and shows the full agent
workflow. The feature is "delete todo". The agent writes the spec, writes
the code, places the marker, links it, and checks the result. You use this
workflow every time the agent adds something.


## Prompt the agent

You prompt. The agent writes the specs and the code. A typical prompt:

```
Add a feature that lets users delete their own todos. Only the todo
owner can delete. Return an error if another user tries.
```

The agent turns the prompt into a spec that the scanner can check against
the code.

## Write the spec

The agent adds the spec to `app.drift.md`:

<!-- d~ignoreStart() -->
```markdown
## delete_todo

Delete a todo item. Only the owner can delete the todo. Return an error
if the requester is not the owner.
```
<!-- d~ignoreEnd() -->

What makes a good spec? The answer is specificity without rigidity. "Only
the owner can delete" is checkable and stable across refactors. "Check the
owner with the user_id field" is too specific. It breaks if the field is
renamed. "Handle errors correctly" is too vague to check.

## Write the code and place the marker

The agent writes the code and wraps it with a marker:

<!-- d~ignoreStart() -->
```python
# d~start(+dtodo, :app.delete_todo)
def delete_todo(todo_id, requester_id):
    todo = next((t for t in todos if t["id"] == todo_id), None)
    if todo is None:
        raise ValueError("todo not found")
    if todo["owner"] != requester_id:
        raise PermissionError("not the owner")
    todos.remove(todo)
# d~end(+dtodo)
```
<!-- d~ignoreEnd() -->

The marker wraps the whole function. The marker ID `dtodo` contains no dot.
The scanner hashes the lines between the declarations. It leaves out the
declaration lines.

## Check the result

The agent runs `drift status`, accepts the new nodes, and runs `drift
check`:

```bash
$ drift check
PASS
```

The feature is tracked. A later change to the spec or to the code inside
the marker makes a closure for the agent to review. The agent did the whole
feature, from the prompt to the tracked code.


## Try it yourself

<!-- d~start(+docfeat_ex, :docs.chapter_04_add_feature) -->

**Goal:** Prompt your agent to add another feature to the todo app, such
as "mark a todo as complete" or "edit the todo title". Watch the agent
write the spec, place the marker, link them, and run `drift status`.

**Check:** The agent's `drift check` prints `PASS`. The spec and marker
counts are larger.

<!-- d~end(+docfeat_ex) -->

---

<!-- d~start(+docnav4, :docs.page_navigation) -->
[&larr; How to add drift to a project](03-how-to-add-drift-to-a-project.md) | [Index](index.md) | [How to fix a bug &rarr;](05-how-to-fix-a-bug.md)
<!-- d~end(+docnav4) -->


<!-- d~end(+docfeat) -->