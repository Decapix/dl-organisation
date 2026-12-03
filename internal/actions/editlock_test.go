package actions

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/editor"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// lockIsFree reports whether the store's write lock could be taken right now,
// without waiting. It is how a test observes what another shell would see
// while an editor is open.
func lockIsFree(t *testing.T, dir string) bool {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, slots.LockFileName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		unix.Flock(int(f.Fd()), unix.LOCK_UN)
		return true
	}
	if err != unix.EWOULDBLOCK {
		t.Fatalf("probe flock: %v", err)
	}
	return false
}

// seedSlot writes one slot to a session's store the way another shell would.
func seedSlot(t *testing.T, s *Session, sl slots.Slot) {
	t.Helper()
	st, err := slots.OpenForUpdate(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	st.Put(sl)
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	st.Close()
}

// sessionPage reads slot n's page through a fresh store, the way another
// shell would see it.
func sessionPage(t *testing.T, s *Session, n int) (page, text string) {
	t.Helper()
	st, err := slots.Open(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	page = st.PageOf(n)
	text, err = s.Notes.Read(page)
	if err != nil {
		t.Fatal(err)
	}
	return page, text
}

// The regression test for the hang: `dl 6 -e` in one shell blocked for as
// long as an editor opened from another dl stayed open, with no message,
// because the exclusive lock was taken before the editor ran and released
// only after it exited. The editor is interactive and may stay open for an
// hour; the lock must not be held while it is.
func TestEditRunsTheEditorWithoutTheLock(t *testing.T) {
	s := testSession(t)
	seedSlot(t, s, slots.Slot{Number: 6, Name: "proj", Path: "/tmp/x"})

	var freeWhileOpen bool
	s.Editor = &editor.Fake{FileHook: func(path string) error {
		freeWhileOpen = lockIsFree(t, s.Dir)
		return os.WriteFile(path, []byte("# proj\n\nafter\n"), 0o644)
	}}

	var out bytes.Buffer
	if err := s.Run(cli.Command{Action: cli.ActionEdit, Ref: "6"}, &out); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if !freeWhileOpen {
		t.Fatal("the store lock was held while the editor was open; every other dl would block")
	}
	if _, text := sessionPage(t, s, 6); !strings.Contains(text, "after") {
		t.Fatalf("page = %q after the edit, want the editor's text", text)
	}
	if !strings.Contains(out.String(), "slot 6 note saved") {
		t.Fatalf("output = %q", out.String())
	}
}

// `dl -s 6 -e` runs the same editor and had the same hang.
func TestSetWithEditRunsTheEditorWithoutTheLock(t *testing.T) {
	s := testSession(t)
	seedSlot(t, s, slots.Slot{Number: 6, Name: "proj", Path: "/tmp/x"})

	var freeWhileOpen bool
	s.Editor = &editor.Fake{FileHook: func(path string) error {
		freeWhileOpen = lockIsFree(t, s.Dir)
		return os.WriteFile(path, []byte("# proj\n\nafter\n"), 0o644)
	}}

	var out bytes.Buffer
	if err := s.Run(cli.Command{Action: cli.ActionSet, Ref: "6", Edit: true}, &out); err != nil {
		t.Fatalf("set -e: %v", err)
	}
	if !freeWhileOpen {
		t.Fatal("the store lock was held while the editor was open; every other dl would block")
	}
	st, _ := slots.Open(s.Dir)
	got, _ := st.Get(6)
	if got.Path != s.Cwd {
		t.Fatalf("slot 6 = %+v, want path %q", got, s.Cwd)
	}
	if _, text := sessionPage(t, s, 6); !strings.Contains(text, "after") {
		t.Fatalf("page = %q, want the editor's text", text)
	}
}

// The page is fixed in the slot before the editor opens, so renaming the
// slot from another shell meanwhile — which would otherwise change its
// default page — cannot leave the note just typed behind.
func TestEditFixesThePageBeforeTheEditorOpens(t *testing.T) {
	s := testSession(t)
	seedSlot(t, s, slots.Slot{Number: 6, Name: "proj", Path: "/tmp/x"})

	s.Editor = &editor.Fake{FileHook: func(path string) error {
		other := testSession(t)
		other.Dir, other.Notes = s.Dir, s.Notes
		cmd := cli.Command{Action: cli.ActionRename, Ref: "6", Name: "renamed"}
		if err := other.Run(cmd, &bytes.Buffer{}); err != nil {
			t.Fatalf("rename from another shell: %v", err)
		}
		return os.WriteFile(path, []byte("# proj\n\ntyped\n"), 0o644)
	}}
	if err := s.Run(cli.Command{Action: cli.ActionEdit, Ref: "6"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	page, text := sessionPage(t, s, 6)
	if page != "proj" || !strings.Contains(text, "typed") {
		t.Fatalf("slot 6 now reads page %q = %q, want page proj with the typed note", page, text)
	}
}

// A shell that has to wait for the lock says so on stderr. Before this, the
// wait was a frozen prompt with nothing on it.
func TestSessionSaysSoWhenWaitingForTheLock(t *testing.T) {
	s := testSession(t)
	holder, err := slots.OpenForUpdate(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		holder.Close()
	}()

	if err := s.Run(cli.Command{Action: cli.ActionSet, Ref: "1"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("set: %v", err)
	}
	if errb := s.Err.(*bytes.Buffer).String(); !strings.Contains(errb, "waiting") {
		t.Fatalf("stderr = %q, want a line saying dl is waiting for the lock", errb)
	}
}
