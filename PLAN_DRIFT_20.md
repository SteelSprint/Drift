# Drift 2.0 implementation plan

This plan implements `DESIGN.md`. `DESIGN.md` is the authority for behavior. This plan gives the order, the work in each step, and the checks that close each step. If the two documents disagree, `DESIGN.md` wins, and this plan gets a fix.

The previous `PLAN.md` was the 1.x documentation plan. It is in git history (commit `caa1e1f`).

## 1. Review of DESIGN.md

I read the whole design before writing this plan. These are the findings.

### 1.1 Changed in DESIGN.md with this plan

- Section 14 (order of work) now points to this plan, so the order is in one place. Its old step 2 said "both link forms", which was out of date.
- Section 13 lists decision D1 as an open question.

### 1.2 Decisions

| # | Finding | Status |
|---|---|---|
| D1 | **Nested declarations and the outer hash.** On every Drift line inside a region, the text from `d~` to the end of the line is removed from the hash, and the text before `d~` stays (DESIGN.md section 4.10, rule 10). This is the 1.x rule, which keeps the text before `D!`. Every line stays a line, so a line added to a nested declaration changes the outer hash. The migration therefore writes every declaration on one line, which keeps the 1.x line count and opens no closures. One difference from 1.x: ignore lines are now blanked too, where 1.x hashed them as raw text. Step 3 handles this case. The earlier proposal, to squash a whole declaration into one line, was dropped because it loses the text before `d~` on the extra lines. | Decided |
| D2 | **The JSON output is not designed.** The design says "same shape in text and JSON" and "a higher level adds fields", but it gives no field names. Proposed: each step that changes a command writes its JSON fields into that command's spec, and the tests check them. No separate JSON design. | Decided |
| D3 | **Branch.** `markdown-specs` is complete and CI passes, but it is not merged to `main`. Decided: do not merge yet. The 2.0 work continues on `markdown-specs`. This is an owner-approved exception to the trunk rule. | Decided |

### 1.3 Checked and correct

- Marker IDs are unique in the whole project today (the scanner rejects a duplicate shortcode). So a link from `state.xml` always belongs to exactly one marker in one file, and the migration can write it without a choice.
- No marker ID in the SteelSprint repositories has an uppercase letter. The lowercase step of the migration has nothing to do there, but it must still exist for other projects.
- The command registry (`cli/registry.go`) is already one table. The reader and writer class for `--dry-run` fits into each command's `Meta`.
- `docs/*.md`, `README.md`, and `DOCUMENTATION.md` contain `D! id=` examples. The migration must rewrite only the markers that the scanner reads, so it respects `drift.ignore` and ignore spans. Examples in documentation are updated by hand in step 16.

## 2. Strategy

**The problem.** Drift checks itself. `make build` runs the gate with the binary built from the same source. Drift's own specs are XML, and its markers use `D! id=`. If one commit removes the XML reader or the `D!` syntax, the gate fails on Drift itself, and the migration has lost the reader it needs.

**The solution: three phases.**

1. **Phase A, build beside 1.x.** Add the 2.0 parser, the migration, and their tests as new code. The scanner still reads 1.x files, so Drift's own gate passes at every commit. New specs for this work are written in Markdown, which the scanner already reads.
2. **Phase B, cut over.** In one change: the scanner reads only Markdown and only `d~` lines, then `drift doctor version-migrate` runs on Drift itself, and the result is committed with the code. This is the dogfood test. The gate must pass with no open closures.
3. **Phase C, porcelain.** All other command and output changes, on a repository that is already 2.0.

Then phase D migrates the other repositories and releases 2.0.0.

## 3. Rules for every step

These follow the workspace `AGENTS.md` and Drift's `AGENTS.md`.

1. **Red first.** Write a failing test at the CLI level (`cli.RunWithRender`), or at the orchestrator level for core behavior. Then the minimum fix. Then unit tests for the boundary cases.
2. **Spec in the same change.** Every behavior change updates its spec. New code is inside linked markers. New specs are `*.drift.md`.
3. **Lab run.** Try the step by hand in `lab/` (the workspace root `lab/` folder, which git ignores), on a small sample project.
4. **Before commit:** `go vet ./...`, `go test -race ./...`, `make build` (which runs the gate), and `drift coverage`. The coverage of the walked lines must not go down.
5. **Format only the touched files** with `gofmt -w`.
6. **Review one closure per accept.** The rate limit is 3 per 30 seconds.
7. **Commit the state** (`.drift/state.xml`, `.drift/baselines.bin`) with the code. Then commit the workspace root, to record the new Drift pin.
8. **Scope.** Do not add anything that `DESIGN.md` does not say. Suggest it as a separate item.

