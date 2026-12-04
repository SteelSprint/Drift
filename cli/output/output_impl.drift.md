# output_impl

## package_layout

Package cli/output/ contains: result.go (Result types), presenter.go (Presenter interface + Render), plain.go (PlainPresenter + format helpers), color.go (ColorPresenter), json.go (JSONPresenter), tty.go (IsTerminal + SelectPresenter + resolveTheme), theme.go (Theme struct + Style + DefaultTheme + AllElementIDs), themes.go (12 built-in themes), theme_load.go (LoadCustomTheme), user_settings.go (LoadUserSettings + SaveUserSettings), tokenize.go (syntax tokenizer), build.go (BuildListResult + BuildShowResult + EntityExists + edge predicates). Subpackage cli/commands/ contains one file per command plus command.go (interface + types), helpers.go (shared init/gitignore helpers), and friction.go (rate-limit telemetry). cli/registry.go has the Registry. cli/cli.go retains Run + RunWithRender + stripGlobalFlags. Every file in this layout is drift-tracked (see [self_hosting_preserved](./output_intent.drift.md#self_hosting_preserved)).

## presenter_interface

Presenter interface in cli/output/presenter.go declares one method per Result type: Todo, List, Show, Coverage, DiffClosure, DiffAll, Ok, Error, Text, Version. Three implementations (PlainPresenter, ColorPresenter, JSONPresenter) — one per [output mode](./output.drift.md#modes) — each implement all methods. The Render(Presenter, Result) function dispatches a Result to the matching method via a single type-switch. See [command interface](./output.drift.md#command_interface).

## result_types

Result types in cli/output/result.go. Sealed interface (unexported isResult method). Concrete types: TodoResult{State}, ListResult{State,Verbose,SpecContents,MarkerContents}, ShowResult{IsSpec,ID,Nodes,Edges}, CoverageResult{Report}, DiffClosureResult{Hash,Diffs}, DiffAllResult{State,Closures}, ChangeSummaryResult{Summary,Preview,Message,Warning}, OkResult{Command,Message}, ErrorResult{Command,Message,Hint,Exit} (per the [error result invariant](./output.drift.md#error_result_invariant)), TextResult{Text}, VersionResult{Version}. ShowResult uses a closure-based shape (Nodes []ShowNode + Edges) from BuildShowResult's bidirectional BFS. ShowResult and ListResult carry pre-resolved content so presenters stay pure (no I/O). ChangeSummaryResult carries an optional Warning field for friction-bypass notices.

## plain_presenter

PlainPresenter in cli/output/plain.go. Methods are byte-identical migrations of the format* functions from the pre-refactor cli/cli.go. No I/O, no color, no JSON. See [plain mode](./output.drift.md#plain_mode).

## color_presenter

ColorPresenter in cli/output/color.go. Carries a Theme field selecting the active theme. Every method renders from Result data using theme element lookups (e.g. t.MarkerID.Apply(idString)) instead of hardcoded color helpers. The guardrail property is maintained because Style.Apply only wraps text in ANSI codes. colorizePatch applies per-line theme coloring (DiffAdd/DiffRemove/DiffHunk) to unified diff output. The Todo method formats closures: each closure shows hash, member counts, Events section (NODE-CHANGED/NODE-ADDED/NODE-REMOVED/EDGE-ADDED/EDGE-REMOVED/BROKEN-EDGE), Members section, and Inspect/Resolve commands using the closure hash. See [color mode](./output.drift.md#color_mode) and [theme system](./output.drift.md#theme_system).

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

cli/output/theme.go defines Style{Color string; Bold bool; Dim bool} and Theme{Name string; MarkerID, SpecID, Filepath, LineNumber, Hash, StatusOK, StatusWarn, StatusError, SectionHeader, Command, Hint, DiffAdd, DiffRemove, DiffHunk, CodeComment, CodeString, CodeKeyword, CodeNumber Style}. Style.Apply(s string) string composes the ANSI SGR sequence: codes are collected in order — dim ("2"), bold ("1"), Color (raw SGR parameter) — joined by semicolons, wrapped as \x1b[CODESm + s + \x1b[0m. Zero-value Style (all fields empty/false) returns s unchanged — no escape codes emitted. Color accepts basic ("31"), bright ("91"), 256-color ("38;5;37"), and true color ("38;2;R;G;B") SGR parameters. The CodeXxx elements apply to syntax-highlighted code content (see [code colorization](./output.drift.md#code_colorization)). See [theme system](./output.drift.md#theme_system).

## theme_definitions

cli/output/themes.go exports 12 Theme vars and a map AllThemes = map[string]Theme{"default": DefaultTheme, "minimal": MinimalTheme, "monochrome": MonochromeTheme, "high-contrast": HighContrastTheme, "dark": DarkTheme, "light": LightTheme, "protanopia": ProtanopiaTheme, "solarized-dark": SolarizedDarkTheme, "solarized-light": SolarizedLightTheme, "gruvbox": GruvboxTheme, "nord": NordTheme, "dracula": DraculaTheme}. lookupTheme(name string) (Theme, bool) looks up by name (case-sensitive). Designer palette themes use 256-color SGR codes with attribution comments citing the original palette and its MIT license. See [built-in themes](./output.drift.md#built_in_themes).

## theme_loader

cli/output/theme_load.go exports ParseCustomTheme(data []byte) (Theme, error) — the pure parser for theme.xml bytes (malformed XML or a missing element is an error naming the first missing element) — and LoadCustomTheme(sess *fileio.Session) (Theme, error), which reads .drift/theme.xml via the Session and parses with ParseCustomTheme. Requires all 18 element IDs present; returns an error naming the first missing element if any are absent. Returns (Theme{}, os.ErrNotExist) if the file does not exist — caller treats this as "no custom theme, use built-in". The returned Theme has Name="custom". The pre-dispatch theme probe (SelectPresenter) uses ParseCustomTheme over plain reads, not LoadCustomTheme (see [custom theme](./output.drift.md#custom_theme) and [fileio.Session](../../internal/fileio/fileio.drift.md#session)).

## tokenizer

cli/output/tokenize.go exports tokenizeLine(line string) []Token where Token{Type string; Text string} and Type is one of: "comment", "string", "keyword", "number", "plain". The tokenizer is a single-pass character scanner with states for string tracking (double-quote, single-quote, backtick) and comment detection (//, #, -- at word boundaries). Comment markers require preceding whitespace, start-of-line, or semicolon to avoid false positives on URLs and operators. The keyword set is a package-level map of ~80 common cross-language words (if, else, for, return, func, def, class, import, const, nil, true, false, etc.). Number detection matches digit sequences optionally containing a single dot. The tokenizer is language-agnostic by design — no file extension lookup, no per-language grammar. See [code colorization](./output.drift.md#code_colorization) and [language agnostic](../../principles.drift.md#language_agnostic).

## user_settings

cli/output/user_settings.go exports UserSettings{Theme string}, ParseUserSettings(data []byte) (UserSettings, error) — the pure parser for user-settings.xml bytes — LoadUserSettings(sess *fileio.Session) (UserSettings, error), which reads .drift/user-settings.xml via the Session (returning (UserSettings{}, nil) when the file does not exist — the normal case for fresh projects), and SaveUserSettings(sess *fileio.Session, settings UserSettings) error. File format: &lt;settings&gt;&lt;theme&gt;NAME&lt;/theme&gt;&lt;/settings&gt;. The file is NOT committed to git (listed in .drift/.gitignore, created by drift init). Created by `drift config theme NAME` under the dispatch Session. Consumed by theme resolution — pre-dispatch via ParseUserSettings over plain reads, in-command via LoadUserSettings (see [theme resolution](./output.drift.md#custom_theme) and [fileio.Session](../../internal/fileio/fileio.drift.md#session)).

## show_rendering

PlainPresenter.Show renders the full citation closure of a single seed (spec or marker) as a stable text block. The header section prints the seed ID, kind, filepath, optional line range (markers only), hash, and a Deleted flag if the seed is gone from disk. A summary line gives node/edge/spec/marker counts and total content bytes. After the seed content, ancestors and descendants are rendered in separate sections (see output_impl.closure_classification) and markers in the closure get their own section. Edges are listed flat at the end as "From → To" lines. The whole block is right-trimmed of newlines before return. When the seed ID is not found in r.Nodes, Show returns a "&lt;kind&gt; &lt;id&gt; not found" string (the dispatch layer separately sets exit code 1 — see cli.show_command R6). Show consumes the pre-resolved ShowResult shape built by BuildShowResult; it does no I/O. See cli.show_command, output_impl.closure_classification, output_impl.section_rendering.

## closure_classification

classifyClosureSpecs(r ShowResult, seedID) walks the closure's edges in both directions from the seed to partition reached specs into ancestors (specs that transitively cite the seed) and descendants (specs the seed transitively cites). It builds outgoing and incoming adjacency maps once, then BFS-walks outgoing from seedID to fixpoint for descendants and incoming from seedID to fixpoint for ancestors. The seed itself is excluded from both lists. Cycles in the spec graph are impossible (core.validate rejects directed cycles), so the BFS terminates at fixpoint without visited-set tricks beyond the per-walk membership check. Returned ancestors and descendants slices are sorted by ID for stable display. Markers in the closure are NOT classified here — they are leaf attendees (markers cannot be cited) and the Show method handles them in their own section. See output_impl.show_rendering.

## section_rendering

renderSpecSection and renderMarkerSection are the per-node text renderers used by PlainPresenter.Show after the seed block. Each writes a header line (ID + filepath, with line range for markers), the node hash, an optional "Status: deleted from disk" line for deleted nodes, and — when content is present — a "--- content ---" separator followed by the raw content bytes and a trailing newline. The two functions are structurally identical except for the header line shape (specs have just filepath; markers have filepath:line-range). Both bail out early on a deleted node (no content section) and on an empty-content live node (no separator). They write into a shared *strings.Builder so the caller controls the surrounding context. See output_impl.show_rendering.

## list_sort_helpers

sortSpecsByID and sortMarkersByID are insertion-sort implementations that sort a slice of core.Spec / core.Marker in place by ID ascending. Insertion sort is chosen over sort.Slice because the typical spec/marker list is small (drift's own repo: ~180 specs and ~130 markers) and the comparison key is a cheap string compare. Both functions are used by PlainPresenter.List (and by extension ColorPresenter.List, which renders the same shape) so the specs and markers sections in `drift list` output are lexicographically ordered by ID — making the output diff-stable across runs even when the state store's slice order shifts. See cli.list_format, output_impl.edge_sort_helper.

## edge_sort_helper

sortEdgesByFromTo(edges) sorts a slice of core.Edge in place lexicographically by (From, then To) using an insertion sort. Used by PlainPresenter.List (and ColorPresenter.List) to render the Edges section in `drift list` output in a stable order. The state store does not guarantee any particular edge slice order across saves (the gob packfile round-trip can reorder), so without an explicit sort the Edges section would shuffle between runs, breaking diff-stable review. The same O(n²) insertion-sort rationale applies as output_impl.list_sort_helpers: drift's own repo has ~290 edges and the comparison key is two cheap string compares. See cli.list_format, output_impl.list_sort_helpers.

## id_predicates

isSpecID(id) reports whether a string carries the module-qualified shape (contains at least one dot). It is implemented via containsDot(s), a single-pass byte scan that returns true on the first '.'. The dot-presence check is intentionally looser than the orchestrator's isSpecID (which requires exactly one dot) — output-side dispatch uses it only to pick a lookup branch (specs vs markers) in BuildShowResult and EntityExists, where any dotted ID is presumed to be a spec. Misses fall through to the marker lookup, which is exhaustive; a malformed ID simply reports "not found" via the standard path. The two functions live in cli/output/build.go alongside the dispatch helpers that consume them. See cli.show_command.
