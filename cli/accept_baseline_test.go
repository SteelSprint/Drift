package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/internal/testutil"
)

// TestAccept_DoesNotBaselineOtherClosuresNodes reproduces Finding 4 at the CLI
// level: accepting one closure must not write another closure's never-reviewed
// node into .drift/state.xml. If it does, abandoning the addition leaves a
// phantom removal closure. See orch.accept_closure, principles.friction.
func TestAccept_DoesNotBaselineOtherClosuresNodes(t *testing.T) {
	dir := t.TempDir()
	writeSpecs := func(body string) {
		for name, content := range map[string]string{
			"main.drift.md": "# main\n\n## Imports\n\n- [m](./m.drift.md)\n",
			"m.drift.md":    body,
		} {
			testutil.WriteSpecFile(t, dir, name, content)
		}
	}
	writeSpecs("# m\n\n## a\n\nAlpha.\n\n## b\n\nBravo.\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")

	run := func(args ...string) (string, int) { return runStatus(t, dir, args...) }
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d\n%s", code, out)
	}
	out, _ := run("status")
	acceptLoop(t, run, out)
	if out, code := run("check"); code != 0 {
		t.Fatalf("fixture not clean: code=%d\n%s", code, out)
	}

	// Two unrelated changes: edit :m.a, and add :m.d with marker +cd.
	writeSpecs("# m\n\n## a\n\nAlpha changed.\n\n## b\n\nBravo.\n\n## d\n\nDelta.\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n\n"+
			testutil.MarkerStart("cd", "m.d")+"\nfunc d() {}\n"+testutil.MarkerEnd("cd")+"\n")

	out, _ = run("status")
	hash := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, ":m.a") && len(strings.Fields(l)) > 0 {
			hash = strings.Fields(l)[0]
			break
		}
	}
	if hash == "" {
		t.Fatalf("no :m.a closure in:\n%s", out)
	}

	// Accept ONLY the :m.a closure. The printed summary must describe that
	// closure only, never the unaccepted :m.d / +cd.
	tok := reviewToken(t, run, hash)
	out, code := run("accept", "--dangerously-override-friction", hash, tok)
	if code != 0 {
		t.Fatalf("accept: code=%d\n%s", code, out)
	}
	for _, leaked := range []string{"m.d", "cd"} {
		if summaryNamesNode(out, leaked) {
			t.Fatalf("accept summary named an unaccepted node %q:\n%s", leaked, out)
		}
	}

	// Invariant: the unaccepted :m.d / +cd must not be in the baseline.
	state, err := os.ReadFile(filepath.Join(dir, ".drift", "state.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(state), `id="m.d"`) || strings.Contains(string(state), `id="cd"`) {
		t.Fatalf("accept wrote an unaccepted node into state.xml:\n%s", state)
	}

	// Abandon the addition. The tree must be clean, with no phantom removal.
	writeSpecs("# m\n\n## a\n\nAlpha changed.\n\n## b\n\nBravo.\n")
	testutil.WriteCodeFile(t, dir, "code.go",
		testutil.MarkerStart("ca", "m.a", "m.b")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	if out, code := run("check"); code != 0 {
		t.Fatalf("phantom work after abandoning an unaccepted addition: code=%d\n%s", code, out)
	}
}

// summaryNamesNode reports whether the accept change summary has a node-change
// line whose node ID is id. It parses the fields so a node ID never matches a
// substring of a short hash.
func summaryNamesNode(out, id string) bool {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && (f[0] == "added" || f[0] == "changed" || f[0] == "removed") && f[1] == id {
			return true
		}
	}
	return false
}
