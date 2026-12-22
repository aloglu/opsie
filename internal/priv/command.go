package priv

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// stopWait is how long a command gets to end by itself once it's told to,
// before it's killed: apt and Docker have things to put in order.
const stopWait = 30 * time.Second

// command is exec.CommandContext for what the helper runs. Each command gets
// a session of its own, so that the end of the connection opsie was opened
// over, which hangs up on everything in its session, doesn't reach it.
func command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopWait
	return cmd
}
