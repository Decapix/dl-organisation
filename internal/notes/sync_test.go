package notes

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fakeGit records every call and answers from a table keyed by the first
// argument ("status", "pull"...).
type fakeGit struct {
	out     map[string]string
	err     map[string]error
	ran     []string // "status --porcelain", "add -A"...
	started []string // what Start was asked to run in the background
	// block, when set, makes pull wait for the context to expire, as a pull
	// to an unreachable machine does.
	block bool
}

func (g *fakeGit) Run(ctx context.Context, dir string, args ...string) (string, error) {
	g.ran = append(g.ran, strings.Join(args, " "))
	if g.block && args[0] == "pull" {
		<-ctx.Done()
		return "", errors.New("git timed out")
	}
	return g.out[args[0]], g.err[args[0]]
}

func (g *fakeGit) Start(dir string, args ...string) error {
	g.started = append(g.started, strings.Join(args, " "))
	return nil
}

// repoSyncer is a Syncer over a directory that looks like a git work tree,
// with a remote.
func repoSyncer(t *testing.T, g *fakeGit) Syncer {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if g.out == nil {
		g.out = map[string]string{}
	}
	if _, ok := g.out["remote"]; !ok {
		g.out["remote"] = "origin\n"
	}
	return Syncer{Root: root, Git: g}
}

func TestPullDoesNothingOutsideARepository(t *testing.T) {
	g := &fakeGit{}
	s := Syncer{Root: t.TempDir(), Git: g}
	if err := s.Pull(); err != nil {
		t.Fatal(err)
	}
	if len(g.ran) != 0 {
		t.Fatalf("git ran %q in a plain directory", g.ran)
	}
}

func TestPullDoesNothingWithoutARemote(t *testing.T) {
	g := &fakeGit{out: map[string]string{"remote": ""}}
	s := repoSyncer(t, g)
	if err := s.Pull(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"remote"}; !reflect.DeepEqual(g.ran, want) {
		t.Fatalf("ran %q, want only %q", g.ran, want)
	}
}

func TestPullRebasesWithAutostash(t *testing.T) {
	g := &fakeGit{out: map[string]string{"rev-list": "0\n"}}
	s := repoSyncer(t, g)
	if err := s.Pull(); err != nil {
		t.Fatal(err)
	}
	want := []string{"remote", "pull --rebase --autostash -q", "rev-list --count @{u}..HEAD"}
	if !reflect.DeepEqual(g.ran, want) {
		t.Fatalf("ran %q, want %q", g.ran, want)
	}
	if len(g.started) != 0 {
		t.Fatalf("pushed %q with nothing to push", g.started)
	}
}

// A push that failed earlier, while the other machine was unreachable, is
// retried once a pull shows the remote is back.
func TestPullPushesWhatAnEarlierPushLeftBehind(t *testing.T) {
	g := &fakeGit{out: map[string]string{"rev-list": "2\n"}}
	s := repoSyncer(t, g)
	if err := s.Pull(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"push -q"}; !reflect.DeepEqual(g.started, want) {
		t.Fatalf("started %q, want %q", g.started, want)
	}
}

