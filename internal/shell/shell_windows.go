package shell

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
)

// Command runs command through cmd. The line is handed over as written: Go would otherwise escape its double quotes
// the way C programs read them, which cmd does not, so `go test -run "A|B"` would reach the program with the quotes
// in the argument, match nothing and pass. With /S, cmd strips exactly the outer pair of quotes added here.
func Command(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + command + `"`}
	return cmd
}

// StopTree has the end of cmd's context stop cmd together with every process it started, through taskkill. Call it
// before the command starts.
func StopTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		return cmd.Process.Kill()
	}
}
