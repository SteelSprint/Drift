// Package output implements the presenter layer of the drift CLI.
//
// File layout (see output_impl.package_layout):
//
//	result.go        — Result interface and concrete types (StatusResult, etc.)
//	presenter.go     — Presenter interface + Render dispatcher
//	plain.go         — PlainPresenter (no ANSI, no JSON)
//	color.go         — ColorPresenter (theme-driven ANSI)
//	json.go          — JSONPresenter (structured output for LLM consumption)
//	ansi.go          — ANSI SGR constants and helpers
//	tty.go           — IsTerminal + SelectPresenter
//	theme.go         — Style, Theme types and Apply
//	themes.go        — 12 built-in themes
//	theme_load.go    — LoadCustomTheme from .drift/theme.xml
//	user_settings.go — LoadUserSettings / SaveUserSettings (.drift/user-settings.xml)
//	tokenize.go      — Language-agnostic code tokenizer (for syntax highlighting)
//	build.go         — Result constructors (BuildInspectResult, etc.)
//
// d~start(+opkg, :output_impl.package_layout)
package output

import (
	"drift/core"
	"drift/orchestrator"
	"drift/ref"
)

// d~end(+opkg)

// d~start(+ores, :output_impl.result_types)
// Result is a sealed interface implemented by exactly the types below. Each
// command path in cli.RunWithRender produces one Result; the selected Presenter
// renders it to a string. Presenters never do command dispatch, I/O, or state
// mutation — they only format what the Result carries.
type Result interface {
	isResult()
}

// StatusResult carries the evaluated state for `drift status`. Hash is the
// requested closure: "" lists every item, and a hash shows that closure with
// its diffs (see cli.status_and_check).
type StatusResult struct {
	State       core.EvaluatedState
	Hash        string
	Diffs       []DiffEntry
	AllDiffs    []orchestrator.ClosureDiff
	AcceptToken string // the review token, set at -vvv; see cli.accept_review_gate
	Verbosity   int
}

// DiffEntry is one side of a closure in `status <hash> -vv` and `check -vv`.
// It is the DiffResult of the orchestrator, with the diff text resolved.
type DiffEntry struct {
	orchestrator.DiffResult
	Current  string
	Baseline string
	HasBase  bool
}

// CheckResult carries the reasons of `drift check`.
type CheckResult struct {
	State     core.EvaluatedState
	Reasons   []string // the failure reasons, built by the command
	Verbosity int
}

// InspectResult carries `drift inspect`. With no reference it is the
// inventory; with one, it is that module, spec, marker, or file location,
// and Content holds the text of a spec or a marker (see cli.inspect_command).
type InspectResult struct {
	State            core.EvaluatedState
	Ref              ref.Ref
	HasRef           bool
	Content          string
	NeighborContents map[string]string
	Verbosity        int
}

// ListResult carries state plus pre-resolved content for verbose previews.
// When Verbose is false, SpecContents and MarkerPreviews are nil and the
// presenter skips previews entirely.
type ListResult struct {
	State          core.EvaluatedState
	Verbose        bool
	SpecContents   map[string]string
	MarkerContents map[string]string
}

// TreeNode is one node of a drawn citation tree (cli.tree_command). The command
// precomputes the ref, the open closures, and the location, so the presenters
// only draw. Repeat is true when the node was already drawn elsewhere, so it
// is a leaf here (the DAG rule).
type TreeNode struct {
	Ref      string
	Closures []string // open closure hashes that contain the node
	Location string   // the spec file, or file:first-last for a marker
	Repeat   bool
	Children []*TreeNode
}

// TreeResult carries the citation tree of `drift tree`. Arg is the original
// argument, for the Next line.
type TreeResult struct {
	Root      *TreeNode
	Edges     []core.Edge // the edges among the tree's nodes
	Arg       string
	IsHash    bool
	Verbosity int
}

func (StatusResult) isResult()  {}
func (CheckResult) isResult()   {}
func (InspectResult) isResult() {}
// CompleteResult carries the candidate tokens of `drift complete`. The
// presenter prints one per line.
type CompleteResult struct {
	Candidates []string
}

func (TreeResult) isResult()    {}
func (CompleteResult) isResult() {}

// ChangeSummaryResult carries a ChangeSummary for dry-run preview or
// post-apply printing. When Preview is true, presenters render a
// "Preview — no changes written" banner; otherwise they render the
// summary as the body following any lead-in message in Message.
//
// Warning is a non-empty string (e.g. "bypass-friction") when the
// operation proceeded under an explicit override. JSON consumers use it
// to detect bypass behavior without parsing stderr.
type ChangeSummaryResult struct {
	Summary orchestrator.ChangeSummary
	Preview bool   // true for dry-run; false for post-apply
	Message string // optional lead-in (e.g. "Closure a3f7b2c1 resolved.")
	Warning string // optional bypass notice (e.g. "bypass-friction"); empty in normal operation
	Next    string // the next command, printed last (cli.verbosity)
}

// CoverageResult carries the read-only coverage report built by the
// orchestrator. Files holds one entry per walked file (sorted by path);
// Totals aggregates the code/markdown buckets plus the spec-layer size.
type CoverageResult struct {
	Report orchestrator.CoverageReport
	// Check carries the coverage-policy verdict when drift.jsonc sets a
	// target; nil when there is no target. Additive — presenters render it
	// after the report, JSON fields are omitempty. See settings.coverage_policy.
	Check *CoverageCheckResult
}

// CoverageCheckResult is the applied coverage policy: the global target and
// the per-path failures (empty when the check passes).
type CoverageCheckResult struct {
	Target   int
	Failures []CoverageFailure
}

// CoverageFailure is one path group below its target.
type CoverageFailure struct {
	Group  string // pattern, or "(global)" for unmatched files
	Actual int    // percent covered
	Target int
}

// Passed reports whether every path group meets its target.
func (c *CoverageCheckResult) Passed() bool { return len(c.Failures) == 0 }

// OkResult is a generic success message for commands that don't produce
// structured data (init, accept).
type OkResult struct {
	Command string
	Message string
}

// ErrorResult carries a structured error.
type ErrorResult struct {
	Command string
	Message string
	Hint    string
	Exit    int
}

// TextResult is a passthrough for embedded prose (help, skill).
type TextResult struct {
	Text string
}

// VersionResult carries the version string for `drift version`.
type VersionResult struct {
	Version string
}

func (CoverageResult) isResult()      {}
func (ChangeSummaryResult) isResult() {}
func (OkResult) isResult()            {}
func (ErrorResult) isResult()         {}
func (TextResult) isResult()          {}
func (VersionResult) isResult()       {}

// d~end(+ores)
