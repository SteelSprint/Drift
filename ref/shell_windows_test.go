//go:build windows

package ref

import (
	"os/exec"
	"syscall"
)

// newShellCmd starts a shell. cmd does not parse its command line with
// CommandLineToArgvW. Go would add another quote layer, and cmd would then
// strip the wrong quotes. /S removes one outer pair, so the inner command
// stays intact. This is required when the helper path contains a space.
func newShellCmd(prog string, baseArgs []string, cmdline string) *exec.Cmd {
	if prog == "cmd" {
		cmd := exec.Command(prog)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `cmd /S /C "` + cmdline + `"`,
		}
		return cmd
	}
	args := append(append([]string{}, baseArgs...), cmdline)
	return exec.Command(prog, args...)
}
