package actions

import (
	"fmt"
	"os"

	"github.com/Decapix/dl-organisation/internal/cli"
)

// CD resolves a reference and hands the target directory to the shell wrapper
// through $DL_CD_FILE, then prints the slot's note — its page in the notes
// vault, pulled first so that a note written on the other machine is there —
// and the names of the page's sub-pages.
//
// Printing the note is the feature the old tool only half had: you jump back
// into a project and immediately read what you were in the middle of.
//
// A group's letter or name lists the group instead: `dl a` shows what is in
// it, and the number you then type takes you there.
func CD(env *Env, cmd cli.Command) error {
	if cmd.Group == "" {
		if g, ok := env.Store.ResolveGroup(cmd.Ref); ok {
			return listGroup(env, g)
		}
	}
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	if cmd.Group != "" {
		g, ok := env.Store.ResolveGroup(cmd.Group)
		if !ok {
			return fmt.Errorf("no group %q; see them with: dl -l", cmd.Group)
		}
		if !g.Contains(sl.Number) {
			return fmt.Errorf("slot %d is not in group %s", sl.Number, g.Letter)
		}
	}
	if !env.exists(sl) {
		return fmt.Errorf("slot %d points at %s, which no longer exists; repoint it with: dl -s %d",
			sl.Number, sl.Path, sl.Number)
	}

	if env.CDFile == "" {
		// No shell integration. Print the path so the user can still use it,
		// and say how to make the cd automatic.
		fmt.Fprintln(env.Out, sl.Path)
		fmt.Fprintln(env.Err, `hint: add eval "$(dl init zsh)" to your shell rc to cd automatically`)
		return nil
	}
	if err := os.WriteFile(env.CDFile, []byte(sl.Path), 0o600); err != nil {
		return fmt.Errorf("write the cd file: %w", err)
	}

	env.pull()
	page := env.loadPage(sl)
	worth := page.HasNote() || len(page.SubPages) > 0

	// A slot in a group arrives with the group's information first: the
	// group is the larger thing you were in the middle of.
	if g, ok := env.Store.GroupOf(sl.Number); ok {
		printGroupInfo(env, g)
		if worth {
			fmt.Fprintln(env.Out)
		}
	}
	if worth {
		fmt.Fprintf(env.Out, "%d %s\n", sl.Number, sl.DisplayName())
		env.printPage(page)
	}
	return nil
}
