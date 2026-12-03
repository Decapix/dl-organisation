package actions

import (
	"fmt"
	"strings"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Edit opens a slot's note — its page in the notes vault — in the user's
// editor. The path and the name are left exactly as they were.
//
// The editor gets the page's note.md itself rather than a copy, so that it
// can follow the page's [[links]] down to its sub-pages: the user's Vim
// plugin turns the vault into a tree of pages from there. The page is
// pulled before it is opened, created with a title line if it is new, and
// committed and pushed afterwards.
//
// The editor runs without the store's lock — it may stay open for an hour,
// and every other dl would wait for it. The only store write, fixing the
// slot's page, happens before the editor starts.
func Edit(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	page, err := freezePage(env, sl.Number)
	if err != nil {
		return err
	}
	if err := editPage(env, page, sl.DisplayName()); err != nil {
		return err
	}
	text, _ := env.Notes.Read(page)
	if notes.HasContent(text) {
		fmt.Fprintf(env.Out, "slot %d note saved (page %s)\n", sl.Number, page)
	} else {
		fmt.Fprintf(env.Out, "slot %d note is empty (page %s)\n", sl.Number, page)
	}
	return nil
}

// editPage is the editor round trip on a page, shared by --edit and
// --set -e: pull, create if new, edit in place, commit.
func editPage(env *Env, page, title string) error {
	env.pull()
	if _, err := env.Notes.Ensure(page, title); err != nil {
		return err
	}
	err := env.Editor.EditFile(env.Notes.File(page))
	// Commit even when the editor failed: it may have saved before it did,
	// and what is on disk is what the user will see next time anyway.
	env.commit(page)
	if err != nil {
		return fmt.Errorf("the editor failed: %w", err)
	}
	return nil
}

// Reset clears a slot's name and detaches its page while keeping where it
// points. It is the "same shelf, new project" command. The page itself is
// not touched: notes are never deleted by dl.
func Reset(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	old := env.Store.PageOf(sl.Number)
	sl.Name, sl.Note, sl.Page = "", "", ""
	env.Store.Put(sl)
	detachPage(env, env.Store, sl.Number, old)
	if err := saveChanges(env); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "slot %d name cleared and page detached, still pointing at %s\n",
		sl.Number, slots.ShortPath(sl.Path, env.Home))
	if env.Notes.Exists(old) {
		fmt.Fprintf(env.Out, "  the old page %s stays in the notes; dl --page %d %q points back at it\n",
			old, sl.Number, old)
	}
	return nil
}

// Delete removes a slot outright. It is the only command that does. Its page
// stays in the vault.
func Delete(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	page := env.Store.PageOf(sl.Number)
	env.Store.Delete(sl.Number)
	if err := saveChanges(env); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "slot %d deleted (%s)\n", sl.Number, slots.ShortPath(sl.Path, env.Home))
	if env.Notes.Exists(page) {
		fmt.Fprintf(env.Out, "  its page %s stays in the notes\n", page)
	}
	return nil
}

// Rename sets or clears a slot's name.
//
// A slot whose page is still the default — its name — would see its page
// renamed with it. When that page already has a note, the slot keeps it:
// the page is fixed before the name changes.
func Rename(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(cmd.Name)
	if err := validateName(env, sl.Number, name); err != nil {
		return err
	}
	if sl.Page == "" {
		if old := env.Store.PageOf(sl.Number); env.Notes.Exists(old) {
			sl.Page = old
		}
	}
	sl.Name = name
	env.Store.Put(sl)
	if err := saveChanges(env); err != nil {
		return err
	}
	if name == "" {
		fmt.Fprintf(env.Out, "slot %d name removed\n", sl.Number)
	} else {
		fmt.Fprintf(env.Out, "slot %d is now %q\n", sl.Number, name)
	}
	return nil
}

// SetNote adds a line at the end of a slot's page. It never replaces: the
// page may hold the links to the project's steps, and a quick one-line note
// must not cost them.
func SetNote(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	text := strings.TrimRight(cmd.Note, " \t\r\n")
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to add: -m appends a line to the note; to change or remove text use dl -e %d",
			sl.Number)
	}
	page, err := freezePage(env, sl.Number)
	if err != nil {
		return err
	}
	if err := appendToPage(env, page, sl.DisplayName(), text); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "slot %d: added to page %s\n", sl.Number, page)
	return nil
}

// appendToPage is the shared tail of -m and --set -m: pull, append, commit.
func appendToPage(env *Env, page, title, text string) error {
	env.pull()
	if err := env.Notes.Append(page, title, text); err != nil {
		rescue(env, text)
		return err
	}
	env.commit(page)
	return nil
}

// validateName rejects names that would make references ambiguous: a purely
// numeric name would collide with slot numbers, a name with a space could not
// be typed as a single argument, and a duplicate would make both slots
// unreachable by name.
func validateName(env *Env, number int, name string) error {
	if name == "" {
		return nil
	}
	if _, numeric := slots.ParseSlotNumber(name); numeric {
		return fmt.Errorf("%q is a slot number, not a usable name", name)
	}
	if strings.ContainsAny(name, " \t") {
		return fmt.Errorf("a name cannot contain spaces")
	}
	for _, other := range env.Store.All() {
		if other.Number != number && strings.EqualFold(other.Name, name) {
			return fmt.Errorf("slot %d is already named %q", other.Number, other.Name)
		}
	}
	if g, ok := env.Store.GroupByName(name); ok {
		return fmt.Errorf("group %s is already named %q", g.Letter, g.Name)
	}
	return nil
}
