# Migrate from Drift 1.6.x to 2.0.0

Drift 2.0.0 is a clean break. There are no aliases. This guide covers the migration.

## One step

Run `drift doctor version-migrate`. It converts the spec files, the state, and the settings in one step. Review its report. Accepted specs keep their baselines. A spec that had open drift before the migration keeps its old baseline, so its drift stays open.

## Command renames

| 1.x | 2.0 |
|---|---|
| `drift status` | `drift status` (view) and `drift check` (gate) |
| `drift status <hash>` | `drift status <hash>` |
| `drift status -vvv` | `drift status -vvv` |
| `drift inspect <id>` | `drift inspect <ref>` |
| `drift inspect` | `drift inspect` |
| `drift accept <hash>` | `drift accept <hash>` |
| `drift link`, `drift unlink` | links on the marker lines in the code |
| `drift coverage --check` | `drift check`, with coverage targets in `drift.jsonc` |
| `drift config theme` | none; there is one fixed palette |

## Build gates

A `drift status` or a `drift coverage --check` in a Makefile or a CI file becomes `drift check`.

## The stricter gate

An unimported spec file now fails `drift check`. In 1.x it was a warning only. Add the file to the `## Imports` section of `main.drift.md`, or add it to `drift.ignore`.

## References

A module is written `:module`, a spec `:module.spec`, and a marker `+marker`, in commands and in output. A bare word is an error with a hint. A file location is `path:line` and a file range is `path:start-end`.

## Markers and links

A marker line changes from `D! id=cval range-start` to a one-line start declaration, and an end line from `D! id=cval range-end` to a one-line end declaration. The ignore lines become `ignoreStart()` and `ignoreEnd()`, each with the sigil in front. Marker IDs are lowercase.

`drift link` and `drift unlink` are removed. A link is a parameter of the start declaration, and the declaration can span lines when there are many links:

<!-- d~ignoreStart() -->
```
// d~start(+cval,
// d~      :core.validate,
// d~      :core.report)
```
<!-- d~ignoreEnd() -->

The migration writes the links and converts the marker lines.

## State

`.drift/state.xml` and `.drift/baselines.bin` stay. The migration renames `.drift/state.lock` to `.drift/drift-session.lock`.

## Settings

The migration moves `.drift/coverage.xml` into `drift.jsonc` at the project root, and deletes `.drift/theme.xml` and `.drift/user-settings.xml`. Use `NO_COLOR` or `options.noColor` in `drift.jsonc` instead of the color flags.

## Agents

Run `drift skill` again to load the new guide.
