package actions

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// fakeSync records what the actions ask of the vault's git.
type fakeSync struct {
	calls   []string
	pullErr error
}

func (f *fakeSync) Pull() error {
	f.calls = append(f.calls, "pull")
	return f.pullErr
}

func (f *fakeSync) Commit(message string) error {
	f.calls = append(f.calls, "commit "+message)
	return nil
}

func (f *fakeSync) Sync(out io.Writer) error {
	f.calls = append(f.calls, "sync")
	fmt.Fprintln(out, "notes in sync")
	return nil
}

// fakeSessions serves a fixed listing.
type fakeSessions struct {
	listing sessions.Listing
	setPage []string
}

func (f *fakeSessions) List() sessions.Listing { return f.listing }

func (f *fakeSessions) SetPage(name, page string) error {
	f.setPage = append(f.setPage, name+" -> "+page)
	return nil
}

func TestCDPrintsThePageAndItsSubPages(t *testing.T) {
	env, out, _ := testEnv(t)
	env.CDFile = filepath.Join(t.TempDir(), "cdfile")
	putWithNote(t, env, slots.Slot{Number: 7, Name: "total", Path: t.TempDir(), Note: "where I stopped"})
	env.Notes.Ensure("total/étape 1", "étape 1")

	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	want := "7 total\nwhere I stopped\n- [[étape 1]]\nsub-pages: étape 1\n"
	if out.String() != want {
		t.Fatalf("output =\n%q\nwant\n%q", out.String(), want)
	}
}

// The note may have been written on the other machine: pull before
// reading it. A pull that fails is a warning, not a failed jump.
func TestCDPullsFirstAndSurvivesAFailedPull(t *testing.T) {
	env, out, errb := testEnv(t)
	env.CDFile = filepath.Join(t.TempDir(), "cdfile")
	env.Sync = &fakeSync{pullErr: errors.New("notes: could not pull (timed out); showing the local copy")}
	putWithNote(t, env, slots.Slot{Number: 7, Name: "total", Path: t.TempDir(), Note: "local copy"})

	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "7"}); err != nil {
		t.Fatalf("a failed pull failed the jump: %v", err)
	}
	if !strings.Contains(out.String(), "local copy") {
		t.Fatalf("output = %q, want the local note", out.String())
	}
	if !strings.Contains(errb.String(), "could not pull") {
		t.Fatalf("stderr = %q, want the warning", errb.String())
	}
}

// A page holding only its title is not a note: nothing is printed for it.
func TestCDIgnoresATitleOnlyPage(t *testing.T) {
	env, out, _ := testEnv(t)
	env.CDFile = filepath.Join(t.TempDir(), "cdfile")
	env.Store.Put(slots.Slot{Number: 7, Name: "total", Path: t.TempDir()})
	env.Notes.Ensure("total", "total")

	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "" {
		t.Fatalf("output = %q, want nothing", out.String())
	}
}

func TestSeeLongPullsButTheShortListDoesNot(t *testing.T) {
	for _, long := range []bool{false, true} {
		env, _, _ := testEnv(t)
		sync := &fakeSync{}
		env.Sync = sync
		env.Store.Put(slots.Slot{Number: 1, Path: "/a"})
		if err := Run(env, cli.Command{Action: cli.ActionSee, Long: long}); err != nil {
			t.Fatal(err)
		}
		if pulled := len(sync.calls) > 0; pulled != long {
			t.Errorf("long=%v: pulled=%v", long, pulled)
		}
	}
}

func TestPagePrintsTheSlotsPage(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/w/scraper"})
	if err := Run(env, cli.Command{Action: cli.ActionPage, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "scraper\n" {
		t.Fatalf("output = %q", out.String())
	}
}

// Pointing a laptop slot and a server slot — or two slots — at one page is
// what --page is for.
func TestPageSetsAndShares(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 1, Name: "total", Path: "/a"})
	env.Store.Put(slots.Slot{Number: 7, Path: "/w/api"})

	cmd := cli.Command{Action: cli.ActionPage, Ref: "7", Page: " total / étape 2 ", PageSet: true}
	if err := Run(env, cmd); err != nil {
		t.Fatal(err)
	}
	if got, _ := env.Store.Get(7); got.Page != "total/étape 2" {
		t.Fatalf("Page = %q", got.Page)
	}

	out.Reset()
	cmd = cli.Command{Action: cli.ActionPage, Ref: "7", Page: "total", PageSet: true}
	if err := Run(env, cmd); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "shared with slot 1 (total)") {
		t.Fatalf("output = %q, want it to say the page is shared", out.String())
	}
}

func TestPageRefusesAPathOutOfTheVault(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/w/api"})
	cmd := cli.Command{Action: cli.ActionPage, Ref: "7", Page: "../etc", PageSet: true}
	if err := Run(env, cmd); err == nil {
		t.Fatal("a page outside the vault was accepted")
	}
}

