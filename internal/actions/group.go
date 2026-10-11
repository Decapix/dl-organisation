package actions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// MakeGroup groups the slots from cmd.Ref to cmd.To. Only the browser issues
// it; see cli.ActionGroup.
func MakeGroup(env *Env, cmd cli.Command) error {
	from, ok1 := slots.ParseSlotNumber(cmd.Ref)
	to, ok2 := slots.ParseSlotNumber(cmd.To)
	if !ok1 || !ok2 {
		return fmt.Errorf("a group runs between two slot numbers")
	}
	g, err := env.Store.AddGroup(from, to)
	if err != nil {
		return err
	}
	if err := saveChanges(env); err != nil {
		return err
	}
	// The letter is re-read after saving: making a group above this one
	// shifts every letter below it.
	g, _ = env.Store.GroupOf(g.From)
	fmt.Fprintf(env.Out, "group %s: slots %d to %d\n", g.Letter, g.From, g.To)
	return nil
}

// Ungroup dissolves the group slot cmd.Ref sits in. The slots stay put.
func Ungroup(env *Env, cmd cli.Command) error {
	n, ok := slots.ParseSlotNumber(cmd.Ref)
	if !ok {
		return fmt.Errorf("%q is not a slot number", cmd.Ref)
	}
	g, ok := env.Store.Ungroup(n)
	if !ok {
		return fmt.Errorf("slot %d is not in a group", n)
	}
	if err := saveChanges(env); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "group %s dissolved, slots %d to %d kept\n", g.Letter, g.From, g.To)
	return nil
}

// printGroupInfo is the group's heading as `dl 7` prints it on arrival: its
// letter and name, then its description.
func printGroupInfo(env *Env, g slots.Group) {
	if g.Name != "" {
		fmt.Fprintf(env.Out, "group %s  %s\n", g.Letter, g.Name)
	} else {
		fmt.Fprintf(env.Out, "group %s\n", g.Letter)
	}
	if g.HasNote() {
		fmt.Fprintln(env.Out, strings.TrimRight(g.Note, "\n"))
	}
}

// listGroup is what `dl a` prints: one line per slot in the group, then the
// group's note when it has one.
func listGroup(env *Env, g slots.Group) error {
	members := env.Store.Members(g)
	width := 2
	for _, sl := range members {
		if w := len(strconv.Itoa(sl.Number)); w > width {
			width = w
		}
	}
	// A named group says so first; an unnamed one is just its list, which
	// is what the letter you typed already told you.
	if g.Name != "" {
		fmt.Fprintf(env.Out, "%s  %s\n", g.Letter, g.Name)
	}
	for _, sl := range members {
		fmt.Fprintf(env.Out, "%-*d  -- %s\n", width, sl.Number, sl.DisplayName())
	}
	if g.HasNote() {
		fmt.Fprintf(env.Out, "\n%s\n", strings.TrimRight(g.Note, "\n"))
	}
	return nil
}

// RenameGroup sets or clears the name of the group slot cmd.Ref sits in.
func RenameGroup(env *Env, cmd cli.Command) error {
	n, ok := slots.ParseSlotNumber(cmd.Ref)
	if !ok {
		return fmt.Errorf("%q is not a slot number", cmd.Ref)
	}
	g, ok := env.Store.GroupOf(n)
	if !ok {
		return fmt.Errorf("slot %d is not in a group", n)
	}
	name := strings.TrimSpace(cmd.Name)
	if err := validateGroupName(env, g, name); err != nil {
		return err
	}
	g, _ = env.Store.UpdateGroup(n, func(g *slots.Group) { g.Name = name })
	if err := saveChanges(env); err != nil {
		return err
	}
	if name == "" {
		fmt.Fprintf(env.Out, "group %s name removed\n", g.Letter)
	} else {
		fmt.Fprintf(env.Out, "group %s is now %q\n", g.Letter, name)
	}
	return nil
}

// EditGroup opens the note of the group slot cmd.Ref sits in, in the editor.
// Like Edit, it takes the write lock only after the editor has closed.
func EditGroup(env *Env, cmd cli.Command) error {
	n, ok := slots.ParseSlotNumber(cmd.Ref)
	if !ok {
		return fmt.Errorf("%q is not a slot number", cmd.Ref)
	}
	g, ok := env.Store.GroupOf(n)
	if !ok {
		return fmt.Errorf("slot %d is not in a group", n)
	}
	edited, err := env.Editor.Edit(g.Note)
	if err != nil {
		return fmt.Errorf("the note is unchanged: %w", err)
	}
	err = update(env, func(st *slots.Store) error {
		var found bool
		g, found = st.UpdateGroup(n, func(g *slots.Group) { g.Note = edited })
		if !found {
			rescue(env, edited)
			return fmt.Errorf("the group was dissolved while the editor was open; the note was not saved")
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "group %s note saved\n", g.Letter)
	return nil
}

// validateGroupName holds a group name to the slot rules, plus one: a single
// letter would be mistaken for another group's letter.
func validateGroupName(env *Env, g slots.Group, name string) error {
	if name == "" {
		return nil
	}
	if _, numeric := slots.ParseSlotNumber(name); numeric {
		return fmt.Errorf("%q is a slot number, not a usable name", name)
	}
	if slots.IsGroupLetter(strings.ToLower(name)) {
		return fmt.Errorf("a one-letter name would read as a group letter")
	}
	if strings.ContainsAny(name, " \t") {
		return fmt.Errorf("a name cannot contain spaces")
	}
	for _, sl := range env.Store.All() {
		if strings.EqualFold(sl.Name, name) {
			return fmt.Errorf("slot %d is already named %q", sl.Number, sl.Name)
		}
	}
	if other, ok := env.Store.GroupByName(name); ok && other.From != g.From {
		return fmt.Errorf("group %s is already named %q", other.Letter, other.Name)
	}
	return nil
}
