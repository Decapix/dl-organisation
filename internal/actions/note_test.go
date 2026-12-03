package actions

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/editor"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// The editor gets the page's note.md itself, not a copy, so it can follow
// the page's links to sub-pages.
func TestEditOpensThePageInPlace(t *testing.T) {
	env, out, _ := testEnv(t)
	fake := &editor.Fake{Result: "rewritten"}
	env.Editor = fake
	putWithNote(t, env, slots.Slot{Number: 7, Name: "proj", Path: "/tmp/x", Note: "before"})

	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if fake.Path != env.Notes.File("proj") {
		t.Fatalf("editor was handed %q, want %q", fake.Path, env.Notes.File("proj"))
	}
	if text := pageText(t, env, 7); text != "rewritten\n" {
		t.Fatalf("page = %q", text)
	}
	if got, _ := env.Store.Get(7); got.Page != "proj" {
		t.Fatalf("Page = %q, want it fixed to proj", got.Page)
	}
	if !strings.Contains(out.String(), "slot 7 note saved (page proj)") {
		t.Fatalf("output = %q", out.String())
	}
}

// A page that does not exist yet is created with its title before the
// editor opens, and linked from the root page so it can be reached from
// there.
func TestEditCreatesANewPageWithATitle(t *testing.T) {
	env, out, _ := testEnv(t)
	var seen string
	env.Editor = &editor.Fake{FileHook: func(path string) error {
		raw, _ := os.ReadFile(path)
		seen = string(raw)
		return nil
	}}
	env.Store.Put(slots.Slot{Number: 7, Name: "scraping", Path: "/tmp/x"})

	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if seen != "# scraping\n\n" {
		t.Fatalf("the editor opened %q, want a titled page", seen)
	}
	root, _ := env.Notes.Read("")
	if !strings.Contains(root, "[[scraping]]") {
		t.Fatalf("root page = %q, want a link to the new page", root)
	}
	// Opened and closed without writing: there is no note yet.
	if !strings.Contains(out.String(), "is empty") {
		t.Fatalf("output = %q", out.String())
	}
}

// The edit is committed once the editor exits; the pull comes first so the
// page opened is the latest.
func TestEditPullsThenCommits(t *testing.T) {
	env, _, _ := testEnv(t)
	sync := &fakeSync{}
	env.Sync = sync
	env.Editor = &editor.Fake{FileHook: func(string) error {
		sync.calls = append(sync.calls, "editor")
		return nil
	}}
	env.Store.Put(slots.Slot{Number: 7, Name: "proj", Path: "/tmp/x"})

	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"pull", "editor", "commit dl: proj"}
	if !reflect.DeepEqual(sync.calls, want) {
		t.Fatalf("calls = %q, want %q", sync.calls, want)
	}
}

// --edit must not touch the path; only the note changes.
func TestEditDoesNotMoveTheSlot(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Editor = &editor.Fake{Result: "x"}
	env.Store.Put(slots.Slot{Number: 7, Path: "/original", Note: ""})

	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := env.Store.Get(7); got.Path != "/original" {
		t.Fatalf("Path = %q, want it unchanged", got.Path)
	}
}

func TestEditFailsWhenTheEditorFails(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Editor = &editor.Fake{Err: errors.New("no editor")}
	putWithNote(t, env, slots.Slot{Number: 7, Path: "/tmp/x", Note: "precious"})

	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err == nil {
		t.Fatal("edit = nil error after an editor failure, want an error")
	}
	if text := pageText(t, env, 7); !strings.Contains(text, "precious") {
		t.Fatalf("page = %q, want it untouched", text)
	}
}

func TestEditOnAnEmptySlotFails(t *testing.T) {
	env, _, _ := testEnv(t)
	if err := Run(env, cli.Command{Action: cli.ActionEdit, Ref: "7"}); err == nil {
		t.Fatal("editing an empty slot = nil error, want an error")
	}
}