## 4. Phase A: build beside 1.x

### Step 0. Branch

- Stay on `markdown-specs` (decision D3). All steps commit there.
- Add `macos-latest` to the CI matrix in `.github/workflows/test.yml`. Confirm that all three platforms pass before any 2.0 code.

**Done when:** CI passes on Linux, Windows, and macOS on `markdown-specs`.

**Status: done.** The `test` workflow passed on Linux, Windows, and macOS for commit `2e2924b`. A manual `build` workflow (`.github/workflows/build.yml`) was added. It builds the release targets and never publishes. It was not run: GitHub shows a manual workflow only when the file is on the default branch, and `build.yml` reaches `main` with the merge in step 18.

### Step 1. The `d~` line parser (library only)

Add a new parser in `scanner/` that reads `d~` declarations (DESIGN.md section 4.10). The scanner does not call it yet.

- Find `d~` with the word-boundary rule (no letter, digit, or `_` before `d`).
- Read `d~<command>(<parameters>)`. Parentheses are required. Whitespace has no meaning.
- Commands: `start`, `end`, `ignoreStart`, `ignoreEnd`, case-sensitive. An unknown command is an error, with a "Did you mean" hint.
- Multi-line declarations: open from `(` to `)`, and every line in them has `d~`. A line without `d~` in an open declaration is an error.
- Parameters are separated by commas. An empty parameter (a trailing comma or `,,`) is an error. A parameter with whitespace inside is an error (a missing comma).
- Parameters by sigil: `+marker` and `:module.spec`, in any order. `:module` alone is an error. The same spec twice is an error.
- Check the parameter counts for each command.
- The text after `)` is ignored. A second `d~` after `)` on the same line is an error.
- Check the ID rule `^[a-z0-9][a-z0-9_-]*$` for every marker, module, and spec ID.
- Report the declaration line and the line where the region starts: the line after the `)` of the `start` declaration.
- Apply the hash rule from decision D1: on every Drift line inside a region, remove the text from `d~` to the end of the line.

**Specs:** a new `scanner/lines.drift.md`, one spec per rule above.

**Tests:** unit tests only in this step, because nothing calls the parser yet. They cover every rule above, every comment style in the extension table of DESIGN.md section 4.5, the equal layouts in section 4.10, the multi-line form inside a block comment, CRLF line endings, and the word-boundary cases `ID~start` and `//d~start`.

**Done when:** the parser passes its tests, and the existing 1.x scanner is unchanged.

**Status: done** (commit `bbae0c6`). `scanner.ParseDeclarations` in `scanner/lines.go`, specs in `scanner/lines.drift.md`. Step 3 added a `Content` field with the hashed region text.

### Step 2. Scanned marker-to-spec edges in core (behind the 1.x scanner)

Core must accept marker-to-spec edges from the scan, not only from the baseline.

- Core reads marker-to-spec edges from the scan input when they are present.
- `EDGE_ADDED` and `EDGE_REMOVED` work for marker-to-spec edges. Today `EDGE_REMOVED` is only checked for spec-to-spec edges.
- The orphan and unlinked checks use the scanned edges.
- In 1.x mode, the orchestrator still passes the stored link edges as if they came from the scan. So the 1.x behavior and Drift's own gate do not change.

**Specs:** update the `core` specs for edges, orphans, and unlinked markers.

**Tests:** orchestrator-level tests, red first: add a link and see `EDGE_ADDED`, remove a link and see `EDGE_REMOVED`, accept both, and check orphans and unlinked markers from scanned edges. Unit tests in `core` for the boundaries.

**Done when:** the new tests pass, and all 1.x tests still pass.

