# Drift - Deterministic spec verification for Spec-Driven Development

Drift is a deterministic markdown synchronization tool for spec-driven development: Drift keeps a Markdown
spec and the code that claims to implement it from disagreeing in silence.

The tool runs entirely locally and is designed to work well with the `git` CLI.

## What programming language ecosystems does Drift support?

Drift supports every programming language. Even HTML.

## 1. Install

macOS or Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.sh | bash
```

Windows:

```powershell
irm https://raw.githubusercontent.com/SteelSprint/Drift/main/scripts/install.ps1 | iex
```

## 2. Prompt your agent to set it up

Tell your agent:

```
Run `drift skill`, then initialize drift in this project and write specs for
the rules this code already follows.
```

That is the entire setup.

## 3. The vocabulary

**Spec.** A `##` section of a Markdown file. The `#` heading names the module
and the `##` heading names the spec, so `:main.slug_shape` points at the
`slug_shape` section of `main.drift.md`.

**Marker.** A region of code, named `+slug_shape` on a comment line above it
and on a comment line below it. `drift mark` writes both lines and uses the
comment syntax of the file type.

**Closure.** What Drift reports when a spec or a marked region changes after
the last review: the node that moved, plus every spec that cites it. `drift
status` lists them, `drift status <hash>` explains one, and `drift accept`
clears one.

Your agent handles the rest.

## Teach your own AI

The manual ships inside the binary, so you can hand it to the agent you
already use.

```bash
drift skill > drift-skill.md
for s in $(drift docs | sed -n 's/^  \([a-z0-9.-]*\)$/\1/p'); do drift docs "$s"; done > drift-manual.md
```

That writes the 765-line guide and a 1,242-line manual covering twelve
chapters. Give both files, plus the code you plan to mark, to your AI and ask
it what you would ask a colleague: how to mark a TypeScript handler, where a
spec belongs when two modules share a rule, what to do about the closure it
just opened. Every answer comes from the version you installed, not from a
website that may be three releases behind.

## FAQ

**What does it actually compare?**
Hashes. A spec's section text gets one hash, a marked code region gets
another, and both are compared against the hashes from the last accept. A
difference opens a closure.

**Why did my first check fail?**
Writing a spec adds a node that no one has reviewed. The gate treats that
like any other change. Review the closure and accept it.

**Why was my accept refused?**
Two reasons. The token rotates, so use the one from the review you just
read. And accepts that arrive within a few seconds of each other are treated
as unreviewed, because a rubber stamp defeats the gate.

**Why does it see my `node_modules` folder?**
Every text file in the tree is scanned. Vendored trees, `.git`, and build
output need a `drift.ignore` at the project root, one path prefix per line:

```
node_modules/
.git/
dist/
```

The scan is cheap either way: 2,000 files in 42 ms. The file is for silence,
not speed.

**Which languages work?**
Any. A marker is a comment, and `drift mark` picks the comment syntax for the
file type. Python, Go, Terraform, YAML, and SQL all worked without
configuration.

**Where do the specs live?**
In `main.drift.md`, as level-two sections. Split them across files by linking
each file from the `## Imports` section of `main.drift.md`.

**Does it send anything anywhere?**
No. The binary makes no network calls and writes no telemetry. State lives in
`.drift/` in your repository, and you commit it.

**What does it cost to run?**
About 7 MB of static binary with two Go dependencies, and roughly 30 ms of
work from `drift init` to a passing gate. The review time is yours.

**Do I have to write the specs?**
No. The agent writes them from the code, and your job is to read them and
say whether they are true. That review is the reason to adopt the tool; a
spec nobody read is worse than no spec.

## This repository

<!-- d~start(+selfhost, :principles.self_hosting) -->
Drift tracks its own specs. Every feature, every command, and every design
decision in this repository has a spec. `make build` runs `drift check` as a
gate. The build fails when a spec drifts from its code. There are no
exceptions. [Browse the specs](docs.drift.md).
<!-- d~end(+selfhost) -->

MIT licensed. The projects this one borrowed ideas from, and where each of them
wins, are in [PRIOR_ART.md](PRIOR_ART.md). Issues and patches are welcome;
there is no contributor guide yet.
