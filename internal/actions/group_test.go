package actions

import (
	"fmt"
	"testing"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/editor"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// fill puts slots 1..n in the store, named s1, s2...
func fill(env *Env, numbers ...int) {
	for _, n := range numbers {
		env.Store.Put(slots.Slot{Number: n, Name: fmt.Sprintf("s%d", n), Path: fmt.Sprintf("/tmp/s%d", n)})
	}
}

func groupSpans(st *slots.Store) string {
	s := ""
	for _, g := range st.Groups() {
		s += fmt.Sprintf("%s:%d-%d ", g.Letter, g.From, g.To)
	}
	return s
}

func TestGroupLetterListsTheGroup(t *testing.T) {
	env, out, _ := testEnv(t)
	fill(env, 1, 2, 3, 4)
	if err := Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "3"}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "a"}); err != nil {
		t.Fatal(err)
	}
	want := "1   -- s1\n2   -- s2\n3   -- s3\n"
	if out.String() != want {
		t.Fatalf("dl a = %q, want %q", out.String(), want)
	}
}

// Letters run a, b, c from the top, so a group made above another one takes
// its letter.
func TestLettersFollowTheOrder(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2, 3, 4, 5, 6)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "5", To: "6"})
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "2"})
	if got := groupSpans(env.Store); got != "a:1-2 b:5-6 " {
		t.Fatalf("groups = %q", got)
	}
}

func TestCompleteDrawsGroupsAsATree(t *testing.T) {
	env, out, _ := testEnv(t)
	fill(env, 1, 2, 3, 4)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "3"})
	out.Reset()
	if err := Run(env, cli.Command{Action: cli.ActionComplete}); err != nil {
		t.Fatal(err)
	}
	want := "a\ta  -- s1, s2, s3\ts1, s2, s3\n" +
		"1\ta  1 -- s1\ts1\n" +
		"2\t│  2 -- s2\ts2\n" +
		"3\t└  3 -- s3\ts3\n" +
		"4\t   4 -- s4\ts4\n"
	if out.String() != want {
		t.Fatalf("complete =\n%q\nwant\n%q", out.String(), want)
	}
}

// `dl a <TAB>` offers only group a's slots.
func TestCompleteAGroupOffersItsSlots(t *testing.T) {
	env, out, _ := testEnv(t)
	fill(env, 1, 2, 3, 4)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "2", To: "3"})
	out.Reset()
	if err := Run(env, cli.Command{Action: cli.ActionComplete, Group: "a"}); err != nil {
		t.Fatal(err)
	}
	if want := "2\t2 -- s2\ts2\n3\t3 -- s3\ts3\n"; out.String() != want {
		t.Fatalf("complete a = %q, want %q", out.String(), want)
	}
}

// `dl a 3` goes to slot 3, and refuses a slot outside the group.
func TestCDScopedToAGroup(t *testing.T) {
	env, _, _ := testEnv(t)
	for _, n := range []int{1, 2, 3} {
		env.Store.Put(slots.Slot{Number: n, Name: fmt.Sprintf("s%d", n), Path: t.TempDir()})
	}
	env.CDFile = t.TempDir() + "/cd"
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "2", To: "3"})
	if err := Run(env, cli.Command{Action: cli.ActionCD, Group: "a", Ref: "3"}); err != nil {
		t.Fatalf("dl a 3: %v", err)
	}
	if err := Run(env, cli.Command{Action: cli.ActionCD, Group: "a", Ref: "1"}); err == nil {
		t.Fatal("dl a 1 went to a slot outside the group")
	}
}

func TestMoveIntoAGroupJoinsIt(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2, 3, 4, 5)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "3"})
	// 5 lands on 2: 2 and 3 shift down to 3 and 4, and all three stay in a.
	if err := Run(env, cli.Command{Action: cli.ActionMove, Ref: "5", To: "2"}); err != nil {
		t.Fatal(err)
	}
	if got := groupSpans(env.Store); got != "a:1-4 " {
		t.Fatalf("groups = %q, want a:1-4", got)
	}
}

func TestMoveOutOfAGroupLeavesIt(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2, 3, 4, 5)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "3"})
	if err := Run(env, cli.Command{Action: cli.ActionMove, Ref: "1", To: "5"}); err != nil {
		t.Fatal(err)
	}
	if got := groupSpans(env.Store); got != "a:1-2 " {
		t.Fatalf("groups = %q, want a:1-2", got)
	}
}

