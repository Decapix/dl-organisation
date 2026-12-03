package actions

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// ErrSilent is a failure with nothing to say: main exits 1 without printing.
// --page-of uses it, because "this directory is in no project" is an answer
// its caller, a script, handles on its own.
var ErrSilent = errors.New("silent failure")

// pull brings the vault up to date before something reads it, and says so
// on stderr when it could not. It never fails the command: the local copy is
// still worth showing.
func (e *Env) pull() {
	if e.Sync == nil {
		return
	}
	if err := e.Sync.Pull(); err != nil && e.Err != nil {
		fmt.Fprintln(e.Err, err)
	}
}

// commit records a write to the vault and pushes it in the background.
func (e *Env) commit(page string) {
	if e.Sync == nil {
		return
	}
	if err := e.Sync.Commit("dl: " + page); err != nil && e.Err != nil {
		fmt.Fprintln(e.Err, err)
	}
}

// loadPage reads a slot's page. A page that cannot be read is shown as
// empty, with a warning: one unreadable page must not stop a listing.
func (e *Env) loadPage(sl slots.Slot) notes.Page {
	page := e.Store.PageOf(sl.Number)
	p, err := e.Notes.Load(page)
	if err != nil && e.Err != nil {
		fmt.Fprintln(e.Err, err)
	}
	return p
}

// printPage prints a page's text without its title, then its sub-pages on
// one line. It prints nothing for a page with neither.
func (e *Env) printPage(p notes.Page) {
	if body := notes.Body(p.Text); p.HasNote() && body != "" {
		fmt.Fprintln(e.Out, body)
	}
	if len(p.SubPages) > 0 {
		fmt.Fprintf(e.Out, "sub-pages: %s\n", strings.Join(p.SubPages, " · "))
	}
}

// freezePage writes slot n's page into the slot if it was only a default,
// and returns it. It runs before anything is written to the page: a default
// follows the slot's name, so renaming the slot later would otherwise point
// it away from its own note.
func freezePage(env *Env, n int) (string, error) {
	var page string
	err := update(env, func(st *slots.Store) error {
		cur, ok := st.Get(n)
		if !ok {
			return fmt.Errorf("slot %d was deleted meanwhile", n)
		}
		page = st.PageOf(n)
		if cur.Page == "" {
			cur.Page = page
			st.Put(cur)
		}
		return nil
	})
	return page, err
}

// detachPage gives slot n a fresh page after its own was taken away, when
// its default would otherwise lead straight back to the old one — an
// unnamed slot's default is its directory's name, which a reset leaves as
// it was. "Starting clean" has to mean an empty page.
func detachPage(env *Env, st *slots.Store, n int, old string) {
	if st.PageOf(n) != old || !env.Notes.Exists(old) {
		return
	}
	sl, _ := st.Get(n)
	sl.Page = env.Notes.FreshPage(old)
	st.Put(sl)
}

// SetPage is --page: print a slot's page, or point the slot at another one.
func SetPage(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	if !cmd.PageSet {
		fmt.Fprintln(env.Out, env.Store.PageOf(sl.Number))
		return nil
	}

	if strings.TrimSpace(cmd.Page) == "" {
		sl.Page = ""
		env.Store.Put(sl)
		if err := saveChanges(env); err != nil {
			return err
		}
		fmt.Fprintf(env.Out, "slot %d is back on its default page: %s\n", sl.Number, env.Store.PageOf(sl.Number))
		return nil
	}

	page, err := notes.CleanPage(cmd.Page)
	if err != nil {
		return err
	}
	sl.Page = page
	env.Store.Put(sl)
	if err := saveChanges(env); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "slot %d -> page %s\n", sl.Number, page)
	pages := env.Store.Pages()
	for _, other := range env.Store.All() {
		if other.Number != sl.Number && pages[other.Number] == page {
			fmt.Fprintf(env.Out, "  shared with slot %d (%s)\n", other.Number, other.DisplayName())
		}
	}
	if !env.Notes.Exists(page) {
		fmt.Fprintf(env.Out, "  a new page: dl -e %d writes it\n", sl.Number)
	}
	return nil
}

// PageOf is --page-of: the page of the slot a directory belongs to.
func PageOf(env *Env, cmd cli.Command) error {
	dir := cmd.Dir
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(env.Cwd, dir)
	}
	sl, ok := env.Store.SlotAt(dir)
	if !ok {
		return ErrSilent
	}
	fmt.Fprintln(env.Out, env.Store.PageOf(sl.Number))
	return nil
}

// Sync is `dl sync`.
func Sync(env *Env, cmd cli.Command) error {
	if env.Sync == nil {
		return errors.New("notes syncing is not available")
	}
	return env.Sync.Sync(env.Out)
}

// Sessions is --sessions: the Claude sessions of a slot's project, grouped
// by page the way the browser shows them.
func Sessions(env *Env, cmd cli.Command) error {
	sl, err := env.Store.Resolve(cmd.Ref)
	if err != nil {
		return err
	}
	if env.Sessions == nil {
		return errors.New("sessions are not available")
	}
	env.pull()
	page := env.loadPage(sl)
	listing := env.Sessions.List()
	if listing.Err != nil {
		return listing.Err
	}
	groups := sessions.ForSlot(listing, page.Path, sl.Path, page.SubPages)

	width := 0
	for _, s := range sessions.Flatten(groups) {
		if w := len([]rune(s.Name)); w > width {
			width = w
		}
	}
	where := ""
	if listing.Remote() {
		where = " — sessions on " + listing.Host
	}
	for i, g := range groups {
		heading := g.Page + where
		if i > 0 {
			heading = g.Name
		}
		fmt.Fprintln(env.Out, heading)
		if len(g.Sessions) == 0 {
			fmt.Fprintln(env.Out, "  (no session)")
		}
		for _, s := range g.Sessions {
			line := fmt.Sprintf("  %s %-*s", sessions.Mark(s), width, s.Name)
			if d := sessions.Detail(g, s); d != "" {
				line += "  [" + d + "]"
			}
			if s.Description != "" {
				line += "  " + s.Description
			}
			fmt.Fprintln(env.Out, strings.TrimRight(line, " "))
		}
	}
	return nil
}