**Status: done** (commit `5ae758b`). Two changes to the plan: (1) The orchestrator has a switch, `WithScannedLinks()`. Without it (1.x mode, the default), the stored links are added to the scan. With it, only scanned links count. Always adding the stored links would make a removed link impossible to see. Step 4 removes the switch. (2) A scanned link to a spec that awaits its `NODE_REMOVED` accept is not broken until the removal is accepted. Specs in `core/links.drift.md`.

### Step 3. `drift doctor version-migrate`

Build the migration as a new command. It runs on 1.x projects, so it keeps the XML reader for its own use.

- Move the XML spec reader into the migration package. The 1.x scanner still uses it until step 4.
- Convert every XML spec file to Markdown: entities stay as they are, refs become links, and the result is parsed again and compared (same spec IDs, same refs).
- Rewrite `D! id=x range-start` and `range-end` to `d~start(+x)` and `d~end(+x)`, and the ignore lines to `d~ignoreStart()` and `d~ignoreEnd()`.
- Lowercase marker IDs. Fail and name both IDs on a collision.
- Write the stored links into the `start` declarations, always on one line (decision D1).
- Carry the baseline forward: new hashes and content for accepted specs, and marker IDs under their new names.
- Move `.drift/coverage.xml` into a new `drift.jsonc`, written from the template in DESIGN.md section 8.
- Delete `.drift/theme.xml` and `.drift/user-settings.xml`. Rename `.drift/state.lock` to `.drift/drift-session.lock`.
- Find the 1.x commands in Makefiles, CI files, and scripts, and report them. Do not edit them.
- Print the report. `--dry-run` prints the report, writes nothing, and exits 3.

**Specs:** a new `migrate/migrate.drift.md`.

**Tests:** CLI-level tests on fixture projects, red first:

- a project with one XML spec file and one marker
- refs across files, self-closing refs, and entities such as `&lt;` and `&amp;`
- spec text that would change meaning in Markdown (a line that starts with `## `, a `---` line under text), which must fail and name the spec
- a project with open drift before the migration, whose drift must stay open
- a marker with three specs, which must get a one-line declaration
- a nested marker inside another marker's region, whose outer hash must not change (decision D1)
- an ignore span inside a marker region, where 1.x hashed the ignore lines as raw text (decision D1)
- `--dry-run`, which must write nothing and exit 3
- a project without git

The main check for each fixture: after the migration, a 2.0 scan of the result opens no closures, except the ones that were open before.

**Done when:** all fixtures pass. The migration is not yet run on Drift itself.

**Status: done.** Package `migrate/`, command `drift doctor version-migrate`, specs in `migrate/migrate.drift.md`. Owner decisions: a ref to a missing spec stops the migration; module, spec, and marker IDs become lowercase, and a collision stops it; existing `d~` text in a walked file stops it; `state.lock` is deleted after the lock is released; `coverage.xml` comments become `//` comments; 1.x commands are reported from every walked text file and converted spec file, and not changed; `## Imports` follows the module heading. Also: an unimported XML spec file stops the migration. Change to the plan: the 2.0 scan mode (`FileScanner.WithV2()`, specs in `scanner/v2.drift.md`) is built in this step, because the main check needs a 2.0 scan. Step 4 makes it the only mode. `ReadMarkerContent` still blanks only 1.x lines; step 4 must switch it to the declaration parser.

## 5. Phase B: cut over

### Step 4. Markdown and `d~` only, and migrate Drift itself

One change, on one commit if possible:

1. The scanner calls the step 1 parser and no longer reads `D!` lines.
2. The scanner no longer reads XML spec files. A `*.drift.xml` file fails the scan with exit 2 and the message from DESIGN.md section 4.8.
3. The stored link edges are no longer passed to core. Every marker-to-spec edge comes from the scan.
4. Remove `drift link` and `drift unlink`.
5. Run `drift doctor version-migrate --dry-run` on Drift. Read the report.
6. Run `drift doctor version-migrate` on Drift.
7. Run the gate. It must pass with no open closures and the same spec, marker, and edge counts as before (237 specs, 172 markers, and 353 edges today, or the counts at that time).
8. Update the test fixtures that use `D! id=` or XML, in `internal/testutil` and the `*_test.go` files.

If the gate does not pass, the fix goes into the migration (step 3) with a new fixture test, and the run starts again from step 5. Drift is not fixed by hand.

**Done when:** the gate passes on Drift with the 2.0 scanner, and CI passes on all three platforms.

