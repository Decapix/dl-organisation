// Package sessions finds the Claude Code sessions that belong to a project.
//
// A session is a tmux session, usually running Claude, created by the user's
// claude-session script (cs). The script keeps a registry and prints it for
// programs with `claude-session ls --tsv`:
//
//	state <TAB> name <TAB> claude id <TAB> dir <TAB> created <TAB> page <TAB> description
//
// state is "running" when the tmux session is alive and "stopped" when only
// the registry remembers it (cs go resumes it). page is the notes page the
// session works on — a project ("total") or one of its steps
// ("total/étape 2") — and is how dl ties a session to a slot, even from the
// other machine where the directories are different.
//
// This package parses that, adds plain tmux sessions the registry does not
// know, decides which sessions belong to a slot and groups them by sub-page.
// Fetching (Source) and opening (Opener) are kept apart from the rules so the
// rules can be tested as plain functions.
package sessions

import (
	"sort"
	"strings"
)

// Session is one session as dl shows it.
type Session struct {
	Name        string
	Running     bool
	ID          string // Claude's session id; empty for a plain tmux session
	Dir         string
	Created     string // YYYY-MM-DD
	Page        string // notes page, may be empty
	Description string
}

// Listing is the result of asking for the sessions: the sessions, where they
// came from, and why there are none when something went wrong.
type Listing struct {
	Sessions []Session
	// Host is the machine they were fetched from over ssh, or "" for this
	// one. Directories only mean something on the machine they are on, so
	// remote sessions are matched to slots by page alone.
	Host string
	// Err is set when the sessions could not be listed, e.g. the server is
	// out of reach. The other fields are then empty.
	Err error
}

// Remote reports whether the listing came from another machine.
func (l Listing) Remote() bool { return l.Host != "" }

// ParseTSV reads `claude-session ls --tsv`. Lines that do not have at least
// the first six fields are skipped rather than failing the whole list: a
// registry line hand-edited wrong should cost that line, not every session.
func ParseTSV(out string) []Session {
	var list []Session
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 7)
		if len(f) < 6 || f[1] == "" {
			continue
		}
		s := Session{
			Running: f[0] == "running",
			Name:    f[1],
			ID:      f[2],
			Dir:     f[3],
			Created: f[4],
			Page:    strings.Trim(strings.TrimSpace(f[5]), "/"),
		}
		if len(f) == 7 {
			s.Description = strings.TrimSpace(f[6])
		}
		list = append(list, s)
	}
	return list
}

// ParseTmux reads `tmux list-sessions -F '#{session_name}\t#{session_path}'`.
// Every session tmux lists is running.
func ParseTmux(out string) []Session {
	var list []Session
	for _, line := range strings.Split(out, "\n") {
		name, dir, _ := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if name == "" {
			continue
		}
		list = append(list, Session{Name: name, Dir: dir, Running: true})
	}
	return list
}

// Merge adds to the registry's sessions the tmux sessions it does not know,
// so that a project's shell opened with plain `tmux new` shows up too.
func Merge(registry, tmux []Session) []Session {
	known := map[string]bool{}
	for _, s := range registry {
		known[s.Name] = true
	}
	out := append([]Session(nil), registry...)
	for _, s := range tmux {
		if !known[s.Name] {
			out = append(out, s)
			known[s.Name] = true
		}
	}
	return out
}

// Belongs reports whether a session is part of the project a slot is about.
//
// A session with a page belongs when the page is the slot's page or one
// under it — a step of the project. A session without one is matched by
// directory instead, the slot's or one below it; that only works on the
// machine the session runs on, so local says whether it does.
func Belongs(s Session, slotPage, slotDir string, local bool) bool {
	if s.Page != "" {
		return slotPage != "" && (s.Page == slotPage || strings.HasPrefix(s.Page, slotPage+"/"))
	}
	if !local || slotDir == "" || s.Dir == "" {
		return false
	}
	dir := strings.TrimRight(slotDir, "/")
	if dir == "" {
		return false // a slot on / would claim every session on the machine
	}
	return s.Dir == dir || strings.HasPrefix(s.Dir, dir+"/")
}

// Group is the sessions of one page of a project.
type Group struct {
	// Page is the page's full path: the project's page itself for the
	// first group, "project/step" for the others.
	Page string
	// Name is the step's name, or "" for the project itself.
	Name     string
	Sessions []Session
}

// ForSlot picks out a slot's sessions and arranges them the way the browser
// shows them: first the ones on the project page itself (and the ones matched
// by directory, which have no page to go by), then one group per sub-page.
//
// Every sub-page gets its group, with or without sessions, so the list also
// shows the project's structure: where the work stands, and which steps have
// nobody on them. A session on a page under a step (project/step/detail)
// goes with that step. A step that only exists in a session's page — no
// note written for it yet — gets a group after the others.
//
// Within a group, running sessions come before stopped ones; otherwise the
// order is the registry's, which is the order they were created in.
func ForSlot(l Listing, slotPage, slotDir string, subPages []string) []Group {
	project := Group{Page: slotPage}
	steps := make([]Group, 0, len(subPages))
	index := map[string]int{}
	for _, name := range subPages {
		index[name] = len(steps)
		steps = append(steps, Group{Page: slotPage + "/" + name, Name: name})
	}

	for _, s := range l.Sessions {
		if !Belongs(s, slotPage, slotDir, !l.Remote()) {
			continue
		}
		rest := strings.TrimPrefix(s.Page, slotPage+"/")
		if s.Page == "" || s.Page == slotPage || rest == s.Page {
			project.Sessions = append(project.Sessions, s)
			continue
		}
		step, _, _ := strings.Cut(rest, "/")
		i, ok := index[step]
		if !ok {
			i = len(steps)
			index[step] = i
			steps = append(steps, Group{Page: slotPage + "/" + step, Name: step})
		}
		steps[i].Sessions = append(steps[i].Sessions, s)
	}

	groups := append([]Group{project}, steps...)
	for i := range groups {
		sort.SliceStable(groups[i].Sessions, func(a, b int) bool {
			return groups[i].Sessions[a].Running && !groups[i].Sessions[b].Running
		})
	}
	return groups
}

// Flatten lists the sessions of some groups in display order. The browser's
// cursor moves along this list.
func Flatten(groups []Group) []Session {
	var out []Session
	for _, g := range groups {
		out = append(out, g.Sessions...)
	}
	return out
}

// Detail is the part of a session's page below its group's page, or "" when
// the session sits on the group's page itself. It is shown next to the
// session so that a session two levels down says where it is.
func Detail(g Group, s Session) string {
	if s.Page == "" || s.Page == g.Page {
		return ""
	}
	return strings.TrimPrefix(s.Page, g.Page+"/")
}

// Mark is the state glyph: ● running, ○ stopped.
func Mark(s Session) string {
	if s.Running {
		return "●"
	}
	return "○"
}

// ShellQuote quotes s for a POSIX shell: in single quotes, with any single
// quote inside closed, escaped and reopened. Pages carry spaces and accents,
// and both the ssh remote command and $DL_OPEN_CMD go through a shell.
func ShellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("-_./=:@%+,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
