package commands

import (
	"fmt"
	"os"

	"drift/cli/output"
	"drift/ref"
)

// AcceptCommand implements `drift accept <hash>`: mark the closure as
// reviewed by syncing its seed events into baseline. Closures containing only
// broken-edge events are refused (require a scan fix).
type AcceptCommand struct{}

// d~start(+crfmt, :cli.accept_format)
func (c AcceptCommand) Run(ctx Context) (output.Result, int) {
	args := ctx.Args
	if len(args) < 2 {
		return output.ErrorResult{
			Command: "accept",
			Message: "usage:\n  drift accept <hash>     Mark the closure as reviewed\n  drift accept --dry-run <hash>   Preview the change summary without writing\n  drift accept --dangerously-override-friction <hash>   Bypass the rate-limit block\n\nExample: drift accept a3f7b2c1",
			Exit:    1,
		}, 1
	}
	var hash string
	var overrideFriction bool
	for _, arg := range args[1:] {
		switch arg {
		case "--dangerously-override-friction":
			overrideFriction = true
		default:
			if hash == "" {
				hash = arg
			}
		}
	}
	dryRun := ctx.DryRun
	if hash == "" {
		return output.ErrorResult{
			Command: "accept",
			Message: "usage:\n  drift accept <hash>     Mark the closure as reviewed\n  drift accept --dry-run <hash>   Preview the change summary without writing\n  drift accept --dangerously-override-friction <hash>   Bypass the rate-limit block\n\nExample: drift accept a3f7b2c1",
			Exit:    1,
		}, 1
	}
	hash, err := ref.ParseHash(hash)
	if err != nil {
		return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 1}, 1
	}
	// d~start(+cnobulk, :cli.no_bulk_accept, :principles.friction)
	if dryRun {
		summary, err := ctx.Orch.PreviewAcceptClosure(ctx.Sess, hash)
		if err != nil {
			return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 1}, 1
		}
		return output.ChangeSummaryResult{
			Summary: summary,
			Preview: true,
		}, 3
	}
	if !overrideFriction {
		if err := checkFriction(ctx.Sess); err != nil {
			return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 2}, 2
		}
	} else {
		// Override squawk: stderr-only line so JSON output stays a clean
		// machine-consumable structure. The warning surfaces in JSON via
		// ChangeSummaryResult.Warning.
		fmt.Fprint(os.Stderr, frictionOverrideSquawk)
	}
	evaluated, summary, err := ctx.Orch.AcceptClosureWithSummary(ctx.Sess, hash)
	if err != nil {
		return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 1}, 1
	}
	_ = evaluated
	if err := recordAccept(ctx.Sess); err != nil {
		// Recording failure MUST NOT fail the reset — the baseline mutation
		// already succeeded. Log to stderr and continue.
		fmt.Fprintf(os.Stderr, "warning: failed to record friction telemetry: %s\n", err.Error())
	}
	result := output.ChangeSummaryResult{
		Summary: summary,
		Preview: false,
		Message: fmt.Sprintf("Closure %s resolved.", hash),
		Next:    "drift status",
	}
	if overrideFriction {
		result.Warning = frictionWarningField
	}
	return result, 0
	// d~end(+cnobulk)
}

// d~end(+crfmt)
func (c AcceptCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassWriter,
		Name:  "accept",
		Alias: "a",
		Short: "Resolve a drift closure by syncing baseline to scan",
		Usage: "Usage:\n  drift accept <hash>           Mark a closure as reviewed (exit 0)\n  drift accept --dry-run <hash>  Preview the change summary without writing; exits 3 (LLM signal: no change applied)\n  drift accept --dangerously-override-friction <hash>  Bypass the rate-limit block (see cli.accept_friction_block); intended for tests and CI\n\nThe hash is the 8-character closure ID printed by `drift status`.\nClosures containing only broken-edge events are refused (fix the scan instead).\n\nRate limit: drift blocks the 4th accept within any 30-second window. The block enforces per-closure review (the friction principle); the override exists for tests and CI but is not advertised in error output.\n\nExamples:\n  drift accept a3f7b2c1\n  drift accept --dry-run a3f7b2c1",
		Flags: []string{"--dry-run", "--dangerously-override-friction"},
	}
}