func TestResetClearsTheNameAndDetachesThePage(t *testing.T) {
	env, out, _ := testEnv(t)
	putWithNote(t, env, slots.Slot{Number: 7, Name: "exam42", Path: "/keep/me", Note: "stale"})
	freezeAll(t, env)

	if err := Run(env, cli.Command{Action: cli.ActionReset, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	got, ok := env.Store.Get(7)
	if !ok {
		t.Fatal("the slot was removed; --reset must keep it")
	}
	if got.Path != "/keep/me" {
		t.Fatalf("Path = %q, want it kept", got.Path)
	}
	if got.Name != "" || got.Page != "" {
		t.Fatalf("Name = %q, Page = %q, want both empty", got.Name, got.Page)
	}
	if text := pageText(t, env, 7); text != "" {
		t.Fatalf("the slot now reads %q, want an empty page", text)
	}
	if !env.Notes.Exists("exam42") {
		t.Fatal("--reset deleted the page; it must only detach it")
	}
	if !strings.Contains(out.String(), "slot 7") || !strings.Contains(out.String(), "exam42") {
		t.Fatalf("output = %q, want a confirmation naming the old page", out.String())
	}
}

// An unnamed slot's default page is its directory's name, which a reset does
// not change. Detaching must still leave the slot on an empty page, so it
// gets a fresh one rather than its old note back.
func TestResetOfAnUnnamedSlotGetsAFreshPage(t *testing.T) {
	env, _, _ := testEnv(t)
	putWithNote(t, env, slots.Slot{Number: 7, Path: "/w/scraper", Note: "old project"})
	freezeAll(t, env)

	if err := Run(env, cli.Command{Action: cli.ActionReset, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if page := env.Store.PageOf(7); page != "scraper-2" {
		t.Fatalf("page after reset = %q, want scraper-2", page)
	}
	if text := pageText(t, env, 7); text != "" {
		t.Fatalf("the slot reads %q after a reset", text)
	}
}

func TestDeleteRemovesTheSlot(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "exam42", Path: "/tmp/x"})

	if err := Run(env, cli.Command{Action: cli.ActionDelete, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := env.Store.Get(7); ok {
		t.Fatal("slot 7 is still there")
	}
	if !strings.Contains(out.String(), "deleted") {
		t.Fatalf("output = %q, want a confirmation", out.String())
	}
}

// dl never deletes a note: the slot goes, its page stays.
func TestDeleteKeepsThePage(t *testing.T) {
	env, out, _ := testEnv(t)
	putWithNote(t, env, slots.Slot{Number: 7, Name: "exam42", Path: "/tmp/x", Note: "keep me"})
	if err := Run(env, cli.Command{Action: cli.ActionDelete, Ref: "7"}); err != nil {
		t.Fatal(err)
	}
	if text, _ := env.Notes.Read("exam42"); !strings.Contains(text, "keep me") {
		t.Fatalf("page = %q, want it kept", text)
	}
	if !strings.Contains(out.String(), "stays") {
		t.Fatalf("output = %q, want it to say the page stays", out.String())
	}
}

func TestDeleteOnAnEmptySlotFails(t *testing.T) {
	env, _, _ := testEnv(t)
	if err := Run(env, cli.Command{Action: cli.ActionDelete, Ref: "7"}); err == nil {
		t.Fatal("deleting an empty slot = nil error, want an error")
	}
}

func TestRename(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/tmp/x"})

	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "exam42"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := env.Store.Get(7); got.Name != "exam42" {
		t.Fatalf("Name = %q", got.Name)
	}
}

func TestRenameWithAnEmptyNameDropsTheName(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "exam42", Path: "/tmp/x"})

	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: ""}); err != nil {
		t.Fatal(err)
	}
	if got, _ := env.Store.Get(7); got.Name != "" {
		t.Fatalf("Name = %q, want empty", got.Name)
	}
}

