package slots

import (
	"fmt"
	"sort"
	"strings"
)

// MaxGroups is how many groups the store can hold: one per letter.
const MaxGroups = 26

// Group is a run of neighbouring slot numbers, From to To inclusive.
//
// A group is a stretch of the numbering rather than a label carried by each
// slot, so it can never be scattered: a slot that lands inside the run is in
// it, one that lands outside is not. Free numbers inside the run are allowed;
// the ends always sit on occupied slots, which Save enforces.
//
// Letter is not stored. Groups are lettered a, b, c from the top every time
// the store is read, so the letters always read in order down the list.
// Name and Note work as a slot's do: the name is a second way to address the
// group, the note is free text shown with it.
type Group struct {
	From   int    `json:"from"`
	To     int    `json:"to"`
	Name   string `json:"name,omitempty"`
	Note   string `json:"note,omitempty"`
	Letter string `json:"-"`
}

// DisplayName is the group's name, or its letter when it has none.
func (g Group) DisplayName() string {
	if g.Name != "" {
		return g.Name
	}
	return g.Letter
}

// HasNote reports whether the group carries a note worth showing.
func (g Group) HasNote() bool { return strings.TrimSpace(g.Note) != "" }

// Contains reports whether slot number n falls inside the group.
func (g Group) Contains(n int) bool { return n >= g.From && n <= g.To }

// IsGroupLetter reports whether ref has the shape of a group reference: one
// lowercase letter. Whether that group exists is the store's business.
func IsGroupLetter(ref string) bool {
	return len(ref) == 1 && ref[0] >= 'a' && ref[0] < 'a'+MaxGroups
}

// Groups returns every group in number order, lettered. It is computed
// against the slots as they are now, so a slot deleted a moment ago has
// already stopped being a group's end.
func (s *Store) Groups() []Group {
	return normalizeGroups(s.groups, s.data)
}

// GroupByLetter finds the group a letter names.
func (s *Store) GroupByLetter(letter string) (Group, bool) {
	for _, g := range s.Groups() {
		if g.Letter == letter {
			return g, true
		}
	}
	return Group{}, false
}

// GroupByName finds a group by its name, ignoring case.
func (s *Store) GroupByName(name string) (Group, bool) {
	for _, g := range s.Groups() {
		if g.Name != "" && strings.EqualFold(g.Name, name) {
			return g, true
		}
	}
	return Group{}, false
}

// ResolveGroup finds the group a reference names: its letter, or its name.
func (s *Store) ResolveGroup(ref string) (Group, bool) {
	if IsGroupLetter(ref) {
		if g, ok := s.GroupByLetter(ref); ok {
			return g, true
		}
	}
	return s.GroupByName(ref)
}

// UpdateGroup replaces the name and note of the group slot number n sits
// in, leaving its extent alone.
func (s *Store) UpdateGroup(n int, fn func(g *Group)) (Group, bool) {
	s.groups = s.Groups()
	for i := range s.groups {
		if s.groups[i].Contains(n) {
			fn(&s.groups[i])
			return s.groups[i], true
		}
	}
	return Group{}, false
}

// GroupOf finds the group slot number n sits in.
func (s *Store) GroupOf(n int) (Group, bool) {
	for _, g := range s.Groups() {
		if g.Contains(n) {
			return g, true
		}
	}
	return Group{}, false
}

// Members returns the occupied slots of a group, in number order.
func (s *Store) Members(g Group) []Slot {
	var out []Slot
	for _, sl := range s.All() {
		if g.Contains(sl.Number) {
			out = append(out, sl)
		}
	}
	return out
}

