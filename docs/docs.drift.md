# docspkg

The user documentation, embedded in the binary. Markdown spec for the `drift/docs` package. See DESIGN.md section 4.9.

## embed

The `docs/` folder holds the user documentation as Markdown files. `docs.Files` embeds every `*.md` file at build time, so the installed binary always matches the version. The same files are the repository's `docs/` folder, so GitHub shows the same text. `drift skill` is the short agent guide; `drift docs` is the deeper topic documentation, one section at a time. The migration guide is `migrate-from-1.6.x-to-2.0.0`.
