package cli_test

import (
	"strings"
	"testing"
	"time"

	"drift/internal/testutil"
)

// CLI-level tests for cli.accept_review_gate: a mutating accept needs the
// token that `drift status <hash> -vvv` prints.

func gateProject(t *testing.T) (string, func(...string) (string, int), string) {
	t.Helper()
	dir := statusProject(t)
	run := func(args ...string) (string, int) { return runStatus(t, dir, args...) }
	run("init")
	out, _ := run("status")
	acceptLoop(t, run, out)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ = run("status")
	return dir, run, closureHash(t, out)
}

// TestAcceptReviewGate pins the refusal paths and the happy path.
func TestAcceptReviewGate(t *testing.T) {
	_, run, hash := gateProject(t)

	if out, code := run("accept", hash); code != 2 || !strings.Contains(out, "was not reviewed") {
		t.Fatalf("no token must be refused:\ncode=%d\n%s", code, out)
	}
	if _, code := run("accept", hash, "000000000000"); code != 2 {
		t.Fatalf("a wrong token must be refused: code=%d", code)
	}
	if _, code := run("accept", hash, ""); code != 2 {
		t.Fatalf("an empty token must be refused: code=%d", code)
	}
	if _, code := run("accept", "--dangerously-override-friction", hash); code != 2 {
		t.Fatalf("the friction override must not bypass the gate: code=%d", code)
	}
	if _, code := run("accept", "--dry-run", hash); code != 3 {
		t.Fatalf("a dry-run needs no token: code=%d", code)
	}
	token := reviewToken(t, run, hash)
	if out, code := run("accept", "--dangerously-override-friction", hash, token); code != 0 {
		t.Fatalf("a reviewed accept must proceed: code=%d\n%s", code, out)
	}
}

// TestAcceptReviewGate_MinElapsed pins the speed bump: a token accepted in the
// same instant as its review is refused, and the same token passes after the
// minimum delay (cli.accept_review_gate).
func TestAcceptReviewGate_MinElapsed(t *testing.T) {
	_, run, hash := gateProject(t)
	out, code := run("status", hash, "-vvv")
	if code != 0 {
		t.Fatalf("status: code=%d\n%s", code, out)
	}
	p := "drift accept " + hash + " "
	i := strings.Index(out, p)
	if i < 0 {
		t.Fatalf("no token in:\n%s", out)
	}
	fresh := strings.Fields(out[i+len(p):])[0]
	if out, code := run("accept", "--dangerously-override-friction", hash, fresh); code != 2 {
		t.Fatalf("a fresh review must not be accepted at once: code=%d\n%s", code, out)
	} else {
		lower := strings.ToLower(out)
		for _, want := range []string{
			"too fast",
			"rubber-stamping",
			"investigate",
			"order of precedence",
			"drift status",
			"report what remains",
			"same token",
		} {
			if !strings.Contains(lower, want) {
				t.Errorf("min-elapsed message missing %q:\n%s", want, out)
			}
		}
		// Workflow neutrality (principles.workflow_neutral): the message must
		// not require a person, and must not forbid an automated loop.
		for _, bad := range []string{
			"--dangerously-override-friction", "override", "bypass",
			"tell the user", "ask the user", "ask a human", "consult a person",
			"tell a person", "human in the loop",
		} {
			if strings.Contains(lower, bad) {
				t.Errorf("min-elapsed message must not mention %q:\n%s", bad, out)
			}
		}
	}
	aged := testutil.AgeToken(fresh, 2*time.Second)
	if out, code := run("accept", "--dangerously-override-friction", hash, aged); code != 0 {
		t.Fatalf("the same review after the delay must be accepted: code=%d\n%s", code, out)
	}
}

// TestAcceptReviewGate_StaleToken pins that an edit between the review and the
// accept invalidates the token.
func TestAcceptReviewGate_StaleToken(t *testing.T) {
	dir, run, hash := gateProject(t)
	token := reviewToken(t, run, hash)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() { changed again }\n"+testutil.MarkerEnd("ca")+"\n")
	if out, code := run("accept", hash, token); code != 2 {
		t.Fatalf("a stale token must be refused: code=%d\n%s", code, out)
	}
}
