package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// The browser's second job, after "where was I": "which Claude sessions are
// working on this, and take me to one". Under the selected slot's note the
// pane lists the project's sessions, grouped by step. s (or tab) moves the
// cursor into that list; enter opens the session in a new terminal window
// and leaves the browser open, because the point is often to open several.

// sessionsMsg carries a fresh listing.
type sessionsMsg struct{ listing sessions.Listing }

// sessionPageMsg says how moving a session to another page went.
type sessionPageMsg struct {
	name, page string
	err        error
}

// loadSessions fetches the sessions in the background.
func (m Model) loadSessions() tea.Cmd {
	return func() tea.Msg { return sessionsMsg{listing: m.session.ListSessions()} }
}

// slotGroups is the selected slot's sessions, grouped as the pane shows
// them. It is nil when the cursor is not on a slot.
func (m Model) slotGroups() []sessions.Group {
	sl := m.selected()
	if sl == nil {
		return nil
	}
	page := m.pages[sl.Number]
	path := page.Path
	if path == "" {
		path = sl.DefaultPage()
	}
	return sessions.ForSlot(m.listing, path, sl.Path, page.SubPages)
}

// selectedSession is the session under the sessions cursor.
func (m Model) selectedSession() (sessions.Session, bool) {
	list := sessions.Flatten(m.slotGroups())
	if m.sessCursor < 0 || m.sessCursor >= len(list) {
		return sessions.Session{}, false
	}
	return list[m.sessCursor], true
}

// clampSessionCursor keeps the cursor on a session after the list changed,
// and leaves the sessions when there is none left to be on.
func (m Model) clampSessionCursor() Model {
	n := len(sessions.Flatten(m.slotGroups()))
	if m.sessCursor >= n {
		m.sessCursor = n - 1
	}
	if m.sessCursor < 0 {
		m.sessCursor = 0
	}
	if n == 0 && (m.mode == modeSessions || m.mode == modePickPage) {
		m.mode = modeList
	}
	return m
}

// sessionsBlock renders the slot's sessions for the pane: a heading, the
// sessions on the project page, then one sub-heading per step. at holds the
// line, within the block, of each session in display order.
func (m Model) sessionsBlock(sl slots.Slot) (block string, at []int) {
	var lines []string
	heading := styleHeader.Render("sessions")
	if m.listing.Remote() {
		heading += styleDim.Render(" on " + m.listing.Host)
	}
	lines = append(lines, heading)

	switch {
	case !m.sessLoaded:
		return strings.Join(append(lines, styleDim.Render("  loading…")), "\n"), nil
	case m.listing.Err != nil:
		lines = append(lines, styleStatus.Render("  "+m.listing.Err.Error())+styleDim.Render(" — R retries"))
		return strings.Join(lines, "\n"), nil
	}

	groups := m.slotGroups()
	selected := -1
	if m.mode == modeSessions || m.mode == modePickPage {
		selected = m.sessCursor
	}
	width := m.note.Width
	i := 0
	for gi, g := range groups {
		indent := "  "
		if gi > 0 {
			lines = append(lines, "  "+styleHeader.Render(g.Name))
			indent = "    "
		}
		if gi == 0 && len(g.Sessions) == 0 && len(groups) == 1 {
			lines = append(lines, styleDim.Render("  none yet — cs in the project starts one"))
		}
		if gi > 0 && len(g.Sessions) == 0 {
			lines = append(lines, styleDim.Render(indent+"—"))
		}
		for _, s := range g.Sessions {
			cursor := "  "
			if i == selected {
				cursor = styleCursor.Render("▸ ")
			}
			mark := styleDim.Render(sessions.Mark(s))
			if s.Running {
				mark = styleNumber.Render(sessions.Mark(s))
			}
			line := indent[2:] + cursor + mark + " " + s.Name
			var extra []string
			if d := sessions.Detail(g, s); d != "" {
				extra = append(extra, "["+d+"]")
			}
			if s.Description != "" {
				extra = append(extra, s.Description)
			}
			if len(extra) > 0 {
				line += "  " + styleDim.Render(strings.Join(extra, "  "))
			}
			at = append(at, len(lines))
			lines = append(lines, truncate(line, width))
			i++
		}
	}
	return strings.Join(lines, "\n"), at
}

// scrollToSession brings the selected session into the pane.
func (m *Model) scrollToSession() {
	content, at := m.paneContent()
	m.note.SetContent(content)
	if m.sessCursor < 0 || m.sessCursor >= len(at) {
		return
	}
	line := at[m.sessCursor]
	if line < m.note.YOffset {
		m.note.SetYOffset(line)
	}
	if h := m.note.Height; h > 0 && line >= m.note.YOffset+h {
		m.note.SetYOffset(line - h + 1)
	}
}

