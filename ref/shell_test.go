package ref

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// Tests that pass each reference form through the shells of the platform and
// check that the argument reaches the program unchanged (DESIGN.md 4.6).
//
// The test binary is its own helper: TestMain prints the argument and exits
// when DRIFT_SHELL_HELPER is set.

func TestMain(m *testing.M) {
	if os.Getenv("DRIFT_SHELL_HELPER") == "1" {
		if len(os.Args) > 1 {
			os.Stdout.WriteString(os.Args[1])
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// shellCase is one shell and the arguments that run a command string.
type shellCase struct {
	name   string
	prog   string
	args   []string
	always bool // run on every OS
}

func shells() []shellCase {
	if runtime.GOOS == "windows" {
		return []shellCase{
			{name: "cmd", prog: "cmd", args: []string{"/C"}, always: true},
			{name: "powershell", prog: "powershell", args: []string{"-NoProfile", "-Command"}},
		}
	}
	return []shellCase{
		{name: "sh", prog: "sh", args: []string{"-c"}, always: true},
		{name: "bash", prog: "bash", args: []string{"-c"}},
		{name: "zsh", prog: "zsh", args: []string{"-c"}},
	}
}

// TestShellPassesReferences runs each form through each available shell.
func TestShellPassesReferences(t *testing.T) {
	helper := os.Args[0]
	forms := []string{
		":auth",
		":auth.login",
		"+cval",
		"core/core.go:42",
		"core/core.go:40-72",
		`src\core.go:42`,
		"a1b2c3d4",
	}
	for _, sh := range shells() {
		if _, err := exec.LookPath(sh.prog); err != nil {
			t.Logf("%s not found, skipping", sh.name)
			continue
		}
		for _, form := range forms {
			cmdline := quoteFor(helper, sh.name) + " " + quoteFor(form, sh.name)
			args := append(append([]string{}, sh.args...), cmdline)
			cmd := exec.Command(sh.prog, args...)
			cmd.Env = append(os.Environ(), "DRIFT_SHELL_HELPER=1")
			out, err := cmd.Output()
			if err != nil {
				t.Errorf("%s %q: %v", sh.name, form, err)
				continue
			}
			got := strings.TrimRight(string(out), "\r\n")
			if got != form {
				t.Errorf("%s: form %q reached the program as %q", sh.name, form, got)
			}
		}
	}
}

// quoteFor quotes s for the given shell when it contains a character the
// shell would interpret. A space needs quotes in every shell. A backslash
// needs quotes only in the POSIX shells (sh, bash, zsh), where it is an
// escape. cmd and PowerShell keep a backslash as written, so they must not
// quote it: PowerShell reads a quoted first word as an expression, not as a
// command, and then rejects the argument that follows.
func quoteFor(s, shell string) string {
	needs := strings.ContainsAny(s, " \t")
	if posixShell(shell) && strings.Contains(s, `\`) {
		needs = true
	}
	if !needs {
		return s
	}
	if posixShell(shell) {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	if shell == "cmd" {
		return `"` + s + `"`
	}
	// PowerShell: double quotes, with an embedded double quote doubled.
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// posixShell reports whether the shell uses POSIX quoting rules, where a
// backslash is an escape character.
func posixShell(shell string) bool {
	switch shell {
	case "sh", "bash", "zsh":
		return true
	default:
		return false
	}
}

// TestQuoteFor pins the command-line rule for every shell on every platform.
// It runs on Linux, macOS, and Windows, so a wrong rule for a shell that is
// not installed on the host is still caught.
func TestQuoteFor(t *testing.T) {
	cases := []struct {
		shell string
		in    string
		want  string
	}{
		// A plain token needs no quoting in any shell.
		{"sh", ":auth", ":auth"},
		{"cmd", ":auth", ":auth"},
		{"powershell", ":auth", ":auth"},
		// A backslash is an escape only in the POSIX shells.
		{"sh", `src\core.go`, `'src\core.go'`},
		{"bash", `src\core.go`, `'src\core.go'`},
		{"zsh", `src\core.go`, `'src\core.go'`},
		{"cmd", `src\core.go`, `src\core.go`},
		{"powershell", `src\core.go`, `src\core.go`},
		// A space needs quotes in every shell.
		{"sh", `a b`, `'a b'`},
		{"cmd", `a b`, `"a b"`},
		{"powershell", `a b`, `"a b"`},
	}
	for _, c := range cases {
		if got := quoteFor(c.in, c.shell); got != c.want {
			t.Errorf("quoteFor(%q, %q) = %q, want %q", c.in, c.shell, got, c.want)
		}
	}
}
