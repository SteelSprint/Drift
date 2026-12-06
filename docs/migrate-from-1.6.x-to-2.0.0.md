<!-- d~start(+docmigrate, :docs.migrate_guide) -->
# Migrate from Drift 1.6.x to 2.0.0

Drift 2.0.0 is a clean break. There are no old names. This guide gives the
migration steps.

## One step

Run `drift doctor version-migrate`. The command converts the spec files, the
state, and the settings in one step. Read the report. A spec that you
accepted before the migration keeps its baseline. A spec with open drift
keeps its old baseline, so its drift stays open.

## Command names

| 1.x | 2.0 |
|---|---|
| `drift todo` | `drift status` (view) and `drift check` (gate) |
| `drift diff <hash>` | `drift status <hash>` |
| `drift diff --all` | `drift status -vvv` |
| `drift show <id>` | `drift inspect <ref>` |
| `drift list` | `drift inspect` |
| `drift reset <hash>` | `drift accept <hash>` |
| `drift link`, `drift unlink` | a link in the marker start declaration |
| `drift coverage --check` | `drift check`, with coverage targets in `drift.jsonc` |
| `drift config theme` | none; Drift has one fixed palette |

## Build gates

Change a `drift todo` or a `drift coverage --check` in a Makefile or a CI
file to `drift check`.

## The stricter gate

An unimported spec file now fails `drift check`. In 1.x, it was a warning
only. Add the file to the `## Imports` section of `main.drift.md`, or add it
to `drift.ignore`.

## References

A module is written `:module`, a spec `:module.spec`, and a marker
`+marker`. The same forms work in commands and in output. A bare word is an
error with a hint. A file location is `path:line`. A file range is
`path:start-end`.

## Markers and links

A start line changes from `D! id=cval range-start` to a one-line start
declaration. An end line changes from `D! id=cval range-end` to a one-line
end declaration. An ignore line changes to `ignoreStart()` or `ignoreEnd()`,
each with the sigil in front. Marker IDs are lowercase.

`drift link` and `drift unlink` are removed. A link is a parameter of the
start declaration. The declaration can span lines when there are many links:

<!-- d~ignoreStart() -->
```
// d~start(+cval,
// d~      :core.validate,
// d~      :core.report)
```
<!-- d~ignoreEnd() -->

The migration writes the links and converts the marker lines.

## State

`.drift/state.xml` and `.drift/baselines.bin` stay. The migration renames
`.drift/state.lock` to `.drift/drift-session.lock`.

## Settings

The migration moves `.drift/coverage.xml` into `drift.jsonc` at the project
root. It deletes `.drift/theme.xml` and `.drift/user-settings.xml`. Use
`NO_COLOR` or `options.noColor` in `drift.jsonc` in place of the color flags.

## Agents

Run `drift skill` again. It loads the new guide.
<!-- d~end(+docmigrate) -->
