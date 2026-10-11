package actions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Complete is plumbing for the shell tab completion installed by `dl init`.
// It prints one tab-separated line per candidate, in menu order:
//
//	word <TAB> display <TAB> description
//
// word is what gets inserted, display is the whole menu line zsh shows, and
// description is for fish, which draws its own menu; bash uses the word
// alone.
//
// With no group, the groups come first, one line each, then every slot with
// the groups drawn as a tree beside the numbers. A slot line always inserts
// the slot, even the one that carries its group's letter. With a group
// (`dl a <TAB>`), only that group's slots are offered.
func Complete(env *Env, cmd cli.Command) error {
	groups := env.Store.Groups()
	all := env.Store.All()

	if cmd.Group != "" {
		g, ok := env.Store.ResolveGroup(cmd.Group)
		if !ok {
			return nil // not a group: nothing to offer, and nothing to complain about
		}
		members := env.Store.Members(g)
		width := numberWidth(members)
		for _, sl := range members {
			fmt.Fprintf(env.Out, "%d\t%-*d -- %s\t%s\n",
				sl.Number, width, sl.Number, sl.DisplayName(), sl.DisplayName())
		}
		return nil
	}

	for _, g := range groups {
		var names []string
		for _, m := range env.Store.Members(g) {
			names = append(names, m.DisplayName())
		}
		// The name is what you gave the group to recognise it by, so it is
		// what the menu shows; an unnamed group is shown by its contents.
		desc := strings.Join(names, ", ")
		if g.Name != "" {
			desc = g.Name
		}
		fmt.Fprintf(env.Out, "%s\t%s  -- %s\t%s\n", g.Letter, g.Letter, desc, desc)
	}

	width := numberWidth(all)
	for _, sl := range all {
		line := fmt.Sprintf("%-*d -- %s", width, sl.Number, sl.DisplayName())
		// The tree column only exists once there is a group to draw.
		if len(groups) > 0 {
			line = slots.GroupMark(groups, sl.Number) + "  " + line
		}
		fmt.Fprintf(env.Out, "%d\t%s\t%s\n", sl.Number, line, sl.DisplayName())
	}
	return nil
}

// numberWidth is the width of the widest slot number, for aligning menus.
func numberWidth(list []slots.Slot) int {
	w := 0
	for _, sl := range list {
		if n := len(strconv.Itoa(sl.Number)); n > w {
			w = n
		}
	}
	return w
}
