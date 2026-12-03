package sessions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Decapix/dl-organisation/internal/proc"
)

// Runner runs a program and returns its standard output. Production code
// uses OSRunner; tests use a fake.
type Runner interface {
	Output(ctx context.Context, name string, args ...string) (string, error)
	// LookPath finds a program, the way exec.LookPath does.
	LookPath(name string) (string, error)
}

// OSRunner is the real Runner.
type OSRunner struct{}

// Output implements Runner.
func (OSRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	return proc.Output(ctx, "", name, args...)
}

// LookPath implements Runner.
func (OSRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// DefaultTimeout bounds one fetch. Going to the server over ssh is the slow
// case, and ssh gives up connecting after three seconds on its own.
const DefaultTimeout = 4 * time.Second

// remoteScript is claude-session's path on the server, relative to the home
// directory ssh lands in. It is spelled out because a non-interactive ssh
// command does not read the profile that puts ~/.local/bin on PATH.
const remoteScript = ".local/bin/claude-session"

// sshOptions make ssh fail fast instead of asking anything: a password
// prompt has nowhere to go, and a dead server should cost seconds, not the
// TCP timeout.
var sshOptions = []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=3"}

// Source is where the sessions are: this machine, or the one named by
// $DL_SESSIONS_HOST.
//
// The user works on the server and reaches it from the laptop, so on the
// laptop the sessions worth seeing are the server's. Setting
// DL_SESSIONS_HOST=fugax on both machines does the right thing on each: the
// laptop asks fugax over ssh, and fugax, seeing its own name, looks locally.
type Source struct {
	Host    string // $DL_SESSIONS_HOST
	Self    string // this machine's short host name
	Home    string // where ~/.local/bin is, for a claude-session not on PATH
	Run     Runner
	Timeout time.Duration // zero means DefaultTimeout
}

// remoteHost is the host to ssh to, or "" when the sessions are local.
func (s Source) remoteHost() string {
	h := strings.TrimSpace(s.Host)
	if h == "" {
		return ""
	}
	// Compare host names, not ssh destinations: "me@fugax" and
	// "fugax.lan" are fugax as far as this question goes.
	short := h
	if i := strings.LastIndexByte(short, '@'); i >= 0 {
		short = short[i+1:]
	}
	short, _, _ = strings.Cut(short, ".")
	if strings.EqualFold(short, s.Self) {
		return ""
	}
	return h
}

func (s Source) context() (context.Context, context.CancelFunc) {
	t := s.Timeout
	if t == 0 {
		t = DefaultTimeout
	}
	return context.WithTimeout(context.Background(), t)
}

// List fetches the sessions. It never returns an error on its own: a failure
// is in Listing.Err, so that the browser can say what went wrong where the
// sessions would have been.
func (s Source) List() Listing {
	ctx, cancel := s.context()
	defer cancel()

	if host := s.remoteHost(); host != "" {
		args := append(append([]string{}, sshOptions...), host, remoteScript+" ls --tsv")
		out, err := s.Run.Output(ctx, "ssh", args...)
		if err != nil {
			return Listing{Host: host, Err: fmt.Errorf("sessions: %s unreachable", host)}
		}
		return Listing{Host: host, Sessions: ParseTSV(out)}
	}

	var registry []Session
	if script := s.script(); script != "" {
		out, err := s.Run.Output(ctx, script, "ls", "--tsv")
		if err != nil {
			return Listing{Err: fmt.Errorf("sessions: claude-session ls failed: %v", err)}
		}
		registry = ParseTSV(out)
	}
	// Plain tmux sessions. tmux exits non-zero when no server is running,
	// which only means there are none.
	var plain []Session
	if _, err := s.Run.LookPath("tmux"); err == nil {
		out, err := s.Run.Output(ctx, "tmux", "list-sessions", "-F", "#{session_name}\t#{session_path}")
		if err == nil {
			plain = ParseTmux(out)
		}
	}
	return Listing{Sessions: Merge(registry, plain)}
}

// script finds claude-session on this machine: on PATH, or in ~/.local/bin,
// which a shell started by something other than a login may not have on it.
// It returns "" when there is none — the user simply has no registry.
func (s Source) script() string {
	if p, err := s.Run.LookPath("claude-session"); err == nil {
		return p
	}
	if s.Home == "" {
		return ""
	}
	p := filepath.Join(s.Home, remoteScript)
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		return p
	}
	return ""
}

// SetPage attaches a session to a page with `claude-session page`, on the
// machine the session lives on.
func (s Source) SetPage(name, page string) error {
	ctx, cancel := s.context()
	defer cancel()
	if host := s.remoteHost(); host != "" {
		remote := remoteScript + " page " + ShellQuote(name) + " " + ShellQuote(page)
		args := append(append([]string{}, sshOptions...), host, remote)
		if _, err := s.Run.Output(ctx, "ssh", args...); err != nil {
			return fmt.Errorf("could not reach %s: %v", host, err)
		}
		return nil
	}
	script := s.script()
	if script == "" {
		return errors.New("claude-session is not installed here")
	}
	_, err := s.Run.Output(ctx, script, "page", name, page)
	return err
}

// Opener opens a session in a new terminal window, leaving dl where it is.
type Opener struct {
	// Cmd is $DL_OPEN_CMD: a shell command in which %s stands for the
	// session name. Empty means the user's open-session script.
	Cmd  string
	Home string // where ~/.local/bin is
	// Start runs a command detached. Nil means proc.Start.
	Start func(name string, args ...string) error
	// LookPath finds a program. Nil means exec.LookPath.
	LookPath func(string) (string, error)
}

// Argv is the command Open runs for a session.
//
// $DL_OPEN_CMD goes through sh -c, with the name shell-quoted in place of
// %s (or appended, when there is no %s). Otherwise it is open-session, which
// opens a kitty window on the laptop wherever dl runs — the laptop itself,
// or the server, which asks the laptop over ssh.
func (o Opener) Argv(name string) []string {
	if strings.TrimSpace(o.Cmd) != "" {
		cmd := o.Cmd
		if strings.Contains(cmd, "%s") {
			cmd = strings.ReplaceAll(cmd, "%s", ShellQuote(name))
		} else {
			cmd += " " + ShellQuote(name)
		}
		return []string{"sh", "-c", cmd}
	}
	return []string{o.openSession(), name}
}

// openSession finds the open-session script: on PATH, else ~/.local/bin.
func (o Opener) openSession() string {
	look := o.LookPath
	if look == nil {
		look = exec.LookPath
	}
	if p, err := look("open-session"); err == nil {
		return p
	}
	if o.Home != "" {
		p := filepath.Join(o.Home, ".local", "bin", "open-session")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "open-session"
}

// Open starts the opener for a session and returns without waiting for it.
func (o Opener) Open(name string) error {
	argv := o.Argv(name)
	// openSession hands back the bare name when it found nothing; running
	// that would only fail the same way, less clearly.
	if argv[0] == "open-session" {
		return errors.New("open-session not found; install it or set DL_OPEN_CMD")
	}
	start := o.Start
	if start == nil {
		start = func(name string, args ...string) error { return proc.Start("", name, args...) }
	}
	if err := start(argv[0], argv[1:]...); err != nil {
		return fmt.Errorf("open %s: %v", name, err)
	}
	return nil
}
