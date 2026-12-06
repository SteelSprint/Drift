package commands

import (
	"drift/cli/output"
	"drift/internal/settings"
	"drift/orchestrator"
	"strings"
)

// CoverageCommand implements `drift coverage` — a read-only report of how
// many lines marker ranges cover. It never signals drift via exit code
// (always 0 on success); drift status is `drift status`'s job.
type CoverageCommand struct{}

// d~start(+ccov, :cli.coverage_command, :cli.command_meta)
func (c CoverageCommand) Run(ctx Context) (output.Result, int) {
	report, err := ctx.Orch.Coverage(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "coverage", Message: err.Error(), Exit: 2}, 2
	}
	cfg, err := settings.Load(ctx.Dir)
	if err != nil {
		return output.ErrorResult{Command: "coverage", Message: err.Error(), Exit: 2}, 2
	}
	// The verdict line comes from drift.jsonc. The command is read-only and
	// always exits 0 on success; `drift check` enforces the target.
	var check *output.CoverageCheckResult
	if cfg.Coverage != nil {
		check = &output.CoverageCheckResult{Target: cfg.Coverage.Target, Failures: coverageFailures(cfg, report)}
	}
	return output.CoverageResult{Report: report, Check: check}, 0
}

// coverageFailures returns the target groups that are below their target, for
// the verdict line. See settings.coverage_policy.
func coverageFailures(cfg settings.Config, report orchestrator.CoverageReport) []output.CoverageFailure {
	var out []output.CoverageFailure
	if cfg.Coverage.Target > 0 {
		pct := int(pctCovered(report.Totals.CoveredLinked, report.Totals.TotalLines))
		if pct < cfg.Coverage.Target {
			out = append(out, output.CoverageFailure{Group: "(global)", Actual: pct, Target: cfg.Coverage.Target})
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
		pct := int(pctCovered(covered, total))
		if pct < p.Target {
			out = append(out, output.CoverageFailure{Group: p.Pattern, Actual: pct, Target: p.Target})
		}
	}
	return out
}


func (c CoverageCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassReader,
		Name:  "coverage",
		Short: "Report spec coverage (lines covered by markers)",
		Flags: nil,
		Args:  InputSpec{Args: Tuple{}},
		Usage: "Usage: drift coverage\n\nRead-only report of how many lines marker ranges cover.\nFiles with markers are listed individually; marker-free subtrees are\ncollapsed to one row. Totals split code vs markdown, plus the size of\nthe spec layer itself. Informational runs always exit 0.\n\nCoverage policy: when drift.jsonc sets a coverage target, a verdict line\nshows the target and pass/fail on every run. `drift check` exits 1 while\ncoverage is below the target. Per-path targets apply to files under the\npattern prefix; the most specific pattern wins; unmatched files use the\nglobal target.\n\nExamples:\n  drift coverage\n  drift coverage --json",
	}
}
// d~end(+ccov)