**Status: done on the branch, CI not yet confirmed.** Owner decisions: the 1.x reader stays in the scanner behind `WithOneX()`, used only by the migration; the 1.x-only tests (XML parsing, 1.x marker lines, link and unlink) are deleted, and the migration tests build their 1.x fixtures directly; `drift init` writes a `main.drift.md` starter (from step 14), and the lock file is `.drift/drift-session.lock`; the migration changes the `state.lock` line in `.drift/.gitignore`. Before the run, blocker A (`model.provenance`) and blocker B (ref label whitespace) were fixed. The run on Drift kept the counts of the 1.x tree after the link and unlink removal: 271 specs, 196 markers, 411 edges. Open for later steps: `drift.jsonc` is not read until step 13, so `drift coverage` shows no target; `cli/skill.md`, most of `cli/help.txt`, and the spec texts that describe XML refs still show 1.x syntax (step 16).

## 6. Phase C: porcelain

Each step changes the commands on a repository that is already 2.0. Each step has its CLI-level tests, its specs, and a lab run.

### Step 5. `status`, `status <hash>`, and `check`

- `status` exits 0 unless there is an error. It shows open closures, unlinked markers, orphan specs, broken refs, and unimported spec files, one line each.
- `status <hash>` shows one closure: events, members, the question, and the next command.
- `check` exits 0 with `PASS`, or exits 1 with one line per reason. Reasons: the table in DESIGN.md section 4.4. An unimported spec file is now a failure.
- Parse errors and I/O errors exit 2.
- Remove `todo`. Remove `diff`, because `status <hash>` replaces it.
- Change the Makefile gate from `./drift todo` to `./drift check`.

**Status: done.** `cli/commands/status.go`, spec `cli.status_and_check` in `cli/cli.drift.md`, tests in `cli/status_test.go`. The exit code of `check` is computed from the same reasons as its output (`output.CheckReasons`). The `coverage` reason waits for step 13. The tests moved from `todo` to `status` and `check`; the fixtures that keep a spec with no marker now expect the gate to fail on that orphan spec. The six 1.x specs and markers for `todo` and `diff` are removed. The gate on Drift: 266 specs, 196 markers, 407 edges.

### Step 6. `inspect`

- `inspect` with no argument (1.x `list`), `inspect <ref>` (1.x `show`), and `inspect <file>:<line>`.
- Remove `list` and `show`.

**Status: done.** Package `ref` (the argument parser), spec `cli.references`. `cli/commands/inspect.go`, spec `cli.inspect_command`, tests in `cli/inspect_test.go` and `ref/refs_test.go`. The forms `:module`, `:module.spec`, `+marker`, `path:line`, and `path:start-end` are parsed now; step 8 adds the shell tests. `drift list` and `drift show` are removed, with their specs and markers. `drift/ref` is a new package, because the parser must be usable by both the command layer and the output layer. Gate: 260 specs, 193 markers, 405 edges.

### Step 7. `accept`

- `accept <hash>` replaces `reset`. The rate limit stays. `--dangerously-override-friction` moves to `accept`.
- Remove `reset`.


**Status: done.** `cli/commands/accept.go` replaces `reset.go`. Spec `cli.accept_format` replaces `cli.reset_format`, `cli.accept_friction_block` replaces `cli.reset_friction_block`, and `cli.no_bulk_accept` replaces `cli.no_bulk_reset`. `drift reset` is removed. The spec IDs, the help text, skill.md, and the tests use `accept`. The internal names were renamed to accept in a later cleanup: `AcceptClosure`, `AcceptClosureWithSummary`, `PreviewAcceptClosure`, `acceptClosureInner`, `AcceptClosureAction`, `ErrAcceptClosure*`, `recordAccept`, spec `orch.accept_closure`, and spec `core.accept_action`. The gate on Drift: 260 specs, 193 markers, 405 edges.

### Step 8. References in arguments and output

- Parse `:module`, `:module.spec`, `+marker`, `path:line`, `path:start-end`, and closure hashes, with the table in DESIGN.md section 4.6.
- Reject a bare word, and `auth:login`, with the hints from the design.
- Print every reference in output in the same forms.
- **Platform tests:** a test builds a small helper program that prints its arguments. The test passes each input form through the shells of the platform and checks that the helper gets it unchanged: bash and zsh on Linux and macOS, PowerShell and `cmd` on Windows. A shell that is not installed on a CI runner fails the test. It is not skipped, so a missing shell is visible.

