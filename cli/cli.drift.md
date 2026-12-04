# cli

## dispatch

Run dispatches on args[0] to init, status, check, inspect, coverage, accept, help, skill, version, config, or doctor. No args, --help, -h, and help all print the help text with exit code 0. Unknown commands return an error message with help text and exit code 1. Missing args for status/check/inspect/accept return a usage message with an example and exit code 1. Accept accepts 1 arg (a closure hash) plus optional --dry-run. Coverage accepts no positional args; its only command-specific flag is --check. Before any subcommand dispatches, the [dispatch pipeline](./output/output.drift.md#dispatch_pipeline) runs three [uniform prechecks](./output/output.drift.md#uniform_prechecks): (0) global_flag_stripping removes --json/--no-color/--color= from args (see [global flags](./output/output.drift.md#global_flags)), (1) the help_flag check, and (2) the unknown_flag_rejection check. All run for every subcommand including those that take no arguments (init, status, skill, coverage). The version command flows through dispatch like every other command (see [version in dispatch](./output/output.drift.md#version_in_dispatch)).

## docs_command

`drift docs` prints the list of documentation sections, one per line, from the embedded `docs/` folder (see [docspkg.embed](../docs/docs.drift.md#embed)). A `*.drift.md` file in that folder is not a section; the embed skips it. `drift docs <section>` prints one section. A section name is the file name without its `.md` suffix and without its leading `NN-` number, so `01-why-drift-exists.md` is `why-drift-exists`. An unknown section is an error with exit 1 that lists the sections. The command never reads the filesystem and never locks state.

## short_names

The four commands of the daily loop have one-letter names: `drift s` for `status`, `drift c` for `check`, `drift i` for `inspect`, and `drift a` for `accept`. Each is one more entry in `cli.Registry` that points at the same command, and the command's `Meta` carries the letter in its `Alias` field. There is no prefix matching: `drift st` is an unknown command, because a prefix match would change meaning when a new command is added. Only these four commands have a short name; `c` means `check`, not `coverage`. `drift help` shows the short name next to the command. Output and `Next:` hints always use the full name, so a reader always sees the real command. An entry whose table key differs from `Meta().Name` is a short name; `drift help` skips it as a separate entry and shows the alias on the full entry.

## dispatch_lock_modes

Before a command's Run, the dispatcher opens the fileio.Session according to the command's Meta().Lock mode (see cli.command_meta):
  LockNone (help, skill, version) — no Session is opened; Context.Sess is nil. The command never touches .drift/.
  LockRequire (status, check, inspect, coverage, accept, config, doctor) — the dispatcher calls fileio.Begin. On ErrNotInitialized (no .drift/state.xml) it returns the prescriptive error "&lt;cmd&gt;: project not initialized here. Run 'drift init' first." with exit code 2, and NO .drift/ directory is created (see [no read side effects](../principles.drift.md#no_read_side_effects)). Any other Begin error (lock failure, I/O) is an ErrorResult with exit code 2.
  LockInit (init only) — the dispatcher calls fileio.BeginCreate, which creates .drift/ so init can write state. Init is the single command that may create .drift/.
This contract REPLACES the former behavior where every dispatch unconditionally created .drift/state.lock via MkdirAll. It also means the state store's own not-found error (cli.prescriptive_error_contract) is unreachable through the CLI for uninitialized projects — dispatch preempts it uniformly for all LockRequire commands. The same error shape remains the contract for direct orchestrator callers (tests, eval harness).

## command_meta

Meta is the single source of truth for per-command metadata: Name, Alias, Short, Usage, Flags, and Lock. Alias is the one-letter short name when the command has one (see [short names](#short_names)), and empty otherwise. Lock is a LockMode enum — LockNone (no .drift/ access), LockRequire (state access; requires an initialized project), LockInit (creates .drift/; only init). The dispatcher reads Meta().Lock before Run to decide session handling (see cli.dispatch_lock_modes). Every command MUST declare its Lock mode explicitly; the zero value LockNone is only correct for commands that never touch state. LockNone commands receive Context.Sess == nil and MUST NOT dereference it — the dispatcher guarantees nil, and a LockNone command that touches Sess is a programming error that the Registry smoke test (TestLockMode_LockNoneCommandsRunWithNilSess) must catch. See cli.dispatch_lock_modes and [no read side effects](../principles.drift.md#no_read_side_effects).

## coverage_command

The coverage command takes no positional arguments and has no command-specific flag. It calls orchestrator Coverage (see orch.coverage_report) and renders a CoverageResult; it is read-only and never mutates state. When the project is not initialized (.drift/state.xml missing), the DISPATCH layer refuses before the command runs: "coverage: project not initialized here. Run 'drift init' first." with exit code 2 and no .drift/ created (see cli.dispatch_lock_modes) — coverage adds no duplicate message of its own. Exit code is 0 on every successful run; the target is enforced by `drift check`, not here. Any other orchestrator error (corrupt state, I/O failure) returns an ErrorResult with exit 1. The command table in the help text lists coverage with a one-line description; `drift coverage --json` renders the same report as structured JSON for build tools. See cli.dispatch, cli.coverage_config, orch.coverage_report, cli.coverage_output.

## coverage_output

The coverage report renders in all three output modes. PLAIN/COLOR follow a Jest-summary-inspired shape: (1) a stat block with labeled lines — Specs (N linked to a marker, M without a marker), Markers (total, linked), Lines (covered of total with percentage, linked count), Files (N of M contain markers, plus the spec-layer line count) — always rendered, never omitted, so the numbers are self-explanatory; (2) an indented "what this means" legend explaining the terms: covered = lines inside a marker range whose edits drift detects; linked = subset whose marker is tied to a spec, so changes open closures pulling in the spec and its citers; specs without markers are visible but unenforced, with the fix (wrap the code in a marker whose start declaration links the spec); (3) a per-file table: files WITH markers first, one row each with a ✓ symbol, path, covered/total, and marker count; then a "Without markers" section where each directory whose ENTIRE subtree contains no marker-bearing file collapses to one row labeled "dir/*" with a · symbol and summed line counts (zero-marker files inside a directory that contains marker files elsewhere are listed individually with a ✗ symbol, so nothing hides in a partially covered directory); (4) a closing interpretive line ("Checked N files. P% of lines are under spec protection."). Percentages are rendered by the presenter from raw counts; a zero denominator renders "n/a". An empty walk (no files) renders a short guidance line. COLOR applies the theme to symbols, stats, and the legend; structure is identical to Plain. JSON: a flat "files" array over ALL walked files (zero-marker files included, .drift.xml spec files excluded) with raw counts only (path, totalLines, coveredAny, coveredLinked, markers, linkedMarkers) plus a "totals" object (filesWalked, filesWithMarkers, totalLines, coveredAny, coveredLinked, markersTotal, markersLinked, specLines, specsTotal, specsLinked). JSON never carries percentages, legend text, or symbols. JSON field contract: additive only — fields are never removed or repurposed across releases. See cli.coverage_command, orch.coverage_report.

## help_flag

For EVERY subcommand (init, status, check, inspect, coverage, accept, skill), if args[1] is --help or -h, the CLI prints that subcommand's usage text with exit code 0 and does NOT dispatch the subcommand. This check happens uniformly at the top of Run before the switch, so it works for subcommands that take no arguments (init, status, skill) as well as those that take arguments. Each subcommand's usage text describes its syntax, purpose, and a short example. Top-level `drift` (no args), `drift help`, `drift --help`, and `drift -h` all print the main help text with exit code 0.

## unknown_flag_rejection

When any arg to a subcommand starts with `--` and is not a recognized flag for that subcommand, the CLI prints "unknown flag: --XYZ" with exit code 1 and does NOT dispatch the subcommand. This prevents silent misinterpretation where a mistyped or unsupported long flag would be treated as a positional argument (e.g. `drift status --json` must NOT parse `--json` as a global flag). Recognized long flags per subcommand: `--help` for all subcommands, and `--dry-run` and `-v`/`-vv`/`-vvv` are handled for every command before this check. `drift status`, `drift inspect`, `drift accept`, and `drift check` accept the short verbosity flags `-v`, `-vv`, and `-vvv`. Any other `--foo` is rejected. Short flags follow the same rule: `-h` is recognized for all subcommands; any other `-x` short flag is rejected as "unknown flag: -x". This check runs AFTER the help_flag check, so `--help` is always honored even on subcommands where it is the only recognized flag. NOTE: The global flags --json, --no-color, and --color= are stripped by the global_flag_stripping pre-pass BEFORE this check runs, so they never trigger unknown_flag_rejection. See [global flag stripping](./output/output.drift.md#global_flag_stripping) and principles.specs_are_truth.

## init_import_hint

The init success message includes one line teaching the import mechanism: how to split specs across files (a link to each file in the ## Imports section of main.drift.md) and the rule that only imported files are scanned. See cli.init_template, cli.todo_unimported_warning.

## no_bulk_accept

DESIGN PRINCIPLE: drift intentionally provides NO command to accept, acknowledge, or dismiss multiple closures at once. `drift accept &lt;hash&gt;` accepts exactly ONE closure per invocation — there is no `--all`, no glob, no multi-arg form, and none will be added. This friction is deliberate and is the whole point of the tool: a bulk accept would let an LLM blindly mark everything as reviewed without actually reviewing the changes, which would make drift useless as a spec-code sync tool. The intended workflow is: `drift status` (see which closures drifted) → `drift status <hash>` (review one closure) → `drift accept &lt;hash&gt;` (resolve ONE closure at a time, after reviewing it). The one-closure-at-a-time accept is the enforcement point: the accept case dispatches to orch.AcceptClosure with exactly args[1] (hash) — a single string, never a slice. Beyond this structural rule, a runtime rate-limit layer (cli.accept_friction_block) blocks rapid sequences of accepts to prevent blind batch dismissal. See principles.friction.

## help

The help command prints, via the [help generator](./output/output_impl.drift.md#help_generator), a multi-line reference: tool description, a prominent "First time? Run drift skill" suggestion, all commands with syntax and their short names where they exist (see [short names](#short_names)): status, check, inspect, accept, coverage, config theme, doctor, help, skill, and version, global flags (--json, --dry-run, -v/-vv/-vvv, --no-color, --color), available themes, marker syntax (d~ declarations with start and end), spec file format (Markdown with a module heading and one section per spec, module.spec qualification), quick start, and worked examples. Exit code 0.

## skill

The skill command prints a comprehensive embedded guide covering: what drift is (the [spec-code sync model](../business/goals/build_open_source_tools/drift/open_source_tools.drift.md#spec_code_sync_model)), the full workflow (init, specs, markers with declarations, status, inspect, accept), spec file format with module/import system, marker syntax and range hashing model, CLI command table (including status, check, inspect, mark, rename, docs, and version), output modes (Plain, Color, JSON with --json flag for LLM consumption), theming system (12 built-in themes, drift config theme command, .drift/theme.xml custom project theme, .drift/user-settings.xml per-user preference), closure-driven drift detection model, .drift/ directory layout (state.xml, baselines.bin, theme.xml, user-settings.xml, .gitignore), drift.ignore file, a "Why no bulk accept?" section explaining the deliberate friction (no bulk accept exists or will be added; the intended workflow is status → inspect → accept one closure at a time), a "Decision tree" section giving explicit guidance for resolving each drift event kind (NODE_CHANGED on marker vs. spec; NODE_ADDED; NODE_REMOVED; EDGE_ADDED; EDGE_REMOVED; EDGE_BROKEN — see cli.skill_decision_tree), a "Marker placement" section guiding marker placement during refactors (keep the marker on the public entry-point function; helpers stay outside the marked range unless they warrant their own marker + spec; nested markers are supported but produce noisier diffs; see cli.skill_marker_placement), and an edge cases section (unpaired markers, nested ranges, deleted specs/markers, broken-edge persistence, accept semantics, check exit codes). The eval harness ([eval.entry_point](../eval/eval.drift.md#entry_point)) validates that agents can follow this guide. Exit code 0. See principles.friction and principles.self_hosting.

## init_template

The init command creates .drift/ (containing state.xml), writes a starter drift.jsonc from the settings template if none exists, and if neither main.drift.xml nor main.drift.md already exists, writes a starter main.drift.md template whose example spec is inside a fenced code block, so it is not a real spec and a fresh project passes `drift check`. The example shows a start declaration and an end declaration with a link to the example spec. An existing entry spec file is never overwritten, so a project with specs can run init only for .drift/. It also creates .drift/.gitignore containing "user-settings.xml", "drift-session.lock", and "friction.json" to prevent accidental commits of per-user theme preferences, runtime lock files, and rate-limit telemetry. The output message instructs the user to edit main.drift.md, mark the code with start declarations, mention the import mechanism ("Split specs across files? Link each file from the ## Imports section of main.drift.md — only imported files are scanned." — see [cli.init_import_hint](#init_import_hint)), and run drift skill. Init is idempotent at the CLI level: if .drift/state.xml already exists (the project is already initialized), init prints "Already initialized. Run `drift status` to check state." with exit code 0 and does NOT modify any existing files. To forcibly reinitialize, the user must delete .drift/state.xml (or .drift/) by hand — drift provides no command to do this, by design (protecting against accidental state loss). See init_idempotent for the orchestrator-level enforcement. Note: baselines.bin is created lazily on the first baseline write (e.g. drift accept), not by init itself.

## init_idempotent

The orchestrator's Init(sess) method takes a fileio.Session and checks StateStore.Initialized() before writing. If the state store reports already-initialized (state.xml exists on disk), Init() returns ErrAlreadyInitialized without writing. If Initialized() reports false, Init() proceeds to save an empty state via the Session (creating state.xml). If Initialized() returns a non-not-found error (e.g. malformed state.xml that exists but won't parse), Init() propagates that error rather than silently overwriting — the user must inspect and delete the corrupt state.xml manually. The CLI's init case maps ErrAlreadyInitialized to a friendly "Already initialized" message with exit code 0 (not an error). See principles.specs_are_truth.

## mark_command

`drift mark +marker :module.spec... path:start-end` writes the `start` and `end` declarations around a range in a code file. The comment style comes from the file extension (see [comment.styles](../internal/comment/comment.drift.md#styles)). One or two specs go on the start line; three or more use the multi-line form (see [comment.build](../internal/comment/comment.drift.md#build)). The start declaration goes on the line before `start`, and the end declaration on the line after `end`. A spec file (`*.drift.md`) is refused, because spec files are not marker hosts. An unknown file type is refused with a note to write the lines by hand. The file keeps its mode. `mark` is a writer: `--dry-run` prints the two declarations and writes nothing. A missing file or a range outside the file is an error with exit 2; a bad argument is exit 2 from the reference parser.

## rename_command

`drift rename <old> <new>` renames a module, a spec, or a marker. The kind comes from the reference, and both references must be the same kind. A module rename changes the level-one heading of the module file and every marker link that names a spec of the module. A spec rename changes the `## ` section heading, every Markdown link that targets the section (`#local`), and every marker link that names the spec; the two references must be in the same module, because a spec move between modules is a different change. A marker rename changes `+marker` on every declaration line of the marker's file. The state is saved with the renamed IDs and the edges that name them. A rename does not change any content hash: a section heading is not part of the section text, a link is canonicalized to its label, and a declaration line is blanked in a marker hash. So `drift check` stays clean. `rename` is a writer: `--dry-run` prints the files it would edit and writes nothing. An unknown reference is an error with exit 2.

## status_and_check

`drift status` and `drift check` are the two views of the state of a project. Both read the scan and the baseline through `Orchestrator.Todo`. A scan error, a bad state file, or an I/O error exits 2 with the error.

`drift status` exits 0 whenever it can read the project. With no argument it prints a summary line and then one line per item. The summary line lists the counts that are not zero, in this order: open closures, unlinked markers, orphan specs, broken refs, and unimported spec files. When every count is zero the line is `Clean. N specs, M markers, K edges.` Each closure line is the hash, then `spec` or `marker`, then the event word (`added`, `changed`, `removed`, `ref added`, `ref removed`, `broken`), then the reference of the seed (`:module.spec` or `+marker`), then the count of citers and of markers in the closure. Each unlinked marker line has `unlinked marker`, the reference, and its location `file:first-last`. Each orphan spec line has `orphan spec`, the reference, and its spec file. Each broken ref line has `broken ref` and the target. When the target is the local ID of exactly one known spec, the line adds ` — did you mean :module.spec?` Each unimported spec file line has `unimported spec file` and the path. The last line is `Next: drift status`.

`drift status <hash>` shows one open closure. The first line is `Closure <hash>: <spec|marker> <reference> <event word>`. Then one line per member: the seed and the specs that a marker seed links are `spec` or `marker`, every other member is `citer`, then the reference, then the location (the spec file, or `file:first-last` for a marker). Then the question. For a marker seed it is `Question: does the code in +marker still do what :module.spec and :module.spec say?` with the linked specs sorted. One linked spec uses `says`, and three or more use a comma before `and`. A removed or unlinked marker takes the spec nodes of the closure, so the question still names them; with no spec nodes it reads `Question: does the code in +marker still do what its spec says?`. For a spec seed it is `Question: does :module.spec still describe what +marker does?` with the markers that link it, sorted. Then two answer lines: `  yes → drift accept <hash>` and `  no  → fix the code, then drift accept <hash>`. The last line is `Next: drift status <hash> -vv   (show the diff)`. An unknown hash is an error with exit 2 and the message `Closure <hash> not found. Run \`drift status\` to list the open closures.`

`drift check` is the gate. It prints `PASS` and exits 0 when the state has no failure reason. Each failure reason is one line under a `FAIL` line, in this order, and the exit code is 1: `N open closure(s): <hashes sorted>`, `N unlinked marker(s): +markers`, `N orphan spec(s): :specs`, `N broken ref(s): :targets`, and `N unimported spec file(s): paths`. A coverage target that is not met is a reason only when targets are set in `drift.jsonc` (the `coverage` section, step 12 of `PLAN.md`). The last line is `Next: drift status`. An unimported spec file fails the gate; in 1.x it was a warning only.

`drift status --json` returns `{open_closures, unlinked_markers, orphan_specs, broken_refs, unimported_spec_files, specs, markers, edges, closures, unlinked, orphans, broken, unimported, next}`. The counts are numbers and the lists are arrays; `closures` holds the closure objects of the JSON todo output (`hash`, `nodes`, `edges`, `events`). `drift status <hash> --json` returns `{hash, seed, event, members, question, accept, next}` with one member `{id, ref, location}` per node. `drift check --json` returns `{pass, reasons, next}`.

The commands `drift todo` and `drift diff` are removed. `drift status` replaces `drift todo`, `drift status <hash>` replaces `drift diff <hash>`, and `drift status -vvv` replaces `drift diff --all` (the verbosity levels come in step 10 of `PLAN.md`). The Makefile gate runs `drift check`. A clean `drift check` certifies only that the hashes agree; see [todo_alignment_vs_correctness](#todo_alignment_vs_correctness) for what it does not certify.

## accept_format

The accept command requires exactly one argument: an 8-character closure hash, plus optional --dry-run and --dangerously-override-friction flags. Missing arguments return a usage error with an example. Without --dry-run: on success it prints "Closure HASH resolved." followed by a per-event change summary (each node hash delta truncated to 8 chars, each edge add/remove) and exits 0. With --dry-run: it prints the same change summary prefixed by a "Preview — no changes written" line and exits 3 (special code alerting LLM consumers that no state mutation occurred). Closures containing only broken-edge events are refused with an error directing the user to fix the scan. Unknown hashes return a "closure hash not found; run `drift status` to list current closures" error. See principles.friction and cli.accept_friction_block for the runtime rate-limit layer that may block an accept.

## verbosity

There are three levels: `-v` (the default, so `-v` and no flag are the same), `-vv`, and `-vvv`. Dispatch removes the flag and puts the level in `Context.Verbosity` as 1, 2, or 3 (see [dispatch](#dispatch)). A result carries the level, and the presenters branch on it. Text and JSON follow the same levels: a higher level adds fields. `drift status` at `-v` prints one line per item, at `-vv` adds the events of each closure, and at `-vvv` adds the diff of every closure. `drift status <hash>` at `-v` prints the members and the question, at `-vv` adds the diff of each changed node, and at `-vvv` adds the content of each member. `drift inspect <ref>` at `-v` prints the graph without content, and at `-vv` adds the content of the item. `drift check` at `-v` prints one line per reason, and at `-vv` adds the items behind each reason. Every output ends with the next command.

## dry_run

Every command accepts `--dry-run`. Dispatch removes the flag and returns the class of the command: `ClassReader` or `ClassWriter`, declared in `Meta.Class`. A reader ignores the flag and runs as normal, so its normal exit code stands; a build gate that runs `drift check --dry-run` still fails on a dirty tree. A writer must write nothing and exit 3. `Context.DryRun` is true for a writer under the flag. `drift init`, `drift accept`, `drift config`, and `drift doctor version-migrate` are writers and print what they would change. A test walks the registry and fails when a command has no class, and a CLI test runs every writer with `--dry-run` on a fixture project, checks exit 3, and checks that no file changed.

## references

A reference is a command-line argument that names a node or a file location. The forms are `:module`, `:module.spec`, and `+marker`. `drift/ref.ParseRef` reads one argument and returns its kind: a marker when it starts with `+`; a module when it starts with `:` and has no dot; a spec when it starts with `:` and has exactly one dot; a file location or file range in every other case. A file range is `path:start-end` and a file location is `path:line`, each split at the last colon, so a Windows path such as `C:\src\core.go:42` works. A path is relative to the project root or absolute, and both `/` and `\` are accepted as separators. A bare word is an error that gives a hint: `core` gives "Use :core for the module or +core for the marker", and `auth:login` gives "Use :auth.login for the spec". A spec reference with two dots, a marker reference with a dot, an empty line number, a range that ends before it starts, and an empty reference are errors. The hints are in the form that the user should type, so a hint can be copied and run. A closure hash is a separate kind. `drift/ref.ParseHash` reads an 8-character hexadecimal string and lowercases it; `drift status <hash>` and `drift accept <hash>` use it. Any other argument gets the hint "A closure hash is 8 hexadecimal characters, for example a1b2c3d4." Output uses the same forms for every reference (see [output interfaces](../cli/output/output.drift.md#command_interface)).

The forms are tested on every platform target. A test passes each form through the shells that the platform has (sh, bash, and zsh on Linux and macOS; cmd and PowerShell on Windows) and checks that the program receives the argument unchanged. A form with a space or a backslash is quoted, because that is a rule of the shell. The test skips a shell that is not installed.

## inspect_command

`drift inspect` has two forms. With no argument it prints the inventory: the line `N specs, M markers, K edges`, then the modules (name and entry file), then every spec (ID, file, the markers that link it, the specs it cites, and the tags `[orphan]` and `[deleted]`), then every marker (ID, location `file:first-last`, the specs it links, and the tags `[unlinked]` and `[deleted]`), then every edge (`From → To` in reference form, sorted by From and To), then the unimported spec files when there are any. Every list is sorted. The last line is a `Next:` command.

With a reference, it shows one item. `:module` shows the module file and its specs. `:module.spec` shows the spec file, the spec text, the markers that link it (`Markers:`), the specs it cites (`Cites:`), and the specs that cite it (`Cited by:`). A spec with no marker has `Markers:  none [orphan]`. `+marker` shows the marker location, the code of the region, and the specs it links (`Specs:`), or `Specs:  none [unlinked]`. A file location or range shows every marker that spans it — the start declaration line, the region, and the end declaration line — then the specs those markers link and the specs that cite those specs; a location in no marker prints `No marker contains path:line`. The last line is a `Next:` command: the first marker for a spec, the first spec for a marker, the first spec for a module, and `drift inspect` for a file location.

Exit code 0 when the project is read. Exit 2 for a reference that is not well formed, a reference that is not found, or a file that does not exist. `--json` gives the inventory as `{specs, markers, edges, orphans, next}`, a spec as `{id, ref, module, file, content, markers, cites, cited_by}`, a marker as `{id, ref, file, lines, content, specs}`, a module as `{id, ref, file, specs}`, and a file location as `{path, line, end, markers}`.

Markers cannot be cited, so the closure of a marker stops at the markers it links (see [model.provenance](../model.drift.md#provenance)). `drift inspect` replaces `drift list` and `drift show`. `drift list` is `drift inspect` with no argument. `drift show <id>` is `drift inspect :module.spec` or `drift inspect +marker`. The verbosity levels (`-v`, `-vv`, `-vvv`) come in step 10 of `PLAN.md`.

## marker_example

The skill guide contains a working example marker (auth_login) in a Go code block demonstrating the range-start/range-end syntax. This marker is drift-tracked — editing the example in skill.md will flag drift, proving that drift can control documentation alongside code. See principles.self_hosting.

## skill_decision_tree

The skill guide includes a "Decision tree" section that gives explicit guidance for resolving each drift event kind in a closure. The tree is a table with at least these columns: Event kind | Question to ask | If yes | If no. It covers every drift event kind (NODE_CHANGED on marker, NODE_CHANGED on spec, NODE_ADDED, NODE_REMOVED, EDGE_ADDED, EDGE_REMOVED, EDGE_BROKEN). Drift itself is a deterministic signal — it reports that a hash changed but does not judge whether the change is semantically consistent with the spec. The decision tree is the rubric the reviewer (human or LLM) applies to decide whether to update code, update the spec, or fix a citation before accepting the closure.

## skill_marker_placement

The skill guide includes a "Marker placement" section that gives guidance for marker placement during refactors and routine edits. Conventions: keep the marker on the public entry-point function that the spec describes; helpers stay outside the marked range unless they warrant their own spec + marker; nested markers are supported but produce noisier diffs and are not preferred. Drift is content-addressed — a marker reports changes to the bytes inside its range. Refactors that move code across a marker boundary without changing behavior still produce NODE_CHANGED events (intentional); the reviewer's job is to confirm the move didn't change semantics. There is no "this was just a refactor" annotation; the reviewer must judge.

## todo_alignment_vs_correctness

Overview: A clean `drift check` certifies ONLY that every linked marker's content hash matches its linked spec's hash AND that no closures are derived. It does NOT certify that the code is correct, that it runs, that it satisfies implicit requirements, or that the task is complete.

Requirements:
  R1. The contract of `drift check` exit 0 is exactly: "all non-deleted markers are linked AND every linked marker's hash equals its linked spec's hash." Nothing more.
  R2. Drift MUST NOT claim runtime correctness, semantic correctness, or task completeness. Drift is a content-alignment signal, not a test suite.
  R3. When drift reports clean, the reviewer (human or LLM) MUST independently verify runtime behavior via smoke tests, integration tests, or manual execution. Drift's green state is necessary but not sufficient for task completion.
  R4. The `drift skill` guide MUST state this contract explicitly so reviewers do not over-trust a green check as task completion. The observation in eval run 0004 (subject shipped panic-prone code while `drift status` was green) motivates this requirement.

See also: cli.status_and_check, principles.specs_are_truth.

## prescriptive_error_contract

Overview: Every error path in drift's command pipeline MUST produce a prescriptive error message that names the problem AND points the user at the fix in one step. Drift MUST NOT return bare error strings ("not found", "invalid") that invite a blind retry.

Defined terms:
  prescriptive error — an error message that (a) names what went wrong specifically, (b) names the input that caused it where applicable, and (c) suggests the next action that would resolve it

Requirements:
  R1. Every ErrorResult returned by a command MUST include a Message satisfying the prescriptive-error definition. Bare error strings without context or remediation hint are forbidden.
  R2. When a CLI command receives an unknown ID (marker, spec, or closure hash), the error MUST list available candidates so the user can copy-paste the correct ID without re-running another command.
  R3. When a CLI command receives a malformed flag combination, the error MUST name the specific conflict and reference the relevant precedence rule.
  R4. Commands SHOULD be audited for compliance.

See also: output.error_result_invariant, principles.friction.

## spec_audit_pattern

Overview: The skill guide includes a "Cookbook" section with a "How to run a spec audit" entry describing the three-phase pattern for catching semantic drift that `drift status` cannot detect — an [enshrined best practice](../business/goals/goals.drift.md#create_best_practices) for drift-using projects. The pattern targets a coding harness that can spawn subagents in parallel; a single human can run the same phases serially against slices of the spec list.

Defined terms:
  audit index — a compact JSON structure with one entry per spec, built once by the harness, distributed to subagents as their slice of ground truth
  group_id    — the linked marker of a spec; specs sharing a marker form a group and the audit reviews the shared code region once, splitting the verdict across the specs
  rubric      — the per-spec review contract subagents apply: enumerate requirements with RFC 2119 keywords, grade each against the linked marker code (or, for unlinked specs, against citers), cite file:line evidence, diagnose without proposing fixes
  synthesis   — the post-parallel pass where the harness aggregates JSON verdicts, scans for cross-spec contradictions that fall outside any one agent's slice, deduplicates findings that point at the same code region, and triages each finding by fix direction (code vs spec text vs marker placement vs human review)

Requirements:
  R1. The skill guide MUST include a "Cookbook" section near the end of the document, after the Examples section.
  R2. The Cookbook section MUST contain an entry titled "How to run a spec audit" describing the three-phase pattern.
  R3. The audit entry MUST describe Phase 0 (build the audit index), Phase 1 (spawn subagents with the rubric), and Phase 2 (synthesize findings across subagent verdicts).
  R4. Phase 0 MUST name the concrete drift commands used to build the index: `drift inspect --json` for the full inventory and `drift inspect :spec-id --json` per spec for the closure structure.
  R5. The audit entry MUST include a worked example of the index entry shape — at minimum the fields `spec_id`, `linked_marker`, `filepath`, `line_range`, `cites`, `cited_by`, and `group_id` — so an agent can assemble the index without inferring the shape from prose.
  R6. Phase 1 MUST state the rubric verbatim: list requirements with RFC 2119 keywords; for specs with a linked marker, read the marker code region and grade each requirement `aligned` / `misaligned` / `unclear` with `file:line` evidence; for unlinked specs, check internal consistency and spot-check citers, verdict `holds` / `violated` / `unclear`; for specs sharing a marker (same `group_id`), audit the code region once and split the verdict; return a structured JSON table, not prose; diagnose only, do NOT propose fixes.
  R7. Phase 1 MUST name the efficiency rules subagents follow: batch `drift inspect` calls and file reads (send multiple tool calls in one message); use `--json` for all drift invocations; do not re-discover ground truth the index already provides.
  R8. Phase 2 MUST name the four synthesis activities: cross-spec contradiction scan, deduplication, fix-direction triage (code, spec text, marker placement, unclear), and the post-fix `drift status` loop that converts audit findings into resolved drift (update spec text or relocate marker → `drift status` → `drift status &lt;hash&gt;` → `drift reset &lt;hash&gt;`).
  R9. The audit entry MUST justify the "diagnose only, do NOT propose fixes" rule — separating diagnosis from fix-decision lets a human review the audit before any code changes and prevents the audit pass from auto-resolving closures it just opened.
  R10. The audit entry MUST include rough expected volumes so an agent running the audit can calibrate. A typical run on a 150-spec project yields ~80% of specs aligned, ~12% misaligned, ~4% violated, ~3% unclear. Partition: ~15 subagents at ~10 specs each.

See also: cli.show_command, cli.skill, principles.self_hosting, principles.specs_are_truth.

## accept_friction_block

Overview: Beyond the structural one-closure-at-a-time rule (cli.no_bulk_accept), drift enforces a runtime rate-limit on `drift accept` to prevent blind batch dismissal of closures. The limit is enforced by a telemetry file under `.drift/`, not by the state baseline; the file is gitignored runtime data.

Defined terms:
  friction window — the sliding time window over which accepts are counted (default 30 seconds)
  friction burst   — the maximum number of successful non-dry-run accepts permitted within the friction window before the next accept is blocked (default 3)
  friction file    — `.drift/friction.json`, a gitignored runtime telemetry file recording Unix-second timestamps of recent successful non-dry-run accepts

Requirements:
  R1. `drift accept &lt;hash&gt;` MUST block (exit 2, ErrorResult) when ≥3 successful non-dry-run accepts have occurred in the prior 30 seconds. The message MUST name the friction principle (the intended workflow is todo → diff --all → accept one closure at a time, with per-closure review before each accept). The message MUST NOT name or suggest the `--dangerously-override-friction` flag.
  R2. `drift accept --dangerously-override-friction &lt;hash&gt;` MUST bypass the block check, emit a stderr squawk ("WARNING: bypassing friction rate limit at user request. I sure hope you know what you're doing."), populate the Warning field on the ChangeSummaryResult so JSON consumers see the bypass notice, and proceed with the accept normally (including recording the timestamp).
  R3. Each successful non-dry-run accept MUST append a Unix-seconds timestamp to `.drift/friction.json`.
  R4. `--dry-run` accepts MUST NOT count toward the rate limit and MUST NOT record a timestamp.
  R5. The friction file MUST route through `fileio.Session` (see fileio.session) — same lock, same atomic-write semantics as other `.drift/` artifacts.
  R6. A missing, empty, or malformed friction.json MUST be treated as zero prior accepts (permissive — telemetry is not authoritative; corruption accepts the count).
  R7. Timestamps older than 60 seconds MUST be pruned from the file on each record to bound file size.
  R8. The `--dangerously-override-friction` flag MUST be recognized ONLY by the accept command (added to its Meta().Flags; other commands reject it via cli.unknown_flag_rejection). The flag MUST be documented in skill.md, help.txt, and the accept command's Usage text. The flag MUST NOT be advertised in error messages or runtime warnings (advertising increases the likelihood of LLM agents adopting bypass behavior).
  R9. The block check and the timestamp recording MUST both occur within the accept command path (cli/commands/accept.go), not in the orchestrator — the orchestrator remains rate-limit-agnostic so direct callers (tests, eval harness, future APIs) are unaffected.

See also: cli.accept_format, cli.no_bulk_accept, principles.friction, fileio.session.

## embedded_assets

The cli package embeds three content assets at compile time via go:embed, exposing them as package-level string vars. SkillContent loads cli/skill.md (the comprehensive agent guide printed by `drift skill`). HelpContent loads cli/help.txt (the reference printed by `drift help` and top-level `--help`). initMainDriftMD loads cli/init_main.drift.md (the starter template written by `drift init` when no entry spec file exists). Embedding the assets at compile time keeps drift a single static binary with no external file dependencies — no lookups, no missing-file errors at runtime. The Registry wires SkillContent into SkillCommand.Text, HelpContent into both HelpCommand.Text and the dispatcher's top-level help path (see cli.dispatch), and initMainDriftMD into InitCommand.InitTemplate. See cli.skill, cli.help, cli.init_template.

## legacy_run_entries

Run(args, dir) is the legacy entry point that preserves the original (args, dir) → (string, int) signature by delegating to RunWithRender with PlainPresenter. It exists so the ~50 pre-refactor test sites that call Run directly stay green untouched. RunAuto(args, dir) is the production entry point used by cmd/drift/main.go: it scans args for `--json` and selects JSONPresenter when present (else PlainPresenter as the conservative default), then delegates to RunWithRender. RunAuto does NOT honor --color=always, NO_COLOR, or TTY detection — those decisions happen in output.SelectPresenter at main.go's call site (see output.color_default). Both Run and RunAuto are thin shims: all real dispatch logic lives in RunWithRender. See cli.dispatch.

## flag_stripping_impl

stripGlobalFlags(args) filters the input slice and returns a new slice with `--json`, `--no-color`, and any `--color=X` token removed. These are the universal global flags (see output.global_flags) handled before subcommand dispatch — they MUST NOT appear in any command's recognized-flags list, and they MUST NOT trigger cli.unknown_flag_rejection. The function preserves arg order and copies the slice (the caller's args slice is never mutated). Flags inside positional arguments (e.g. a closure hash that happens to start with `--`) are not specially handled — drift closure hashes are 8 hex chars and never start with `--`. RunWithRender calls stripGlobalFlags as the first step in the dispatch pipeline, before the help check, before unknown-flag rejection, and before Registry lookup. See output.global_flag_stripping.

## command_flag_helpers

hasFlag(args, flag) is a small helper that reports whether an exact flag appears in args[1:]. It does a linear scan and returns true on the first exact match. fileExists(path) reports whether a path exists and is a regular file; the inspect command uses it to reject a file location that does not exist. Both live in cli/commands/command.go. The cli/commands layer has no shared flag-parsing utility: each command parses its own flags from ctx.Args inline (see cli.unknown_flag_rejection for the dispatcher-side validation that catches typos). See cli.inspect_command.

## friction_constants

The friction rate-limit constants live in cli/commands/friction.go and define the policy bounds enforced by checkFriction and recordAccept. frictionWindow (30 * time.Second) is the sliding window over which accepts are counted; frictionBurst (3) is the maximum successful non-dry-run accepts permitted within the window before the next is blocked; frictionPruneAge (60 * time.Second) is the age threshold past which a recorded timestamp is dropped from the file on the next recordAccept call (so the file does not grow unboundedly); frictionFileName ("friction.json") is the basename of the telemetry file inside .drift/. The values encode the friction principle (see principles.friction) into concrete numbers — a burst of 3 in 30 seconds is fast enough for legitimate per-closure review but blocks blind batch dismissal of a 10-closure drift dump. See cli.accept_friction_block.

## friction_override_constants

frictionOverrideSquawk is the fixed stderr line written when an accept proceeds under --dangerously-override-friction (see cli.accept_friction_block R2). It is NOT placed in the JSON changeSummary.Message — that field is the caller-supplied lead-in ("Closure HASH resolved."). frictionWarningField ("bypass-friction") is the value placed in the JSON changeSummary `warning` field so programmatic consumers can detect a bypass without parsing stderr. The two constants together implement the "loud but parseable" contract: stderr squawk for human review, structured warning field for LLM/CI consumers. Neither constant is referenced in the block error message (R1 forbids advertising the override there). See cli.accept_friction_block, output.change_summary_format.

## friction_telemetry_shape

frictionFile is the on-disk JSON shape of .drift/friction.json: a single field Resets []int64 listing Unix-second timestamps of recent successful non-dry-run accepts. The encoder is encoding/json with the default tag (`json:"resets"`). A missing, empty, or malformed file is treated as zero timestamps by both checkFriction (permissive — see R6) and recordAccept (which starts fresh with just the new timestamp). The shape is intentionally minimal — no metadata, no schema version, no operation IDs — because telemetry is not authoritative and any unparseable file is treated as zero. See cli.accept_friction_block, cli.friction_constants.

## friction_error_type

errFrictionBlocked is the sentinel error returned by checkFriction when the rate limit is exceeded. Its message names the friction principle and the intended workflow (status → inspect → accept one closure at a time) but MUST NOT name --dangerously-override-friction (see cli.accept_friction_block R1). The error is a simpleError — a private string-newtype with an Error() method — so callers cannot Unwrap it or inspect internal state, which prevents the friction internals from becoming part of the public API surface. simpleError is the only error wrapper in cli/commands that does not come from fmt.Errorf or errors.New; the wrapping pattern exists so future telemetry-driven decisions (rate changes, cooldown logic) can stay behind the simpleError interface. See cli.accept_friction_block.
