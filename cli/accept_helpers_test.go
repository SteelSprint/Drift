package cli

import (
	"strings"
	"testing"
)

// reviewToken runs `status <hash> -vvv` and returns the review token printed in
// the accept line (cli.accept_review_gate). Tests in this package compute the
// token this way, the way a reader would.
func reviewToken(t *testing.T, run func(...string) (string, int), hash string) string {
	t.Helper()
	out, code := run("status", hash, "-vvv")
	if code != 0 {
		t.Fatalf("status %s -vvv: code=%d\n%s", hash, code, out)
	}
	p := "drift accept " + hash + " "
	i := strings.Index(out, p)
	if i < 0 {
		t.Fatalf("no review token for %s:\n%s", hash, out)
	}
	f := strings.Fields(out[i+len(p):])
	if len(f) == 0 {
		t.Fatalf("empty review token for %s:\n%s", hash, out)
	}
	return f[0]
}

// acceptOverride accepts one closure with the friction override and the review
// token. The override bypasses the rate limit only, not the gate.
func acceptOverride(t *testing.T, run func(...string) (string, int), hash string) (string, int) {
	t.Helper()
	return run("accept", "--dangerously-override-friction", hash, reviewToken(t, run, hash))
}
