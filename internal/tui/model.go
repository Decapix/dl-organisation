// Package tui is dl's interactive browser. It owns no behaviour of its own:
// every key that changes something builds a cli.Command and hands it to the
// same actions the command line uses. Model.Update is a pure function of
// state and message, which is what makes the whole interaction testable
// without a terminal.
package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/sessions"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Session is what the browser needs from the store, the notes vault and the
// Claude sessions. actions.Session implements it; the tests use a fake.
type Session interface {
	Slots() ([]slots.Slot, error)
	Groups() ([]slots.Group, error)
	Pages() (map[int]notes.Page, error) // every slot's page, by number
	Run(cmd cli.Command, out io.Writer) error
	CurrentDir() string // what `a` would save
	HomeDir() string    // for shortening paths for display

	// SyncNotes pulls the notes vault. It may take seconds, so the
	// browser calls it in the background, as it does ListSessions.
	SyncNotes() error
	ListSessions() sessions.Listing
	OpenSession(name string) error
	SetSessionPage(name, page string) error
}

// mode is which input the browser is currently taking.
type mode int

const (
	modeList mode = iota
	modeFilter
	modeRename
	modeConfirm
	modeOrganize
	modeHelp
	modeSessions // the cursor is in the selected slot's sessions
	modePickPage // choosing the page to move a session to
)

// Layout constants. Below wideMin the note moves under the list; below
// narrowMin it is dropped entirely.
const (
	wideMin   = 80
	narrowMin = 60

	// header, its blank line, and the footer's two rows (status and hints).
	chromeRows = 4
)

// listPaneWidth is how wide the list pane gets. The list takes the larger
// share because a truncated path is harder to recognise than a wrapped note.
func listPaneWidth(total int) int {
	if total >= wideMin {
		return total * 55 / 100
	}
	return total - 2
}

// notePaneWidth is the whole width of the note block, border and padding
// included.
func notePaneWidth(total int) int {
	w := total - 2
	if total >= wideMin {
		w = total - listPaneWidth(total) - 3 // gap, border and padding
	}
	if w < 1 {
		return 1
	}
	return w
}

// noteChrome is the columns notePaneWidth spends on the left border and the
// padding beside it.
const noteChrome = 2

// noteContentWidth is how wide the viewport inside the note block may be.
// Setting the viewport to notePaneWidth instead would overflow the block by
// exactly these two columns, wrapping every full-width line and pushing the
// body one row taller than the layout budgeted for.
func noteContentWidth(total int) int {
	if total < wideMin {
		return notePaneWidth(total) // stacked: no border, no padding
	}
	w := notePaneWidth(total) - noteChrome
	if w < 1 {
		return 1
	}
	return w
}

// bodyRows is how many rows the list and the note have to share, after the
// header, its blank line and the footer are taken out.
func bodyRows(height int) int {
	h := height - chromeRows
	if h < 1 {
		return 1
	}
	return h
}

// listRows is how many slot rows fit on screen. Side by side the list gets
// the whole body; stacked it gets the larger share, because the list is what
// you steer with and the note can be scrolled.
func listRows(width, height int) int {
	body := bodyRows(height)
	if width >= wideMin || width < narrowMin {
		return body
	}
	rows := body * 60 / 100
	if rows < 1 {
		return 1
	}
	return rows
}

// notePaneHeight is how many rows the note pane gets.
func notePaneHeight(width, height int) int {
	if width < narrowMin {
		return 0 // no note pane at all
	}
	if width >= wideMin {
		return bodyRows(height)
	}
	h := bodyRows(height) - listRows(width, height)
	if h < 1 {
		return 1
	}
	return h
}

