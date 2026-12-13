//go:build !windows

package shell

import (
	"context"
	"os/exec"
)

// Command runs command through sh.
func Command(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}
