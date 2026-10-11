package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Two slots can be moved in a row without leaving the mode.
func TestOrganizeModeSurvivesSeveralMoves(t *testing.T) {
	f := &fakeSession{slots: fourInARow()}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('o'), space(), key('j'), space(), key('j'), space(), key('j'), space()} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if len(f.ran) != 2 {
		t.Fatalf("ran %v, want two moves", f.ran)
	}
	if m.mode != modeOrganize {
		t.Fatalf("mode = %v, want modeOrganize", m.mode)
	}
}

// v, move, g: the rows in between become a group, from the first row's
// number to the last one's.
func TestVThenGGroupsTheSelection(t *testing.T) {
	f := &fakeSession{slots: fourInARow()}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('j'), key('o'), key('v'), key('j'), key('j')} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if !strings.Contains(m.View(), "selecting 2–4") {
		t.Fatalf("the footer does not show the selection:\n%s", m.View())
	}
	next, _ := m.Update(key('g'))
	m = next.(Model)

	got := f.lastCommand()
	if got.Action != cli.ActionGroup || got.Ref != "2" || got.To != "4" {
		t.Fatalf("command = %+v, want group 2..4", got)
	}
	if m.selecting || m.mode != modeOrganize {
		t.Fatalf("selecting = %v, mode = %v after g", m.selecting, m.mode)
	}
}

// Outside a selection g keeps its old meaning.
func TestGWithoutASelectionGoesToTheTop(t *testing.T) {
	f := &fakeSession{slots: fourInARow()}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('G'), key('o'), key('g')} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if m.cursor != 0 || len(f.ran) != 0 {
		t.Fatalf("cursor = %d, ran %v; want the top and nothing run", m.cursor, f.ran)
	}
}

func TestUDissolvesTheGroupUnderTheCursor(t *testing.T) {
	f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 2, To: 3, Letter: "a"}}}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('o'), key('u')} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if len(f.ran) != 0 || m.status == "" {
		t.Fatalf("u outside a group ran %v, status %q", f.ran, m.status)
	}
	next, _ := m.Update(key('j'))
	next, _ = next.(Model).Update(key('u'))
	if got := f.lastCommand(); got.Action != cli.ActionUngroup || got.Ref != "2" {
		t.Fatalf("command = %+v, want ungroup 2", got)
	}
}

// A group gets its own line, left of its slots, then a line and a corner.
func TestGroupsAreDrawnAsATree(t *testing.T) {
	f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 1, To: 3, Letter: "a", Name: "work", Note: "client stuff"}}}
	m := modelOver(f, 100, 24)
	view := m.View()
	for _, want := range []string{"▸ a  work  — client stuff", "│ 1", "│ 2", "└ 3"} {
		if !strings.Contains(view, want) {
			t.Errorf("the list does not show %q:\n%s", want, view)
		}
	}
}

// In organize mode n names the group, and enter goes back to organize mode.
func TestNInOrganizeModeNamesTheGroup(t *testing.T) {
	f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 1, To: 2, Letter: "a"}}}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('o'), key('n'), key('w'), key('o'), special(tea.KeyEnter)} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	got := f.lastCommand()
	if got.Action != cli.ActionGroupName || got.Ref != "1" || got.Name != "wo" {
		t.Fatalf("command = %+v, want group name wo on slot 1", got)
	}
	if m.mode != modeOrganize {
		t.Fatalf("mode = %v, want back in modeOrganize", m.mode)
	}
}

func TestTheNotePaneShowsTheGroup(t *testing.T) {
	f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 1, To: 2, Letter: "a", Name: "work", Note: "client stuff"}}}
	m := modelOver(f, 100, 24)
	if v := m.View(); !strings.Contains(v, "work") || !strings.Contains(v, "client stuff") {
		t.Fatalf("the note pane does not show the group:\n%s", v)
	}
}

// d in organize mode, inside a group, asks which to delete and stays in
// organize mode afterwards.
func TestDInOrganizeModeChoosesSlotOrGroup(t *testing.T) {
	for _, tc := range []struct {
		answer rune
		want   cli.Action
	}{{'s', cli.ActionDelete}, {'g', cli.ActionUngroup}} {
		f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 1, To: 2, Letter: "a"}}}
		m := modelOver(f, 100, 24)
		for _, k := range []tea.Msg{key('o'), key('j'), key('j'), key('d'), key(tc.answer)} {
			next, _ := m.Update(k)
			m = next.(Model)
		}
		if got := f.lastCommand(); got.Action != tc.want || got.Ref != "2" {
			t.Errorf("answer %c ran %+v, want %v on 2", tc.answer, got, tc.want)
		}
		if m.mode != modeOrganize {
			t.Errorf("answer %c left mode = %v, want modeOrganize", tc.answer, m.mode)
		}
	}
}

// Outside a group it is a plain y/N, and anything else cancels.
func TestDInOrganizeModeOutsideAGroup(t *testing.T) {
	f := &fakeSession{slots: fourInARow()}
	m := modelOver(f, 100, 24)
	for _, k := range []tea.Msg{key('o'), key('d'), key('n')} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if len(f.ran) != 0 {
		t.Fatalf("n ran %v, want cancelled", f.ran)
	}
	for _, k := range []tea.Msg{key('d'), key('y')} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	if got := f.lastCommand(); got.Action != cli.ActionDelete || got.Ref != "1" || m.mode != modeOrganize {
		t.Fatalf("ran %+v, mode %v", got, m.mode)
	}
}

// On a group's own line, n and e work on the group from the plain list.
func TestHeaderRowNamesTheGroupFromTheList(t *testing.T) {
	f := &fakeSession{slots: fourInARow(), groups: []slots.Group{{From: 2, To: 3, Letter: "a"}}}
	m := modelOver(f, 100, 24)
	if !m.view[1].header() {
		t.Fatalf("row 1 is not the group header: %+v", m.view[1])
	}
	for _, k := range []tea.Msg{key('j'), key('n'), key('x'), key('y'), special(tea.KeyEnter)} {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	got := f.lastCommand()
	if got.Action != cli.ActionGroupName || got.Ref != "2" || got.Name != "xy" {
		t.Fatalf("command = %+v, want group name xy on 2", got)
	}
	if m.mode != modeList {
		t.Fatalf("mode = %v, want back in the list", m.mode)
	}
}
