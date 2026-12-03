// Package cli turns argv into a Command value. It knows nothing about the
// store, the filesystem, or rendering, which makes the whole grammar testable
// as a pure function.
package cli

import "fmt"

// Action is the single operation an invocation performs.
type Action int

const (
	ActionTUI      Action = iota // bare `dl`
	ActionCD                     // dl <ref>, dl -c <ref>
	ActionSet                    // dl -l [ref]
	ActionSee                    // dl -l
	ActionEdit                   // dl -e <ref>
	ActionReset                  // dl -r <ref>
	ActionDelete                 // dl -d <ref>
	ActionPath                   // dl -p <ref>
	ActionAbout                  // dl -a <ref>
	ActionRename                 // dl -n <ref> <name>
	ActionSetNote                // dl -m <ref> <text>: append to the page
	ActionMove                   // dl --move <ref> <to>
	ActionCompact                // dl --compact
	ActionDoctor                 // dl doctor
	ActionInit                   // dl init <shell>
	ActionHelp                   // dl -h, dl <action> -h
	ActionVersion                // dl --version
	ActionComplete               // dl --complete; plumbing for shell tab completion
	ActionUpgrade                // dl --upgrade
	ActionPage                   // dl --page <ref> [page]
	ActionPageOf                 // dl --page-of <dir>
	ActionSessions               // dl --sessions <ref>
	ActionSync                   // dl sync

	// The browser builds these two itself; the command line has no flag for
	// them, because a group is something you draw while looking at the list.
	ActionGroup     // group slots Ref..To
	ActionUngroup   // dissolve the group slot Ref sits in
	ActionGroupName // name the group slot Ref sits in
	ActionGroupEdit // edit the note of the group slot Ref sits in
)

// String is used by help lookup and by error messages.
func (a Action) String() string {
	switch a {
	case ActionTUI:
		return "tui"
	case ActionCD:
		return "--cd"
	case ActionSet:
		return "--set"
	case ActionSee:
		return "--list"
	case ActionEdit:
		return "--edit"
	case ActionReset:
		return "--reset"
	case ActionDelete:
		return "--delete"
	case ActionPath:
		return "--path"
	case ActionAbout:
		return "--about"
	case ActionRename:
		return "--name"
	case ActionSetNote:
		return "--note"
	case ActionMove:
		return "--move"
	case ActionCompact:
		return "--compact"
	case ActionDoctor:
		return "doctor"
	case ActionInit:
		return "init"
	case ActionHelp:
		return "--help"
	case ActionVersion:
		return "--version"
	case ActionComplete:
		return "--complete"
	case ActionUpgrade:
		return "--upgrade"
	case ActionPage:
		return "--page"
	case ActionPageOf:
		return "--page-of"
	case ActionSessions:
		return "--sessions"
	case ActionSync:
		return "sync"
	case ActionGroup:
		return "group"
	case ActionUngroup:
		return "ungroup"
	case ActionGroupName:
		return "group name"
	case ActionGroupEdit:
		return "group note"
	}
	return "unknown"
}

// Command is a fully parsed invocation.
type Command struct {
	Action Action
	Ref    string // slot reference, when the action takes one
	Name   string // -n value
	Note   string // -m value: a line to append to the page
	To     string // --move target slot number
	Edit   bool   // -e alongside -s
	Reset  bool   // -r alongside -s
	Long   bool   // -v on --list
	Quiet  bool   // -q on --list
	Shell  string // `init` argument
	Group  string // `dl a 7`: the group the ref must belong to; --complete a: the group to complete

	// Page is --page's second operand, and PageSet says there was one:
	// `dl --page 7` prints the page, `dl --page 7 ""` puts it back to the
	// default.
	Page    string
	PageSet bool
	Dir     string // --page-of operand

	// HelpFor is the action whose help to print when Action is ActionHelp.
	// ActionTUI means the global overview.
	HelpFor Action
}

// UsageError is a mistake in how the command was typed, as opposed to a
// runtime failure. main maps it to exit code 2 and prints the action's help
// pointer rather than the global help page.
type UsageError struct {
	Msg    string
	Action Action // the action the user was reaching for, for the help pointer
}

func (e *UsageError) Error() string { return e.Msg }

// usagef builds a UsageError tied to an action.
func usagef(a Action, format string, args ...any) *UsageError {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Action: a}
}
