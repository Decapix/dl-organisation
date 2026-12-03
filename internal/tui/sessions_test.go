package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// projectSession is the fixture of this file: slot 1 is the "total" project
// with two steps, slot 2 an unrelated one; four sessions, three of them
// total's.
func projectSession() *fakeSession {
	return &fakeSession{
		slots: []slots.Slot{
			{Number: 1, Name: "total", Path: "/srv/total"},
			{Number: 2, Name: "other", Path: "/srv/other"},
		},
		pages: map[int]notes.Page{
			1: {Path: "total", Text: "# total\n\nthe plan\n", SubPages: []string{"étape 1", "étape 2"}},
			2: {Path: "other"},
		},
		listing: sessions.Listing{Host: "fugax", Sessions: []sessions.Session{
			{Name: "nightly", Running: true, Page: "total", Description: "fix the nightly build"},
			{Name: "step2", Page: "total/étape 2", Description: "rewrite the API client"},
			{Name: "step2b", Running: true, Page: "total/étape 2"},
			{Name: "elsewhere", Running: true, Page: "other"},
		}},
	}
}

// withSessions is a test model that has received its listing.
func withSessions(f *fakeSession) Model {
	m := newTestModel(f)
	next, _ := m.Update(sessionsMsg{listing: f.ListSessions()})
	return next.(Model)
}

// press feeds keys to the model and returns it with the last command.
func press(m Model, keys ...tea.KeyMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		next, cmd = m.Update(k)
		m = next.(Model)
	}
	return m, cmd
}

// The browser opens at once and fetches the slow things — the pull and the
// session list — in the background.
func TestInitPullsTheNotesAndListsTheSessionsInTheBackground(t *testing.T) {
	f := projectSession()
	cmd := New(f).Init()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("Init() = %T, want a batch", cmd())
	}
	var kinds []string
	for _, c := range batch {
		kinds = append(kinds, fmt.Sprintf("%T", c()))
	}
	got := strings.Join(kinds, " ")
	for _, want := range []string{"reloadMsg", "notesSyncedMsg", "sessionsMsg"} {
		if !strings.Contains(got, want) {
			t.Errorf("Init runs %s, missing %s", got, want)
		}
	}
	if f.synced != 1 {
		t.Errorf("SyncNotes called %d times, want 1", f.synced)
	}
}

// Once the pull is over the pages are re-read; a failed pull says so.
func TestAFinishedPullReloads(t *testing.T) {
	m := newTestModel(projectSession())
	next, cmd := m.Update(notesSyncedMsg{err: errors.New("notes: could not pull (timed out); showing the local copy")})
	if cmd == nil {
		t.Fatal("no reload after the pull")
	}
	if _, ok := cmd().(reloadMsg); !ok {
		t.Fatalf("after the pull: %T, want a reload", cmd())
	}
	if !strings.Contains(next.(Model).status, "local copy") {
		t.Fatalf("status = %q, want the pull warning", next.(Model).status)
	}
}

func TestThePaneSaysTheSessionsAreLoading(t *testing.T) {
	m := newTestModel(projectSession())
	if got := m.note.View(); !strings.Contains(got, "loading") {
		t.Fatalf("pane = %q, want a loading line", got)
	}
}

// Under the note: the project's sessions, then every step — with its
// sessions, or a dash when nobody is on it.
func TestThePaneListsTheSessionsByStep(t *testing.T) {
	m := withSessions(projectSession())
	got := m.note.View()
	order := []string{"the plan", "sessions on fugax", "● nightly", "fix the nightly build",
		"étape 1", "—", "étape 2", "● step2b", "○ step2", "rewrite the API client"}
	at := 0
	for _, want := range order {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("pane is missing %q after position %d:\n%s", want, at, got)
		}
		at += i + len(want)
	}
	if strings.Contains(got, "elsewhere") {
		t.Fatalf("another project's session is listed:\n%s", got)
	}
}

func TestThePaneSaysWhenTheServerIsUnreachable(t *testing.T) {
	f := projectSession()
	f.listing = sessions.Listing{Host: "fugax", Err: errors.New("sessions: fugax unreachable")}
	m := withSessions(f)
	if got := m.note.View(); !strings.Contains(got, "fugax unreachable") {
		t.Fatalf("pane = %q", got)
	}
	m, _ = press(m, key('s'))
	if m.mode != modeList || !strings.Contains(m.status, "unreachable") {
		t.Fatalf("s with no listing: mode %v, status %q", m.mode, m.status)
	}
}

