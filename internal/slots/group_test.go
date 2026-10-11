package slots

import "testing"

// Groups survive a save and a reload, with their ends trimmed to occupied
// slots and their letters recomputed.
func TestGroupsPersist(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenForUpdate(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{2, 3, 5, 8, 9} {
		st.Put(Slot{Number: n, Path: "/tmp"})
	}
	if _, err := st.AddGroup(1, 6); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroup(8, 9); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	st.Close()

	ro, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := ro.Groups()
	if len(got) != 2 || got[0] != (Group{From: 2, To: 5, Letter: "a"}) || got[1] != (Group{From: 8, To: 9, Letter: "b"}) {
		t.Fatalf("groups = %+v", got)
	}
}

// Grouping over an existing group replaces it, which is how one is resized.
func TestAddGroupReplacesOverlaps(t *testing.T) {
	st, _ := OpenForUpdate(t.TempDir())
	defer st.Close()
	for n := 1; n <= 5; n++ {
		st.Put(Slot{Number: n, Path: "/tmp"})
	}
	st.AddGroup(1, 2)
	st.AddGroup(4, 5)
	if _, err := st.AddGroup(2, 4); err != nil {
		t.Fatal(err)
	}
	got := st.Groups()
	if len(got) != 1 || got[0].From != 2 || got[0].To != 4 {
		t.Fatalf("groups = %+v, want one group 2-4", got)
	}
}

func TestAddGroupOverEmptySlotsFails(t *testing.T) {
	st, _ := OpenForUpdate(t.TempDir())
	defer st.Close()
	st.Put(Slot{Number: 1, Path: "/tmp"})
	if _, err := st.AddGroup(3, 6); err == nil {
		t.Fatal("grouping empty slots succeeded")
	}
}

func TestDeletingAnEndShrinksTheGroup(t *testing.T) {
	st, _ := OpenForUpdate(t.TempDir())
	defer st.Close()
	for n := 1; n <= 3; n++ {
		st.Put(Slot{Number: n, Path: "/tmp"})
	}
	st.AddGroup(1, 3)
	st.Delete(3)
	if g := st.Groups(); len(g) != 1 || g[0].To != 2 {
		t.Fatalf("groups = %+v, want a:1-2", g)
	}
}