// A name that looks like a slot number would make the ref grammar ambiguous
// for the user even though the parser handles it, so it is rejected outright.
func TestRenameRejectsANumericName(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/tmp/x"})
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "42"}); err == nil {
		t.Fatal("a purely numeric name was accepted")
	}
}

func TestRenameRejectsADuplicateName(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "exam42", Path: "/a"})
	env.Store.Put(slots.Slot{Number: 8, Path: "/b"})

	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "8", Name: "EXAM42"}); err == nil {
		t.Fatal("a duplicate name was accepted; refs would become ambiguous")
	}
}

// Renaming a slot to the name it already has is a no-op, not a duplicate.
func TestRenameToTheSameNameSucceeds(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "exam42", Path: "/a"})
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "exam42"}); err != nil {
		t.Fatalf("renaming to the same name failed: %v", err)
	}
}

func TestRenameRejectsANameWithSpaces(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/a"})
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "two words"}); err == nil {
		t.Fatal("a name with a space was accepted")
	}
}

// -m appends: the page may hold links to its sub-pages, and a one-line note
// must not cost them.
func TestSetNoteAppendsALine(t *testing.T) {
	env, out, _ := testEnv(t)
	sync := &fakeSync{}
	env.Sync = sync
	putWithNote(t, env, slots.Slot{Number: 7, Name: "proj", Path: "/tmp/x", Note: "old\n- [[étape 1]]"})

	err := Run(env, cli.Command{Action: cli.ActionSetNote, Ref: "7", Note: "new\n"})
	if err != nil {
		t.Fatal(err)
	}
	if text := pageText(t, env, 7); text != "# proj\n\nold\n- [[étape 1]]\nnew\n" {
		t.Fatalf("page = %q", text)
	}
	if got, _ := env.Store.Get(7); got.Page != "proj" {
		t.Fatalf("Page = %q, want it fixed", got.Page)
	}
	if want := []string{"pull", "commit dl: proj"}; !reflect.DeepEqual(sync.calls, want) {
		t.Fatalf("sync calls = %q, want %q", sync.calls, want)
	}
	if !strings.Contains(out.String(), "added to page proj") {
		t.Fatalf("output = %q", out.String())
	}
}

// -m used to clear the note with an empty text. Now that it appends, an
// empty text has nothing to do, and says where clearing went.
func TestSetNoteWithEmptyTextPointsAtEdit(t *testing.T) {
	env, _, _ := testEnv(t)
	putWithNote(t, env, slots.Slot{Number: 7, Path: "/tmp/x", Note: "old"})

	err := Run(env, cli.Command{Action: cli.ActionSetNote, Ref: "7", Note: "  "})
	if err == nil || !strings.Contains(err.Error(), "dl -e 7") {
		t.Fatalf("err = %v, want a pointer at dl -e", err)
	}
	if text := pageText(t, env, 7); !strings.Contains(text, "old") {
		t.Fatalf("page = %q, want it untouched", text)
	}
}

// Renaming a slot whose page is still its default — the name — would
// rename the page and leave the note behind. A page with a note is fixed
// before the name changes.
func TestRenameKeepsAnExistingPage(t *testing.T) {
	env, _, _ := testEnv(t)
	putWithNote(t, env, slots.Slot{Number: 7, Name: "total", Path: "/tmp/x", Note: "made on the server"})
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "big"}); err != nil {
		t.Fatal(err)
	}
	if page := env.Store.PageOf(7); page != "total" {
		t.Fatalf("page = %q after the rename, want total", page)
	}
}

// With no page written yet there is nothing to keep, and the page follows
// the new name.
func TestRenameMovesAnUnwrittenPage(t *testing.T) {
	env, _, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Path: "/w/app"})
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "7", Name: "total"}); err != nil {
		t.Fatal(err)
	}
	if page := env.Store.PageOf(7); page != "total" {
		t.Fatalf("page = %q, want the new name", page)
	}
}
