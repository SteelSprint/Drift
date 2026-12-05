# Drift 2.0 CLI design

This document is the working design for Drift 2.0. It changes the porcelain: command names, flags, output, configuration, and guidance. It also makes Markdown the only spec format. It does not change the core algorithm: specs, markers, edges, hashes, baselines, and closures stay the same.

Status marks:

- **[decided]**: the owner agreed.
- **[proposed]**: suggested, not yet agreed. Marked items are added only with the owner's approval.
- **[open]**: not settled.

## 1. What Drift is

**[decided]** Drift is a workspace tool for the agent. It gives the agent a small set of constraints that keep it on track, and it detects discrepancies between specs and code automatically.

**[decided]** Drift does not start agents. There is no `drift apply`, no patcher, and no lifecycle hooks. The agent is the compiler. Drift is its memory: what the specs say, what changed, what depends on the change, and what is not yet reviewed.

Drift does what an agent does badly:

- remember the specs across sessions
- know what changed since the last review
- know what depends on a change
- refuse to forget an unreviewed change

The agent does what Drift cannot do: read English, write code, and judge whether the two agree.

## 2. Principles

1. **One next step.** Every output ends with the next command. The agent never needs to remember the workflow.
2. **Short by default.** Long output costs agent context and hides the important line. Detail is available on request.
3. **Ask the question.** When Drift shows a change, it also shows the question the agent must answer, for example "Does the code still implement the spec?"
4. **Same shape in text and JSON.** JSON has the same fields and the same next command.
5. **A view is not a gate.** `drift status` shows the state and exits 0. `drift check` is the gate and exits 1 on failure.
6. **Safe to try.** Every command accepts `--dry-run`.
7. **One spec format.** Specs are CommonMark Markdown.

## 3. The agent loop

```
drift status              what is open, one line per item
drift status <hash>       what changed, and the question to answer
drift inspect <ref>       what a module, spec, or marker means, and what depends on it
(edit the code or the spec)
drift accept <hash>       mark the closure as reviewed
drift check               the gate: pass or fail, and why
```

## 4. Commands

### 4.1 The 2.0 command set

| Command | Short | Purpose | Status |
|---|---|---|---|
| `drift init` | | Create `.drift/`, a starter `main.drift.md`, and `drift.jsonc` | [decided] |
| `drift status` | `drift s` | Show open closures, unlinked markers, orphan specs, and structural problems. One line each. Exits 0. | [decided] |
| `drift status <hash>` | `drift s <hash>` | Show one closure: events, members, the question, and the next command | [decided] |
| `drift check` | `drift c` | The gate. Exit 0 when clean, exit 1 with a brief list of reasons. | [decided] |
| `drift inspect` | `drift i` | With no argument: list every module, spec, marker, and edge (1.x `list`) | [decided] |
| `drift inspect <ref>` | `drift i <ref>` | A module, a spec, or a marker: its links, its citers, and its content (1.x `show`) | [decided] |
| `drift inspect <file>:<line>` | `drift i <file>:<line>` | Which markers contain this line, which specs they implement, and which specs cite those specs | [decided] |
| `drift accept <hash>` | `drift a <hash>` | Mark a closure as reviewed (1.x `reset`) | [decided] |
| `drift mark <file>:<start>-<end> <marker> <spec>...` | | Write the marker lines, with their links, around a range | [decided] |
| `drift rename <old> <new>` | | Rename a module, a spec, or a marker | [decided] |
| `drift doctor version-migrate` | | Migrate a 1.6.x project to 2.0 in one step | [decided] |
| `drift coverage` | | The coverage report | [decided] |
| `drift docs [section]` | | The user documentation, by section | [decided] |
| `drift skill` | | The agent guide | [decided] |
| `drift help` | | The command reference | [decided] |
| `drift version` | | The version | [decided] |

### 4.2 Short names

**[decided]** The commands used in every loop get one-letter names: `drift s`, `drift c`, `drift i`, and `drift a`.

The dispatcher looks up the command name in one table, so a short name is one more entry that points at the same command.

**[decided]** Rules:

1. Short names are fixed entries in the table. Drift does not match prefixes, because a prefix match changes meaning when a new command is added.
2. Only the four loop commands get short names. `c` means `check`, not `coverage`, because `check` is the command people run most.
3. `drift help` shows the short name next to each command.
4. Output and hints always use the full name, so a reader always sees the real command.

### 4.3 Removed in 2.0