// AddGroup makes the slots from..to a group. Any group overlapping that
// stretch is replaced by the new one, which is how a group is grown, shrunk
// or merged: select the stretch you want and group it again. The new group
// inherits the name and note of the first group it replaces.
func (s *Store) AddGroup(from, to int) (Group, error) {
	if from > to {
		from, to = to, from
	}
	var kept []Group
	made := Group{From: from, To: to}
	inherited := false
	for _, g := range s.Groups() {
		if g.To < from || g.From > to {
			kept = append(kept, g)
			continue
		}
		if !inherited {
			made.Name, made.Note, inherited = g.Name, g.Note, true
		}
	}
	candidate := normalizeGroups(append(kept, made), s.data)
	found := false
	for _, g := range candidate {
		if g.From >= from && g.To <= to {
			made, found = g, true
		}
	}
	if !found {
		return Group{}, fmt.Errorf("slots %d to %d are all empty — nothing to group", from, to)
	}
	if len(candidate) > MaxGroups {
		return Group{}, fmt.Errorf("at most %d groups, one per letter", MaxGroups)
	}
	s.groups = candidate
	return made, nil
}

// Ungroup dissolves the group slot number n sits in. The slots stay where
// they are. It reports the group that was removed.
func (s *Store) Ungroup(n int) (Group, bool) {
	groups := s.Groups()
	for i, g := range groups {
		if g.Contains(n) {
			s.groups = append(groups[:i:i], groups[i+1:]...)
			return g, true
		}
	}
	return Group{}, false
}

// GroupMembership maps every grouped slot number to the index of its group.
//
// It is one half of how an action that renumbers slots keeps their groups:
// take the membership before, translate it to the new numbers, and hand it
// to RestoreGroups after.
func (s *Store) GroupMembership() map[int]int {
	m := map[int]int{}
	// Pin the canonical list, so the indices still mean the same groups
	// when RestoreGroups reads their names back.
	s.groups = s.Groups()
	for n := range s.data {
		for i, g := range s.groups {
			if g.Contains(n) {
				m[n] = i
			}
		}
	}
	return m
}

// RestoreGroups rebuilds the groups from a membership keyed by the slots'
// current numbers. Each group spans its lowest to its highest member; the
// caller is responsible for the members being neighbours.
func (s *Store) RestoreGroups(m map[int]int) {
	spans := map[int]*Group{}
	for n, id := range m {
		if _, ok := s.data[n]; !ok {
			continue
		}
		g, ok := spans[id]
		if !ok {
			spans[id] = &Group{From: n, To: n}
			if id >= 0 && id < len(s.groups) {
				spans[id].Name, spans[id].Note = s.groups[id].Name, s.groups[id].Note
			}
			continue
		}
		if n < g.From {
			g.From = n
		}
		if n > g.To {
			g.To = n
		}
	}
	groups := make([]Group, 0, len(spans))
	for _, g := range spans {
		groups = append(groups, *g)
	}
	s.groups = normalizeGroups(groups, s.data)
}

// normalizeGroups puts the groups in their canonical form: ends trimmed to
// occupied slots, groups with no slot left dropped, sorted, overlaps
// resolved in favour of the earlier group, and lettered from the top.
func normalizeGroups(groups []Group, data map[int]Slot) []Group {
	var out []Group
	for _, g := range groups {
		lo, hi := 0, 0
		for n := range data {
			if !g.Contains(n) {
				continue
			}
			if lo == 0 || n < lo {
				lo = n
			}
			if n > hi {
				hi = n
			}
		}
		if lo == 0 {
			continue
		}
		out = append(out, Group{From: lo, To: hi, Name: g.Name, Note: g.Note})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })

	kept := out[:0]
	for _, g := range out {
		if len(kept) > 0 && g.From <= kept[len(kept)-1].To {
			continue // a hand-edited file can overlap; the earlier one wins
		}
		kept = append(kept, g)
	}
	for i := range kept {
		kept[i].Letter = string(rune('a' + i))
	}
	return kept
}

// Glyphs drawn in the group column, shared by the listing, the completion
// menu and the browser so that a group looks the same everywhere.
const (
	GlyphGroupMiddle = "│"
	GlyphGroupEnd    = "└"
)

// GroupMark is what the group column shows for slot number n: the group's
// letter on its first slot, a line down through the middle, a corner on the
// last, and a blank outside any group.
func GroupMark(groups []Group, n int) string {
	for _, g := range groups {
		switch {
		case n == g.From:
			return g.Letter
		case n == g.To:
			return GlyphGroupEnd
		case g.Contains(n):
			return GlyphGroupMiddle
		}
	}
	return " "
}
