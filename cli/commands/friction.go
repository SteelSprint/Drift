package commands

import (
	"encoding/json"
	"os"
	"time"

	"drift/internal/fileio"
)

// d~start(+fconst, :cli.friction_constants)
// Friction rate-limit constants (see cli.accept_friction_block).
const (
	frictionWindow   = 30 * time.Second
	frictionBurst    = 7
	frictionPruneAge = 60 * time.Second
	frictionFileName = "friction.json"
)

// d~end(+fconst)

// d~start(+fover, :cli.friction_override_constants)
// frictionOverrideSquawk is written to stderr when an accept proceeds under
// --dangerously-override-friction. Not in the JSON changeSummary.Message —
// that field is the caller-supplied lead-in ("Closure HASH resolved.").
const frictionOverrideSquawk = "WARNING: bypassing friction rate limit at user request. I sure hope you know what you're doing.\n"

// frictionWarningField is surfaced in the JSON changeSummary output as the
// `warning` field when an accept proceeded under override, so programmatic
// consumers can detect the bypass without parsing stderr.
const frictionWarningField = "bypass-friction"

// d~end(+fover)

// d~start(+fshape, :cli.friction_telemetry_shape)
// frictionFile is the on-disk telemetry shape: a list of Unix-second
// timestamps of recent successful non-dry-run accepts. Missing/empty/malformed
// file is treated as zero timestamps (permissive — see R6).
type frictionFile struct {
	Resets []int64 `json:"resets"`
}

// d~end(+fshape)

// d~start(+frblk, :cli.accept_friction_block)
// checkFriction loads the friction telemetry file via the Session and returns
// nil if the rate limit is not exceeded. If ≥ frictionBurst accepts have
// occurred within frictionWindow, it returns a non-nil error whose message
// states the goal, not the guard: it names the friction principle and the
// intended workflow, and it does not state the count or the window. A reader
// who knows the numbers satisfies them instead of the review (see
// principles.state_the_goal). The message MUST NOT advertise the
// --dangerously-override-friction flag either (see R1).
//
// Missing, empty, or malformed friction.json is treated as zero prior accepts
// (permissive — telemetry is not authoritative). The Session lock is already
// held by the caller for the duration of the CLI invocation, so the read is
// serialized with any concurrent accept.
func checkFriction(sess *fileio.Session) error {
	data, err := sess.Read(frictionFileName)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		// Malformed/unreadable telemetry — permissive: do not block.
		return nil
	}
	var ff frictionFile
	if err := json.Unmarshal(data, &ff); err != nil {
		return nil
	}
	now := time.Now().Unix()
	cutoff := now - int64(frictionWindow/time.Second)
	recent := 0
	for _, ts := range ff.Resets {
		if ts >= cutoff {
			recent++
		}
	}
	if recent < frictionBurst {
		return nil
	}
	return errFrictionBlocked
}

// d~end(+frblk)

// d~start(+frrec, :cli.accept_friction_block)
// recordAccept appends the current Unix-second timestamp to the friction
// telemetry file via the Session, pruning entries older than frictionPruneAge.
// Called only after a successful non-dry-run accept.
//
// If the existing file is missing or malformed, recording starts fresh with
// just the new timestamp. Pruning bounds the file to roughly
// frictionBurst entries over frictionPruneAge.
func recordAccept(sess *fileio.Session) error {
	data, err := sess.Read(frictionFileName)
	var ff frictionFile
	if err == nil {
		_ = json.Unmarshal(data, &ff)
	}
	now := time.Now().Unix()
	pruneCutoff := now - int64(frictionPruneAge/time.Second)
	var kept []int64
	for _, ts := range ff.Resets {
		if ts >= pruneCutoff {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	ff.Resets = kept
	out, mErr := json.Marshal(ff)
	if mErr != nil {
		return mErr
	}
	return sess.Write(frictionFileName, out)
}

// d~end(+frrec)

// d~start(+ferr, :cli.friction_error_type)
var errFrictionBlocked = simpleError("Drift stopped this accept. Drift's friction principle keeps the code and the specs in agreement, one closure at a time. Resolving a pile of closures without reading them is rubber-stamping: the two sides drift apart while the tool reports them aligned. Drift does not prescribe a workflow, so a person in the loop and a fully autonomous loop are both valid. It asks one thing: review a closure before you accept it. Read it (`drift status <hash> -vvv`), investigate, fix the code or spec if needed, then run `drift accept <hash> <token>`, in order of precedence (ready before blocked, as shown in `drift status`). If the block persists, report what remains instead of sleeping and retrying.")

// simpleError wraps a string as an error without exposing the friction
// internals to callers that might try to unwrap or inspect it.
type simpleError string

func (s simpleError) Error() string { return string(s) }

// d~end(+ferr)
