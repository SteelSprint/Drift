package commands

import (
	"fmt"
	"os"
	"time"

	"drift/cli/output"
	"drift/orchestrator"
)

// AcceptCommand implements `drift accept <hash>`: mark the closure as
// reviewed by syncing its seed events into baseline. Closures containing only
// broken-edge events are refused (require a scan fix).
type AcceptCommand struct{}

// d~start(+crfmt, :cli.accept_format)
func (c AcceptCommand) Run(ctx Context) (output.Result, int) {
	overrideFriction := ctx.HasFlag("--dangerously-override-friction")
	hash := ctx.Input.Hash(0)
	token := ctx.Input.String(1)
	dryRun := ctx.DryRun
	if hash == "" {
		return output.ErrorResult{
			Command: "accept",
			Message: "usage:\n  drift accept <hash>     Mark the closure as reviewed\n  drift accept --dry-run <hash>   Preview the change summary without writing\n  drift accept --dangerously-override-friction <hash>   Bypass the rate-limit block\n\nExample: drift accept a3f7b2c1",
			Exit:    2,
		}, 2
	}
	if !dryRun {
		if err := checkReviewToken(ctx, hash, token); err != nil {
			return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 2}, 2
		}
	}
	// d~start(+cnobulk, :cli.no_bulk_accept, :principles.friction)
	if dryRun {
		summary, err := ctx.Orch.PreviewAcceptClosure(ctx.Sess, hash)
		if err != nil {
			return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 2}, 2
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
		return output.ErrorResult{Command: "accept", Message: err.Error(), Exit: 2}, 2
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

// d~start(+cgate, :cli.accept_review_gate, :cli.command_meta)
// checkReviewToken enforces the review gate: a mutating accept must carry the
// token that `drift status <hash> -vvv` printed, recomputed from the closure's
// current provenance and diff. It also enforces the minimum elapsed time
// between the review and the accept (MinReviewElapsed), a speed bump that
// stops a collapsed review-and-accept.
func checkReviewToken(ctx Context, hash, token string) error {
	if token == "" {
		return fmt.Errorf("closure %s was not reviewed; run `drift status %s -vvv`, then accept.", hash, hash)
	}
	minted, checksum, ok := orchestrator.SplitReviewToken(token)
	if !ok {
		return fmt.Errorf("the review token for %s is malformed. Run `drift status %s -vvv` again.", hash, hash)
	}
	if elapsed := time.Since(minted); elapsed < orchestrator.MinReviewElapsed {
		return fmt.Errorf("closure %s was reviewed too fast to be a real review. Drift keeps specs and code truly aligned, so its one rule is that a closure is reviewed before it is accepted; a blind accept is rubber-stamping. Drift does not prescribe who reviews or how the loop runs: a person in the loop and a fully autonomous loop are both valid. Read the closure (`drift status %s -vvv`), investigate, fix the code or spec if needed, then accept it, one closure at a time, in order of precedence (ready before blocked, as shown in `drift status`). If the block persists, report what remains instead of sleeping and retrying. Once you have reviewed the diff, accept the same token again.", hash, hash)
	}
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return err
	}
	diffs, err := ctx.Orch.DiffClosure(ctx.Sess, hash)
	if err != nil {
		return err
	}
	for i := range state.Closures {
		if state.Closures[i].Hash == hash {
			if orchestrator.ReviewToken(state.Closures[i], diffs) != checksum {
				return fmt.Errorf("the review token for %s does not match. Run `drift status %s -vvv` again.", hash, hash)
			}
			return nil
		}
	}
	return fmt.Errorf("Closure %s not found. Run `drift status` to list the open closures.", hash)
}

func (c AcceptCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassWriter,
		Name:  "accept",
		Alias: "a",
		Short: "Resolve a drift closure by syncing baseline to scan",
		Usage: "Usage:\n  drift accept <hash> <token>   Mark a closure as reviewed (exit 0)\n  drift accept --dry-run <hash>  Preview the change summary without writing; exits 3 (LLM signal: no change applied)\n  drift accept --dangerously-override-friction <hash> <token>  Bypass the rate-limit block (see cli.accept_friction_block); intended for tests and CI\n\nThe hash is the 8-character closure ID printed by `drift status`; the token\nis printed by `drift status <hash> -vvv` (the review gate).\nClosures containing only broken-edge events are refused (fix the scan instead).\n\nFriction: rapid sequences of accepts are blocked, because drift expects per-closure review. The override exists for tests and CI but is not advertised in error output. The block names no count and no window, so a reader works the review instead of pacing the guard.\n\nExamples:\n  drift status a3f7b2c1 -vvv\n  drift accept a3f7b2c1 0123456789ab",
		Flags: []string{"--dry-run", "--dangerously-override-friction"},
		Args:  InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash}, {Kind: KindToken, Optional: true}}}},
	}
}

// d~end(+cgate)
