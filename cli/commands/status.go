package commands

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"drift/cli/output"
	"drift/internal/settings"
	"drift/orchestrator"
	"drift/ref"
)

// d~start(+cstatus, :cli.status_and_check, :cli.command_meta)

// StatusCommand implements `drift status` and `drift status <hash>`.
type StatusCommand struct{}

func (c StatusCommand) Run(ctx Context) (output.Result, int) {
	hash := ctx.Input.Hash(0)
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "status", Message: err.Error(), Exit: 2}, 2
	}
	if hash == "" {
		res := output.StatusResult{State: state, Verbosity: ctx.Verbosity}
		if ctx.Verbosity >= 3 {
			closures, _, err := ctx.Orch.DiffAll(ctx.Sess)
			if err == nil {
				res.AllDiffs = closures
			}
		}
		return res, 0
	}
	hash, err = ref.ParseHash(hash)
	if err != nil {
		return output.ErrorResult{Command: "status", Message: err.Error(), Exit: 2}, 2
	}
	diffs, err := ctx.Orch.DiffClosure(ctx.Sess, hash)
	if err != nil {
		if errors.Is(err, orchestrator.ErrDiffClosureNotFound) {
			return output.ErrorResult{Command: "status", Message: "Closure " + hash + " not found. Run `drift status` to list the open closures.", Exit: 2}, 2
		}
		return output.ErrorResult{Command: "status", Message: err.Error(), Exit: 2}, 2
	}
	res := output.StatusResult{State: state, Hash: hash, Diffs: toDiffEntries(diffs), Verbosity: ctx.Verbosity}
	if ctx.Verbosity >= 3 {
		for i := range state.Closures {
			if state.Closures[i].Hash == hash {
				res.AcceptToken = orchestrator.MintReviewToken(state.Closures[i], diffs, time.Now())
				break
			}
		}
	}
	return res, 0
}

// toDiffEntries copies the diff results of the orchestrator into the result.
func toDiffEntries(diffs []orchestrator.DiffResult) []output.DiffEntry {
	out := make([]output.DiffEntry, 0, len(diffs))
	for _, d := range diffs {
		out = append(out, output.DiffEntry{DiffResult: d})
	}
	return out
}


func (c StatusCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassReader,
		Name:  "status",
		Alias: "s",
		Short: "Show open closures, unlinked markers, orphan specs, and structural problems",
		Usage: "Usage:\n  drift status              Show every open item, one line each (exit 0)\n  drift status <hash>       Show one closure: nodes, edges, the question (exit 0)\n  drift status -vv <hash>   Also show the diff of each changed node\n\nThe hash is the 8-character closure ID that `drift status` prints.\nAn unknown hash is an error (exit 2).\n\nFlags: -v, -vv, -vvv, -vvvv set the verbosity. The default is -v.",
		Flags: []string{"-v", "-vv", "-vvv", "-vvvv"},
		Args:  InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash, Optional: true}}}},
	}
}
// d~end(+cstatus)

// d~start(+ccheck, :cli.status_and_check, :cli.command_meta)

// CheckCommand implements `drift check`: the gate.
type CheckCommand struct{}

func (c CheckCommand) Run(ctx Context) (output.Result, int) {
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "check", Message: err.Error(), Exit: 2}, 2
	}
	reasons := output.CheckReasons(state)
	cfg, err := settings.Load(ctx.Dir)
	if err != nil {
		return output.ErrorResult{Command: "check", Message: err.Error(), Exit: 2}, 2
	}
	if reason := coverageReason(ctx, cfg); reason != "" {
		reasons = append(reasons, reason)
	}
	result := output.CheckResult{State: state, Reasons: reasons, Verbosity: ctx.Verbosity}
	if len(reasons) > 0 {
		return result, 1
	}
	return result, 0
}

// coverageReason returns the check reason for an unmet coverage target, or "".
// The global target applies to the whole project; a path target applies to
// the files under its pattern. See settings.coverage_policy.
func coverageReason(ctx Context, cfg settings.Config) string {
	if cfg.Coverage == nil {
		return ""
	}
	report, err := ctx.Orch.Coverage(ctx.Sess)
	if err != nil {
		return "coverage: " + err.Error()
	}
	var out []string
	if cfg.Coverage.Target > 0 {
		pct := pctCovered(report.Totals.CoveredLinked, report.Totals.TotalLines)
		if pct < float64(cfg.Coverage.Target) {
			out = append(out, fmt.Sprintf("%.1f%% < target %d%%", pct, cfg.Coverage.Target))
		}
	}
	for _, p := range cfg.Coverage.Paths {
		covered, total := 0, 0
		for _, f := range report.Files {
			if strings.HasPrefix(f.Path, p.Pattern) {
				covered += f.CoveredLinked
				total += f.TotalLines
			}
		}
		pct := pctCovered(covered, total)
		if pct < float64(p.Target) {
			out = append(out, fmt.Sprintf("path %s: %.1f%% < target %d%%", p.Pattern, pct, p.Target))
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "coverage target not met: " + strings.Join(out, "; ")
}

// pctCovered returns covered/total as a percentage, or 100 when total is 0.
func pctCovered(covered, total int) float64 {
	if total == 0 {
		return 100
	}
	return float64(covered) / float64(total) * 100
}


func (c CheckCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassReader,
		Name:  "check",
		Alias: "c",
		Short: "The gate: exit 0 when clean, exit 1 with one line per reason",
		Usage: "Usage: drift check\n\nExit 0 and print PASS when the project is clean.\nExit 1 and print one line per reason when it is not:\nopen closures, unlinked markers, orphan specs, broken refs,\nunimported spec files, and an unmet coverage target (when targets are set).\nExit 2 on an error, for example a spec file that does not parse.\n\nNo arguments.",
		Flags: nil,
		Args:  InputSpec{Args: Tuple{}},
	}
}
// d~end(+ccheck)
