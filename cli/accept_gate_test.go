package cli_test

import (
	"strings"
	"testing"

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
