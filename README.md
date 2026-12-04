# Drift: catch when code drifts from your rules

You prompt an agent. The agent writes code fast. Then it drifts away from
your request. Each edit adds a small assumption that you did not approve.
Over a long task, the assumptions add up. Drift finds this drift.

Drift gives your agent:

- **Accuracy.** The agent checks its own work against your rules before it
  reports that the task is done.
- **Fewer prompts.** You say what you want one time. The agent uses it for
  every later edit.
- **Memory.** Your rules live in the repository. Drift links each rule to
  the code that implements it.
- **Fewer mistakes.** When a change breaks a rule, the agent finds the
  problem before you do.
- **Good pushback.** If you ask for something that goes against your own
  rules, the agent tells you.
- **Reliability on long tasks.** Drift checks the work often. A 50-step task
  cannot collect 50 small wrong turns.
- **Work that outlives the chat.** Close the tab, start again, or give the
  work to another agent. The rules stay in the repository.

## No new workflow

Keep your usual prompts. Drift is a tool for your agent, not a tool for you
to learn. The agent writes the specs, places the markers, runs the checks,
and resolves the drift. You review the work.

Three terms. A **spec** is a rule or a requirement in plain English. A
**marker** wraps the code that implements one spec. **Drift** is the signal
that fires when the spec and the code disagree. Read [Why drift
exists](docs/01-why-drift-exists.md) for the full picture.

## Quick start

1. Install Drift (see [Install](#install)).
2. Give the binary to your LLM agent. Tell the agent to run `drift skill`.

The agent learns the rest from `drift skill`: how to write specs, place
markers, link them, check for drift, and resolve it. You prompt. The agent
works.

## Documentation

The full documentation lives in [`docs/`](docs/index.md). Read [Why drift
exists](docs/01-why-drift-exists.md) for the problem and the solution. Read
[Getting started](docs/02-getting-started.md) to install Drift and hand off
the work to your agent.

## Install

**macOS and Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.ps1 | iex
```

To pin a version:

```bash
# macOS and Linux
curl -fsSL https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.sh | DRIFT_VERSION=v1.0.0 bash

# Windows
$env:DRIFT_VERSION='v1.0.0'; irm https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.ps1 | iex
```

The installer writes `~/.local/bin/drift` on macOS and Linux, and
`%USERPROFILE%\.local\bin\drift.exe` on Windows. Set `DESTDIR` to change the
location. To build from source, run `make build`.

## Drift tracks its own specs

<!-- d~start(+selfhost, :principles.self_hosting) -->
Drift tracks its own specs. Every feature, every command, and every design
decision in this repository has a spec. `make build` runs `drift check` as a
gate. The build fails when a spec drifts from its code. There are no
exceptions. [Browse the specs](docs.drift.md).
<!-- d~end(+selfhost) -->
