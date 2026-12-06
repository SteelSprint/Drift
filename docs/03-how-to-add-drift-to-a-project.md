<!-- d~start(+docaddp, :docs.chapter_03_add_drift_to_project) -->

# How to add drift to a project

[&larr; Getting started](02-getting-started.md) | [Index](index.md) | [How to add a feature &rarr;](04-how-to-add-a-feature.md)

This chapter adds Drift to an existing codebase. The example is a small
Python todo app. You see what the agent does during setup: reads the code,
writes specs for it, places markers, and accepts the first closures. Every
new Drift user does this.

If you have no project, create a simple `app.py` with a few functions. We
use this todo app in the rest of the book:

```python
todos = []

def create_todo(title, user_id):
    if not title:
        raise ValueError("title must not be empty")
    todo = {"id": len(todos) + 1, "title": title, "owner": user_id}
    todos.append(todo)
    return todo

def list_todos(user_id):
    return [t for t in todos if t["owner"] == user_id]
```


## Read the existing code

Tell the agent to read the code and find the rules:

```
Run drift skill, then read this codebase. Find the main rules and
behaviors. Write one spec for each rule. Place markers around the code
that implements each rule.
```

The agent reads `drift skill`, reads the code, and finds the behaviors that
are rules, not details. In the todo app, two good specs are:

- "The title must not be empty" (the check in `create_todo`)
- "Todos are scoped per user" (the filter in `list_todos`)

These are rules that the project enforces. If the agent later breaks one,
Drift catches it.

## Write the specs

The agent writes each rule as a spec in a `*.drift.md` file:

<!-- d~ignoreStart() -->
```markdown
# app

## create_todo

Create a new todo item. The title must not be empty. Return the new todo
with an auto-incremented id.

## list_todos

List all todos that belong to the requesting user. Do not return todos
owned by other users.
```
<!-- d~ignoreEnd() -->

The specs are short. That is the point. A good spec holds the rule in one
or two sentences. It does not force an implementation. "The title must not
be empty" is checkable. "Call len(title) == 0 on line 4" is too rigid. It
breaks on a refactor.

## Place the markers

Next, the agent wraps the code with markers:

<!-- d~ignoreStart() -->
```python
# d~start(+ctodo, :app.create_todo)
def create_todo(title, user_id):
    if not title:
        raise ValueError("title must not be empty")
    todo = {"id": len(todos) + 1, "title": title, "owner": user_id}
    todos.append(todo)
    return todo
# d~end(+ctodo)
```
<!-- d~ignoreEnd() -->

The marker ID `ctodo` contains no dot. Any text file can hold a marker:
Python, Go, JavaScript, YAML, and more. The scanner hashes the lines
between the declarations. It leaves out the declaration lines.

## Review and accept

The agent runs `drift status`:

```bash
$ drift status
4 open closures
a1b2c3d4  spec added       :app.create_todo     1 citers, 1 markers
b2c3d4e5  marker added     +ctodo               1 citers, 1 markers
...
```

The new specs and markers make closures. They are in the scan but not in
the baseline. The agent reviews each closure with `drift status <hash>`,
checks that the spec matches the code, and runs `drift accept <hash>` to
set the baseline.

After the agent accepts all the closures, it runs `drift check` again:

```bash
$ drift check
PASS
```

Your todo app is now tracked. A later change to a spec or its code makes a
closure for the agent to review.

## What to commit to git

Commit these files to git. They are shared baselines:

- `.drift/state.xml`: the baseline state
- `.drift/baselines.bin`: the content snapshots
- `*.drift.md`: the spec files
- `drift.jsonc`: the project settings (optional)

The `.drift/.gitignore` file (written by `drift init`) already excludes the
local files, such as `drift-session.lock` and `friction.json`. You do not
need to manage it.


## Try it yourself

<!-- d~start(+docaddp_ex, :docs.chapter_03_add_drift_to_project) -->

**Goal:** Take the todo app above (or a small project of your own). Give
Drift to your agent. Tell the agent to read the code, write the specs,
place the markers, link them, and accept the closures.

**Check:** The agent's `drift check` prints `PASS`. Then tell the agent to
edit one function inside a marker and run `drift status` again. A closure
appears with the changed marker and its spec.

<!-- d~end(+docaddp_ex) -->

---

<!-- d~start(+docnav3, :docs.page_navigation) -->
[&larr; Getting started](02-getting-started.md) | [Index](index.md) | [How to add a feature &rarr;](04-how-to-add-a-feature.md)
<!-- d~end(+docnav3) -->


<!-- d~end(+docaddp) -->