// Model is the browser's whole state.
type Model struct {
	session Session

	slots  []slots.Slot       // everything the store holds
	groups []slots.Group      // the store's groups, lettered
	pages  map[int]notes.Page // each slot's page in the notes vault
	view   []row              // the lines on screen: slots, and the holes between them
	cursor int                // index into view

	// top is the first row of view that is on screen. The list is windowed
	// rather than drawn whole: a full-screen program that renders more lines
	// than the terminal has scrolls its own footer away.
	top int

	mode   mode
	status string // the last action's output or error, shown in the footer

	// filter is the query typed after `/`. It stays applied when the user
	// returns to the list, so you can filter and then act on what is left.
	filter textinput.Model

	// note is the right-hand pane. It is a viewport so that a note longer
	// than the screen can be scrolled rather than truncated.
	note viewport.Model

	// rename is the inline input shown by `n`. renameGroup is set when it
	// names the group under the cursor rather than the slot, which is what
	// n does in organize mode.
	rename       textinput.Model
	renameGroup  bool
	renameReturn mode // where a group rename goes back to

	// confirmPrompt is the question shown in modeConfirm, and confirmCmd is
	// what answering yes would run. A single keystroke destroying something
	// deserves a question; a typed command line does not.
	confirmPrompt string
	confirmCmd    cli.Command

	// confirmGroupCmd, when set, is a second answer: g runs it, and s runs
	// confirmCmd. It is how d inside a group asks which of the two to
	// delete. confirmReturn is the mode to go back to afterwards, so that a
	// delete from organize mode does not drop you out of it.
	confirmGroupCmd *cli.Command
	confirmReturn   mode

	// picked is the slot number being carried in organize mode, or 0 when
	// nothing is held. Reordering is a two-step gesture — pick up, move,
	// put down — because a one-shot "move slot 7 to 2" is hard to aim
	// without seeing the list slide.
	picked int

	// anchor is the row a group selection started on, when selecting is
	// set. The selection runs from there to the cursor, either way round.
	anchor    int
	selecting bool

	width, height int

	// finalOutput is printed to stdout after the program exits, so the note
	// a jump prints survives the alternate screen being torn down.
	finalOutput string

	// exists reports whether a slot's directory is still there. It is a seam
	// so that layout tests can pin the marker column without creating real
	// directories. Nil means the real filesystem check.
	exists func(path string) bool

	// listing is every Claude session, fetched once in the background when
	// the browser opens and again on R; sessLoaded is false until the first
	// answer arrives. Fetching from the server can take seconds, and the
	// list is the same for every slot, so it is not refetched per slot.
	listing    sessions.Listing
	sessLoaded bool

	// sessCursor is the selected session, an index into the selected
	// slot's sessions in display order, while mode is modeSessions.
	sessCursor int

	// pickPages are the pages a session can be moved to — the project's and
	// its steps' — and pickIdx the one on offer, in modePickPage.
	pickPages []string
	pickIdx   int
}

// New builds a browser over a session. Call Run rather than using this
// directly, except in tests.
func New(s Session) Model {
	in := textinput.New()
	in.Prompt = "/"
	in.Placeholder = "name, path or note"

	ren := textinput.New()
	ren.Prompt = "name: "
	ren.CharLimit = 40

	return Model{session: s, filter: in, rename: ren}
}

// slotExists reports whether a slot is still valid, through the seam when
// there is one.
func (m Model) slotExists(sl slots.Slot) bool {
	if m.exists != nil {
		return m.exists(sl.Path)
	}
	return sl.Exists()
}

// Init loads the slots and their pages at once, and starts the two slow
// things in the background: pulling the notes from the other machine, and
// listing the sessions. The list is usable before either answers.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.reload(), m.syncNotes(), m.loadSessions())
}

// reloadMsg carries a fresh slot list, its groups and pages, or the error
// that stopped it.
type reloadMsg struct {
	slots  []slots.Slot
	groups []slots.Group
	pages  map[int]notes.Page
	err    error
}

// reload re-reads the store and the pages. It is a command rather than a
// direct call so that a save made in another shell is picked up the same
// way as one made here.
func (m Model) reload() tea.Cmd {
	return func() tea.Msg {
		got, err := m.session.Slots()
		if err != nil {
			return reloadMsg{err: err}
		}
		groups, err := m.session.Groups()
		if err != nil {
			return reloadMsg{err: err}
		}
		pages, err := m.session.Pages()
		return reloadMsg{slots: got, groups: groups, pages: pages, err: err}
	}
}

// notesSyncedMsg says the background pull is over.
type notesSyncedMsg struct{ err error }

// syncNotes pulls the notes vault in the background.
func (m Model) syncNotes() tea.Cmd {
	return func() tea.Msg { return notesSyncedMsg{err: m.session.SyncNotes()} }
}