func TestPageEmptyGoesBackToTheDefault(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/w/api", Page: "elsewhere"})
	cmd := cli.Command{Action: cli.ActionPage, Ref: "7", PageSet: true}
	if err := Run(env, cmd); err != nil {
		t.Fatal(err)
	}
	if got, _ := env.Store.Get(7); got.Page != "" {
		t.Fatalf("Page = %q, want empty", got.Page)
	}
	if !strings.Contains(out.String(), "default page: api") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestPageOf(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Cwd = "/srv"
	env.Store.Put(slots.Slot{Number: 1, Path: "/srv"})
	env.Store.Put(slots.Slot{Number: 2, Name: "total", Path: "/srv/total"})
	env.Store.Put(slots.Slot{Number: 3, Path: "/srv/total/api", Page: "total/étape 2"})

	cases := map[string]string{
		"/srv/total":            "total\n",
		"/srv/total/src/deeper": "total\n",
		"/srv/total/api/x":      "total/étape 2\n",
		"total/web":             "total\n", // relative to the current directory
		"/srv/other":            "srv\n",
	}
	for dir, want := range cases {
		var out bytes.Buffer
		env.Out = &out
		if err := Run(env, cli.Command{Action: cli.ActionPageOf, Dir: dir}); err != nil {
			t.Fatalf("--page-of %s: %v", dir, err)
		}
		if out.String() != want {
			t.Errorf("--page-of %s = %q, want %q", dir, out.String(), want)
		}
	}
}

// Outside every slot, --page-of prints nothing and fails quietly: its
// caller is a script, for which "no project" is a normal answer.
func TestPageOfOutsideEverySlotIsSilent(t *testing.T) {
	env, out, errb := testEnv(t)
	env.Store.Put(slots.Slot{Number: 1, Path: "/srv/total"})
	err := Run(env, cli.Command{Action: cli.ActionPageOf, Dir: "/elsewhere"})
	if !errors.Is(err, ErrSilent) {
		t.Fatalf("err = %v, want ErrSilent", err)
	}
	if out.Len()+errb.Len() != 0 {
		t.Fatalf("printed %q / %q, want nothing", out.String(), errb.String())
	}
}

func TestSyncRunsTheSyncer(t *testing.T) {
	env, out, _ := testEnv(t)
	sync := &fakeSync{}
	env.Sync = sync
	if err := Run(env, cli.Command{Action: cli.ActionSync}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sync.calls, []string{"sync"}) || !strings.Contains(out.String(), "in sync") {
		t.Fatalf("calls = %q, output = %q", sync.calls, out.String())
	}
}

func TestSessionsPrintsTheProjectGroupedBySubPage(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "total", Path: "/srv/total"})
	env.Notes.Ensure("total/étape 1", "étape 1")
	env.Notes.Ensure("total/étape 2", "étape 2")
	env.Sessions = &fakeSessions{listing: sessions.Listing{Host: "fugax", Sessions: []sessions.Session{
		{Name: "nightly", Running: true, Page: "total", Description: "fix the nightly build"},
		{Name: "step2", Page: "total/étape 2", Description: "rewrite the API client"},
		{Name: "deep", Page: "total/étape 2/tests"},
		{Name: "other", Running: true, Page: "other"},
	}}}

	if err := Run(env, cli.Command{Action: cli.ActionSessions, Ref: "total"}); err != nil {
		t.Fatal(err)
	}
	want := "total — sessions on fugax\n" +
		"  ● nightly  fix the nightly build\n" +
		"étape 1\n" +
		"  (no session)\n" +
		"étape 2\n" +
		"  ○ step2    rewrite the API client\n" +
		"  ○ deep     [tests]\n"
	if out.String() != want {
		t.Fatalf("output =\n%s\nwant\n%s", out.String(), want)
	}
}

func TestSessionsReportsAnUnreachableHost(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "total", Path: "/srv/total"})
	env.Sessions = &fakeSessions{listing: sessions.Listing{
		Host: "fugax", Err: errors.New("sessions: fugax unreachable"),
	}}
	err := Run(env, cli.Command{Action: cli.ActionSessions, Ref: "total"})
	if err == nil || err.Error() != "sessions: fugax unreachable" {
		t.Fatalf("err = %v", err)
	}
}

// The browser pulls once at start; commands it runs afterwards do not pull
// again, so a jump does not wait on the server a second time.
func TestSessionSkipsThePullOnceTheBrowserPulled(t *testing.T) {
	s := testSession(t)
	sync := &fakeSync{}
	s.Sync = sync
	seedSlot(t, s, slots.Slot{Number: 1, Name: "a", Path: "/a"})

	if err := s.Run(cli.Command{Action: cli.ActionAbout, Ref: "1"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncNotes(); err != nil {
		t.Fatal(err)
	}
	if err := s.Run(cli.Command{Action: cli.ActionAbout, Ref: "1"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"pull", "pull"}; !reflect.DeepEqual(sync.calls, want) {
		t.Fatalf("calls = %q, want one pull from about and one from SyncNotes", sync.calls)
	}
}

func TestSessionPagesReadsEverySlotsPage(t *testing.T) {
	s := testSession(t)
	seedSlot(t, s, slots.Slot{Number: 1, Name: "a", Path: "/a"})
	seedSlot(t, s, slots.Slot{Number: 2, Name: "b", Path: "/b"})
	s.Notes.Append("a", "a", "note of a")

	pages, err := s.Pages()
	if err != nil {
		t.Fatal(err)
	}
	if !pages[1].HasNote() || pages[2].HasNote() || pages[2].Path != "b" {
		t.Fatalf("Pages() = %+v", pages)
	}
}
