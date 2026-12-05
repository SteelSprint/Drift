//go:build !windows

package ref

import "os/exec"

func newShellCmd(prog string, baseArgs []string, cmdline string) *exec.Cmd {
	args := append(append([]string{}, baseArgs...), cmdline)
	return exec.Command(prog, args...)
}