| 1.x command or feature | 2.0 replacement | Status |
|---|---|---|
| `drift todo` | `drift status` (view) and `drift check` (gate) | [decided] |
| `drift diff <hash>` | `drift status <hash>` | [decided] |
| `drift diff --all` | `drift status -vvv` | [decided] |
| `drift show <id>` | `drift inspect <ref>` | [decided] |
| `drift list [--verbose]` | `drift inspect` with no argument | [decided] |
| `drift reset <hash>` | `drift accept <hash>` | [decided] |
| `drift link`, `drift unlink` | links on the marker lines in the code (section 4.10) | [decided] |
| `drift coverage --check` | `drift check`, when coverage targets are set | [decided] |
| `*.drift.xml` spec files | `*.drift.md`, through `drift doctor version-migrate` | [decided] |
| `.drift/coverage.xml` | `coverage` in `drift.jsonc` | [decided] |
| `drift config theme` | none | [decided] |
| 12 themes, `.drift/theme.xml`, `.drift/user-settings.xml` | one fixed palette | [decided] |
| `--no-color`, `--color=` | `NO_COLOR` or `options.noColor` | [decided] |
| `drift apply` (never released) | none | [decided] |

**[decided]** There are no aliases for the 1.x names. Drift 2.0.0 is a clean break.

### 4.4 `status` and `check`

**[decided]** `drift status` exits 0 when it can read the project. It exits 2 only on an error, for example a spec file that does not parse. It is the view for agents and people.

**[decided]** `drift check` is the gate for CI and build scripts. It exits 0 when clean. It exits 1 with one line per reason when not clean.

**[decided]** The rule for a failure reason: `check` fails when the agreement between specs and code is unverified, or when Drift cannot see part of it.

| Reason | Why it fails the gate |
|---|---|
| Open closure | A change is not reviewed. |
| Unlinked marker | A tracked region links to no spec, so nobody can say what it must do. |
| Orphan spec | No marker can reach the spec, so drift can never be detected for it. |
| Broken ref | A spec cites a spec that does not exist. Its meaning is incomplete. |
| Unimported spec file | The file's specs are invisible to every command. Add the file to the imports, or add it to `drift.ignore`. |
| Coverage target not met | Only when targets are set in `drift.jsonc`. |

| Case | Result |
|---|---|
| Parse error, bad state file, I/O error | Exit 2. `check` cannot evaluate the project, which is an error, not a failure. |
| A clean tree | Exit 0, one line: `PASS`. |

Note: in 1.x, unimported spec files only produce a warning. In 2.0, they fail `check`. The migration guide must say so.

**[decided]** There is no `drift lint`. `drift check` reports the structural problems, and `drift status` shows them.

Example:

```
$ drift check
FAIL
  2 open closures: a1b2c3d4, 9f8e7d6c
  1 unlinked marker: +cparse
Next: drift status
```

### 4.5 `mark`

**[decided]** `mark` writes the marker lines and the links around a range (section 4.10). Example: `drift mark core/core.go:40-72 +cval :core.validate`.

**[decided]** `mark` puts one or two specs on the `d~start(...)` line. For three or more, it writes the multi-line form with one parameter per line (section 4.10). In a block-comment style, it puts the multi-line form inside one block comment.

**[decided]** Drift chooses the comment syntax from the file extension. For an unknown extension, `mark` fails, and the message tells the agent to write the marker lines by hand for that file type.

**[decided]** `mark` refuses spec files (`*.drift.md`), because spec files are not marker hosts.

**[decided]** The extension table:

| Comment | Languages | Extensions |
|---|---|---|
| `// d~…` | Go, C, C++, C#, Java, Kotlin, Scala, Swift, Dart, Rust, PHP | `.go`, `.c`, `.h`, `.cpp`, `.cc`, `.hpp`, `.cs`, `.java`, `.kt`, `.kts`, `.scala`, `.swift`, `.dart`, `.rs`, `.php` |
| `// d~…` | JavaScript, TypeScript, React | `.js`, `.mjs`, `.cjs`, `.jsx`, `.ts`, `.mts`, `.cts`, `.tsx` |
| `// d~…` | Sass, Less | `.scss`, `.sass`, `.less` |
| `/* d~… */` | CSS | `.css` |
| `# d~…` | Python, Ruby, shell, PowerShell, R, Perl | `.py`, `.pyi`, `.rb`, `.sh`, `.bash`, `.zsh`, `.ps1`, `.psm1`, `.r`, `.pl` |
| `# d~…` | Config and build files | `.yaml`, `.yml`, `.toml`, `.tf`, `.ini`, `Makefile`, `Dockerfile` |
| `-- d~…` | SQL, Lua, Haskell | `.sql`, `.lua`, `.hs` |
| `<!-- d~… -->` | Markdown, HTML, XML, .NET project files | `.md`, `.html`, `.htm`, `.xml`, `.svg`, `.xaml`, `.csproj`, `.fsproj`, `.vbproj`, `.props`, `.targets`, `.config`, `.resx` |
| `<!-- d~… -->` | Vue, Svelte, Astro | `.vue`, `.svelte`, `.astro` |
| `@* d~… *@` | Razor (.NET) | `.cshtml`, `.razor` |
| `{/* d~… */}` | MDX | `.mdx` |
| `{{/* d~… */}}` | Go templates | `.tmpl`, `.gotmpl` |
| `{{!-- d~… --}}` | Handlebars, Mustache | `.hbs`, `.handlebars`, `.mustache` |
| `{# d~… #}` | Jinja, Twig, Nunjucks | `.jinja`, `.jinja2`, `.j2`, `.twig`, `.njk` |
| `<%# d~… %>` | ERB, EJS | `.erb`, `.ejs` |
| `{{-- d~… --}}` | Blade (Laravel) | `.blade.php` |
| `//- d~…` | Pug | `.pug` |
| `{% comment %} d~… {% endcomment %}` | Liquid | `.liquid` |

