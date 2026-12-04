# output_impl

## package_layout

Package cli/output/ contains: result.go (Result types), presenter.go (Presenter interface + Render), plain.go (PlainPresenter + format helpers), color.go (ColorPresenter), json.go (JSONPresenter), tty.go (IsTerminal + SelectPresenter + resolveTheme), theme.go (Theme struct + Style + DefaultTheme + AllElementIDs), themes.go (12 built-in themes), theme_load.go (LoadCustomTheme), user_settings.go (LoadUserSettings + SaveUserSettings), tokenize.go (syntax tokenizer), build.go (BuildInspectResult + content readers + EntityExists + edge predicates). Subpackage cli/commands/ contains one file per command plus command.go (interface + types), helpers.go (shared init/gitignore helpers), and friction.go (rate-limit telemetry). cli/registry.go has the Registry. cli/cli.go retains Run + RunWithRender + stripGlobalFlags. Every file in this layout is drift-tracked (see [self_hosting_preserved](./output_intent.drift.md#self_hosting_preserved)).

## presenter_interface

Presenter interface in cli/output/presenter.go declares one method per Result type: Todo, List, Show, Coverage, DiffClosure, DiffAll, Ok, Error, Text, Version. Three implementations (PlainPresenter, ColorPresenter, JSONPresenter) — one per [output mode](./output.drift.md#modes) — each implement all methods. The Render(Presenter, Result) function dispatches a Result to the matching method via a single type-switch. See [command interface](./output.drift.md#command_interface).

## result_types

Result types in cli/output/result.go. Sealed interface (unexported isResult method). Concrete types: TodoResult{State}, ListResult{State,Verbose,SpecContents,MarkerContents}, ShowResult{IsSpec,ID,Nodes,Edges}, CoverageResult{Report}, DiffClosureResult{Hash,Diffs}, DiffAllResult{State,Closures}, ChangeSummaryResult{Summary,Preview,Message,Warning}, OkResult{Command,Message}, ErrorResult{Command,Message,Hint,Exit} (per the [error result invariant](./output.drift.md#error_result_invariant)), TextResult{Text}, VersionResult{Version}. ShowResult uses a closure-based shape (Nodes []ShowNode + Edges) from BuildShowResult's bidirectional BFS. ShowResult and ListResult carry pre-resolved content so presenters stay pure (no I/O). ChangeSummaryResult carries an optional Warning field for friction-bypass notices.

## plain_presenter

PlainPresenter in cli/output/plain.go. Methods are byte-identical migrations of the format* functions from the pre-refactor cli/cli.go. No I/O, no color, no JSON. See [plain mode](./output.drift.md#plain_mode).

## color_presenter

ColorPresenter in cli/output/color.go. Carries the fixed Theme. Every method renders from Result data using theme element lookups (e.g. t.MarkerID.Apply(idString)) instead of hardcoded color helpers. The guardrail property is maintained because Style.Apply only wraps text in ANSI codes. colorizePatch applies per-line theme coloring (DiffAdd/DiffRemove/DiffHunk) to unified diff output. See [color mode](./output.drift.md#color_mode) and [color palette](./output.drift.md#color_palette).

## json_presenter

JSONPresenter in cli/output/json.go. Uses encoding/json with struct-driven field ordering and HTML escaping disabled for readability. Per-method serialization per [the JSON schema](./output.drift.md#json_schema). The marshal helper uses json.Encoder with SetEscapeHTML(false) and trims the trailing newline. Closure events carry a "kind" discriminator ("nodeChanged", "nodeAdded", "nodeRemoved", "edgeAdded", "edgeRemoved", "brokenEdge") so JSON consumers can dispatch on event kind. See [JSON mode](./output.drift.md#json_mode).

## command_interface_impl

cli/commands/command.go defines Command interface (Run(ctx Context) (Result, int); Meta() Meta), Context struct (Args, Dir, Orch), Meta struct (Name, Short, Usage, Flags), and the Version package var. The Context carries the orchestrator so commands can call orch methods. Every command flows through the same [uniform dispatch](./output_intent.drift.md#uniform_dispatch) pipeline. Meta is the single source of truth for command metadata. See [command interface](./output.drift.md#command_interface) and [metadata single source](./output_intent.drift.md#metadata_single_source).

## registry

cli/registry.go exports var Registry = map[string]commands.Command{...} mapping command names to Command instances. Commands needing embedded content (help text, skill guide, init template) receive it via struct fields set at Registry construction time. Provides derived helpers subcommandHelp(name) (returns cmd.Meta().Usage) and recognizedFlagsFor(cmd) (builds map from cmd.Meta().Flags). The rejectUnknownFlags function uses recognizedFlagsFor. See [metadata single source](./output_intent.drift.md#metadata_single_source).

## help_generator

The help text is currently still embedded as cli/help.txt (embedded via go:embed in cli.go). The HelpCommand returns it as a TextResult. In a future landing, the help text will be generated from the Registry (static prose from fragments.go + command table from Registry enumeration). See [registry](#registry).

## guardrail_test

cli/output/guardrail_test.go holds the spot-check tests: stripANSI(ColorPresenter.X(r)) == PlainPresenter.X(r) for representative Result values (ChangeSummary with all node/edge kinds, CoverageResult with and without a policy Check, Ok/Error/Text/Version), dispatched through the production Render path. The tests and the stripANSI helper exist since the 2026-09 audit (AUDIT_FINDINGS.md A1); before that, the spec claimed tests that did not exist. See output.guardrail_property.

## theme_types

cli/output/theme.go defines Style{Color string; Bold bool; Dim bool} and Theme{Name string; MarkerID, SpecID, Filepath, LineNumber, Hash, StatusOK, StatusWarn, StatusError, SectionHeader, Command, Hint, DiffAdd, DiffRemove, DiffHunk, CodeComment, CodeString, CodeKeyword, CodeNumber Style}. Style.Apply(s string) string composes the ANSI SGR sequence: codes are collected in order — dim ("2"), bold ("1"), Color (raw SGR parameter) — joined by semicolons, wrapped as \x1b[CODESm + s + \x1b[0m. Zero-value Style (all fields empty/false) returns s unchanged — no escape codes emitted. Style.Color holds an SGR parameter; the 2.0 palette uses only the standard colors "31" (red), "32" (green), and "35" (magenta), plus bold. The CodeXxx elements apply to syntax-highlighted code content (see [code colorization](./output.drift.md#code_colorization)). See [color palette](./output.drift.md#color_palette).

## tokenizer

cli/output/tokenize.go exports tokenizeLine(line string) []Token where Token{Type string; Text string} and Type is one of: "comment", "string", "keyword", "number", "plain". The tokenizer is a single-pass character scanner with states for string tracking (double-quote, single-quote, backtick) and comment detection (//, #, -- at word boundaries). Comment markers require preceding whitespace, start-of-line, or semicolon to avoid false positives on URLs and operators. The keyword set is a package-level map of ~80 common cross-language words (if, else, for, return, func, def, class, import, const, nil, true, false, etc.). Number detection matches digit sequences optionally containing a single dot. The tokenizer is language-agnostic by design — no file extension lookup, no per-language grammar. See [code colorization](./output.drift.md#code_colorization) and [language agnostic](../../principles.drift.md#language_agnostic).

## id_predicates

isSpecID(id) reports whether a string carries the module-qualified shape (contains at least one dot). It is implemented via containsDot(s), a single-pass byte scan that returns true on the first '.'. The output layer uses it only to pick a lookup branch (specs vs markers) in the inspect and edge helpers, where any dotted ID is presumed to be a spec. Misses fall through to the marker lookup, which is exhaustive; a malformed ID simply reports "not found" via the standard path. See cli.inspect_command.
