package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

const shellName = "Windows PowerShell"

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", command)
	for _, name := range []string{"SystemRoot", "PATH", "USERPROFILE", "TEMP", "TMP", "APPDATA", "LOCALAPPDATA", "PATHEXT", "ProgramFiles", "ComSpec"} {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	return cmd
}