// selectedRow is the line under the cursor. Its zero value is a row covering
// no slot number, which every caller treats as "nothing here".
func (m Model) selectedRow() row {
	if m.cursor < 0 || m.cursor >= len(m.view) {
		return row{}
	}
	return m.view[m.cursor]
}

// selected is the slot under the cursor, or nil when the cursor is on an
// empty row or the list is empty. Returning nil for an empty row is what
// makes every slot key a no-op there without each one having to check.
func (m Model) selected() *slots.Slot {
	return m.selectedRow().slot
}

// slotCount is how many real slots the view holds, which is what the header
// reports: an empty row is not a slot.
func (m Model) slotCount() int {
	n := 0
	for _, r := range m.view {
		if r.slot != nil {
			n++
		}
	}
	return n
}

// applyFilter recomputes view from slots and the current query. With no query
// the holes in the numbering are shown; with one they are not, because
// filtering is for finding something and an empty slot is not something.
func (m *Model) applyFilter() {
	if q := m.filter.Value(); q != "" {
		m.view = slotRows(filterSlots(m.slots, m.pages, q))
	} else {
		m.view = withGroupHeaders(buildRows(m.slots), m.groups)
	}
	m.clampCursor()
	m.scrollToCursor()
	m.syncNote()
}

// syncNote points the note pane at the selected slot and rewinds it to the
// top, so moving to another slot never lands you halfway down its note.
func (m *Model) syncNote() {
	content, _ := m.paneContent()
	m.note.SetContent(content)
	m.note.GotoTop()
}

// refreshPane redraws the pane in place, keeping its scroll: for changes that
// are not a move to another slot, such as the sessions arriving.
func (m *Model) refreshPane() {
	content, _ := m.paneContent()
	m.note.SetContent(content)
}

// paneContent is what the note pane shows for the selected row. For a slot
// it is the note, then its sessions; lines tells which line of the content
// each session is on, so the pane can be scrolled to the selected one.
func (m Model) paneContent() (content string, lines []int) {
	r := m.selectedRow()
	// Inside a group, the group's own name and note head the pane: they are
	// what the slots under the letter have in common.
	head := ""
	if g, ok := m.groupAt(r.from); ok && r.from > 0 {
		head = styleHeader.Render("group "+g.Letter) + "  " + g.Name + "\n"
		if g.HasNote() {
			head += g.Note + "\n"
		}
		head += styleDim.Render("───") + "\n"
	}
	switch {
	case r.header():
		g := *r.group
		body := styleHeader.Render("group "+g.Letter) + "  " + g.Name + "\n"
		if g.Name == "" {
			body = styleHeader.Render("group "+g.Letter) + "  " + styleDim.Render("no name — n to give it one") + "\n"
		}
		if g.HasNote() {
			body += "\n" + g.Note
		} else {
			body += "\n" + styleDim.Render("no description — e to write one")
		}
		return body, nil
	case r.slot != nil:
		text := head
		if page := m.pages[r.slot.Number]; page.HasNote() {
			text += notes.Body(page.Text) + "\n"
		}
		block, at := m.sessionsBlock(*r.slot)
		offset := strings.Count(text, "\n")
		if text != "" {
			text += "\n"
			offset++
		}
		for _, l := range at {
			lines = append(lines, l+offset)
		}
		return text + block, lines
	case r.collapsed():
		return fmt.Sprintf("slots %d to %d are empty", r.from, r.to), nil
	case r.from > 0:
		return fmt.Sprintf("slot %d is empty\n\npress a to save the current directory here", r.from), nil
	}
	return "", nil
}

