package actions

import (
	"strings"
	"testing"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// The shell scripts feed --complete straight into their completion menus, so
// the output must be exactly one "word<TAB>display<TAB>description" line per
// candidate — nothing else.
func TestCompleteListsNumbersAndNames(t *testing.T) {
	env, out, _ := testEnv(t)
	env.Store.Put(slots.Slot{Number: 7, Name: "exam42", Path: "/tmp/a"})
	env.Store.Put(slots.Slot{Number: 8, Path: "/tmp/some dir"})

	if err := Run(env, cli.Command{Action: cli.ActionComplete}); err != nil {
		t.Fatal(err)
	}
	want := "7\t7 -- exam42\texam42\n8\t8 -- some dir\tsome dir\n"
	if out.String() != want {
		t.Fatalf("complete output = %q, want %q", out.String(), want)
	}
}

// An unnamed slot falls back to the directory base name, matching the
// listing, and an empty store completes to nothing.
func TestCompleteOnAnEmptyStorePrintsNothing(t *testing.T) {
	env, out, _ := testEnv(t)

	if err := Run(env, cli.Command{Action: cli.ActionComplete}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("complete output = %q, want nothing", out.String())
	}
}
