<!-- d~start(+docstart, :docs.chapter_02_getting_started) -->

# Getting started

[&larr; Why drift exists](01-why-drift-exists.md) | [Index](index.md) | [How to add drift to a project &rarr;](03-how-to-add-drift-to-a-project.md)

This chapter installs Drift and gives it to your LLM agent. At the end, your
agent writes specs, places markers, and checks its own work.


## Install

**macOS and Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.ps1 | iex
```

The installer writes `~/.local/bin/drift` on macOS and Linux, and
`%USERPROFILE%\.local\bin\drift.exe` on Windows. Add the directory to your
`PATH` if you need to. To build from source, run `make build` (Go 1.26 or
later).

## Give Drift to your agent

Drift is a tool for LLMs. The agent is the main user. It writes the specs,
places the markers, runs the loop, and accepts the closures. You prompt. The
agent works.

After the install, tell your agent to run `drift skill`:

```
Run drift skill to learn how drift works, then initialize drift in
this project.
```

The agent reads the guide, runs `drift init`, and looks through your code
for rules to write as specs. It writes the specs, places markers around the
code, links them, and runs `drift status` to check the alignment.

You do very little here. The agent does the whole setup. Your job is to
review the specs. Do they hold the rules that matter to you?

## What the agent does

<!-- d~ignoreStart() -->
```
drift init          create .drift/, a starter main.drift.md, and drift.jsonc
drift skill         print the agent guide (the agent reads this first)
drift inspect       list specs, markers, and links
drift status        show what changed, one line per item
drift status <hash> show one closure
drift accept <hash> mark a closure as reviewed
```
<!-- d~ignoreEnd() -->

The agent writes the specs (short rules in Markdown), places the markers
(comments around the code), links each marker to its specs, and runs
`drift status`. When the code or a spec changes, Drift derives a closure,
and the agent reviews it.

## Check the setup

Ask the agent to run `drift status` and show you the output:

```bash
$ drift check
PASS
```

Your project is now tracked. The agent wrote the specs, placed the markers,
and accepted the first closures. From here, Drift keeps watch. A change to
either side makes a closure, and the agent reviews it before it reports
done.

You can see the specs and the code at all times. Edit either side. Drift
keeps them in sync.

The next chapter adds Drift to an existing project from the start, so you
can see what the agent does during setup.


## Try it yourself

<!-- d~start(+docstart_ex, :docs.chapter_02_getting_started) -->

**Goal:** Install Drift. Give the binary to your agent. Tell the agent to
run `drift skill`. Let the agent start the project, write a few specs for
existing code, and run `drift status`.

**Check:** The agent's `drift check` prints `PASS`, and the spec and marker
counts are larger. If you see closures, that is fine. The agent has not
accepted them yet. Tell the agent to review and accept each one.

<!-- d~end(+docstart_ex) -->

---

<!-- d~start(+docnav2, :docs.page_navigation) -->
[&larr; Why drift exists](01-why-drift-exists.md) | [Index](index.md) | [How to add drift to a project &rarr;](03-how-to-add-drift-to-a-project.md)
<!-- d~end(+docnav2) -->


<!-- d~end(+docstart) -->