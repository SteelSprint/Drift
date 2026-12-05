package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// CLI-level tests for cli.completion_command: the per-shell registration
// script.

func runCompletion(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return cli.RunWithRender(append([]string{"completion"}, args...), dir, output.PlainPresenter{})
}

// TestCompletion_Scripts pins a registration script per shell, each naming the
// `drift complete` helper.
func TestCompletion_Scripts(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"bash":       "complete -F",
		"zsh":        "compdef",
		"fish":       "complete -c drift",
		"powershell": "Register-ArgumentCompleter",
	}
	for shell, marker := range cases {
		out, code := runCompletion(t, dir, shell)
		if code != 0 {
			t.Fatalf("%s: code=%d\n%s", shell, code, out)
		}
		if !strings.Contains(out, marker) {
			t.Fatalf("%s script must contain %q:\n%s", shell, marker, out)
		}
		if !strings.Contains(out, "complete") {
			t.Fatalf("%s script must call the complete helper:\n%s", shell, out)
		}
	}
}

// TestCompletion_Install writes the bash script to a HOME and checks the file
// and the advisory.
func TestCompletion_Install(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()

	out, code := runCompletion(t, dir, "bash", "--install")
	if code != 0 {
		t.Fatalf("install: code=%d\n%s", code, out)
	}
	want := filepath.Join(home, ".local", "share", "bash-completion", "completions", "drift")
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("the script was not written to %s: %v\n%s", want, err, out)
	}
	if !strings.Contains(string(data), "complete -F") {
		t.Fatalf("the written file is not the bash script:\n%s", data)
	}
	if !strings.Contains(out, want) {
		t.Fatalf("the advisory must name the written path %s:\n%s", want, out)
	}
}

// TestCompletion_InstallBashAdvisory pins the bash source line, because this
// bash-completion does not auto-load the user directory.
func TestCompletion_InstallBashAdvisory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	out, _ := runCompletion(t, dir, "bash", "--install")
	if !strings.Contains(out, "source") || !strings.Contains(out, ".bashrc") {
		t.Fatalf("the bash advisory must name the source line and .bashrc:\n%s", out)
	}
}

// TestCompletion_Errors pins the error paths.
func TestCompletion_Errors(t *testing.T) {
	dir := t.TempDir()
	out, code := runCompletion(t, dir)
	if code != 2 || !strings.Contains(out, "bash") {
		t.Fatalf("no shell must exit 2 and list the shells:\ncode=%d\n%s", code, out)
	}
	out, code = runCompletion(t, dir, "tcsh")
	if code != 2 || !strings.Contains(out, "bash") {
		t.Fatalf("an unknown shell must exit 2 and list the shells:\ncode=%d\n%s", code, out)
	}
}
