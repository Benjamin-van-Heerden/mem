//go:build !windows

package shell

import (
	"context"
	"os/exec"
	"syscall"
)

// Command runs command through sh.
func Command(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}

// StopTree has the end of cmd's context stop cmd together with every process it started, by running it in a process
// group of its own and killing the group. Call it before the command starts.
func StopTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
