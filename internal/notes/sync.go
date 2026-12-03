package notes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Decapix/dl-organisation/internal/proc"
)

// Git runs git commands in a repository. Production code uses OSGit; tests
// use a fake that records the calls.
type Git interface {
	// Run runs git with args in dir under ctx and returns its standard
	// output.
	Run(ctx context.Context, dir string, args ...string) (string, error)
	// Start runs git with args in dir without waiting for it. The process
	// outlives dl.
	Start(dir string, args ...string) error
}

// OSGit is the real git.
type OSGit struct{}

// Run implements Git.
func (OSGit) Run(ctx context.Context, dir string, args ...string) (string, error) {
	return proc.Output(ctx, dir, "git", args...)
}

// Start implements Git.
func (OSGit) Start(dir string, args ...string) error {
	return proc.Start(dir, "git", args...)
}

// Default time limits. PullTimeout is the one the user feels: it is how long
// `dl 7` can wait for the other machine before showing the local copy.
const (
	DefaultPullTimeout = 3 * time.Second
	localTimeout       = 5 * time.Second  // add, commit, status: no network
	syncTimeout        = 60 * time.Second // dl sync, which the user asked for
)

// Syncer keeps the vault in step with its git remote, so the notes are the
// same on the laptop and on the server.
//
// Everything it does is best effort except Sync. The vault is the user's own
// repository: dl never creates it, never configures it, and never lets a
// network problem fail a command that is about something else. A vault that
// is not a git repository, or has no remote, is simply local.
type Syncer struct {
	Root        string
	Git         Git
	PullTimeout time.Duration // zero means DefaultPullTimeout
}

// isRepo reports whether the vault is a git work tree. .git may be a file
// (a worktree or a submodule), so only its presence is checked.
func (s Syncer) isRepo() bool {
	if s.Git == nil || s.Root == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(s.Root, ".git"))
	return err == nil
}

// hasRemote reports whether the repository has a remote to talk to.
func (s Syncer) hasRemote() bool {
	ctx, cancel := context.WithTimeout(context.Background(), localTimeout)
	defer cancel()
	out, err := s.Git.Run(ctx, s.Root, "remote")
	return err == nil && strings.TrimSpace(out) != ""
}

// Pull brings in what the other machine pushed, giving up after
// PullTimeout. It returns nil when there is nothing to pull from, and an
// error only so that the caller can choose to mention it: the local copy is
// still there to read either way.
//
// --autostash lets it run over pages an agent edited and nobody committed
// yet. If the local branch is ahead afterwards — a push that failed while
// the other machine was out of reach — the push is retried in the
// background.
func (s Syncer) Pull() error {
	if !s.isRepo() || !s.hasRemote() {
		return nil
	}
	timeout := s.PullTimeout
	if timeout == 0 {
		timeout = DefaultPullTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if _, err := s.Git.Run(ctx, s.Root, "pull", "--rebase", "--autostash", "-q"); err != nil {
		return fmt.Errorf("notes: could not pull (%v); showing the local copy", err)
	}
	if s.ahead() {
		_ = s.Git.Start(s.Root, "push", "-q")
	}
	return nil
}

// ahead reports whether HEAD has commits its upstream does not.
func (s Syncer) ahead() bool {
	ctx, cancel := context.WithTimeout(context.Background(), localTimeout)
	defer cancel()
	out, err := s.Git.Run(ctx, s.Root, "rev-list", "--count", "@{u}..HEAD")
	if err != nil {
		return false
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	return err == nil && n > 0
}

// Commit records everything that changed in the vault and pushes it in the
// background, so the shell prompt comes back at once. It commits the whole
// tree rather than the one page dl wrote, because pages written by other
// tools would otherwise sit uncommitted until someone remembered `dl sync`.
//
// An error means the commit itself failed; a failed push is not reported,
// because nothing is waiting for it. The next pull retries it.
func (s Syncer) Commit(message string) error {
	if !s.isRepo() {
		return nil
	}
	committed, err := s.commit(message)
	if err != nil {
		return fmt.Errorf("notes: could not commit (%v)", err)
	}
	if committed && s.hasRemote() {
		_ = s.Git.Start(s.Root, "push", "-q")
	}
	return nil
}

// commit stages everything and commits it if there is anything to commit.
func (s Syncer) commit(message string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), localTimeout)
	defer cancel()
	status, err := s.Git.Run(ctx, s.Root, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(status) == "" {
		return false, nil
	}
	if _, err := s.Git.Run(ctx, s.Root, "add", "-A"); err != nil {
		return false, err
	}
	if _, err := s.Git.Run(ctx, s.Root, "commit", "-q", "-m", message); err != nil {
		return false, err
	}
	return true, nil
}

// ErrNotARepo is what Sync says about a vault that is not under git.
var ErrNotARepo = errors.New("the notes directory is not a git repository")

// Sync is `dl sync`: commit whatever is pending, pull, push, and say what
// happened. Unlike the rest of the type it reports every failure, because
// syncing is what the user asked for.
func (s Syncer) Sync(out io.Writer) error {
	if !s.isRepo() {
		return fmt.Errorf("%w: %s (clone your notes repository there to sync it)", ErrNotARepo, s.Root)
	}
	committed, err := s.commit("dl sync")
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	if committed {
		fmt.Fprintln(out, "committed local changes")
	} else {
		fmt.Fprintln(out, "nothing to commit")
	}
	if !s.hasRemote() {
		fmt.Fprintln(out, "no remote configured; the notes stay on this machine")
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()
	fmt.Fprintln(out, "pulling…")
	if _, err := s.Git.Run(ctx, s.Root, "pull", "--rebase", "--autostash", "-q"); err != nil {
		return fmt.Errorf("pull: %w", err)
	}
	fmt.Fprintln(out, "pushing…")
	if _, err := s.Git.Run(ctx, s.Root, "push", "-q"); err != nil {
		return fmt.Errorf("push: %w", err)
	}
	fmt.Fprintln(out, "notes in sync")
	return nil
}
