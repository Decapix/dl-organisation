package slots

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PagesBackupName is where MigratePages keeps the store as it was before the
// notes left it.
const PagesBackupName = StoreFileName + ".bak-pages"

// Pages returns every slot's page, keyed by slot number.
//
// A slot whose page was set keeps it. One that has none gets its default
// page (Slot.DefaultPage), unless a lower-numbered slot already has that
// page, in which case it gets "<default>-<number>". Two unnamed slots on
// directories both called "src" would otherwise share a note without anyone
// having asked for it. The check only looks down the list, so that pointing
// a slot at another's page on purpose (`dl --page 9 total`) shares it rather
// than pushing the other one aside.
//
// A default page is computed, not stored, so renaming a slot that has never
// had a note renames its page too. It is written into the slot (frozen) the
// first time something is written to the page.
func (s *Store) Pages() map[int]string {
	out := make(map[int]string, len(s.data))
	taken := map[string]bool{}
	for _, sl := range s.All() {
		p := sl.Page
		if p == "" {
			p = sl.DefaultPage()
			if taken[p] {
				p += "-" + strconv.Itoa(sl.Number)
			}
		}
		taken[p] = true
		out[sl.Number] = p
	}
	return out
}

// PageOf is the page of slot n, as Pages computes it. A slot that is not in
// the store gets its plain default.
func (s *Store) PageOf(n int) string {
	if p, ok := s.Pages()[n]; ok {
		return p
	}
	return Slot{Number: n}.DefaultPage()
}

// SlotAt returns the slot a directory belongs to: the one whose path is the
// directory itself or its nearest ancestor. It is how a session started
// anywhere inside a project finds the project's page.
func (s *Store) SlotAt(dir string) (Slot, bool) {
	dir = filepath.Clean(dir)
	var best Slot
	found := false
	for _, sl := range s.All() {
		p := filepath.Clean(sl.Path)
		inside := dir == p || strings.HasPrefix(dir, p+string(filepath.Separator)) ||
			p == string(filepath.Separator)
		if inside && (!found || len(p) > len(filepath.Clean(best.Path))) {
			best, found = sl, true
		}
	}
	return best, found
}

// PageImporter is what MigratePages needs from the notes vault: a way to put
// a slot's note into its page. notes.Vault provides it, bound to a host name
// and a date.
type PageImporter interface {
	Import(page, title, note string) error
}

// NeedsPageMigration reports whether the store still holds notes in the old
// inline form. It is cheap, so main checks it on every run, and only pays
// for a pull and a migration when it says yes.
func NeedsPageMigration(dir string) bool {
	st, err := Open(dir)
	if err != nil {
		return false
	}
	for _, sl := range st.All() {
		if sl.Note != "" {
			return true
		}
	}
	return false
}

// MigratePages moves every slot's inline note into the notes vault, once, and
// returns the pages it wrote.
//
// Before touching anything it copies slots.json to slots.json.bak-pages —
// only the first time, so a second migration (an old dl on another machine
// wrote a note in the old form since) cannot overwrite the copy of the
// original. Then, for each slot with a note, it fixes the slot's page, has
// imp write the note there and empties the note. A slot without a note is
// left alone: its page stays a default until something is written to it.
//
// All pages are worked out before any is fixed, because fixing one changes
// which defaults are taken for the slots after it.
func MigratePages(dir string, imp PageImporter) ([]string, error) {
	st, err := OpenForUpdate(dir)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	pages := st.Pages()
	var todo []Slot
	for _, sl := range st.All() {
		if sl.Note != "" {
			todo = append(todo, sl)
		}
	}
	if len(todo) == 0 {
		return nil, nil
	}
	if err := backupOnce(st.file(), filepath.Join(dir, PagesBackupName)); err != nil {
		return nil, err
	}

	var written []string
	for _, sl := range todo {
		if sl.HasNote() {
			page := pages[sl.Number]
			if err := imp.Import(page, sl.DisplayName(), sl.Note); err != nil {
				// Stop before saving: every note not yet cleared is still
				// in slots.json and the next run picks up from here. A page
				// already written gets the note again, under an "imported"
				// heading — a duplicate, never a loss.
				return written, fmt.Errorf("move slot %d's note to page %s: %w", sl.Number, page, err)
			}
			sl.Page = page
			written = append(written, page)
		}
		sl.Note = ""
		st.Put(sl)
		// Saved after each slot, so a failure on the next one cannot put
		// back a note that has already been moved.
		if err := st.Save(); err != nil {
			return written, err
		}
	}
	return written, nil
}

// backupOnce copies src to dst unless dst already exists.
func backupOnce(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("back up %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("back up %s: %w", src, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("back up %s: %w", src, err)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return fmt.Errorf("back up %s: %w", src, err)
	}
	return out.Close()
}