// clampCursor keeps the cursor inside the view after it changes size.
func (m *Model) clampCursor() {
	if m.cursor >= len(m.view) {
		m.cursor = len(m.view) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// scrollToCursor moves the window the minimum distance needed to bring the
// cursor back on screen, so stepping through a long list never jumps.
func (m *Model) scrollToCursor() {
	rows := listRows(m.width, m.height)
	if rows < 1 {
		rows = 1
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+rows {
		m.top = m.cursor - rows + 1
	}
	// A shorter list than the window means there is nothing to scroll past.
	if max := len(m.view) - rows; m.top > max {
		m.top = max
	}
	if m.top < 0 {
		m.top = 0
	}
}

// Update is the state machine. Every branch returns a new Model; nothing is
// mutated through a pointer receiver from here.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.note.Width = noteContentWidth(msg.Width)
		m.note.Height = notePaneHeight(msg.Width, msg.Height)
		m.scrollToCursor()
		m.syncNote()
		return m, nil

	case reloadMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.slots = msg.slots
		m.groups = msg.groups
		m.pages = msg.pages
		m.applyFilter()
		return m, nil

	case notesSyncedMsg:
		// A failed pull is worth a line: the notes on screen may be behind
		// the other machine's. The list stays usable either way.
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		return m, m.reload()

	case sessionsMsg:
		m.listing = msg.listing
		m.sessLoaded = true
		m = m.clampSessionCursor()
		m.refreshPane()
		return m, nil

	case sessionPageMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.status = fmt.Sprintf("%s is now on %s", msg.name, msg.page)
		return m, m.loadSessions()

	case editFinishedMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.status = "note saved"
		return m, m.reload()

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// handleKey routes a keypress to the current mode.
//
// It clears the status first: a message about something you did three
// keystrokes ago is noise. An action that sets a new one does so after this
// point, so a key never wipes its own message.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.status = ""
	if m.mode == modeHelp {
		m.mode = modeList // any key closes the overlay
		return m, nil
	}
	switch m.mode {
	case modeFilter:
		return m.handleFilterKey(msg)
	case modeRename:
		return m.handleRenameKey(msg)
	case modeConfirm:
		return m.handleConfirmKey(msg)
	case modeOrganize:
		return m.handleOrganizeKey(msg)
	case modeSessions:
		return m.handleSessionsKey(msg)
	case modePickPage:
		return m.handlePickPageKey(msg)
	}
	return m.handleListKey(msg)
}

// moveCursor handles the navigation keys, shared by the list and organize
// modes. It reports whether the key was one of them.
func (m Model) moveCursor(key string) (Model, bool) {
	switch key {
	case "up", "k":
		m.cursor--
	case "down", "j":
		if m.cursor < len(m.view)-1 {
			m.cursor++
		}
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(m.view) - 1
	case "ctrl+d", "pgdown":
		m.note.HalfViewDown()
		return m, true
	case "ctrl+u", "pgup":
		m.note.HalfViewUp()
		return m, true
	default:
		return m, false
	}
	m.clampCursor()
	m.scrollToCursor()
	m.syncNote()
	return m, true
}

// handleListKey is the main keymap.
func (m Model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if moved, ok := m.moveCursor(msg.String()); ok {
		return moved, nil
	}
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "a":
		// On a single empty row, save into that slot: showing a free number
		// is only half the value, filling it is the other half. Anywhere
		// else --set picks the lowest free slot.
		if r := m.selectedRow(); r.empty() && !r.collapsed() && r.from > 0 {
			return m.run(cli.Command{Action: cli.ActionSet, Ref: strconv.Itoa(r.from)})
		}
		return m.run(cli.Command{Action: cli.ActionSet})

	case "d":
		if m.selectedRow().header() {
			return m.askDelete()
		}
		sl := m.selected()
		if sl == nil {
			m.status = m.emptyRowMessage("delete")
			return m, nil
		}
		m.mode = modeConfirm
		m.confirmPrompt = fmt.Sprintf("delete slot %d (%s)? [y/N]", sl.Number, sl.DisplayName())
		m.confirmCmd = cli.Command{Action: cli.ActionDelete, Ref: strconv.Itoa(sl.Number)}
		return m, nil

	case "r":
		sl := m.selected()
		if sl == nil {
			m.status = m.emptyRowMessage("clear")
			return m, nil
		}
		m.mode = modeConfirm
		m.confirmPrompt = fmt.Sprintf("clear slot %d's name and note? [y/N]", sl.Number)
		m.confirmCmd = cli.Command{Action: cli.ActionReset, Ref: strconv.Itoa(sl.Number)}
		return m, nil

	case "e":
		if m.selectedRow().header() {
			return m.editGroupNote()
		}
		sl := m.selected()
		if sl == nil {
			m.status = m.emptyRowMessage("edit")
			return m, nil
		}
		return m, tea.Exec(
			&editCommand{session: m.session, ref: strconv.Itoa(sl.Number)},
			func(err error) tea.Msg { return editFinishedMsg{err: err} },
		)

	case "n":
		if m.selectedRow().header() {
			return m.startGroupRename()
		}
		sl := m.selected()
		if sl == nil {
			m.status = m.emptyRowMessage("rename")
			return m, nil
		}
		m.mode = modeRename
		m.rename.SetValue(sl.Name)
		m.rename.CursorEnd()
		m.rename.Focus()
		return m, textinput.Blink

	case "o":
		// Organize mode exists so that space is unambiguous: in the main
		// keymap it would be one stray thumb away from rearranging the list.
		// It stays on until you leave it, so moving several slots and
		// drawing groups is one session, not one o per gesture.
		m.mode = modeOrganize
		m.picked = 0
		m.selecting = false
		return m, nil

	case "c":
		// Compacting is about the whole store, so it works from any row,
		// including an empty one. It asks first because it changes numbers
		// you have in your fingers.
		m.mode = modeConfirm
		m.confirmPrompt = "renumber every slot to close the gaps? [y/N]"
		m.confirmCmd = cli.Command{Action: cli.ActionCompact}
		return m, nil

	case "/":
		m.mode = modeFilter
		m.filter.Focus()
		return m, textinput.Blink

	case "?":
		m.mode = modeHelp
		return m, nil

	case "s", "tab":
		return m.enterSessions()

	case "R":
		return m.refresh()

	case "enter":
		return m.jump()
	}
	return m, nil
}

// run executes a command, records what it said, and schedules a reload so the
// list reflects the change.
func (m Model) run(cmd cli.Command) (tea.Model, tea.Cmd) {
	var out strings.Builder
	if err := m.session.Run(cmd, &out); err != nil {
		m.status = err.Error()
		return m, nil
	}
	m.status = strings.TrimSpace(firstLine(out.String()))
	return m, m.reload()
}

// firstLine is the part of an action's output that fits in a status bar.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// handleConfirmKey takes the y/N answer. Anything but y cancels, so a
// mistyped key is always the safe outcome.
//
// When there is a group answer as well, s and g pick between the two and
// anything else cancels.
func (m Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.mode = m.confirmReturn
	pending, group := m.confirmCmd, m.confirmGroupCmd
	m.confirmPrompt = ""
	m.confirmCmd = cli.Command{}
	m.confirmGroupCmd = nil
	m.confirmReturn = modeList
	switch k := msg.String(); {
	case group != nil && k == "g":
		return m.run(*group)
	case group != nil && k == "s" && pending.Action != 0:
		return m.run(pending)
	case group == nil && (k == "y" || k == "Y"):
		return m.run(pending)
	}
	m.status = "cancelled"
	return m, nil
}

// askDelete is d in organize mode. Outside a group it is the list's delete;
// inside one it asks whether the slot or the group goes. Deleting a group
// dissolves it: its slots stay, because removing several directories'
// worth of notes on one keystroke is not a thing to do by accident.
func (m Model) askDelete() (tea.Model, tea.Cmd) {
	r := m.selectedRow()
	g, grouped := m.groupAt(r.from)
	sl := r.slot
	if sl == nil && !grouped {
		m.status = m.emptyRowMessage("delete")
		return m, nil
	}
	m.confirmReturn = m.mode
	m.mode = modeConfirm
	if sl != nil {
		m.confirmCmd = cli.Command{Action: cli.ActionDelete, Ref: strconv.Itoa(sl.Number)}
	}
	if !grouped {
		m.confirmPrompt = fmt.Sprintf("delete slot %d (%s)? [y/N]", sl.Number, sl.DisplayName())
		return m, nil
	}
	m.confirmGroupCmd = &cli.Command{Action: cli.ActionUngroup, Ref: strconv.Itoa(r.from)}
	if sl == nil {
		m.confirmPrompt = fmt.Sprintf("delete group %s (%s), keeping its slots? [g/N]",
			g.Letter, g.DisplayName())
		return m, nil
	}
	m.confirmPrompt = fmt.Sprintf("delete [s]lot %d (%s) or [g]roup %s (slots kept)? [s/g/N]",
		sl.Number, sl.DisplayName(), g.Letter)
	return m, nil
}

// handleRenameKey takes the new name.
func (m Model) handleRenameKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m = m.endRename()
		return m, nil
	case "enter":
		if m.renameGroup {
			name := m.rename.Value()
			m = m.endRename()
			return m.run(cli.Command{
				Action: cli.ActionGroupName,
				Ref:    strconv.Itoa(m.selectedRow().from),
				Name:   name,
			})
		}
		sl := m.selected()
		m = m.endRename()
		if sl == nil {
			return m, nil
		}
		return m.run(cli.Command{
			Action: cli.ActionRename,
			Ref:    strconv.Itoa(sl.Number),
			Name:   m.rename.Value(),
		})
	}
	var cmd tea.Cmd
	m.rename, cmd = m.rename.Update(msg)
	return m, cmd
}

