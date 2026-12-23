//go:build unix

package agent

import (
	"os/exec"
	"syscall"
)

func configureShell(cmd *exec.Cmd) {
	// Cancel the pipeline together so children don't keep editing after Esc.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
