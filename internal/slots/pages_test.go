package slots

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultPage(t *testing.T) {
	cases := []struct {
		sl   Slot
		want string
	}{
		{Slot{Number: 7, Name: "total", Path: "/w/x"}, "total"},
		{Slot{Number: 7, Path: "/w/scraper"}, "scraper"},
		{Slot{Number: 7, Path: "/w/mon projet"}, "mon projet"}, // spaces are fine
		{Slot{Number: 7, Path: "/home/u/.config"}, "config"},   // no hidden pages
		{Slot{Number: 7, Path: "/"}, "slot-7"},
		{Slot{Number: 7, Path: "/w/..."}, "slot-7"},
	}
	for _, c := range cases {
		if got := c.sl.DefaultPage(); got != c.want {
			t.Errorf("DefaultPage(%+v) = %q, want %q", c.sl, got, c.want)
		}
	}
}

func TestPages(t *testing.T) {
	st := tempStore(t)
	st.Put(Slot{Number: 1, Name: "total", Path: "/a"})
	st.Put(Slot{Number: 2, Path: "/x/src"})
	st.Put(Slot{Number: 3, Path: "/y/src"})                    // same default as 2
	st.Put(Slot{Number: 4, Path: "/z", Page: "total/étape 2"}) // set explicitly
	st.Put(Slot{Number: 5, Path: "/q", Page: "total"})         // shares slot 1's page on purpose

	want := map[int]string{1: "total", 2: "src", 3: "src-3", 4: "total/étape 2", 5: "total"}
	if got := st.Pages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Pages() = %v, want %v", got, want)
	}
	if got := st.PageOf(3); got != "src-3" {
		t.Errorf("PageOf(3) = %q", got)
	}
}

// --page-of finds the project a directory is in: the slot on the directory
// itself or on its deepest ancestor.
func TestSlotAtPicksTheDeepestPrefix(t *testing.T) {
	st := tempStore(t)
	st.Put(Slot{Number: 1, Path: "/home/u/work"})
	st.Put(Slot{Number: 2, Path: "/home/u/work/total"})
	st.Put(Slot{Number: 3, Path: "/home/u/work/total-old"})

	cases := []struct {
		dir  string
		want int // 0: none
	}{
		{"/home/u/work/total", 2},
		{"/home/u/work/total/src/deep", 2},
		{"/home/u/work/total-old/x", 3}, // not slot 2: the prefix ends at a separator
		{"/home/u/work/other", 1},
		{"/home/u/work/", 1},
		{"/home/u", 0},
		{"/elsewhere", 0},
	}
	for _, c := range cases {
		sl, ok := st.SlotAt(c.dir)
		got := 0
		if ok {
			got = sl.Number
		}
		if got != c.want {
			t.Errorf("SlotAt(%q) = slot %d, want %d", c.dir, got, c.want)
		}
	}
}

// fakeImporter records what MigratePages hands the vault.
type fakeImporter struct {
	got  map[string]string // page -> note
	fail string            // a page whose import fails
}

func (f *fakeImporter) Import(page, title, note string) error {
	if page == f.fail {
		return errors.New("disk full")
	}
	if f.got == nil {
		f.got = map[string]string{}
	}
	f.got[page] = title + ": " + note
	return nil
}

func TestMigratePagesMovesTheNotesOut(t *testing.T) {
	dir := t.TempDir()
	st, _ := OpenForUpdate(dir)
	st.Put(Slot{Number: 1, Name: "total", Path: "/a", Note: "fix the loop"})
	st.Put(Slot{Number: 2, Path: "/x/src", Note: "two"})
	st.Put(Slot{Number: 3, Path: "/y/src", Note: "three"})
	st.Put(Slot{Number: 4, Path: "/plain"})
	st.Put(Slot{Number: 5, Path: "/blank", Note: "  \n"})
	st.Put(Slot{Number: 6, Path: "/set", Page: "shared", Note: "six"})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(filepath.Join(dir, StoreFileName))
	st.Close()

	if !NeedsPageMigration(dir) {
		t.Fatal("NeedsPageMigration = false with notes in the store")
	}
	imp := &fakeImporter{}
	pages, err := MigratePages(dir, imp)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"total", "src", "src-3", "shared"}; !reflect.DeepEqual(pages, want) {
		t.Errorf("pages = %q, want %q", pages, want)
	}
	want := map[string]string{
		"total": "total: fix the loop", "src": "src: two", "src-3": "src: three", "shared": "set: six",
	}
	if !reflect.DeepEqual(imp.got, want) {
		t.Errorf("imported %v, want %v", imp.got, want)
	}

	after, _ := Open(dir)
	for _, sl := range after.All() {
		if sl.Note != "" {
			t.Errorf("slot %d still has its note %q", sl.Number, sl.Note)
		}
	}
	// Pages are fixed for the slots that had a note, and only for them.
	for n, page := range map[int]string{1: "total", 2: "src", 3: "src-3", 4: "", 5: ""} {
		if sl, _ := after.Get(n); sl.Page != page {
			t.Errorf("slot %d Page = %q, want %q", n, sl.Page, page)
		}
	}

	backup, err := os.ReadFile(filepath.Join(dir, PagesBackupName))
	if err != nil || string(backup) != string(original) {
		t.Fatalf("backup = %q (%v), want the original store", backup, err)
	}
	if NeedsPageMigration(dir) {
		t.Error("NeedsPageMigration = true after migrating")
	}
}

// A second migration — an old dl elsewhere wrote a note in the old form —
// must keep the first backup, which is the one holding the original notes.
func TestMigratePagesKeepsTheFirstBackup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, PagesBackupName), []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := OpenForUpdate(dir)
	st.Put(Slot{Number: 1, Path: "/a", Note: "late note"})
	st.Save()
	st.Close()

	if _, err := MigratePages(dir, &fakeImporter{}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, PagesBackupName)); string(raw) != "first" {
		t.Fatalf("backup = %q, want the first one kept", raw)
	}
}

func TestMigratePagesWithNothingToMoveDoesNothing(t *testing.T) {
	dir := t.TempDir()
	st, _ := OpenForUpdate(dir)
	st.Put(Slot{Number: 1, Path: "/a"})
	st.Save()
	st.Close()

	pages, err := MigratePages(dir, &fakeImporter{})
	if err != nil || len(pages) != 0 {
		t.Fatalf("MigratePages = %v, %v; want nothing", pages, err)
	}
	if _, err := os.Stat(filepath.Join(dir, PagesBackupName)); err == nil {
		t.Fatal("a backup was made with nothing to migrate")
	}
}

// A failed import keeps that note in slots.json, so the next run retries it.
func TestMigratePagesKeepsANoteItCouldNotMove(t *testing.T) {
	dir := t.TempDir()
	st, _ := OpenForUpdate(dir)
	st.Put(Slot{Number: 1, Name: "ok", Path: "/a", Note: "moved"})
	st.Put(Slot{Number: 2, Name: "bad", Path: "/b", Note: "kept"})
	st.Save()
	st.Close()

	if _, err := MigratePages(dir, &fakeImporter{fail: "bad"}); err == nil {
		t.Fatal("MigratePages = nil error after a failed import")
	}
	after, _ := Open(dir)
	if sl, _ := after.Get(1); sl.Note != "" || sl.Page != "ok" {
		t.Errorf("slot 1 = %+v, want its note moved", sl)
	}
	if sl, _ := after.Get(2); sl.Note != "kept" {
		t.Errorf("slot 2 note = %q, want it kept for the next run", sl.Note)
	}
}

// tempStore is an in-memory store over a throwaway directory.
func tempStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenForUpdate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