// The other machine is off: the pull gives up at its deadline and says so,
// and the caller carries on with the local copy.
func TestPullGivesUpAtItsDeadline(t *testing.T) {
	g := &fakeGit{block: true}
	s := repoSyncer(t, g)
	s.PullTimeout = 50 * time.Millisecond

	start := time.Now()
	err := s.Pull()
	if err == nil || !strings.Contains(err.Error(), "local copy") {
		t.Fatalf("err = %v, want a warning about the local copy", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("Pull took %v, the deadline did not hold", took)
	}
}

func TestCommitStagesEverythingAndPushesInTheBackground(t *testing.T) {
	g := &fakeGit{out: map[string]string{"status": " M total/note.md\n?? agent/note.md\n"}}
	s := repoSyncer(t, g)
	if err := s.Commit("dl: total"); err != nil {
		t.Fatal(err)
	}
	want := []string{"status --porcelain", "add -A", "commit -q -m dl: total", "remote"}
	if !reflect.DeepEqual(g.ran, want) {
		t.Fatalf("ran %q, want %q", g.ran, want)
	}
	if want := []string{"push -q"}; !reflect.DeepEqual(g.started, want) {
		t.Fatalf("started %q, want %q", g.started, want)
	}
}

func TestCommitWithNothingChangedDoesNothing(t *testing.T) {
	g := &fakeGit{}
	s := repoSyncer(t, g)
	if err := s.Commit("dl: total"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"status --porcelain"}; !reflect.DeepEqual(g.ran, want) {
		t.Fatalf("ran %q, want %q", g.ran, want)
	}
	if len(g.started) != 0 {
		t.Fatalf("pushed %q with nothing committed", g.started)
	}
}

func TestCommitWithoutARemoteDoesNotPush(t *testing.T) {
	g := &fakeGit{out: map[string]string{"status": " M x\n", "remote": ""}}
	s := repoSyncer(t, g)
	if err := s.Commit("dl: x"); err != nil {
		t.Fatal(err)
	}
	if len(g.started) != 0 {
		t.Fatalf("pushed %q with no remote", g.started)
	}
}

func TestCommitReportsAFailedCommit(t *testing.T) {
	g := &fakeGit{
		out: map[string]string{"status": " M x\n"},
		err: map[string]error{"commit": errors.New("please tell me who you are")},
	}
	s := repoSyncer(t, g)
	if err := s.Commit("dl: x"); err == nil || !strings.Contains(err.Error(), "who you are") {
		t.Fatalf("err = %v, want the commit failure", err)
	}
}

func TestSyncCommitsPullsAndPushes(t *testing.T) {
	g := &fakeGit{out: map[string]string{"status": "?? agent/note.md\n"}}
	s := repoSyncer(t, g)
	var out bytes.Buffer
	if err := s.Sync(&out); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"status --porcelain", "add -A", "commit -q -m dl sync",
		"remote", "pull --rebase --autostash -q", "push -q",
	}
	if !reflect.DeepEqual(g.ran, want) {
		t.Fatalf("ran %q, want %q", g.ran, want)
	}
	if !strings.Contains(out.String(), "in sync") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestSyncReportsAFailedPull(t *testing.T) {
	g := &fakeGit{err: map[string]error{"pull": errors.New("could not resolve host")}}
	s := repoSyncer(t, g)
	if err := s.Sync(&bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "resolve host") {
		t.Fatalf("err = %v, want the pull failure", err)
	}
}

func TestSyncOutsideARepositoryIsAnError(t *testing.T) {
	s := Syncer{Root: t.TempDir(), Git: &fakeGit{}}
	if err := s.Sync(&bytes.Buffer{}); !errors.Is(err, ErrNotARepo) {
		t.Fatalf("err = %v, want ErrNotARepo", err)
	}
}

// TestRealGitRoundTrip runs the whole loop against real repositories: a bare
// one standing in for ~/notes.git on the server, and two clones standing in
// for the laptop and the server's own checkout.
func TestRealGitRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	base := t.TempDir()
	bare := filepath.Join(base, "notes.git")
	laptop := filepath.Join(base, "laptop")
	server := filepath.Join(base, "server")

	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(base, "init", "-q", "--bare", "-b", "main", bare)
	git(base, "clone", "-q", bare, laptop)
	git(base, "clone", "-q", bare, server)
	for _, dir := range []string{laptop, server} {
		git(dir, "config", "user.name", "t")
		git(dir, "config", "user.email", "t@t")
		git(dir, "config", "commit.gpgsign", "false")
		git(dir, "checkout", "-q", "-b", "main")
	}
	// The first push has to create the branch; after that the clones track it.
	write(t, Vault{Root: laptop}, "", "# Notes\n")
	git(laptop, "add", "-A")
	git(laptop, "commit", "-q", "-m", "init")
	git(laptop, "push", "-q", "-u", "origin", "main")
	git(server, "pull", "-q", "origin", "main")
	git(server, "branch", "-q", "--set-upstream-to=origin/main")

	// The laptop writes a page; `dl sync` there publishes it.
	lv := Vault{Root: laptop}
	if err := lv.Append("total", "total", "written on the laptop"); err != nil {
		t.Fatal(err)
	}
	ls := Syncer{Root: laptop, Git: OSGit{}, PullTimeout: 10 * time.Second}
	var out bytes.Buffer
	if err := ls.Sync(&out); err != nil {
		t.Fatalf("laptop sync: %v\n%s", err, out.String())
	}

	// The server pulls before showing it.
	ss := Syncer{Root: server, Git: OSGit{}, PullTimeout: 10 * time.Second}
	if err := ss.Pull(); err != nil {
		t.Fatalf("server pull: %v", err)
	}
	text, _ := Vault{Root: server}.Read("total")
	if !strings.Contains(text, "written on the laptop") {
		t.Fatalf("server's page = %q, want the laptop's line", text)
	}

	// An agent edits on the server without committing; the next pull on
	// the server still works (autostash) and Commit picks the edit up.
	write(t, Vault{Root: server}, "total/agent", "# agent\n\nfrom an agent\n")
	if err := ss.Pull(); err != nil {
		t.Fatalf("pull over a dirty tree: %v", err)
	}
	if err := ss.Commit("dl: total"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	// The push runs in the background; wait for it to reach the bare repo.
	deadline := time.Now().Add(10 * time.Second)
	for {
		cmd := exec.Command("git", "--git-dir", bare, "log", "--oneline", "main")
		log, _ := cmd.Output()
		if strings.Contains(string(log), "dl: total") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the background push never arrived; bare log:\n%s", log)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := ls.Pull(); err != nil {
		t.Fatalf("laptop pull: %v", err)
	}
	if text, _ := lv.Read("total/agent"); !strings.Contains(text, "from an agent") {
		t.Fatalf("the agent's page did not reach the laptop: %q", text)
	}
}