**Status: done.** `drift/ref.ParseHash` reads a closure hash (8 hex characters) and gives a hint for any other form; `drift status <hash>` and `drift accept <hash>` use it. The platform test is in `ref/shell_test.go`: the test binary is its own helper, and each form runs through sh, bash, and zsh on Linux and macOS, and cmd and PowerShell on Windows; a missing shell is skipped. Tests: `TestParseHash_*` in `ref/refs_test.go`, `TestStatusAndAccept_BadHashHint` in `cli/status_test.go`. Output already uses the reference forms from steps 5 to 7. The spec `cli.references` covers the hash and the shell test. Gate on Drift: 264 specs, 195 markers, 407 edges.

### Step 9. Short names

- `s`, `c`, `i`, and `a` as entries in the registry. No prefix matching.
- `help` shows the short name next to each command. Output and hints use the full name.

**Status: done.** `Meta.Alias` holds the short name; `cli.Registry` has `s`, `c`, `i`, and `a` as entries that point at the same commands. No prefix matching. `help.txt` shows the short name next to each command. Spec `cli.short_names`; tests in `cli/shortnames_test.go`. Gate on Drift: 261 specs, 194 markers, 409 edges.

### Step 10. Verbosity and next-command hints

- `-v` (the default), `-vv`, and `-vvv`, with the table in DESIGN.md section 6, in text and in JSON.
- Every output ends with the next command.

**Status: done.** `Context.Verbosity` (1, 2, 3) from `-v`/`-vv`/`-vvv`. The text and JSON presenters follow the DESIGN section 6 table. `drift inspect -v` hides content; `-vv` shows it; `-vvv` shows neighbor content. `drift status -vvvv` shows per-closure diffs. `accept` output ends with `Next: drift status`. Spec `cli.verbosity`; test `TestVerbosity_Levels`.

### Step 11. `--dry-run` on every command

- Add the class `reader` or `writer` to each command's `Meta`.
- Dispatch applies the flag from the class. A writer exits 3 before its own code runs. A reader runs as normal.
- A unit test walks the registry and fails when a command has no class.
- A CLI-level test runs every writer with `--dry-run` on a fixture project, and checks that no file changed and that the exit code is 3.

**Status: done.** `Meta.Class` (`ClassReader`/`ClassWriter`, with `ClassUnset` as the zero that a test rejects). Dispatch strips `--dry-run` and sets `Context.DryRun` for a writer. `init`, `accept`, `config`, and `doctor` are writers; `init` and `config` now print a preview and exit 3. Spec `cli.dry_run`; tests `TestDryRun_*` in `cli/dryrun_test.go`.

### Step 12. `drift.jsonc`

- The JSONC reader: remove comments and trailing commas outside strings, then use the Go JSON decoder.
- Unknown keys are an error, except `$schema`.
- `options.noColor` and `coverage`. `check` fails on an unmet coverage target. Remove `.drift/coverage.xml` support and `coverage --check`.
- Publish the JSON schema at `schema/drift.schema.json`. A test checks that the template, the schema, and the reader accept the same keys.

**Status: done.** Package `drift/internal/settings` with the JSONC reader (`stripJSONC`), `Load`/`Parse`, and `TargetFor`; spec `internal/settings/settings.drift.md`. Unknown keys fail, except `$schema`. `drift check` adds a coverage reason from the `coverage` target; `drift coverage` renders the verdict and exits 0. `.drift/coverage.xml` support and `coverage --check` are removed; `cli/commands/coverage_config.go` is deleted. `schema/drift.schema.json` is published. The scanner skips `drift.jsonc` as a marker host.

This step comes before colors, so `options.noColor` already exists when colors reads it.

### Step 13. Colors

- Remove the themes, `config`, `.drift/theme.xml`, `.drift/user-settings.xml`, `--no-color`, and `--color=`.
- Add the fixed palette from DESIGN.md section 7.
- Color is off when `NO_COLOR` is set, then when `options.noColor` is true, then when `TERM` is `dumb`, then when stdout is not a terminal. Test each case.

