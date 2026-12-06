// Package termux runs Termux:API CLI helpers under a strict timeout and
// terminates the entire process group on expiry so wedged helpers or their
// children never stall scheduled sync runs.
package termux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// Run executes name with args under timeout, returning stdout. On Unix
// platforms it places the child in its own process group and kills the group
// on timeout so descendant processes cannot outlive the deadline.
func Run(timeout, waitDelay time.Duration, name string, args ...string) ([]byte, error) {
	bin, err := exec.LookPath(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = waitDelay
	configureProcessGroup(cmd)
	// Ensure the entire process group is terminated on every exit path
	// (deadline, WaitDelay expiry when a child holds stdout, or normal exit).
	// Limit: cmd.Output() only waits for the direct child; after the process
	// group is killed, orphaned descendants are reparented to init, which reaps them.
	defer func() {
		_ = killProcessGroup(cmd)
	}()

	out, err := cmd.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%s timed out after %s: %w", name, timeout, ctx.Err())
	}
	return out, err
}