// endRename closes the name input and goes back to the mode it was opened
// from: a slot is named from the list, a group from either.
func (m Model) endRename() Model {
	m.mode = modeList
	if m.renameGroup {
		m.mode = m.renameReturn
	}
	m.renameGroup = false
	m.rename.Blur()
	m.rename.Prompt = "name: "
	return m
}

// handleFilterKey feeds the query input and refilters on every keystroke, so
// the list narrows as you type.
func (m Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		// Keep the query; the user filtered in order to act on what is left.
		m.mode = modeList
		m.filter.Blur()
		return m, nil
	case "esc", "ctrl+c":
		m.mode = modeList
		m.filter.Blur()
		m.filter.SetValue("")
		m.applyFilter()
		return m, nil
	}

	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	m.applyFilter()
	return m, cmd
}

// handleOrganizeKey is the editing loop: moving slots and drawing groups.
//
// Space picks the slot under the cursor up and, on the second press, puts it
// where the cursor is now. Everything in between is ordinary navigation, so
// you watch the list while you aim. v starts a selection, g turns it into a
// group, u dissolves the group under the cursor. The mode stays on after
// each of these; esc steps back one level — out of a carry or a selection
// first, out of the mode last.
func (m Model) handleOrganizeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// g is "first slot" everywhere else; while a selection is open it means
	// "group", which is the only thing a selection is for.
	if m.selecting && msg.String() == "g" {
		return m.makeGroup()
	}
	if moved, ok := m.moveCursor(msg.String()); ok {
		return moved, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		switch {
		case m.picked != 0:
			m.picked = 0
			m.status = "move cancelled"
		case m.selecting:
			m.selecting = false
		default:
			m.mode = modeList
		}
		return m, nil
	case "q", "o":
		m.mode = modeList
		m.picked = 0
		m.selecting = false
		return m, nil
	case " ", "space":
		if m.selecting {
			m.status = "finish the selection first: g groups it, esc drops it"
			return m, nil
		}
		if m.picked == 0 {
			return m.pickUp()
		}
		return m.putDown()
	case "v":
		if m.picked != 0 {
			return m, nil
		}
		if m.filter.Value() != "" {
			m.status = "clear the filter to draw a group: it hides the empty rows"
			return m, nil
		}
		m.selecting = !m.selecting
		m.anchor = m.cursor
		return m, nil
	case "u":
		return m.ungroup()
	case "d":
		if m.picked != 0 || m.selecting {
			return m, nil
		}
		return m.askDelete()
	case "n":
		return m.startGroupRename()
	case "e":
		return m.editGroupNote()
	}
	return m, nil
}