// enterSessions is s (or tab) on the list: the cursor moves into the
// selected slot's sessions.
func (m Model) enterSessions() (tea.Model, tea.Cmd) {
	if m.selected() == nil {
		m.status = m.emptyRowMessage("show the sessions of")
		return m, nil
	}
	if m.width > 0 && m.width < narrowMin {
		m.status = "too narrow to show sessions — widen the terminal, or use dl --sessions"
		return m, nil
	}
	switch {
	case !m.sessLoaded:
		m.status = "the sessions are still loading"
		return m, nil
	case m.listing.Err != nil:
		m.status = m.listing.Err.Error() + " — R retries"
		return m, nil
	case len(sessions.Flatten(m.slotGroups())) == 0:
		m.status = "no session for this project — cs in its directory starts one"
		return m, nil
	}
	m.mode = modeSessions
	m.sessCursor = 0
	m.scrollToSession()
	return m, nil
}

// refresh is R: fetch the sessions again and re-read the pages, which an
// editor or an agent may have changed since.
func (m Model) refresh() (tea.Model, tea.Cmd) {
	m.status = "refreshing the sessions and the notes…"
	return m, tea.Batch(m.loadSessions(), m.reload())
}

// handleSessionsKey is the keymap while the cursor is in the sessions.
func (m Model) handleSessionsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(sessions.Flatten(m.slotGroups()))
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "tab", "s", "q", "left", "h":
		m.mode = modeList
		m.refreshPane()
		return m, nil
	case "up", "k":
		if m.sessCursor > 0 {
			m.sessCursor--
		}
		m.scrollToSession()
		return m, nil
	case "down", "j":
		if m.sessCursor < n-1 {
			m.sessCursor++
		}
		m.scrollToSession()
		return m, nil
	case "ctrl+d", "pgdown":
		m.note.HalfViewDown()
		return m, nil
	case "ctrl+u", "pgup":
		m.note.HalfViewUp()
		return m, nil
	case "enter":
		s, ok := m.selectedSession()
		if !ok {
			return m, nil
		}
		if err := m.session.OpenSession(s.Name); err != nil {
			m.status = err.Error()
			return m, nil
		}
		m.status = fmt.Sprintf("opening %s in a new window", s.Name)
		return m, nil
	case "p":
		return m.startPickPage()
	case "R":
		return m.refresh()
	case "?":
		m.mode = modeHelp
		return m, nil
	}
	return m, nil
}

// startPickPage is p on a session: offer the project's page and each of its
// steps, starting from the one the session is on.
func (m Model) startPickPage() (tea.Model, tea.Cmd) {
	s, ok := m.selectedSession()
	if !ok {
		return m, nil
	}
	groups := m.slotGroups()
	m.pickPages = m.pickPages[:0]
	m.pickIdx = 0
	for i, g := range groups {
		m.pickPages = append(m.pickPages, g.Page)
		for _, gs := range g.Sessions {
			if gs.Name == s.Name {
				m.pickIdx = i
			}
		}
	}
	m.mode = modePickPage
	return m, nil
}

// handlePickPageKey chooses the page and, on enter, moves the session there
// with claude-session — over ssh when the sessions are on the server, so in
// the background.
func (m Model) handlePickPageKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.mode = modeSessions
		return m, nil
	case "left", "h", "up", "k", "shift+tab":
		if m.pickIdx > 0 {
			m.pickIdx--
		}
		return m, nil
	case "right", "l", "down", "j", "tab":
		if m.pickIdx < len(m.pickPages)-1 {
			m.pickIdx++
		}
		return m, nil
	case "enter":
		s, ok := m.selectedSession()
		m.mode = modeSessions
		if !ok || m.pickIdx >= len(m.pickPages) {
			return m, nil
		}
		page := m.pickPages[m.pickIdx]
		if page == s.Page {
			m.status = fmt.Sprintf("%s is already on %s", s.Name, page)
			return m, nil
		}
		m.status = fmt.Sprintf("moving %s to %s…", s.Name, page)
		session := m.session
		return m, func() tea.Msg {
			return sessionPageMsg{name: s.Name, page: page, err: session.SetSessionPage(s.Name, page)}
		}
	}
	return m, nil
}

// pickPrompt is the footer line of modePickPage.
func (m Model) pickPrompt() string {
	s, _ := m.selectedSession()
	page := ""
	if m.pickIdx < len(m.pickPages) {
		page = m.pickPages[m.pickIdx]
	}
	return styleStatus.Render(fmt.Sprintf("move %s to ‹ %s › — ←→ choose  ⏎ move  esc cancel", s.Name, page))
}