// Reordering inside a group keeps every member, ends included.
func TestMoveWithinAGroupKeepsIt(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2, 3, 4)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "3"})
	if err := Run(env, cli.Command{Action: cli.ActionMove, Ref: "1", To: "3"}); err != nil {
		t.Fatal(err)
	}
	if got := groupSpans(env.Store); got != "a:1-3 " {
		t.Fatalf("groups = %q, want a:1-3", got)
	}
}

func TestCompactCarriesGroups(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 5, 6, 9)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "5", To: "9"})
	if err := Run(env, cli.Command{Action: cli.ActionCompact}); err != nil {
		t.Fatal(err)
	}
	if got := groupSpans(env.Store); got != "a:2-4 " {
		t.Fatalf("groups = %q, want a:2-4", got)
	}
}

func TestUngroupKeepsTheSlots(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "2"})
	if err := Run(env, cli.Command{Action: cli.ActionUngroup, Ref: "2"}); err != nil {
		t.Fatal(err)
	}
	if got := groupSpans(env.Store); got != "" || env.Store.Len() != 2 {
		t.Fatalf("groups = %q, %d slots", got, env.Store.Len())
	}
}

func TestNamedGroupIsReachableByNameAndShowsItsNote(t *testing.T) {
	env, out, _ := testEnv(t)
	fill(env, 1, 2, 3)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "2"})
	if err := Run(env, cli.Command{Action: cli.ActionGroupName, Ref: "2", Name: "work"}); err != nil {
		t.Fatal(err)
	}
	env.Editor = &editor.Fake{Result: "the client projects"}
	if err := Run(env, cli.Command{Action: cli.ActionGroupEdit, Ref: "1"}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "work"}); err != nil {
		t.Fatal(err)
	}
	want := "a  work\n1   -- s1\n2   -- s2\n\nthe client projects\n"
	if out.String() != want {
		t.Fatalf("dl work = %q, want %q", out.String(), want)
	}
}

func TestGroupNamesAreValidated(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 1, 2, 3, 4)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "2"})
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "3", To: "4"})
	Run(env, cli.Command{Action: cli.ActionGroupName, Ref: "3", Name: "taken"})
	for _, name := range []string{"b", "12", "two words", "s1", "taken"} {
		if err := Run(env, cli.Command{Action: cli.ActionGroupName, Ref: "1", Name: name}); err == nil {
			t.Errorf("group name %q was accepted", name)
		}
	}
	// And a slot cannot take a group's name either.
	if err := Run(env, cli.Command{Action: cli.ActionRename, Ref: "1", Name: "taken"}); err == nil {
		t.Error("a slot took a group's name")
	}
}

// The name and note belong to the group, not to its numbers: they survive
// a move, a compact and a resize.
func TestGroupNameSurvivesRenumbering(t *testing.T) {
	env, _, _ := testEnv(t)
	fill(env, 2, 3, 6, 7)
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "6", To: "7"})
	Run(env, cli.Command{Action: cli.ActionGroupName, Ref: "6", Name: "work"})
	Run(env, cli.Command{Action: cli.ActionMove, Ref: "2", To: "7"})
	Run(env, cli.Command{Action: cli.ActionCompact})
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "2", To: "4"})
	g, ok := env.Store.GroupByName("work")
	if !ok || g.From != 2 || g.To != 4 {
		t.Fatalf("group work = %+v, %v; want 2-4", g, ok)
	}
}

// Arriving in a grouped slot prints the group's information first.
func TestCDIntoAGroupedSlotPrintsTheGroupFirst(t *testing.T) {
	env, out, _ := testEnv(t)
	env.CDFile = t.TempDir() + "/cd"
	putWithNote(t, env, slots.Slot{Number: 1, Name: "api", Path: t.TempDir(), Note: "fix the retry loop"})
	env.Store.Put(slots.Slot{Number: 2, Name: "front", Path: t.TempDir()})
	Run(env, cli.Command{Action: cli.ActionGroup, Ref: "1", To: "2"})
	Run(env, cli.Command{Action: cli.ActionGroupName, Ref: "1", Name: "work"})
	env.Editor = &editor.Fake{Result: "client projects"}
	Run(env, cli.Command{Action: cli.ActionGroupEdit, Ref: "1"})
	out.Reset()
	if err := Run(env, cli.Command{Action: cli.ActionCD, Ref: "1"}); err != nil {
		t.Fatal(err)
	}
	want := "group a  work\nclient projects\n\n1 api\nfix the retry loop\n"
	if out.String() != want {
		t.Fatalf("dl 1 = %q, want %q", out.String(), want)
	}
}