// startGroupRename opens the name input on the group under the cursor. It
// is n on a group's header, and n anywhere inside a group in organize mode.
func (m Model) startGroupRename() (tea.Model, tea.Cmd) {
	g, ok := m.groupAt(m.selectedRow().from)
	if !ok {
		m.status = "not in a group — n names the group under the cursor here"
		return m, nil
	}
	m.renameReturn = m.mode
	m.mode = modeRename
	m.renameGroup = true
	m.rename.Prompt = "group " + g.Letter + " name: "
	m.rename.SetValue(g.Name)
	m.rename.CursorEnd()
	m.rename.Focus()
	return m, textinput.Blink
}

// editGroupNote opens the group's note in the editor.
func (m Model) editGroupNote() (tea.Model, tea.Cmd) {
	r := m.selectedRow()
	if _, ok := m.groupAt(r.from); !ok {
		m.status = "not in a group — e edits the group's note here"
		return m, nil
	}
	return m, tea.Exec(
		&editCommand{session: m.session, ref: strconv.Itoa(r.from), action: cli.ActionGroupEdit},
		func(err error) tea.Msg { return editFinishedMsg{err: err} },
	)
}

// selection is the stretch of rows between the anchor and the cursor, in
// view order. ok is false when nothing is being selected.
func (m Model) selection() (lo, hi int, ok bool) {
	if !m.selecting {
		return 0, 0, false
	}
	lo, hi = m.anchor, m.cursor
	if lo > hi {
		lo, hi = hi, lo
	}
	if lo < 0 || hi >= len(m.view) {
		return 0, 0, false
	}
	return lo, hi, true
}