Notes:

- The scanner finds `d~` anywhere in a line, and the text after `)` is ignored, so every comment style above already works when an agent writes it by hand. `mark` only chooses the style.
- The longest match wins: `.blade.php` uses Blade comments, not PHP comments.
- In a JSX or TSX file, `//` comments only work outside the markup. Inside markup, the agent writes `{/* d~… */}` by hand.

### 4.6 Addressing: modules, specs, and markers

**[decided]** Modules, specs, and markers must be easy to name in a shell, on every operating system.

#### Which characters are safe

A reference is a command-line argument. The first character is the most dangerous, because shells give special meaning to many characters at the start of a word. These are the results for bash, zsh, fish, dash, PowerShell, and Windows `cmd`:

| Character at the start | Problem | Shells |
|---|---|---|
| `!` | History expansion: "event not found" | bash, interactive (tested); zsh, interactive |
| `@` | Splatting: passes the contents of a variable | PowerShell |
| `#` | Starts a comment | bash, zsh, fish, PowerShell |
| `$` | Variable expansion | all |
| `%` | Variable expansion in batch files; process expansion in old fish | cmd, fish before 3.0 |
| `~` | Home directory expansion (`~root` becomes `/root`) | bash (tested), zsh, fish, PowerShell 7.4+ |
| `=` | Command path expansion (`=auth` fails with "auth not found") | zsh (tested) |
| `^` | Escape character; glob negation | cmd; zsh with `extendedglob` (tested) |
| `,` | Array operator; argument separator | PowerShell; cmd |
| `-` | A flag | Drift itself, and most tools |
| `&` `\|` `;` `<` `>` `(` `)` `{` `}` `[` `]` `*` `?` `'` `"` `` ` `` `\` | Operators, globs, quotes, escapes | all |
| `+` | none known | safe |
| `:` | none known | safe |
| `.` | none in shells; reads as a hidden file or a relative path | safe, but confusing |
| `_` | none; but `_` is a normal ID character | safe, but not a sigil |

"Tested" means it was checked in this workspace. fish, PowerShell, and `cmd` are not installed here, so their rows come from the documented rules of those shells. The platform tests below must confirm them before 2.0.

So only two characters are good sigils: **`+`** and **`:`**. Letters, digits, `.`, `_`, and `-` are safe inside a reference, after the first character.

#### The decision

**[decided]** User input uses these forms:

| Kind | Form | Example |
|---|---|---|
| module | `:module` | `:auth` |
| spec | `:module.spec` | `:auth.login` |
| marker | `+marker` | `+cval` |

Reasons:

1. Every reference shows its kind in the first character. Drift sorts an argument without a name lookup, so a module and a marker with the same name never collide.
2. `+` and `:` are the only characters that are safe at the start of a word in every shell above.
3. The same forms are used in code (section 4.10), in commands, and in output. A reference can be copied from any of them into a command.

**[decided]** How Drift reads an argument:

| Argument | Kind |
|---|---|
| starts with `+` | marker |
| starts with `:`, no dot | module |
| starts with `:`, one dot | spec |
| ends with `:<line>` or `:<start>-<end>`, and does not start with `:` | file location or file range |
| 8 hex characters, where a closure hash is expected | closure hash |

**[decided]** Drift rejects a bare word as a reference and gives a hint, for example: "Use `:core` for the module or `+core` for the marker." For `auth:login`, the hint is: "Use `:auth.login` for the spec." This keeps every reference unambiguous.

#### Other user input

Two more kinds of argument are user input:

| Kind | Where | Form | Example |
|---|---|---|---|
| file location | `drift inspect` | `path:line` | `core/core.go:42` |
| file range | `drift mark` | `path:start-end` | `core/core.go:40-72` |
| closure hash | `drift status`, `drift accept` | 8 hex characters | `a1b2c3d4` |

**[decided]** Rules for file input:

- The path is relative to the project root, or absolute.
- Drift splits at the **last** colon, so a Windows path such as `C:\src\core.go:42` works.
- Drift accepts `/` and `\` as separators on every operating system.
- A path with spaces needs quotes, as for any command. This is a rule of the shell, not of Drift.
- `:` and `-` are safe inside a word in every shell in the table above.
- A leading `:` always means a reference, never a file. Drift splits at the last colon only when the argument does not start with `:`.

**[decided]** Tests cover the input forms and the file locations on every platform target: Windows, Linux, and macOS. The CI matrix runs on all three. The tests check parsing (`:module`, `:module.spec`, `+marker`, `path:line`, `path:start-end`, Windows drive letters, both separators) and passing each form through the shells of the platform: bash and zsh on Linux and macOS, PowerShell and `cmd` on Windows.

#### Output

Output does not need to be shell-safe in general. But a "Next:" hint is a command that the agent or the person runs as it is. So every reference in output uses the same forms as input: `:auth`, `:auth.login`, `+cval`. Then a hint can always be copied and run.

### 4.7 `rename`

**[decided]** One command renames a module, a spec, or a marker. The kind comes from the reference (section 4.6).

| Kind | Example | Updates |
|---|---|---|
| module | `drift rename :auth :identity` | The module heading, every spec ID in it, every ref and link that names those specs, and the edges in the baseline |
| spec | `drift rename :auth.login :auth.sign_in` | The spec heading, every ref to it, every link that names it, and the edges in the baseline |
| marker | `drift rename +cval +validate` | Every line of the marker in the code, including its links, and the edges in the baseline |

A rename does not change any content hash, because the hash of a spec does not include its ID or the targets of its refs.

**[decided]** `rename` edits the parameters where they are, on any line of the declaration, and keeps the layout of the lines.

### 4.8 `doctor` and `doctor version-migrate`

**[decided]** `drift doctor version-migrate` migrates a 1.6.x project to 2.0 in one step. It replaces the 1.x `convert` idea.

**[decided]** `drift doctor` is a namespace for commands about Drift itself and its files. `version-migrate` is its only command in 2.0. `drift doctor` with no argument is not a command.

**[decided]** What `drift doctor version-migrate` does, in order:

1. Converts every `*.drift.xml` spec file to `*.drift.md`, starting from `main.drift.xml`, and updates every import.
2. Rewrites every marker line from `D! id=cval range-start` to `d~start(+cval)` (and `range-end` to `d~end(+cval)`), and every ignore line from `D! instruction=ignore-span-start` to `d~ignoreStart()` (and the end to `d~ignoreEnd()`). Lowercases every marker ID; if two IDs become the same, it fails and names both. Writes every link from `.drift/state.xml` into the `start` declaration, always on one line, so the line count stays the same as in 1.x (section 4.10, rule 11). Removes the stored links (section 4.10).
3. Renames `.drift/state.lock` to `.drift/drift-session.lock` (section 9.1).
4. Carries the baseline forward for every spec that was accepted before the migration.
5. Moves `.drift/coverage.xml` into a new `drift.jsonc`.
6. Deletes `.drift/theme.xml` and `.drift/user-settings.xml`.
7. Finds `drift todo`, `drift diff`, `drift show`, `drift list`, `drift reset`, `drift link`, `drift unlink`, and `drift coverage --check` in Makefiles, CI files, and scripts, and reports each line with its 2.0 replacement. It does not edit those files.
8. Prints a report: files converted, specs whose hash changed and why, and the lines to edit by hand.

With `--dry-run`, it prints the same report and writes nothing.

**[decided]** The migration does not depend on git. It runs the same with or without a git repository, and with or without uncommitted changes.

**[decided]** How the migration keeps hashes stable:

1. **Keep XML entities as they are.** `&lt;` stays `&lt;` in the Markdown file. CommonMark shows `&lt;` as `<`, so the file reads correctly, and the raw text is the same as in the XML file. The hash does not change. If the migration wrote a plain `<`, Markdown could read it as HTML and hide the text.
2. **Turn refs into links.** `<ref spec="auth.login">label</ref>` becomes `[label](./auth.drift.md#login)`, with the relative path to the file of module `auth`. A self-closing ref becomes a link with an empty label. The hash rule replaces a ref with its label in both formats, so the hash does not change.
3. **Check the structure.** Some spec text can change meaning in Markdown: a line that starts with `## `, a line of `---` or `===` under text, or text that looks like a spec link. The migration parses its own output again. It fails, and names the spec, if the result does not have the same spec IDs and the same refs as the XML file.
4. **Carry the baseline forward.** For each spec that was accepted before the migration, where the scan hash equals the baseline hash, the migration writes the new hash and the new content to the baseline. Then a correct migration opens no closures. A spec that had open drift before the migration keeps its old baseline, so its drift stays open.

**[decided]** The migration is the only part of 2.0 that reads XML spec files. A 2.0 scan that finds a `*.drift.xml` file fails with exit 2 and says: "XML spec files are not supported in 2.0. Run `drift doctor version-migrate`."

### 4.9 `docs`

**[decided]** `drift docs` prints the user documentation. The documentation has sections. `drift skill` stays as the agent guide.

**[decided]** The migration guide is `drift docs migrate-from-1.6.x-to-2.0.0`.

**[decided]** Behavior:

- `drift docs` lists the sections, one line each.
- `drift docs <section>` prints one section.
- The sections are embedded in the binary, so they always match the installed version.
- The same files are the `docs/` folder in the repository, so GitHub shows the same text.

| | `drift skill` | `drift docs` |
|---|---|---|
| Reader | an agent at the start of a session | a person, or an agent that needs one topic |
| Content | the concepts and the loop, short | one topic in depth |
| Size | one page | many sections |

### 4.10 Links live in the code

**[decided]** A link from a marker to a spec is written in the code, on the marker lines. `drift link`, `drift unlink`, and stored link edges are removed.

**[decided]** Marker lines use the input forms: `+marker` for the marker, and `:module.spec` for a linked spec. The links are parameters of the `start` declaration.

```go
// d~start(+cval, :core.validate, :core.reachability)
func validate() { ... }
// d~end(+cval)
```

**[decided]** `d~` is the Drift sigil. On a line, the text from `d~` to the end of the line belongs to Drift, and Drift parses it. The text before `d~` belongs to the host file. This leaves room for more Drift syntax later.

**[decided]** A declaration has one shape: `d~<command>(<parameter>, <parameter>, ...)`. The parentheses are always required, also when there are no parameters. Parameters are separated by commas. Spaces and tabs are only whitespace: they are allowed between `d~`, the command, `(`, the parameters, the commas, and `)`.

**[decided]** A declaration can span lines. It is open from `(` to `)`, and every line in it starts with `d~`. These layouts are the same declaration:

```go
// d~start(+cval, :core.validate, :core.reachability)

// d~start(+cval,
// d~  :core.validate, :core.reachability)

// d~ start(
// d~   +cval,
// d~   :core.validate,
// d~   :core.reachability
// d~ )
```

In a block-comment style, every line of the comment is inside one comment, so the multi-line form sits inside one block comment:

```html
<!--
d~start(
d~  +cval,
d~  :core.validate
d~)
-->
```

The single-line form also works in a block comment: `<!-- d~start(+cval, :core.validate) -->`. The text after `)` is ignored, so the closer can follow it.

**[decided]** The commands:

| Declaration | Parameters | Meaning |
|---|---|---|
| `d~start(+marker, :module.spec, ...)` | one marker, zero or more specs | Start of a marker region, with its links |
| `d~end(+marker)` | one marker | End of a marker region |
| `d~ignoreStart()` | none | Start of a span that the scanner skips |
| `d~ignoreEnd()` | none | End of a span that the scanner skips |

Commands are camelCase. IDs are lowercase (see below). Commands are keywords of the Drift syntax, not IDs.

The parser:

1. Find `d~`. The character before `d` must not be a letter, a digit, or `_`, so `ID~start` and `AND~end` do not match.
2. Read the command word, up to `(`. The match is case-sensitive. An unknown command is an error: "`d~strat`: unknown command. Did you mean `start`?" A command without `(` is an error, for example the 1.x-like form `d~start +cval`.
3. Read the parameters up to the first `)`. If the line ends before `)`, the next line must also contain `d~`, and the text after its `d~` continues the parameters. A line without `d~` in an open declaration is an error, and a blank line too: "`d~start(` has no `)`. Continue the declaration on the next line with `d~`."
4. Split the parameters on commas, and remove the whitespace around each one. Classify each one by its first character: `+` is a marker, `:` is a spec.
5. Check the parameters against the table above. The order of the parameters does not matter, because each one shows its kind.

Rules:

1. A link must name a spec. `:core` alone is an error: "A link must name a spec: `:core.<spec>`."
2. An empty parameter is an error: "missing parameter after `,`". This includes a trailing comma before `)` and `,,`.
3. A parameter with whitespace inside is an error, because a comma is missing: "`+cval :core.validate`: separate parameters with commas."
4. The same spec twice in one declaration is an error, and the message names the spec.
5. The text after `)` is ignored. A second `d~` after `)` on the same line is an error: one declaration per line.
6. A marker that links to no spec is an unlinked marker. `drift check` fails on it.
7. A link to a spec that does not exist is a broken edge. `drift check` fails on it.
8. The layout does not change the edges. Moving a link to another line of the declaration produces no events.
9. Links do not change the code hash of their own marker. The region starts on the line after the `)` of the `start` declaration, so the whole declaration is outside the region.
10. **[decided]** The hash rule for Drift lines inside a region: on every Drift line, the text from `d~` to the end of the line is removed, and the text before `d~` stays. Every line stays a line. This is the 1.x rule, which keeps the text before `D!`. It applies to every Drift line, also the ignore declarations. Inside an ignore span, lines are not Drift lines, so they are hashed as they are, except the `ignoreEnd()` line.
11. Because of rule 10, a line added to or removed from a nested declaration changes the hash of the outer region. A change to the links on an existing line does not. `version-migrate` writes every declaration on one line, so the migration keeps the line count of 1.x and opens no closures for nested markers.
12. `mark` puts one or two specs on the `start` line. For three or more, it writes the multi-line form with one parameter per line, so merges stay line by line.
13. If a formatter wraps a declaration, the text after the wrap moves to a line without `d~`. The declaration is then open with no `d~` on the next line, so the scan fails at that line. A wrapped line is reported, not ignored.

Reasons:

- A declaration has one shape, `d~<command>(...)`, and reads like a function call. The parser has no special case for any kind of line.
- `(` and `)` mark the edges of the declaration, so no list of comment closers is needed. Any comment style works when it is written by hand.
- Commas separate parameters, so whitespace has no meaning, and a missing comma or a missing parameter is an error, not a silent change.
- A wrapped line, a typo in a command, and a missing `)` are reported, not ignored.
- `grep 'd~'` finds every Drift line.
- A plain word such as `start` can appear in prose. The `d~` prefix makes a false match unlikely, and the word-boundary rule removes the rest.
- A marker rename edits only the marker parameters.
- A future command is one more row in the table.
- `d~` is lowercase, so it reads as a word in code, not as an operator.

Known cost: `grep 'd~start(+cval'` does not find the multi-line form. `grep '+cval'` finds every declaration of a marker, and `grep ':core.validate'` finds every link to a spec. Speed is not a cost: `grep 'd~'` is a literal search.

**[decided]** IDs are lowercase. Modules, specs, and markers use one rule: `^[a-z0-9][a-z0-9_-]*$`. The scanner checks it and fails the scan with exit 2 on an ID that does not match, for example: "`+cVal`: marker IDs are lowercase. Use `+cval`."

What this changes in Drift:

| Area | Change |
|---|---|
| Scanner | It reads `d~` declarations, also multi-line ones, and returns marker-to-spec edges, as it returns refs for spec-to-spec edges. |
| Core | Every edge comes from the scan. A new link is an `EDGE_ADDED` event, and a removed link is an `EDGE_REMOVED` event. Both are reviewed and accepted like any other change. |
| Orphan and unlinked checks | They use the scanned edges, not the baseline edges. |
| State | `.drift/state.xml` keeps the accepted edges, as the baseline. It no longer holds links that exist nowhere else. |

Reasons:

- The link is next to the code it describes, so it is visible in a code diff and moves with the code.
- The multi-line form keeps each line short when a marker has many specs, so formatters and line-length linters leave marker lines alone, and two branches that add different links add different lines.
- An agent cannot remove a link to hide drift without an `EDGE_REMOVED` event that must be accepted.
- One kind of edge source makes it easier to know what Drift is doing.

**Known costs:**

- A spec rename edits code files, through `drift rename`.
- To link a region, the code file must be edited.
- Spec IDs appear in code comments, which can ship to users, for example in HTML and CSS.

**Suggestion, not in scope:** if a real need appears, for example files that only people may edit, stored links can be added later for that case only.

## 5. Flags

### 5.1 Global flags

| Flag | Meaning | Status |
|---|---|---|
| `--json` | Structured output | [decided] |
| `--dry-run` | Show what would change, write nothing | [decided] |
| `-v`, `-vv`, `-vvv` | Verbosity (see section 6) | [decided] |

**[decided]** There are no color flags. Section 7.1 has the color rules.

### 5.2 `--dry-run` on every command

**[decided]** Every command accepts `--dry-run`, so an agent can add it to any command safely.

**[decided]** The exit code rule:

- A command that writes (`init`, `accept`, `mark`, `rename`, `doctor version-migrate`) prints the change it would make, writes nothing, and exits 3.
- A command that only reads (`status`, `check`, `inspect`, `coverage`, `docs`, `skill`, `help`, `version`) never writes. With `--dry-run`, it runs as normal and keeps its normal exit code.

Reason: exit 3 means "nothing was written". A build gate that calls `drift check --dry-run` must still fail when the tree is not clean.

**[decided]** The rule is enforced by the code, not by each command:

1. One table in `cli` declares every command and its class: `reader` or `writer`.
2. Dispatch applies `--dry-run` from that table. A writer returns exit 3 before it calls its own code. A reader ignores the flag.
3. A unit test walks the table and fails when a command has no class, or when a class is not `reader` or `writer`.

So a new command cannot forget the rule, and cannot write during a dry run.

### 5.3 The accept rate limit

**[decided]** The rate limit stays. It blocks the fourth `accept` within 30 seconds, because a burst of accepts means the agent did not review.

**[decided]** `--dangerously-override-friction` moves from `reset` to `accept`. It is for tests and CI.

## 6. Verbosity

**[decided]** Three levels: `-v`, `-vv`, and `-vvv`. The default is `-v`, so `-v` and no flag give the same output. There is no `-q`. A quiet level can be added later if a need appears.

**[decided]** What each level shows:

| Level | `drift status` | `drift status <hash>` | `drift inspect <ref>` | `drift check` |
|---|---|---|---|---|
| `-v` (default) | One line per item | Nodes, edges, the question, the next command | The graph, without content | Pass or fail, one line per reason |
| `-vv` | Adds the events of each closure | Adds the diff of each changed node | Adds the content of the item | Adds the items behind each reason |
| `-vvv` | Adds every diff (1.x `diff --all`) | Adds the content of the seed and its neighbours | Adds the content of every node | Same as `-vv` |
| `-vvvv` | Same as `-vvv` | Adds the content of every member | Same as `-vvv` | Same as `-vv` |

**[decided]** `--json` follows the same levels: a higher level adds fields.

## 7. Colors

**[decided]** One fixed palette. There are no themes, no dark or light modes, and no color settings, except turning color off.

**[decided]** The palette must be readable on both white and black terminal backgrounds. These rules make that possible:

1. Use only the 8 standard ANSI foreground colors. Each terminal theme maps them to its own readable shades. Never use 256-color or truecolor codes, because they bypass the terminal theme.
2. Use only red, green, and magenta, plus bold and the default foreground.
3. Never use yellow or cyan: they are hard to read on white. Never use blue: it is hard to read on black. Never use white or black text, and never use background colors.
4. Color never carries meaning alone. Every colored item also has a word or a symbol, for example `changed`, `added`, or `✗`.

| Meaning | Style |
|---|---|
| Removed, broken, failed | red |
| Added, clean, passed | green |
| Changed | magenta |
| References and the next command | bold |
| Everything else | default foreground |

### 7.1 When color is on

**[decided]** Color is off when any of these is true, checked in this order:

1. `NO_COLOR` is set to a non-empty value.
2. `options.noColor` is `true` in `drift.jsonc`.
3. `TERM` is `dumb`.
4. Standard output is not a terminal.

**How terminal detection works.** Drift asks the operating system whether standard output is a terminal device. On Linux and macOS, it checks the file mode of stdout: a terminal is a character device. On Windows, the same Go call reports a console. When stdout goes to a pipe, a file, or a CI log, it is not a terminal, so Drift prints no color. Drift 1.x already does this. Agents read output through pipes, so agents never get escape codes.

**About `TERM=dumb`.** `TERM` is a Unix convention, on Linux and macOS. It names the terminal type. `dumb` means a terminal with no control codes. Emacs shell buffers and some editor terminals set it. Windows does not use `TERM`, but Git Bash and MSYS set it. The check is harmless when `TERM` is not set.

Note: with no color flags, there is no way to force color into a pipe, for example `drift status | less -R`. This is acceptable for 2.0.

## 8. `drift.jsonc`

**[decided]** The project settings file uses JSONC: JSON with comments. The template has a comment for every property. The coverage section is commented out, with a comment that explains how to use it.

**[decided]** The coverage targets move from `.drift/coverage.xml` into the settings file.

**[decided]** The file name is `drift.jsonc`, not `drift.json`:

- VS Code and most editors recognize the `.jsonc` extension and allow comments with no setup. A `.json` file with comments shows errors in most editors.
- The `$schema` key works the same in a `.jsonc` file.

**[decided]** The template that `drift init` writes:

```jsonc
{
  // The JSON schema for this file. Editors use it for completion and validation.
  "$schema": "https://raw.githubusercontent.com/SteelSprint/Drift/v2.0.0/schema/drift.schema.json",

  // The version of this file's format. Drift uses it for migrations.
  "version": 1,

  "options": {
    // Turn colored output off. The NO_COLOR environment variable overrides this.
    "noColor": false
  }

  // Coverage targets for `drift check`. Remove the comment markers to use them.
  // "target" is the minimum percentage of lines under linked markers, for the
  // whole project. Each entry in "paths" adds a stricter or looser minimum for
  // the files whose path starts with "pattern".
  //
  // "coverage": {
  //   "target": 80,
  //   "paths": [
  //     { "pattern": "cmd/", "target": 90 }
  //   ]
  // }
}
```

**[decided]** Details:

- The file is at the project root, next to `main.drift.md`. It is optional. Without it, every option has its default, and there are no coverage targets.
- Drift reads JSONC with a small parser in the Drift code: it removes comments and trailing commas outside strings, then uses the Go JSON decoder. No new dependency.
- The JSON schema is published at a versioned URL for the `$schema` key. Later, the file name `drift.jsonc` can be registered in the SchemaStore catalog, so editors find the schema without the key.
- Unknown keys are an error, except `$schema`. A typo fails instead of being ignored.

## 9. Spec format: Markdown only

**[decided]** Drift 2.0 reads only Markdown spec files (`*.drift.md`). XML spec files are not supported. More formats may be added later.

**[decided]** Specs have no line numbers. A spec is identified by its file and its ID.

Reasons:

1. One format means one parser, one set of rules, and one set of tests.
2. XML gaps disappear: the ID grammar, same-file refs, and escapes.
3. Markdown is readable for people, renders on GitHub, and is standard CommonMark.

What stays the same:

- the graph: modules, specs, refs, imports, and markers (links move into the code, section 4.10)
- the hash rule: refs are replaced by their labels
- the state files: `.drift/state.xml` and `.drift/baselines.bin`

### 9.1 The `.drift/` folder

**[decided]** `.drift/state.xml` keeps its name and its place. `.drift/` holds other files too, so the state file stays with them.

**[decided]** `.drift/state.lock` is renamed to `.drift/drift-session.lock`. It is the advisory lock that is held while a command runs.

| File | Committed | 2.0 |
|---|---|---|
| `state.xml` | yes | stays |
| `baselines.bin` | yes | stays |
| `coverage.xml` | yes | moves into `drift.jsonc` |
| `theme.xml` | if present | removed |
| `user-settings.xml` | no | removed |
| `state.lock` | no | renamed `drift-session.lock` |
| `friction.json` | no | stays |
| `.gitignore` | yes | stays; the migration changes its `state.lock` line to `drift-session.lock` |

**[decided]** Stable state files are a separate task, designed later. The known problem: a small change rewrites much of `state.xml` and all of `baselines.bin`, because the records are not sorted, `state.xml` stores marker line numbers, and `baselines.bin` is a gob-encoded Go map with no fixed order.

## 10. Exit codes

| Code | Meaning | Status |
|---|---|---|
| 0 | Success. For `status`: the state was read. For `check`: clean. | [decided] |
| 1 | `check` only: not clean | [decided] |
| 2 | Error, for example a parse error, an XML spec file, or bad arguments | [decided] |
| 3 | Dry run of a command that writes: nothing written | [decided] |

## 11. Example output

### `drift status`

```
2 open closures, 1 unlinked marker

a1b2c3d4  spec changed     :core.validate       +3 citers, 2 markers
9f8e7d6c  marker changed   +cval                → :core.validate
          unlinked marker  +cparse              core/parse.go:40-72

Next: drift status a1b2c3d4
```

### `drift status a1b2c3d4`

```
Closure a1b2c3d4: spec :core.validate changed

  spec    :core.validate         core/core.drift.md
  marker  +cval                  core/core.go:112-140
  citer   :cli.status            cli/cli.drift.md

Question: does the code in +cval still do what :core.validate says?
  yes → drift accept a1b2c3d4
  no  → fix the code, then drift accept a1b2c3d4

Next: drift status a1b2c3d4 -vv   (show the diff)
```

### Clean

```
Clean. 240 specs, 173 markers, 356 edges.
```

## 12. Release and migration

**[decided]** Drift 2.0.0 is a clean break. There are no aliases.

**[decided]** The migration guide is `drift docs migrate-from-1.6.x-to-2.0.0`. Version 1.6.x is deprecated and unsupported from the 2.0.0 release.

**[decided]** The migration guide covers:

1. Run `drift doctor version-migrate`. It converts the spec files, the state, and the settings in one step. Review its report. Accepted specs keep their baselines.
2. Command renames: the table in section 4.3.
3. Build gates: `drift todo` and `drift coverage --check` in a Makefile or CI become `drift check`.
4. The stricter gate: unimported spec files now fail `drift check`.
5. References: modules are written `:module`, specs `:module.spec`, and markers `+marker`, in commands and in output.
6. Markers and links: marker lines change from `D! id=cval range-start` to `d~start(+cval)`, and ignore lines change to `d~ignoreStart()` and `d~ignoreEnd()`. Marker IDs are lowercase. `drift link` and `drift unlink` are removed. Links are parameters of the `start` declaration, which can span lines when there are many. The migration does both.
7. State: `.drift/state.xml` and `.drift/baselines.bin` stay. The migration renames `.drift/state.lock` to `.drift/drift-session.lock`.
8. Settings: the migration moves `.drift/coverage.xml` into `drift.jsonc` and deletes `.drift/theme.xml` and `.drift/user-settings.xml`. Use `NO_COLOR` or `options.noColor` instead of the color flags.
9. Agents: run `drift skill` again to load the new guide.

**[decided]** Drift itself is migrated first, and its own specs and code are used to test `drift doctor version-migrate` until the result is correct. Then every other SteelSprint repository is migrated, before the 2.0.0 release.

## 13. Open questions

None. Every item in this document is decided.

## 14. Order of work

The order of work is in `PLAN.md`.