// s moves into the sessions, ↑↓ pick one, enter opens it and the browser
// stays where it is; esc goes back to the slots.
func TestSessionsFocusPicksAndOpens(t *testing.T) {
	f := projectSession()
	m := withSessions(f)

	m, _ = press(m, key('s'))
	if m.mode != modeSessions {
		t.Fatalf("mode = %v after s, want modeSessions", m.mode)
	}
	if !strings.Contains(m.note.View(), "▸ ● nightly") {
		t.Fatalf("the first session is not selected:\n%s", m.note.View())
	}

	m, _ = press(m, key('j'), key('j'), key('j')) // past the end stays on the last
	if s, _ := m.selectedSession(); s.Name != "step2" {
		t.Fatalf("selected %q after three downs, want step2 (the last)", s.Name)
	}
	m, _ = press(m, key('k'))
	if s, _ := m.selectedSession(); s.Name != "step2b" {
		t.Fatalf("selected %q after up, want step2b", s.Name)
	}

	m, cmd := press(m, special(tea.KeyEnter))
	if cmd != nil {
		t.Fatalf("enter returned a command (%T); the browser must stay open", cmd())
	}
	if len(f.opened) != 1 || f.opened[0] != "step2b" {
		t.Fatalf("opened %q, want step2b", f.opened)
	}
	if !strings.Contains(m.status, "opening step2b") {
		t.Fatalf("status = %q", m.status)
	}

	m, _ = press(m, special(tea.KeyEsc))
	if m.mode != modeList {
		t.Fatalf("mode = %v after esc, want modeList", m.mode)
	}
	if strings.Contains(m.note.View(), "▸") {
		t.Fatalf("a session still looks selected after leaving:\n%s", m.note.View())
	}
	// The list keys work again.
	m, _ = press(m, key('j'))
	if m.cursor != 1 {
		t.Fatalf("cursor = %d after j back in the list, want 1", m.cursor)
	}
}

func TestTabAlsoMovesIntoTheSessions(t *testing.T) {
	m := withSessions(projectSession())
	m, _ = press(m, special(tea.KeyTab))
	if m.mode != modeSessions {
		t.Fatalf("mode = %v after tab", m.mode)
	}
	m, _ = press(m, special(tea.KeyTab))
	if m.mode != modeList {
		t.Fatalf("mode = %v after a second tab, want back in the list", m.mode)
	}
}

func TestOpeningFailureIsReported(t *testing.T) {
	f := projectSession()
	f.openErr = errors.New("open-session not found; install it or set DL_OPEN_CMD")
	m := withSessions(f)
	m, _ = press(m, key('s'), special(tea.KeyEnter))
	if !strings.Contains(m.status, "DL_OPEN_CMD") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestSWithoutSessionsStaysInTheList(t *testing.T) {
	m := withSessions(projectSession())
	m, _ = press(m, key('j'), key('s')) // slot 2: "other" has one session…
	if m.mode != modeSessions {
		t.Fatalf("slot 2 has a session; mode = %v", m.mode)
	}

	f := projectSession()
	f.listing.Sessions = nil
	m = withSessions(f)
	m, _ = press(m, key('s'))
	if m.mode != modeList || !strings.Contains(m.status, "no session") {
		t.Fatalf("mode %v, status %q; want to stay in the list and say why", m.mode, m.status)
	}
}

// Below 60 columns there is no pane to show the sessions in.
func TestSessionsNeedThePane(t *testing.T) {
	m := withSessions(projectSession())
	next, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 24})
	m, _ = press(next.(Model), key('s'))
	if m.mode != modeList || !strings.Contains(m.status, "narrow") {
		t.Fatalf("mode %v, status %q", m.mode, m.status)
	}
}

