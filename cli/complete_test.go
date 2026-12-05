package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI-level tests for cli.complete_command: the candidate helper for shell
// completion.

// completeProject returns a project with one open closure and known specs and
// markers, and the open closure hash.
func completeProject(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m",
		[2]string{"alpha", "Alpha."},
		[2]string{"beta", "Beta cites [alpha](#alpha)."},
	) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.alpha")+"\nfunc a() {}\n"+testutil.MarkerEnd("ca")+"\n")
	runStatus(t, dir, "init")
	out, _ := runStatus(t, dir, "status")
	acceptLoop(t, func(args ...string) (string, int) { return runStatus(t, dir, args...) }, out)
	testutil.WriteCodeFile(t, dir, "code.go", testutil.MarkerStart("ca", "m.alpha")+"\nfunc a() { changed }\n"+testutil.MarkerEnd("ca")+"\n")
	out, _ = runStatus(t, dir, "status")
	return dir, closureHash(t, out)
}

func runComplete(t *testing.T, dir string, words ...string) string {
	t.Helper()
	out, code := cli.RunWithRender(append([]string{"complete", "--"}, words...), dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("complete -- %v: code=%d\n%s", words, code, out)
	}
	return out
}

// TestComplete_HashPrefix pins the closure-hash candidates.
func TestComplete_HashPrefix(t *testing.T) {
	dir, hash := completeProject(t)
	out := runComplete(t, dir, "drift", "status", hash[:4])
	if !strings.Contains(out, hash) {
		t.Fatalf("prefix %q must list %s:\n%s", hash[:4], hash, out)
	}
	// An empty partial lists every open hash.
	out = runComplete(t, dir, "drift", "status")
	if !strings.Contains(out, hash) {
		t.Fatalf("an empty partial must list the open hashes:\n%s", out)
	}
}

// TestComplete_RefPrefix pins the spec, marker, and module candidates.
func TestComplete_RefPrefix(t *testing.T) {
	dir, _ := completeProject(t)
	if out := runComplete(t, dir, "drift", "inspect", ":m."); !strings.Contains(out, ":m.alpha") || !strings.Contains(out, ":m.beta") {
		t.Fatalf("`:m.` must list the specs of m:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "inspect", ":m.a"); strings.Contains(out, ":m.beta") || !strings.Contains(out, ":m.alpha") {
		t.Fatalf("`:m.a` must narrow to :m.alpha:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "inspect", "+c"); !strings.Contains(out, "+ca") {
		t.Fatalf("`+c` must list +ca:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "tree", ":"); !strings.Contains(out, ":m") {
		t.Fatalf("tree must offer the module and spec forms:\n%s", out)
	}
}

// TestComplete_Commands pins that the first word completes to a command name,
// short names and the tree included.
func TestComplete_Commands(t *testing.T) {
	dir, _ := completeProject(t)
	out := runComplete(t, dir, "drift", "st")
	if !strings.Contains(out, "status") {
		t.Fatalf("`st` must complete to status:\n%s", out)
	}
	out = runComplete(t, dir, "drift")
	for _, want := range []string{"status", "check", "inspect", "tree", "accept"} {
		if !strings.Contains(out, "\n"+want+"\n") && out != want+"\n" && !strings.HasPrefix(out, want+"\n") {
			t.Fatalf("the command list must name %q:\n%s", want, out)
		}
	}
	// A short name is an alias, not a completion (cli.short_names).
	for _, alias := range []string{"s", "c", "i", "a"} {
		for _, line := range strings.Split(out, "\n") {
			if line == alias {
				t.Fatalf("completion must not offer the alias %q:\n%s", alias, out)
			}
		}
	}
	// A hidden command is not offered either.
	for _, line := range strings.Split(out, "\n") {
		if line == "complete" {
			t.Fatalf("completion must not offer the hidden command:\n%s", out)
		}
	}
}

// TestComplete_Flags pins that a partial starting with `-` completes to the
// command's flags plus the globals.
func TestComplete_Flags(t *testing.T) {
	dir, _ := completeProject(t)
	if out := runComplete(t, dir, "drift", "accept", "--"); !strings.Contains(out, "--dry-run") || !strings.Contains(out, "--json") {
		t.Fatalf("accept -- must offer its flags and the globals:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "status", "-v"); !strings.Contains(out, "-vvv") || !strings.Contains(out, "-vvvv") {
		t.Fatalf("status -v must offer the verbosity flags:\n%s", out)
	}
	// A command-specific flag appears only on its own command.
	if out := runComplete(t, dir, "drift", "accept", "--danger"); !strings.Contains(out, "--dangerously-override-friction") {
		t.Fatalf("accept must offer its override flag:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "status", "--danger"); strings.Contains(out, "--dangerously-override-friction") {
		t.Fatalf("status must not offer accept's override flag:\n%s", out)
	}
}

// TestComplete_NoNoise pins that a position with no candidates prints nothing.
func TestComplete_NoNoise(t *testing.T) {
	dir, _ := completeProject(t)
	if out := runComplete(t, dir, "drift", "status", "zzz"); strings.TrimSpace(out) != "" {
		t.Fatalf("a partial that matches nothing must print nothing:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "version", "x"); strings.TrimSpace(out) != "" {
		t.Fatalf("a command that takes no reference must print nothing:\n%s", out)
	}
	if out := runComplete(t, dir, "drift", "nope", "x"); strings.TrimSpace(out) != "" {
		t.Fatalf("an unknown command must print nothing:\n%s", out)
	}
}
