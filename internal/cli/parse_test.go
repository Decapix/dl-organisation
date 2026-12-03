package cli

import (
	"errors"
	"testing"
)

func TestParseTable(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		want Command
	}{
		{"bare opens the TUI", nil, Command{Action: ActionTUI}},
		{"bare ref is a cd", []string{"7"}, Command{Action: ActionCD, Ref: "7"}},
		{"complete is plumbing for the shells", []string{"--complete"}, Command{Action: ActionComplete}},
		{"named ref is a cd", []string{"exam42"}, Command{Action: ActionCD, Ref: "exam42"}},
		{"explicit short cd", []string{"-c", "7"}, Command{Action: ActionCD, Ref: "7"}},
		{"cd scoped to a group", []string{"a", "7"}, Command{Action: ActionCD, Group: "a", Ref: "7"}},
		{"complete a group", []string{"--complete", "a"}, Command{Action: ActionComplete, Group: "a"}},
		{"explicit long cd", []string{"--cd", "7"}, Command{Action: ActionCD, Ref: "7"}},

		{"set with no ref", []string{"-s"}, Command{Action: ActionSet}},
		{"set with ref", []string{"-s", "7"}, Command{Action: ActionSet, Ref: "7"}},
		{"set long", []string{"--set", "7"}, Command{Action: ActionSet, Ref: "7"}},
		{"set with name", []string{"-s", "7", "-n", "exam42"},
			Command{Action: ActionSet, Ref: "7", Name: "exam42"}},
		{"set with note", []string{"-s", "7", "-m", "fix the loop"},
			Command{Action: ActionSet, Ref: "7", Note: "fix the loop"}},
		{"set with edit", []string{"-s", "7", "-e"},
			Command{Action: ActionSet, Ref: "7", Edit: true}},
		{"set with reset", []string{"-s", "7", "-r"},
			Command{Action: ActionSet, Ref: "7", Reset: true}},
		{"set with everything", []string{"-s", "7", "-r", "-n", "x", "-e"},
			Command{Action: ActionSet, Ref: "7", Reset: true, Name: "x", Edit: true}},
		{"flags may precede the ref", []string{"-s", "-n", "x", "7"},
			Command{Action: ActionSet, Ref: "7", Name: "x"}},
		{"long flag with equals", []string{"-s", "7", "--name=exam42"},
			Command{Action: ActionSet, Ref: "7", Name: "exam42"}},
		{"a note that looks like the ref is still the note",
			[]string{"-s", "7", "-m", "7"},
			Command{Action: ActionSet, Ref: "7", Note: "7"}},

		{"see", []string{"-l"}, Command{Action: ActionSee}},
		{"see long", []string{"--list"}, Command{Action: ActionSee}},
		{"see long form", []string{"-l", "-v"}, Command{Action: ActionSee, Long: true}},
		{"see quiet", []string{"-l", "-q"}, Command{Action: ActionSee, Quiet: true}},

		{"edit as an action", []string{"-e", "7"}, Command{Action: ActionEdit, Ref: "7"}},
		{"reset as an action", []string{"-r", "7"}, Command{Action: ActionReset, Ref: "7"}},
		{"delete", []string{"-d", "7"}, Command{Action: ActionDelete, Ref: "7"}},
		{"path", []string{"-p", "7"}, Command{Action: ActionPath, Ref: "7"}},
		{"about", []string{"-a", "7"}, Command{Action: ActionAbout, Ref: "7"}},
		{"about after the ref", []string{"7", "-a"}, Command{Action: ActionAbout, Ref: "7"}},
		{"about long", []string{"--about", "exam42"}, Command{Action: ActionAbout, Ref: "exam42"}},
		{"rename as an action", []string{"-n", "7", "exam42"},
			Command{Action: ActionRename, Ref: "7", Name: "exam42"}},
		{"set note as an action", []string{"-m", "7", "fix the loop"},
			Command{Action: ActionSetNote, Ref: "7", Note: "fix the loop"}},

		{"move", []string{"--move", "7", "2"}, Command{Action: ActionMove, Ref: "7", To: "2"}},
		{"move by name", []string{"--move", "exam42", "2"},
			Command{Action: ActionMove, Ref: "exam42", To: "2"}},
		{"move help", []string{"--move", "-h"},
			Command{Action: ActionHelp, HelpFor: ActionMove}},
		{"compact", []string{"--compact"}, Command{Action: ActionCompact}},
		{"compact help", []string{"--compact", "-h"},
			Command{Action: ActionHelp, HelpFor: ActionCompact}},
		{"doctor", []string{"doctor"}, Command{Action: ActionDoctor}},
		{"init", []string{"init", "zsh"}, Command{Action: ActionInit, Shell: "zsh"}},
		{"version", []string{"--version"}, Command{Action: ActionVersion}},
		{"upgrade", []string{"--upgrade"}, Command{Action: ActionUpgrade}},

		{"page prints", []string{"--page", "7"}, Command{Action: ActionPage, Ref: "7"}},
		{"page sets", []string{"--page", "7", "total/étape 2"},
			Command{Action: ActionPage, Ref: "7", Page: "total/étape 2", PageSet: true}},
		{"page set to empty resets it", []string{"--page", "7", ""},
			Command{Action: ActionPage, Ref: "7", PageSet: true}},
		{"page help", []string{"--page", "-h"}, Command{Action: ActionHelp, HelpFor: ActionPage}},
		{"page of a directory", []string{"--page-of", "/srv/total/src"},
			Command{Action: ActionPageOf, Dir: "/srv/total/src"}},
		{"sessions", []string{"--sessions", "total"}, Command{Action: ActionSessions, Ref: "total"}},
		{"sync", []string{"sync"}, Command{Action: ActionSync}},
		{"sync help", []string{"sync", "--help"}, Command{Action: ActionHelp, HelpFor: ActionSync}},
		// Like doctor, sync is a word only in first position, so a slot
		// named sync stays reachable.
		{"a slot named sync", []string{"-c", "sync"}, Command{Action: ActionCD, Ref: "sync"}},

		{"global help", []string{"-h"}, Command{Action: ActionHelp, HelpFor: ActionTUI}},
		{"global help long", []string{"--help"}, Command{Action: ActionHelp, HelpFor: ActionTUI}},
		{"action help", []string{"-s", "-h"}, Command{Action: ActionHelp, HelpFor: ActionSet}},
		{"action help long", []string{"--cd", "--help"}, Command{Action: ActionHelp, HelpFor: ActionCD}},
		{"help before the action still works", []string{"-h", "-s"},
			Command{Action: ActionHelp, HelpFor: ActionSet}},
		{"init help", []string{"init", "-h"}, Command{Action: ActionHelp, HelpFor: ActionInit}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(c.argv)
			if err != nil {
				t.Fatalf("Parse(%q) returned an error: %v", c.argv, err)
			}
			if got != c.want {
				t.Fatalf("Parse(%q) =\n  %+v\nwant\n  %+v", c.argv, got, c.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		argv []string
	}{
		{"unknown short flag", []string{"-x"}},
		{"unknown long flag", []string{"--nope"}},
		{"two actions", []string{"-c", "-l", "7"}},
		{"two actions long", []string{"--set", "--delete", "7"}},
		{"cd without a ref", []string{"-c"}},
		{"delete without a ref", []string{"-d"}},
		{"path without a ref", []string{"-p"}},
		{"about without a ref", []string{"-a"}},
		{"about and cd together", []string{"-c", "7", "-a"}},
		{"edit without a ref", []string{"-e"}},
		{"reset without a ref", []string{"-r"}},
		{"rename without a name", []string{"-n", "7"}},
		{"set note without text", []string{"-m", "7"}},
		{"too many positionals", []string{"7", "8", "9"}},
		{"see takes no ref", []string{"-l", "7"}},
		{"compact takes no ref", []string{"--compact", "7"}},
		{"move needs a target", []string{"--move", "7"}},
		{"move takes exactly two", []string{"--move", "7", "2", "3"}},
		{"compact is an action of its own", []string{"--compact", "-l"}},
		{"long and quiet together", []string{"-l", "-v", "-q"}},
		{"name modifier without a value", []string{"-s", "7", "-n"}},
		{"note modifier without a value", []string{"-s", "7", "-m"}},
		{"init without a shell", []string{"init"}},
		{"init with an unknown shell", []string{"init", "csh"}},
		{"long form outside see", []string{"-s", "-v"}},
		{"quiet outside see", []string{"-c", "7", "-q"}},
		{"flag bundling is not supported", []string{"-sl"}},
		{"page without a ref", []string{"--page"}},
		{"page with too much", []string{"--page", "7", "a", "b"}},
		{"page-of without a dir", []string{"--page-of"}},
		{"sessions without a ref", []string{"--sessions"}},
		{"sync takes no arguments", []string{"sync", "now"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Parse(c.argv); err == nil {
				t.Fatalf("Parse(%q) = nil error, want a usage error", c.argv)
			}
		})
	}
}

// Every parse failure must be a *UsageError so main can exit 2 and point at
// the right help page.
func TestParseErrorsAreUsageErrors(t *testing.T) {
	_, err := Parse([]string{"-s", "-v"})
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("error type = %T, want *UsageError", err)
	}
	if ue.Action != ActionSet {
		t.Fatalf("UsageError.Action = %v, want %v", ue.Action, ActionSet)
	}
}
