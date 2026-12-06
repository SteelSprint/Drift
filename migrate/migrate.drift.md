# migrate

`drift doctor version-migrate` converts a Drift 1.x project to the 2.0 format in one step. This module keeps its own reader for 1.x XML spec files and 1.x marker lines, so it still works after the 2.0 scanner drops them.

## command

`drift doctor version-migrate` runs the migration in the project root. `drift doctor` with no subcommand, or with an unknown subcommand, is an error with exit code 2 that lists `version-migrate`. The project must be initialized. On success, the command prints the report and exits 0. With `--dry-run`, it prints the same report, writes nothing, and exits 3. A migration error exits 2 and writes nothing. The migration does not use git, so it runs the same with or without a git repository.

## preconditions

The project must be a 1.x project: `main.drift.xml` exists and `main.drift.md` does not. `drift.jsonc` must not exist yet. The 1.x scan must succeed. Every XML spec file that the scanner walks must be in the import graph, because Drift 2.0 rejects every XML spec file. Each precondition that fails is an error that names the file.

## plan_then_write

The migration first builds every new file in memory. Then it checks the result with a 2.0 scan of a staged copy outside the project (see [verify](#verify)). It writes to the project only when every check passes, so a failed migration leaves the project unchanged. The writes are atomic per file.

## spec_conversion

Every XML spec file in the import graph becomes a Markdown spec file with the same path and the extension `.drift.md`, and the XML file is deleted. The Markdown file has a level-one heading with the module name (`main` for the entry file), then an `## Imports` section when the XML file has imports, then one level-two section per spec in file order. An import becomes a list item with a link to the imported file, and the link label is the module name of that file. An import of `x.drift.xml` links to `x.drift.md`. Each spec section holds the trimmed raw text of the XML spec. XML entities stay as they are. A ref `<ref spec="m.s">label</ref>` becomes the link `[label](path#s)`, where `path` is the relative path from the converted file to the file of module `m`, or the link `[label](#s)` when `m` is the module of the same file. A self-closing ref becomes a link with an empty label. Whitespace at the start or end of a ref label goes outside the link brackets, so the canonical text does not change.

## markdown_links

Markdown spec files that already exist stay in place. In their links, a destination that names a `.drift.xml` file is changed to the `.drift.md` file, and a spec anchor of a renamed spec gets the new ID. No other text changes.

## broken_refs

A ref or a Markdown spec link whose target spec does not exist cannot be converted. The migration fails and lists every such ref with its spec and target. The user fixes the refs and runs the migration again.

## id_lowercase

Marker, module, and spec IDs become lowercase. The change applies to the spec files, the refs, the marker lines, and the state. If two IDs become the same after the change, the migration fails and names both. An ID that still breaks the 2.0 ID rule `^[a-z0-9][a-z0-9_-]*$` after the change is an error that names it.

## marker_rewrite

Only the lines that the 1.x scanner reads as marker lines change. Lines in files that `drift.ignore` excludes, and lines inside 1.x ignore spans, do not change. In a marker line, the text `D! id=x range-start` becomes `d~start(+x, :m.a, :m.b)` with every stored link of the marker on that one line, sorted by spec ID. `D! id=x range-end` becomes `d~end(+x)`. `D! instruction=ignore-span-start` becomes `d~ignoreStart()`, and `D! instruction=ignore-span-end` becomes `d~ignoreEnd()`. The text before and after the matched text stays. A one-line declaration keeps the 1.x line count, so marker hashes and nested outer hashes stay the same.

## sigil_conflicts

After the rewrite, every walked file must parse as 2.0 declarations. A file that already contains the sigil `d~` in other text fails the check. The migration fails and lists each file and line. The user adds an ignore span or a `drift.ignore` entry and runs the migration again.

## verify

The migration stages the converted spec files, the rewritten code files, and `drift.ignore` in a temporary directory and scans them in 2.0 mode. The scan must give the same spec IDs, the same refs, the same markers, and the same links as the 1.x project, with the IDs renamed. A difference is an error that names the node or the edge.

## baseline_carry

For every spec and marker in the baseline whose 1.x scan hash equals its baseline hash, the baseline gets the 2.0 hash, and `baselines.bin` gets the 2.0 content for that hash. A node with open drift keeps its old baseline hash, so its drift stays open after the migration. Every node gets its renamed ID, every spec gets its new file path, and every marker that the 2.0 scan finds gets its new line numbers. Every stored edge gets its renamed endpoints. The stored links stay in the state as the accepted edges.

## drift_folder

`.drift/coverage.xml` becomes `drift.jsonc` at the project root, from the `drift.jsonc` template (see [settings.template](../internal/settings/settings.drift.md#template)), with the coverage section filled in from the XML targets. Each XML comment in `coverage.xml` becomes a `//` comment above the coverage section. Without `coverage.xml`, `drift.jsonc` is the template with the coverage section commented out. `.drift/theme.xml`, `.drift/user-settings.xml`, and `.drift/coverage.xml` are deleted. The command holds the 2.0 lock, `.drift/drift-session.lock`, and it deletes the 1.x lock file `.drift/state.lock`. In `.drift/.gitignore`, a line that is only `state.lock` becomes `drift-session.lock`. The other lines and the line endings stay, and the report lists the change. A `.gitignore` without that line is not changed.

## old_commands

The migration searches every walked text file and every converted spec file for 1.x commands: `drift todo`, `drift diff`, `drift show`, `drift list`, `drift reset`, `drift link`, `drift unlink`, and `drift coverage --check`. It reports each one with its file, its line, and its 2.0 replacement: `drift todo` becomes `drift status` (view) or `drift check` (gate); `drift diff <hash>` becomes `drift status <hash>`; `drift diff --all` becomes `drift status -vvv`; `drift show <id>` becomes `drift inspect <ref>`; `drift list` becomes `drift inspect` with no argument; `drift reset <hash>` becomes `drift accept <hash>`; `drift link` and `drift unlink` become the links on the marker lines; and `drift coverage --check` becomes `drift check`. It does not change these files.

## report

The report lists the spec files that were converted, the Markdown files whose links changed, the code files whose marker lines changed, the IDs that became lowercase, every node whose hash changed with the reason, every node whose drift stays open, the `.drift/` files that changed, and the 1.x commands that need a manual edit.