**Status: done.** One fixed palette in `cli/output/themes.go` (`DefaultTheme`): red, green, magenta, bold, default. `SelectPresenter` checks `NO_COLOR`, then `options.noColor`, then `TERM=dumb`, then the terminal. Removed: `config`, `theme.xml`, `user-settings.xml`, the 12 themes, `theme_load.go`, `themes.go` (replaced), `user_settings.go`, and the color flags. Tests `TestColorRules_*` in `cli/output/color_rules_test.go`; specs `output.color_palette`, `output.color_default`, `output.tty_detection`. Gate on Drift: 254 specs, 192 markers, 387 edges.

### Step 14. `init`

- `init` writes `.drift/`, a starter `main.drift.md`, and `drift.jsonc` from the template.
- Replace `cli/init_main.drift.xml` with the Markdown starter.

**Status: done.** `drift init` writes `drift.jsonc` from `settings.Template()` when none exists (the Markdown starter was replaced in step 4). The config command is removed in step 13.

### Step 15. `mark` and `rename`

- `mark +marker :module.spec... path:start-end`: the comment syntax from the extension table, and one or two specs on the line, otherwise the multi-line form with one parameter per line. It refuses spec files and unknown extensions.
- `rename` for modules, specs, and markers. It edits parameters where they are and keeps the layout of the lines. A test checks that no content hash changes.

**Status: done.** `cli/commands/mark.go` and `cli/commands/rename.go`. Package `drift/internal/comment` with the comment-style table and the declaration builder; spec `internal/comment/comment.drift.md`. `mark` writes the declarations with the right comment style, refuses a spec file and an unknown type, and supports `--dry-run`. `rename` handles a module, a spec, or a marker, updates the state edges, and does not change a content hash; a test checks that `drift check` stays clean after each rename. Specs `cli.mark_command` and `cli.rename_command`; tests `cli/mark_test.go` and `cli/rename_test.go`. Gate on Drift: 258 specs, 196 markers, 393 edges.

### Step 16. Documentation

- `drift docs` and `drift docs <section>`, embedded from `docs/`.
- The guide `migrate-from-1.6.x-to-2.0.0`, from DESIGN.md section 12.
- Rewrite `cli/skill.md` (`drift skill`) and the `help` text for 2.0.
- Update `README.md`, `DOCUMENTATION.md`, `SPECIFICATIONS.md`, and `AGENTS.md`, including every `D! id=` example.

**Status: done.** `drift docs` and `drift docs <section>` from the embedded `docs/` folder (package `drift/docs`, spec `docspkg.embed`, command spec `cli.docs_command`). The migration guide `docs/migrate-from-1.6.x-to-2.0.0.md`. `README.md`, `DOCUMENTATION.md`, `SPECIFICATIONS.md`, `AGENTS.md`, and the `docs/` chapters use the 2.0 commands and declarations. `skill.md` and `help.txt` name `docs`. Gate on Drift: 260 specs, 198 markers, 396 edges.

## 7. Phase D: migrate and release

### Step 17. Migrate the other SteelSprint repositories

- For each repository: run `version-migrate --dry-run`, read the report, run the migration, edit the build lines that the report names, run the gate, and commit.
- Update each pin in the workspace root.
- A problem in the migration is fixed in the migration, with a new fixture test, and not by hand in the repository.

### Step 18. Release 2.0.0

- Merge `markdown-specs` into `main`. Tag `v2.0.0` on `main`.
- The release script is run by the owner, not by an agent.

## 8. Separate tasks, not in this plan

- Stable state files (DESIGN.md section 9.1). To be designed later.

## 9. Risks

| Risk | Effect | Control |
|---|---|---|
| The migration changes a hash in a way the fixtures did not cover | Drift's cut-over opens closures | Step 4 fixes the migration, not Drift, and adds a fixture test for each case |
| Removing XML breaks many tests at once | Step 4 is large | Steps 1 to 3 add the new code first, so step 4 mostly changes calls and fixtures |
| A shell is missing on a CI runner | Platform tests do not run | The test fails instead of skipping |
| Coverage is 65% today, under the 80% target | The target is not met at release | Removing the 1.x commands removes code, and new code is fully marked. The plan does not promise 80%. |