// makeGroup turns the selection into a group.
func (m Model) makeGroup() (tea.Model, tea.Cmd) {
	lo, hi, ok := m.selection()
	if !ok {
		return m, nil
	}
	m.selecting = false
	return m.run(cli.Command{
		Action: cli.ActionGroup,
		Ref:    strconv.Itoa(m.view[lo].from),
		To:     strconv.Itoa(m.view[hi].to),
	})
}

// ungroup dissolves the group under the cursor.
func (m Model) ungroup() (tea.Model, tea.Cmd) {
	r := m.selectedRow()
	if r.from == 0 {
		return m, nil
	}
	if _, ok := m.groupAt(r.from); !ok {
		m.status = "not in a group"
		return m, nil
	}
	return m.run(cli.Command{Action: cli.ActionUngroup, Ref: strconv.Itoa(r.from)})
}

// groupAt is the group slot number n sits in.
func (m Model) groupAt(n int) (slots.Group, bool) {
	for _, g := range m.groups {
		if g.Contains(n) {
			return g, true
		}
	}
	return slots.Group{}, false
}

// pickUp takes the slot under the cursor into hand.
func (m Model) pickUp() (tea.Model, tea.Cmd) {
	sl := m.selected()
	if sl == nil {
		m.status = m.emptyRowMessage("pick up")
		return m, nil
	}
	m.picked = sl.Number
	return m, nil
}

// putDown moves the held slot to wherever the cursor is.
func (m Model) putDown() (tea.Model, tea.Cmd) {
	r := m.selectedRow()
	// A collapsed run stands for a stretch of numbers, so there is no one
	// place it means.
	if r.collapsed() {
		m.status = fmt.Sprintf("slots %d to %d are empty — pick a single row", r.from, r.to)
		return m, nil
	}
	if r.from == 0 {
		return m, nil
	}
	held := m.picked
	m.picked = 0
	if r.from == held {
		return m, nil // put back where it came from
	}
	return m.run(cli.Command{
		Action: cli.ActionMove,
		Ref:    strconv.Itoa(held),
		To:     strconv.Itoa(r.from),
	})
}

// emptyRowMessage explains why a slot key did nothing.
func (m Model) emptyRowMessage(verb string) string {
	r := m.selectedRow()
	switch {
	case r.header():
		return fmt.Sprintf("group %s's own line — n names it, e edits its note, d deletes it", r.group.Letter)
	case r.collapsed():
		return fmt.Sprintf("slots %d to %d are empty — nothing to %s", r.from, r.to, verb)
	case r.from > 0:
		return fmt.Sprintf("slot %d is empty — nothing to %s", r.from, verb)
	default:
		return ""
	}
}

// jump runs --cd on the selected slot and quits. On failure it stays open and
// reports why, because an error the user can act on is worth a screen.
func (m Model) jump() (tea.Model, tea.Cmd) {
	sl := m.selected()
	if sl == nil {
		m.status = m.emptyRowMessage("jump to")
		return m, nil
	}
	var out strings.Builder
	if err := m.session.Run(cli.Command{
		Action: cli.ActionCD,
		Ref:    strconv.Itoa(sl.Number),
	}, &out); err != nil {
		m.status = err.Error()
		return m, nil
	}
	// The note the cd action printed is shown after the alternate screen is
	// torn down, so it is still on screen in the new directory.
	m.finalOutput = out.String()
	return m, tea.Quit
}
