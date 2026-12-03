// Package proc runs the helper programs dl leans on — git for the notes
// vault, claude-session, tmux and ssh for the session list, the user's
// window opener — in the two ways dl needs: waited for under a deadline, or
// started and forgotten.
//
// Both put the child in a session of its own, away from dl's terminal. That
// is not tidiness. A program that wants a password (ssh to an unreachable or
// key-less host, git over https) opens /dev/tty directly, whatever its stdin
// is; inside the browser that prompt would land in the middle of the
// alternate screen and steal the keyboard. Without a controlling terminal it
// fails instead, which is what a best-effort background job should do.
package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// waitDelay is how long Output waits for the child's pipes to close after it
// has been killed. ssh, run by git, inherits git's stdout: killing git alone
// would leave Wait blocked on a pipe ssh still holds.
const waitDelay = 500 * time.Millisecond

// Output runs name with args in dir and returns its standard output. The
// context bounds the whole run: when it expires the child and everything it
// started are killed, and the error says it timed out.
//
// Standard error is folded into the returned error rather than discarded, so
// a caller that chooses to report a failure has something to report.
func Output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Kill the whole process group: the child is its leader (Setsid), and
	// its own children — ssh under git — belong to it.
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = waitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return stdout.String(), fmt.Errorf("%s timed out", name)
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return stdout.String(), fmt.Errorf("%s: %w", name, err)
		}
		// The last line is the one that says what went wrong; git and ssh
		// both put context above it.
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return stdout.String(), fmt.Errorf("%s: %s", name, msg)
	}
	return stdout.String(), nil
}

// Start launches name with args in dir and returns as soon as it is running.
// The child does not share dl's terminal or standard streams, and outlives
// dl: it is how a push or a new terminal window happens without the shell
// prompt, or the browser, waiting for it.
func Start(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Nil streams are /dev/null: nothing the child prints can reach the
	// screen dl is drawing.
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap it when it finishes, so a browser left open for a day does not
	// collect zombies. If dl exits first, init adopts the child.
	go cmd.Wait()
	return nil
}
