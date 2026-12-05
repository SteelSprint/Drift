# output

## modes

Drift supports exactly three output modes — Plain, Color, JSON. Plain is the byte-identical continuation of pre-output-layer output (the safe baseline). Color wraps semantic categories of output in ANSI sequences. JSON serializes per-command structured objects. Every command supports all three modes via global flags. See [audiences](./output_intent.drift.md#audiences).

## color_default

The default mode is Color when stdout is a terminal and no rule turns color off. Color is off when any of these is true, checked in this order (DESIGN.md 7.1): (1) `NO_COLOR` is set to a non-empty value; (2) `options.noColor` is `true` in `drift.jsonc`; (3) `TERM` is `dumb`; (4) stdout is not a terminal. There are no color flags in 2.0: `--no-color` and `--color=` are removed, and `--json` selects JSON. See [TTY detection](#tty_detection).
## tty_detection

TTY detection uses `os.Stdout.Stat()` and checks `(mode &amp; os.ModeCharDevice) != 0`. This is the stdlib-only test; `golang.org/x/term` is NOT used (see [the output layer's stdlib-only rule](./output_intent.drift.md#stdlib_only)). `NO_COLOR` is honored per https://no-color.org/: any non-empty value disables color. `options.noColor` from `drift.jsonc` disables color (see [settings.load](../../internal/settings/settings.drift.md#load)). `TERM=dumb` disables color; Windows does not set `TERM`, so the check is harmless there. Agents read output through pipes, so stdout is not a terminal and agents never get escape codes.
## global_flags

The only global flag is `--json`, accepted on every subcommand (including help, skill, and version). It is stripped from args by a global pre-pass before per-subcommand flag validation runs, so it never triggers unknown_flag_rejection. See [global flag stripping](#global_flag_stripping) and [JSON always plain](#json_always_plain).
## global_flag_stripping

The global flag pre-pass scans args[1:] for the three global flags and removes them from the slice that the dispatched command sees. The pre-pass does NOT validate combinations (e.g. --json + --no-color is allowed; precedence is resolved later by SelectPresenter). The pre-pass handles both --color=VALUE and standalone --no-color / --json forms.

## flag_precedence

`--json` gives JSON mode and no ANSI. Otherwise the presenter depends only on the color rules: `NO_COLOR`, then `options.noColor`, then `TERM=dumb`, then the terminal check. See [color default](#color_default).
## plain_mode

Plain mode is the byte-identical continuation of pre-output-layer output. PlainPresenter migrates the existing format* functions (formatTodo, formatList, formatShow*, formatDiff*, unlinkedMarkerWarning) verbatim. Plain output NEVER emits ANSI sequences — the [pipe-safe](./output_intent.drift.md#pipe_safe) guarantee. Plain output is the baseline for the [guardrail property](#guardrail_property).

## color_mode

Color is the default mode when stdout is a TTY (see [color default](#color_default) and the [interactive default](./output_intent.drift.md#interactive_default) intent). Color mode is an independent presenter implementation that renders from Result data using shared prose constants. Color is NOT a wrapper over Plain; it formats each method's output from the Result independently. Color emits ANSI sequences per the palette. See [color palette](#color_palette).

## color_palette

The one fixed palette of 2.0 (see [fixed palette](../../DESIGN.md)). It uses only the 8 standard ANSI foreground colors, and never color alone: each colored item carries a word or a symbol. Removed, broken, and failed items are red (SGR 31). Added, clean, and passed items are green (32). Changed items are magenta (35). References and the next command are bold. Everything else uses the default foreground. There are no bright colors, no 256-color or truecolor codes, no yellow, cyan, blue, white, or black, and no background colors. The palette is declared once in `cli/output/themes.go`.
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

## json_always_plain

JSON mode NEVER applies themes or colors. JSONPresenter output is always structured JSON data — no ANSI escape codes, no theme lookup, no color of any kind. This is non-negotiable: JSON output must be parseable by any JSON consumer without stripping escape codes. --json overrides --color=always, the user's theme preference, and every other color-related setting. See [JSON mode](#json_mode).

## code_colorization

Code content displayed in drift inspect, drift status -vv, and drift inspect --verbose is syntax-highlighted using a language-agnostic token classifier. Four token types are recognized: comments (line prefixes //, #, --), strings (quoted sequences), keywords (~80 common cross-language words like if, func, return, import), and numbers (numeric literals). Each token type maps to a theme element (code_comment, code_string, code_keyword, code_number). The classifier is deliberately approximate — no language grammar, no block comments, no type inference. False positives in non-code files are acceptable since highlighting is cosmetic. This is language-agnostic by design: no file extension lookup, no per-language configuration. See [language agnostic](../../principles.drift.md#language_agnostic).

## diff_seed_label

In `drift status <hash>`, each node line of a closure names its role: a seed is `seed`, the specs that a marker seed links are `target`, and every node that was pulled in by propagation is `citer`. The header names the seed, or `seeds` with the full list when the closure merged several. The rule is uniform in Plain and Color (a member of the seed has no `citer` role). JSON carries `seed` (the primary), `seeds` (the full list), `members`, and `edges`. See [status and check](../cli.drift.md#status_and_check).

## change_summary_format

The ChangeSummaryResult carries a per-event change summary describing the mutations the orchestrator applied (or would apply, in --dry-run preview). Its text body is the operation label followed by NodeChange entries (Kind: changed/added/removed; OldHash/NewHash truncated to 8 chars) and EdgeChange entries (Kind: added/removed; From, To). Hashes are truncated to 8 chars in all presenters so the summary stays scannable; full 40-char hashes remain available in state.xml and `drift list` for forensics. When Preview is true, the Plain and Color presenters prepend a "Preview — no changes written" banner; the JSON presenter sets a top-level `preview: true` field. Non-preview results carry the caller-supplied Message as a lead-in (e.g. "Closure a3f7b2c1 resolved."). The optional Warning field carries a bypass-notice string (e.g. "bypass-friction" when --dangerously-override-friction is used); it is empty in normal operation. JSON encodes the full ChangeSummary structurally, including the Warning field when non-empty, and the `next` field with the next command (see [verbosity](../../cli/cli.drift.md#verbosity)). See [reset format](../cli.drift.md#accept_format), [friction block](../cli.drift.md#accept_friction_block).
