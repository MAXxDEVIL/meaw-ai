//go:build !unix

package agent

import "os/exec"

func configureShell(cmd *exec.Cmd) {}