// p moves a session to another step: the choices are the project's page and
// its steps, starting on the session's own; enter runs claude-session page in
// the background, then refreshes the list.
func TestPMovesASessionToAnotherStep(t *testing.T) {
	f := projectSession()
	m := withSessions(f)
	m, _ = press(m, key('s'), key('j')) // step2b, on étape 2

	m, _ = press(m, key('p'))
	if m.mode != modePickPage {
		t.Fatalf("mode = %v after p", m.mode)
	}
	want := []string{"total", "total/étape 1", "total/étape 2"}
	if strings.Join(m.pickPages, "|") != strings.Join(want, "|") || m.pickIdx != 2 {
		t.Fatalf("pick = %q at %d, want %q at 2", m.pickPages, m.pickIdx, want)
	}
	if !strings.Contains(m.View(), "move step2b to ‹ total/étape 2 ›") {
		t.Fatalf("footer does not show the choice:\n%s", m.View())
	}

	m, _ = press(m, special(tea.KeyLeft))
	m, cmd := press(m, special(tea.KeyEnter))
	if m.mode != modeSessions || cmd == nil {
		t.Fatalf("mode %v, cmd %v after enter", m.mode, cmd)
	}
	msg := cmd()
	if len(f.moved) != 1 || f.moved[0] != "step2b -> total/étape 1" {
		t.Fatalf("moved %q", f.moved)
	}
	next, cmd := m.Update(msg)
	if !strings.Contains(next.(Model).status, "step2b is now on total/étape 1") {
		t.Fatalf("status = %q", next.(Model).status)
	}
	if _, ok := cmd().(sessionsMsg); !ok {
		t.Fatal("the sessions are not refetched after a move")
	}
}

func TestPEscCancels(t *testing.T) {
	f := projectSession()
	m := withSessions(f)
	m, _ = press(m, key('s'), key('p'), special(tea.KeyEsc))
	if m.mode != modeSessions || len(f.moved) != 0 {
		t.Fatalf("mode %v, moved %q", m.mode, f.moved)
	}
}

// R fetches the sessions again and pulls the notes, from the list and from
// the sessions.
func TestRRefreshes(t *testing.T) {
	for _, keys := range [][]tea.KeyMsg{{key('R')}, {key('s'), key('R')}} {
		f := projectSession()
		m := withSessions(f)
		m, cmd := press(m, keys...)
		if cmd == nil || !strings.Contains(m.status, "refreshing") {
			t.Fatalf("R: cmd %v, status %q", cmd, m.status)
		}
		batch := cmd().(tea.BatchMsg)
		for _, c := range batch {
			c()
		}
		if f.synced != 1 {
			t.Fatalf("R pulled %d times, want 1", f.synced)
		}
	}
}

func TestTheSessionsFooterKeepsItsHeight(t *testing.T) {
	m := withSessions(projectSession())
	before := lineCount(m.View())
	m, _ = press(m, key('s'))
	got := m.View()
	if lineCount(got) != before {
		t.Fatalf("the view is %d lines in the sessions, %d in the list", lineCount(got), before)
	}
	if !strings.Contains(got, "esc back") {
		t.Fatalf("the footer does not say how to get out:\n%s", got)
	}
}

// With more sessions than the pane is tall, moving down scrolls the pane so
// the selected one stays on screen.
func TestThePaneFollowsTheSelectedSession(t *testing.T) {
	f := projectSession()
	f.listing.Sessions = nil
	for i := 0; i < 40; i++ {
		f.listing.Sessions = append(f.listing.Sessions,
			sessions.Session{Name: fmt.Sprintf("s%02d", i), Page: "total"})
	}
	m := withSessions(f)
	m, _ = press(m, key('s'))
	for i := 0; i < 39; i++ {
		m, _ = press(m, key('j'))
	}
	if !strings.Contains(m.note.View(), "▸ ○ s39") {
		t.Fatalf("the last session is not on screen:\n%s", m.note.View())
	}
	for i := 0; i < 39; i++ {
		m, _ = press(m, key('k'))
	}
	if !strings.Contains(m.note.View(), "▸ ○ s00") {
		t.Fatalf("the first session is not on screen after coming back up:\n%s", m.note.View())
	}
}

// The / filter searches the page text.
func TestTheFilterSearchesThePage(t *testing.T) {
	m := withSessions(projectSession())
	m = typeString(func() Model { m, _ := press(m, key('/')); return m }(), "plan")
	if m.slotCount() != 1 || m.selected() == nil || m.selected().Name != "total" {
		t.Fatalf("filtering on the page's text left %d slots", m.slotCount())
	}
}
