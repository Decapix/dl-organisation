// Command dl bookmarks directories in numbered slots and keeps a free-form
// note on each one.
//
// This file is wiring only: parse argv, build the environment, dispatch, and
// turn errors into exit codes. All behaviour lives in internal/actions so that
// the interactive browser can reuse it unchanged.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/Decapix/dl-organisation/internal/actions"
	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/editor"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/shellinit"
	"github.com/Decapix/dl-organisation/internal/slots"
	"github.com/Decapix/dl-organisation/internal/tui"
	"github.com/Decapix/dl-organisation/internal/upgrade"
)

// actions.Session must satisfy the browser's interface. The assertion lives
// here because neither package may import the other.
var _ tui.Session = (*actions.Session)(nil)

// version is overridden at build time with -ldflags "-X main.version=...".
// Left alone, it falls back to the module version "go install" records, so
// that --version and --upgrade can tell two builds apart.
var version = "dev"

func init() {
	if version != "dev" {
		return
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = bi.Main.Version
	}
}

// Exit codes. The shell wrapper propagates these, so `dl 7 && make` behaves.
const (
	exitOK      = 0
	exitFailure = 1 // a runtime failure: bad ref, dead path, store I/O
	exitUsage   = 2 // the command was typed wrong
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// run is main's body, extracted so the end-to-end test can call it directly.
func run(argv []string) int {
	cmd, err := cli.Parse(argv)
	if err != nil {
		var ue *cli.UsageError
		if errors.As(err, &ue) {
			fmt.Fprintf(os.Stderr, "dl: %s\n", ue.Msg)
			fmt.Fprintf(os.Stderr, "see: dl %s--help\n", helpPointer(ue.Action))
			return exitUsage
		}
		fmt.Fprintf(os.Stderr, "dl: %v\n", err)
		return exitUsage
	}

	// These answer without touching the store, so they keep working even
	// when the config directory is unreadable.
	switch cmd.Action {
	case cli.ActionHelp:
		fmt.Fprint(os.Stdout, cli.Help(cmd.HelpFor))
		return exitOK
	case cli.ActionVersion:
		fmt.Fprintf(os.Stdout, "dl %s\n", version)
		return exitOK
	case cli.ActionInit:
		script, err := shellinit.Script(cmd.Shell)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dl: %v\n", err)
			return exitFailure
		}
		fmt.Fprint(os.Stdout, script)
		return exitOK
	case cli.ActionUpgrade:
		if err := runUpgrade(); err != nil {
			fmt.Fprintf(os.Stderr, "dl: %v\n", err)
			return exitFailure
		}
		return exitOK
	}

	if err := runStoreCommand(cmd); err != nil {
		if !errors.Is(err, actions.ErrSilent) {
			fmt.Fprintf(os.Stderr, "dl: %v\n", err)
		}
		return exitFailure
	}
	return exitOK
}

// runUpgrade replaces the running binary with a fresh build of main.
func runUpgrade() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate the dl binary: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	plan, err := upgrade.NewPlan(exe, os.Environ(), exec.LookPath)
	if err != nil {
		return err
	}
	return upgrade.Run(plan, version, os.Stdout, os.Stderr)
}

// runStoreCommand builds a Session and dispatches through it.
func runStoreCommand(cmd cli.Command) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate the home directory: %w", err)
	}
	dir := slots.DefaultDir(os.Getenv, home)

	// One-time import of the legacy ~/.cdl layout. It is a no-op once the new
	// store exists, so calling it on every run costs a single stat.
	if n, err := slots.Migrate(home, dir); err != nil {
		fmt.Fprintf(os.Stderr, "dl: could not import ~/.cdl: %v\n", err)
	} else if n > 0 {
		fmt.Fprintf(os.Stderr, "dl: imported %d slot%s from ~/.cdl (kept as ~/.cdl.bak)\n",
			n, pluralS(n))
	}

	vault := notes.Vault{Root: notes.DefaultRoot(os.Getenv, home)}
	syncer := notes.Syncer{Root: vault.Root, Git: notes.OSGit{}}
	host := shortHostname()
	migratePages(dir, vault, syncer, host, home)

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("locate the current directory: %w", err)
	}

	session := &actions.Session{
		Dir:    dir,
		Home:   home,
		Cwd:    cwd,
		CDFile: os.Getenv("DL_CD_FILE"),
		Editor: editor.OS{},
		Now:    time.Now,
		Err:    os.Stderr,
		// Built on stdout so that lipgloss decides about colour from the
		// real terminal: a pipe or NO_COLOR gets plain text.
		Renderer: lipgloss.NewRenderer(os.Stdout),
		Notes:    vault,
		Sync:     syncer,
		Sessions: sessions.Source{
			Host: os.Getenv("DL_SESSIONS_HOST"),
			Self: host,
			Home: home,
			Run:  sessions.OSRunner{},
		},
		Opener: sessions.Opener{Cmd: os.Getenv("DL_OPEN_CMD"), Home: home},
	}

	// A bare `dl` opens the browser. It is not a store command, so it does
	// not go through session.Run: the browser drives the session itself, one
	// command at a time.
	if cmd.Action == cli.ActionTUI {
		return tui.Run(session, os.Stdout)
	}
	return session.Run(cmd, os.Stdout)
}

// migratePages moves the notes still stored inline in slots.json into the
// notes vault, the first time a version that has the vault runs. It is a
// single read of the store when there is nothing to move.
//
// It pulls first: if the other machine migrated already, its pages are
// then here, and this machine's notes for the same projects are added to
// them under a heading instead of clashing with them in git.
func migratePages(dir string, vault notes.Vault, syncer notes.Syncer, host, home string) {
	if !slots.NeedsPageMigration(dir) {
		return
	}
	if err := syncer.Pull(); err != nil {
		fmt.Fprintf(os.Stderr, "dl: %v\n", err)
	}
	imp := notes.Importer{Vault: vault, Host: host, Date: time.Now().Format("2006-01-02")}
	pages, err := slots.MigratePages(dir, imp)
	if len(pages) > 0 {
		fmt.Fprintf(os.Stderr, "dl: moved %d note%s into %s (the old store is kept as %s)\n",
			len(pages), pluralS(len(pages)), slots.ShortPath(vault.Root, home),
			slots.ShortPath(filepath.Join(dir, slots.PagesBackupName), home))
		if err := syncer.Commit("dl: import slot notes from " + host); err != nil {
			fmt.Fprintf(os.Stderr, "dl: %v\n", err)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "dl: could not move every note into the notes vault: %v\n", err)
	}
}

// shortHostname is this machine's name without its domain, as hostname -s
// prints it.
func shortHostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	short, _, _ := strings.Cut(h, ".")
	return short
}

// helpPointer renders the action name for the "see: dl ... --help" line.
// ActionTUI has no flag of its own, so a bare `dl --help` is the right pointer.
func helpPointer(a cli.Action) string {
	if a == cli.ActionTUI {
		return ""
	}
	return a.String() + " "
}

// pluralS returns the "s" for a count.
func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
