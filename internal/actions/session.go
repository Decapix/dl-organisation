package actions

import (
	"errors"
	"io"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/editor"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// SessionOpener opens a Claude session in a new terminal window.
// sessions.Opener implements it.
type SessionOpener interface {
	Open(name string) error
}

// Session owns the store's lifecycle so that no caller has to.
//
// It opens the store for the duration of one command and closes it again. A
// one-shot CLI invocation could just as well hold it open, but the browser
// runs for minutes at a time, and an exclusive flock held across keystrokes
// would block every other shell. Both callers therefore go through the same
// type, and there is one place that decides when the lock is taken.
type Session struct {
	Dir  string // the store directory
	Home string // for shortening paths in output
	Cwd  string // what --set records

	// CDFile is $DL_CD_FILE: the file the shell wrapper reads to perform the
	// cd. Empty means the integration is not installed.
	CDFile string

	Editor   editor.Editor
	Now      func() time.Time
	Err      io.Writer          // warnings and hints
	Renderer *lipgloss.Renderer // colours the output; nil means plain

	Notes    notes.Vault   // where the slots' notes live
	Sync     NoteSync      // nil: the vault is not synced
	Sessions SessionSource // nil: no sessions
	Opener   SessionOpener // nil: sessions cannot be opened

	// pulled is set once the browser has pulled the vault at start-up.
	// The commands it then runs do not pull again: a jump from the
	// browser should not wait three seconds on a server it just asked.
	// Atomic because the browser pulls from a background goroutine.
	pulled atomic.Bool
}

// Slots reads the store without taking the write lock and returns every slot
// in number order. It re-reads each time, so a save made in another shell
// shows up on the next call.
func (s *Session) Slots() ([]slots.Slot, error) {
	store, err := slots.Open(s.Dir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.All(), nil
}

// Groups reads the store's groups the same way Slots reads its slots.
func (s *Session) Groups() ([]slots.Group, error) {
	store, err := slots.Open(s.Dir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.Groups(), nil
}

// Run executes one command, writing the action's output to out.
//
// The store is opened for update only when the action writes without first
// running the editor, so listing and jumping never wait behind a write in
// progress elsewhere. The two editor actions open it read-only and take the
// lock themselves, for the write alone: see update.
func (s *Session) Run(cmd cli.Command, out io.Writer) error {
	var (
		store *slots.Store
		err   error
	)
	if writesStore(cmd) {
		store, err = openForUpdate(s.Dir, s.Err)
	} else {
		store, err = slots.Open(s.Dir)
	}
	if err != nil {
		return err
	}
	defer store.Close()

	var sync NoteSync = s.Sync
	if sync != nil && s.pulled.Load() {
		sync = noPull{sync}
	}
	return Run(&Env{
		Store:    store,
		Out:      out,
		Err:      s.Err,
		Cwd:      s.Cwd,
		Home:     s.Home,
		CDFile:   s.CDFile,
		Editor:   s.Editor,
		Now:      s.Now,
		Renderer: s.Renderer,
		Notes:    s.Notes,
		Sync:     sync,
		Sessions: s.Sessions,
	}, cmd)
}

// noPull is a NoteSync whose Pull does nothing; see Session.pulled.
type noPull struct{ NoteSync }

func (noPull) Pull() error { return nil }

// Pages reads every slot's page from the vault, keyed by slot number. A page
// that cannot be read comes back empty rather than failing the lot.
func (s *Session) Pages() (map[int]notes.Page, error) {
	store, err := slots.Open(s.Dir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	out := map[int]notes.Page{}
	for n, page := range store.Pages() {
		p, _ := s.Notes.Load(page)
		out[n] = p
	}
	return out, nil
}

// SyncNotes pulls the vault, once, for the browser. Later commands run from
// the browser skip their own pull.
func (s *Session) SyncNotes() error {
	defer s.pulled.Store(true)
	if s.Sync == nil {
		return nil
	}
	return s.Sync.Pull()
}

// ListSessions fetches the Claude sessions. It can take seconds when they
// are on another machine; the browser calls it in the background.
func (s *Session) ListSessions() sessions.Listing {
	if s.Sessions == nil {
		return sessions.Listing{}
	}
	return s.Sessions.List()
}

// OpenSession opens a session in a new terminal window, without waiting.
func (s *Session) OpenSession(name string) error {
	if s.Opener == nil {
		return errors.New("no way to open a session is configured")
	}
	return s.Opener.Open(name)
}

// SetSessionPage files a session under another page of its project.
func (s *Session) SetSessionPage(name, page string) error {
	if s.Sessions == nil {
		return errors.New("sessions are not available")
	}
	return s.Sessions.SetPage(name, page)
}

// CurrentDir reports the directory --set would record. It exists so that
// Session satisfies the browser's interface; the browser cannot read the
// struct field because that would make it depend on the concrete type.
func (s *Session) CurrentDir() string { return s.Cwd }

// HomeDir reports the home directory, used to shorten paths for display.
func (s *Session) HomeDir() string { return s.Home }

// writesStore reports whether a command needs the write lock for its whole
// run. Commands that open the editor or write a page do not: they would hold
// it across an interactive session of any length, or a pull from the other
// machine, and take it themselves for the moment they need it.
func writesStore(cmd cli.Command) bool {
	switch cmd.Action {
	case cli.ActionSet:
		// With -m or -e, Set takes the lock for the slot's write alone:
		// the page is written after, with a pull and an editor that must
		// not hold up other shells.
		return !cmd.Edit && cmd.Note == ""
	case cli.ActionPage:
		return cmd.PageSet
	case cli.ActionReset, cli.ActionDelete, cli.ActionRename,
		cli.ActionCompact, cli.ActionMove,
		cli.ActionGroup, cli.ActionUngroup, cli.ActionGroupName:
		return true
	}
	return false
}
