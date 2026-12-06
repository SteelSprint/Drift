<!-- d~start(+docsteer, :docs.chapter_07_change_spec) -->

# How to change a spec

[&larr; How to refactor a module](06-how-to-refactor-a-module.md) | [Index](index.md) | [How to remove a feature &rarr;](08-how-to-remove-a-feature.md)

So far the code changed and Drift caught the mismatch. Now we change a spec
and watch Drift move the change along the link graph. Here Drift becomes a
control plane: one spec edit shows you every piece of code that depends on
the spec.


## Change the spec

Tighten a rule in the todo app. The original spec is:

<!-- d~ignoreStart() -->
```markdown
## create_todo

Create a new todo item. The title must not be empty. Return the new todo
with an auto-incremented id.
```
<!-- d~ignoreEnd() -->

Now you want a minimum title length. You change the spec:

<!-- d~ignoreStart() -->
```markdown
## create_todo

Create a new todo item. The title must not be empty and must have at
least three characters. Return the new todo with an auto-incremented id.
```
<!-- d~ignoreEnd() -->

The spec content changed. The agent runs `drift status`:

```bash
$ drift status
1 open closure
d5e6f7a8  spec changed     :app.create_todo     1 citers, 1 markers
```

Drift found the spec change.

## Drift moves the change along the graph

If other specs link to `app.create_todo`, those specs also appear in the
closure. This is the **citer chain**: when a spec changes, every spec that
links to it, directly or through another spec, is suspect.

Suppose `app.delete_todo` cites `app.create_todo`, because both work with
todo items. The link graph is:

```
app.create_todo  (changed)
  <- cited by app.delete_todo
    <- cited by app.api_handler
```

All three specs are in the closure. Every marker that links to those specs
is in the closure too. The closure is the full set of code that the spec
change affects.

## The agent uses the closure as a list of work

The closure tells the agent what the change affects. The agent:

1. Reads the closure members: the specs and markers.
2. Reads the diff: what changed in the spec.
3. Updates the code inside each marker to match the new spec.
4. Accepts the closure.

For the title-length change, the agent checks the `create_todo` marker. If
the code already enforces the three-character minimum (the agent may have
added it in chapter 5), the spec and the code agree, and the agent accepts.
If not, the agent adds the check and accepts.

If `delete_todo` or `api_handler` need changes too, the agent sees them in
the closure and fixes them before the accept. You do not search the code for
other users of the rule. The link graph already knows.

## The control plane

This is specs as a control plane. One spec edit shows the full downstream
effect. The agent updates the affected code. You review the result.

You do not search the codebase for dependencies. Drift shows them through
the link graph. The key point: you steer the project by editing a spec.


## Try it yourself

<!-- d~start(+docsteer_ex, :docs.chapter_07_change_spec) -->

**Goal:** Edit a spec in your project. Make a requirement stricter or
looser. Then tell the agent to run `drift status` and read the closure. If
you have links between specs, the closure holds the dependent specs.

**Check:** Read the closure output. Tell the agent to update the affected
code, then accept the closure.

<!-- d~end(+docsteer_ex) -->

---

<!-- d~start(+docnav7, :docs.page_navigation) -->
[&larr; How to refactor a module](06-how-to-refactor-a-module.md) | [Index](index.md) | [How to remove a feature &rarr;](08-how-to-remove-a-feature.md)
<!-- d~end(+docnav7) -->


<!-- d~end(+docsteer) -->