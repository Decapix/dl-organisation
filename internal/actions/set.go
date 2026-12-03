package actions

import (
	"fmt"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Set saves the current directory into a slot.
//
// An occupied slot is overwritten without asking — that is the design choice
// that keeps the common case one command long. What makes it safe is that
// nothing is ever destroyed implicitly: the name and the note's page survive
// the overwrite, and only an explicit -r or --delete removes them.
//
// -m and -e write to the slot's page after the slot is saved, and outside
// the store's lock: see Edit.
func Set(env *Env, cmd cli.Command) error {
	var (
		number       int
		sl           slots.Slot
		existed      bool
		previousPath string
		page         string
	)
	writesPage := cmd.Note != "" || cmd.Edit
	err := update(env, func(st *slots.Store) error {
		var err error
		number, err = resolveSetTarget(st, cmd.Ref)
		if err != nil {
			if cmd.Note != "" {
				rescue(env, cmd.Note)
			}
			return err
		}
		sl, existed = st.Get(number)
		previousPath = sl.Path
		oldPage := st.PageOf(number)

		// An unnamed slot's default page is its directory's name, so
		// moving it would move it off its note. A page with something in
		// it is fixed first, as Rename does.
		if existed && sl.Page == "" && !cmd.Reset && env.Notes.Exists(oldPage) {
			sl.Page = oldPage
		}
		sl = applySetFlags(sl, cmd)
		sl.Number = number
		sl.Path = env.Cwd
		sl.Updated = env.now()
		st.Put(sl)
		if cmd.Reset && existed {
			detachPage(env, st, number, oldPage)
			sl, _ = st.Get(number)
		}
		page = st.PageOf(number)
		// A page about to be written is fixed first: see freezePage.
		if writesPage && sl.Page == "" {
			sl.Page = page
			st.Put(sl)
		}
		return nil
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(env.Out, "slot %d -> %s\n", number, slots.ShortPath(sl.Path, env.Home))
	// Only report a replacement when something actually moved.
	if existed && previousPath != "" && previousPath != sl.Path {
		fmt.Fprintf(env.Out, "  was %s\n", slots.ShortPath(previousPath, env.Home))
		if !cmd.Reset && (sl.Name != "" || env.Notes.Exists(page)) {
			fmt.Fprintf(env.Out, "  name and note kept — dl -e %d to update, dl -s %d -r to start clean\n",
				number, number)
		}
	}

	if cmd.Note != "" {
		if err := appendToPage(env, page, sl.DisplayName(), cmd.Note); err != nil {
			// The slot is saved; only the note is missing, and rescue has
			// printed it.
			fmt.Fprintf(env.Err, "warning: the note could not be added: %v\n", err)
		}
	}
	if cmd.Edit {
		if err := editPage(env, page, sl.DisplayName()); err != nil {
			// A broken editor must not cost the user the save they asked for.
			fmt.Fprintf(env.Err, "warning: %v; the slot is saved\n", err)
		}
	}
	return nil
}

// applySetFlags applies -r and -n to a slot, in that order: -r runs first
// so that a -n in the same command survives it. -r detaches the page too;
// Set gives the slot a fresh one if the default would lead back to it.
func applySetFlags(sl slots.Slot, cmd cli.Command) slots.Slot {
	if cmd.Reset {
		sl.Name, sl.Note, sl.Page = "", "", ""
	}
	if cmd.Name != "" {
		sl.Name = cmd.Name
	}
	return sl
}

// resolveSetTarget turns --set's optional ref into a slot number.
//
// Unlike the other actions it accepts a number for a slot that does not exist
// yet, because creating slot 7 out of nothing is the normal case. A name, on
// the other hand, must already exist — there is nothing to name yet otherwise.
func resolveSetTarget(st *slots.Store, ref string) (int, error) {
	if ref == "" {
		return st.FirstFree()
	}
	if n, ok := slots.ParseSlotNumber(ref); ok {
		return n, nil
	}
	// Not a number: it has to be an existing name.
	sl, err := st.Resolve(ref)
	if err != nil {
		return 0, fmt.Errorf("%w (a new slot must be given a number between %d and %d)",
			err, slots.MinSlot, slots.MaxSlot)
	}
	return sl.Number, nil
}
