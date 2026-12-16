//go:build !sim

package replay

import (
	"context"
	"os/exec"
	"time"
)

const commandWaitDelay = time.Second

// newCommand bounds cleanup and, on Unix, kills the whole process group so
// build children cannot keep inherited output pipes open after cancellation.
func newCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = commandWaitDelay
	configureCommand(cmd)
	return cmd
}
