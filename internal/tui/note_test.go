package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/slots"
)

func TestTheNotePaneFollowsTheCursor(t *testing.T) {
	m := newTestModel(&fakeSession{slots: threeSlots()})
	if !strings.Contains(m.note.View(), "first note") {
		t.Fatalf("note pane = %q, want slot 1's note", m.note.View())
	}

	next, _ := m.Update(key('G')) // slot 3
	m = next.(Model)
	if !strings.Contains(m.note.View(), "gamma note") {
		t.Fatalf("note pane = %q, want slot 3's note", m.note.View())
	}
}

// A slot without a note shows no text above its sessions — in particular
// not the previous slot's.
func TestTheNotePaneHasNoNoteForASlotWithoutOne(t *testing.T) {
	m := newTestModel(&fakeSession{slots: threeSlots()})
	next, _ := m.Update(key('j')) // slot 2, no note
	m = next.(Model)
	if got := strings.TrimSpace(m.note.View()); !strings.HasPrefix(got, "sessions") {
		t.Fatalf("note pane = %q, want the sessions heading first", got)
	}
}

// The page's title line is not repeated: the slot's name is already on the
// row the cursor is on.
func TestTheNotePaneShowsThePageWithoutItsTitle(t *testing.T) {
	f := &fakeSession{slots: threeSlots(), pages: map[int]notes.Page{
		1: {Path: "alpha", Text: "# alpha\n\nthe plan\n"},
	}}
	m := newTestModel(f)
	got := m.note.View()
	if !strings.Contains(got, "the plan") || strings.Contains(got, "# alpha") {
		t.Fatalf("note pane = %q, want the page's body without its title", got)
	}
}

func TestALongNoteScrolls(t *testing.T) {
	long := strings.Repeat("a line of the note\n", 80)
	m := newTestModel(&fakeSession{slots: []slots.Slot{
		{Number: 1, Name: "long", Path: "/home/u/x", Note: long},
	}})
	if m.note.AtBottom() {
		t.Fatal("an 80-line note fits on a 24-row screen? the viewport is not sized")
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	m = next.(Model)
	if m.note.YOffset == 0 {
		t.Fatal("ctrl-d did not scroll the note")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m = next.(Model)
	if m.note.YOffset != 0 {
		t.Fatalf("ctrl-u left the offset at %d, want back at 0", m.note.YOffset)
	}
}

// Moving to another slot resets the scroll, so you never read slot B's note
// starting halfway down because slot A's was long.
func TestMovingResetsTheScroll(t *testing.T) {
	long := strings.Repeat("line\n", 80)
	m := newTestModel(&fakeSession{slots: []slots.Slot{
		{Number: 1, Path: "/home/u/a", Note: long},
		{Number: 2, Path: "/home/u/b", Note: "short"},
	}})
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	next, _ = next.(Model).Update(key('j'))
	m = next.(Model)
	if m.note.YOffset != 0 {
		t.Fatalf("YOffset = %d after moving, want 0", m.note.YOffset)
	}
}
