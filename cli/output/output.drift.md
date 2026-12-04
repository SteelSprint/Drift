# output

## modes

Drift supports exactly three output modes — Plain, Color, JSON. Plain is the byte-identical continuation of pre-output-layer output (the safe baseline). Color wraps semantic categories of output in ANSI sequences. JSON serializes per-command structured objects. Every command supports all three modes via global flags. See [audiences](./output_intent.drift.md#audiences).

## color_default

The default mode is Color when (stdout is a TTY) AND (NO_COLOR env var is unset). In all other cases the default mode is Plain. The user can force Color with --color=always (overrides non-TTY and NO_COLOR) or force Plain with --no-color / --color=never. See [TTY detection](#tty_detection) and [flag precedence](#flag_precedence).

## tty_detection

TTY detection uses os.Stdout.Stat() and checks (mode &amp; os.ModeCharDevice) != 0. This is the stdlib-only test; golang.org/x/term is NOT used (see [the output layer's stdlib-only rule](./output_intent.drift.md#stdlib_only)). NO_COLOR is honored per https://no-color.org/: any non-empty value disables color when set, unless explicitly overridden by --color=always. See [flag precedence](#flag_precedence).

## global_flags

Three global flags — the [user override](./output_intent.drift.md#user_override) mechanism are accepted on EVERY subcommand (including help, skill, version): --json, --no-color, --color={auto,always,never}. These are stripped from args by a global pre-pass BEFORE per-subcommand flag validation runs. They never appear in any command's Meta().Flags list. They never trigger unknown_flag_rejection. See [unknown flag rejection](../cli.drift.md#unknown_flag_rejection) for the updated rule.

## global_flag_stripping

The global flag pre-pass scans args[1:] for the three global flags and removes them from the slice that the dispatched command sees. The pre-pass does NOT validate combinations (e.g. --json + --no-color is allowed; precedence is resolved later by SelectPresenter). The pre-pass handles both --color=VALUE and standalone --no-color / --json forms.

## flag_precedence

When multiple output mode indicators are present, the precedence (highest to lowest) is: (1) --json → JSON mode (ANSI never emitted); (2) --no-color → Plain mode; (3) --color=never → Plain; (4) --color=always → Color with resolved theme; (5) NO_COLOR env var set → Plain; (6) stdout is not a TTY → Plain; (7) default → Color with resolved theme. Theme resolution (see [custom theme](#custom_theme)) is independent of flag precedence and applies only when Color mode is active. See [JSON always plain](#json_always_plain).

## plain_mode

Plain mode is the byte-identical continuation of pre-output-layer output. PlainPresenter migrates the existing format* functions (formatTodo, formatList, formatShow*, formatDiff*, unlinkedMarkerWarning) verbatim. Plain output NEVER emits ANSI sequences — the [pipe-safe](./output_intent.drift.md#pipe_safe) guarantee. Plain output is the baseline for the [guardrail property](#guardrail_property).

## color_mode

Color is the default mode when stdout is a TTY (see [color default](#color_default) and the [interactive default](./output_intent.drift.md#interactive_default) intent). Color mode is an independent presenter implementation that renders from Result data using shared prose constants. Color is NOT a wrapper over Plain; it formats each method's output from the Result independently. Color emits ANSI sequences per the palette. See [color palette](#color_palette).

## color_palette

The DEFAULT theme's palette: diff + lines = bright green (92); diff - lines = bright red (91); hunk @@ headers = bright cyan + bold (96;1); [DRIFTED], [deleted], error messages = bright red (91); [TODO], [unlinked], drift status lines = bright yellow (93); [synced], Status: in sync, No changes detected = bright green (92); section headers (=== Spec/Marker ===) = bold (1); marker IDs = bright blue + bold (94;1); spec IDs = bright magenta + bold (95;1); filepaths/locations = dim (2); hashes = dim (2); commands/CTAs = bright green (92); hints = bright cyan (96). This spec describes ONE theme; all elements are configurable via the [theme system](#theme_system).

## guardrail_property

For every Result r and every Presenter method X, stripANSI(ColorPresenter.X(r)) MUST equal PlainPresenter.X(r) byte-for-byte. This is the correctness invariant that makes Color safe to implement independently of Plain. It is enforced by spot-check tests (cli/output/guardrail_test.go, stripANSI helper) covering change summaries (all three node kinds + edge kinds), coverage reports with and without a policy check verdict, and the text-shaped results. The audit-documented A1 padding violation (ChangeSummary kinds) is fixed in the Color presenter: raw text is padded BEFORE Style.Apply so stripping recovers Plain bytes. See [guardrail test](./output_impl.drift.md#guardrail_test).

## json_mode

JSON mode serializes a per-command structured object via encoding/json — the [machine-readable](./output_intent.drift.md#machine_readable) contract. Output is a single JSON object with no trailing newline (main.go adds the newline). Field order is deterministic (struct-defined, not map[string]interface{}). JSON output NEVER contains ANSI sequences. See [JSON schema](#json_schema).

## json_schema

Per-command JSON shapes: (the [explicit contract](./output_intent.drift.md#explicit_contract) for JSON mode) todo → {ok, specs, markers, edges, closures:[{hash, nodes:[{id,kind,filepath?,line?}], edges:[{from,to}], events:[{kind,nodeId?,edge?,oldHash?,newHash?,seed}]}], unlinkedMarkers}; list → {specs:[{id,filepath,deleted,unlinked,drifted,text?}], markers:[{id,filepath,startLine,endLine,deleted,unlinked,drifted,preview?}], edges:[{from,to,status}]}; show → {seed, nodes:[{id,kind,filepath?,lines?,hash?,deleted?,content?}], edges:[{from,to}], summary:{nodeCount,edgeCount,specCount,markerCount,totalContentBytes}}; diff closure → {hash, diffs:[{kind,spec?,marker?,isSeed,role}]}; diff --all → {closures:[{hash,events,diffs}]}; init → {ok,command,message}; reset → {preview,message,warning?,summary:{operation,nodeChanges,edgeChanges}}; help/skill → {text}; version → {version}; errors → {ok:false,error,hint?,exit}. Each DiffSide has {id,filepath?,lines?,baselineHash,currentHash,hasBaseline,deleted,baseline?,current?,patch?}.

## result_types

RunWithRender returns a (Result, int) tuple where Result is a sealed interface implemented by: TodoResult, ListResult, ShowResult, CoverageResult, DiffClosureResult, DiffAllResult, ChangeSummaryResult, OkResult, ErrorResult, TextResult, VersionResult. Each Result type is a thin wrapper around orchestrator/core data. See [result types impl](./output_impl.drift.md#result_types).

## error_result_invariant

Every error path produces an ErrorResult. There are no bare return err.Error() sites in the command pipeline. ErrorResult carries Command, Message, Hint, and Exit. Plain reproduces today's error text byte-identically; JSON emits {ok:false,error,hint?,exit}. The Message follows [the prescriptive error contract](../cli.drift.md#prescriptive_error_contract). See [error uniformity](./output_intent.drift.md#error_uniformity).

## dispatch_pipeline

RunWithRender executes the following ordered steps for every invocation: (1) stripGlobalFlags; (2) help_flag check; (3) unknown_flag_rejection check; (4) registry lookup; (5) construct orchestrator + CommandContext; (6) cmd.Run(ctx) → (Result, exitCode); (7) presenter.Render(result) → output string; (8) return (string, int). No step may be skipped for any command.

## command_interface

Every command is a struct implementing the Command interface: Run(ctx CommandContext) (Result, int) and Meta() CommandMeta. The Run signature forces [Result](#result_types) return (Go type system enforcement).

## uniform_prechecks

Before any subcommand dispatches, three uniform checks run: (1) global_flag_stripping removes --json/--no-color/--color= from args; (2) help_flag intercepts cmd --help/-h and returns the command's usage text; (3) unknown_flag_rejection rejects any unrecognized --flag or -x. These checks run for EVERY subcommand including those that take no arguments. See [unknown flag rejection](../cli.drift.md#unknown_flag_rejection).

## version_in_dispatch

The version command flows through the dispatch pipeline like every other command (was previously a main.go pre-check). Returns VersionResult{Version}. Plain prints "drift version &lt;X&gt;"; JSON prints {"version":"&lt;X&gt;"}. --version and -v at args[0] are normalized to "version" by main.go before dispatch.

## theme_system

The ColorPresenter renders output using a Theme — a mapping from 18 named elements to Style values. Each element represents a distinct visual category: marker_id, spec_id, filepath, line_number, hash, status_ok, status_warn, status_error, section_header, command, hint, diff_add, diff_remove, diff_hunk, code_comment, code_string, code_keyword, code_number. A Style composes ANSI attributes: a Color SGR parameter (e.g. "92" for bright green, "38;5;37" for 256-color), a Bold flag, and a Dim flag. Style.Apply(s) wraps s in the composed ANSI sequence; a zero-value Style returns s unchanged. The [guardrail property](#guardrail_property) holds for every theme because Apply only wraps text in ANSI codes — it never changes the text content. See [themable output](./output_intent.drift.md#themable_output).

## built_in_themes

Drift ships 12 built-in themes: default (vibrant bright ANSI), minimal (status colors only), monochrome (bold/dim only, no color), high-contrast (max brightness, no dimming), dark (tuned for dark backgrounds), light (tuned for light backgrounds, basic colors, no dim), protanopia (red-green color blind friendly: blue/yellow/cyan only), solarized-dark, solarized-light, gruvbox, nord, dracula (designer palettes using 256-color codes, all MIT-licensed). Users select via `drift config theme NAME` which writes to [user-settings.xml](./output_impl.drift.md#user_settings). The default theme when color is active and no preference is set is "default". See [theme system](#theme_system).

## custom_theme

Theme resolution uses a 3-level precedence: (1) .drift/theme.xml — a FULL override with all 18 elements specified as <element id="X" color="Y" bold="true" dim="true"/> entries. If any element is missing, the file is rejected with an error naming the first missing element. This file is committed to git and shared by all developers on the project. (2) .drift/user-settings.xml — per-user preference storing the built-in theme name (e.g. "gruvbox"). This file is NOT committed (listed in .drift/.gitignore). (3) DefaultTheme — the fallback when neither file exists or specifies a valid theme. If user-settings.xml contains an invalid theme name, drift prints a warning to stderr and falls back to DefaultTheme. Theme files are read with plain file reads (os.ReadFile), NOT via a fileio.Session — theme resolution runs on EVERY invocation before dispatch (including bare `drift` and unknown commands), so it must never create .drift/ or take the state lock (see principles.no_read_side_effects). Writers use atomic rename, so a concurrent reader sees the old or the new file, never a torn read; on any read or parse error the resolver falls back to DefaultTheme. See [theme system](#theme_system) and [no read side effects](../../principles.drift.md#no_read_side_effects).

## json_always_plain

JSON mode NEVER applies themes or colors. JSONPresenter output is always structured JSON data — no ANSI escape codes, no theme lookup, no color of any kind. This is non-negotiable: JSON output must be parseable by any JSON consumer without stripping escape codes. --json overrides --color=always, the user's theme preference, and every other color-related setting. See [JSON mode](#json_mode).

## code_colorization

Code content displayed in drift show, drift diff, and drift list --verbose is syntax-highlighted using a language-agnostic token classifier. Four token types are recognized: comments (line prefixes //, #, --), strings (quoted sequences), keywords (~80 common cross-language words like if, func, return, import), and numbers (numeric literals). Each token type maps to a theme element (code_comment, code_string, code_keyword, code_number). The classifier is deliberately approximate — no language grammar, no block comments, no type inference. False positives in non-code files are acceptable since highlighting is cosmetic. This is language-agnostic by design: no file extension lookup, no per-language configuration. See [language agnostic](../../principles.drift.md#language_agnostic).

## config_theme

The `drift config theme NAME` command sets the user's theme preference by writing the theme name to .drift/user-settings.xml (not committed to git). `drift config theme` with no name prints the current effective theme. The theme name must be one of the 12 built-in themes (see [built-in themes](#built_in_themes)); unknown names are rejected with an error listing available themes. The setting is per-user and per-project — two developers on the same project can have different themes. This preference is overridden by .drift/theme.xml (project-level, committed) per the [theme resolution precedence](#custom_theme). See [user settings](./output_impl.drift.md#user_settings).

## diff_seed_label

When rendering DiffClosureResult or DiffAllResult, each node side is annotated with its role in the closure: [SEED] when the node ID matches one of the closure's event Seed fields (the node that originated the closure), or [citer] when the node was pulled in by propagation. The label appears inline immediately after the entity ID, matching the placement convention of [deleted] / [unlinked] / [DRIFTED] tags elsewhere. The rule is uniform across Plain, Color, and JSON presenters. JSON encodes the role as a boolean IsSeed field on each diff side. See [diff command](../cli.drift.md#diff_command).

## change_summary_format

The ChangeSummaryResult carries a per-event change summary describing the mutations the orchestrator applied (or would apply, in --dry-run preview). Its text body is the operation label followed by NodeChange entries (Kind: changed/added/removed; OldHash/NewHash truncated to 8 chars) and EdgeChange entries (Kind: added/removed; From, To). Hashes are truncated to 8 chars in all presenters so the summary stays scannable; full 40-char hashes remain available in state.xml and `drift list` for forensics. When Preview is true, the Plain and Color presenters prepend a "Preview — no changes written" banner; the JSON presenter sets a top-level `preview: true` field. Non-preview results carry the caller-supplied Message as a lead-in (e.g. "Closure a3f7b2c1 resolved."). The optional Warning field carries a bypass-notice string (e.g. "bypass-friction" when --dangerously-override-friction is used); it is empty in normal operation. JSON encodes the full ChangeSummary structurally, including the Warning field when non-empty. See [reset format](../cli.drift.md#reset_format), [friction block](../cli.drift.md#reset_friction_block).
