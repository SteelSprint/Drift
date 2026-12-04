# settings

The project settings file, `drift.jsonc`, at the project root. Markdown spec for the `drift/internal/settings` package. See DESIGN.md section 8.

## load

`settings.Load(dir)` reads `drift.jsonc` from the project root. A missing file is not an error: it returns an empty `Config`, so every option keeps its default and there are no coverage targets. The file is optional. `settings.Parse(data)` reads the bytes.

The `Config` shape is `$schema`, `version`, `options`, and `coverage`. `options.noColor` turns colored output off. The reader removes comments and trailing commas outside strings (see [jsonc_reader](#jsonc_reader)) and then uses the Go JSON decoder with `DisallowUnknownFields`, so an unknown key fails and names the key. `$schema` is a declared field and is always allowed. A malformed file fails with the file name and the decoder error. A coverage target outside 0-100, or a path entry with no pattern, fails.

## jsonc_reader

`stripJSONC` removes `//` line comments and `/* */` block comments, and removes a trailing comma before `}` or `]`, all outside strings. A string is copied byte for byte, honoring backslash escapes, so a comment marker inside a string is kept. An unterminated block comment is an error. The result is valid JSON for the Go decoder. There is no new dependency (see principles.pinned_dependencies).

## coverage_policy

`Config.TargetFor(path)` returns the coverage target for a file path: the target of the longest matching `paths` pattern, else the global `coverage.target`, else 0 for no target. When `coverage` is absent the policy is empty. `drift check` fails when a target is not met (see [cli.status_and_check](../../cli/cli.drift.md#status_and_check)); `drift coverage` renders the verdict but exits 0.

## template

`settings.Template()` is the starter `drift.jsonc` that `drift init` writes (see [cli.init_template](../../cli/cli.drift.md#init_template)). It carries a comment for every property, and the coverage section is commented out. The `$schema` value is the published schema URL. The schema lives at `schema/drift.schema.json`; a test checks that the template, the schema, and the reader accept the same keys.
