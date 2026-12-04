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
			want := form
			if sh.name == "cmd" && strings.Contains(form, `\`) {
				// cmd keeps backslashes; the parser accepts them.
				want = form
			}
			if got != want {
				t.Errorf("%s: form %q reached the program as %q", sh.name, form, got)
			}
		}
	}
}

// quoteFor quotes s for the given shell when it contains a character the
// shell would interpret. A space needs quotes in every shell; a backslash
// needs quotes in the POSIX shells (cmd keeps it as written). The plain
// reference forms need no quoting.
func quoteFor(s, shell string) string {
	needs := strings.ContainsAny(s, " \t")
	if shell != "cmd" && strings.Contains(s, `\`) {
		needs = true
	}
	if !needs {
		return s
	}
	switch shell {
	case "cmd":
		return `"` + s + `"`
	default:
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
}
