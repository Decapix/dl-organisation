package actions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Decapix/dl-organisation/internal/cli"
	"github.com/Decapix/dl-organisation/internal/notes"
	"github.com/Decapix/dl-organisation/internal/slots"
)

// Row markers.
const (
	markerNote = "*" // the slot carries a note
	markerDead = "x" // the path no longer exists
	markerNone = " "
)

// See lists every slot in number order.
func See(env *Env, cmd cli.Command) error {
	all := env.Store.All()

	// --quiet is for pipes: full paths, nothing else, no header, and no
	// "nothing here" message that a downstream command would choke on.
	if cmd.Quiet {
		for _, sl := range all {
			fmt.Fprintln(env.Out, sl.Path)
		}
		return nil
	}

	if len(all) == 0 {
		fmt.Fprintln(env.Out, "no slots yet — save one with: dl -s")
		return nil
	}

	fmt.Fprintf(env.Out, "%d slot%s\n\n", len(all), plural(len(all)))

	// The long form prints the notes, so it reads them fresh; the short
	// form only needs to know which pages say something, and stays instant.
	if cmd.Long {
		env.pull()
	}
	pages := make(map[int]notes.Page, len(all))
	for _, sl := range all {
		pages[sl.Number] = env.loadPage(sl)
	}

	numWidth, nameWidth := columnWidths(all)
	// The group column appears only once there is a group to draw, so a
	// store without any lists exactly as it always did.
	groups := env.Store.Groups()
	for i, sl := range all {
		group := ""
		if len(groups) > 0 {
			group = slots.GroupMark(groups, sl.Number) + " "
		}
		// Rows alternate between two colours; in long form the note lines
		// under a row take its colour, so a row and its note read as one
		// block.
		fmt.Fprintln(env.Out, env.stripe(i, fmt.Sprintf("  %s %s%*d  %-*s  %s",
			marker(pages[sl.Number], env.exists(sl)),
			group,
			numWidth, sl.Number,
			nameWidth, sl.DisplayName(),
			slots.ShortPath(sl.Path, env.Home),
		)))
		if !cmd.Long {
			continue
		}
		// In long form the note sits under its row, indented past the number
		// column: 2 (margin) + 1 (marker) + 1 (space) + numWidth + 2.
		if page := pages[sl.Number]; page.HasNote() {
			for _, line := range strings.Split(notes.Body(page.Text), "\n") {
				// A blank line stays blank: indenting it would leave
				// trailing whitespace in the output.
				if strings.TrimSpace(line) == "" {
					fmt.Fprintln(env.Out)
					continue
				}
				fmt.Fprintln(env.Out, env.stripe(i, fmt.Sprintf("%*s%s", numWidth+6+len([]rune(group)), "", line)))
			}
		}
		if i < len(all)-1 {
			fmt.Fprintln(env.Out)
		}
	}
	return nil
}

// marker is the one-character state flag at the start of a row. A dead path
// outranks a note: the broken thing is the one worth spotting.
func marker(page notes.Page, exists bool) string {
	switch {
	case !exists:
		return markerDead
	case page.HasNote():
		return markerNote
	default:
		return markerNone
	}
}

// columnWidths measures the number and name columns so the table lines up
// whatever the data.
func columnWidths(all []slots.Slot) (numWidth, nameWidth int) {
	for _, sl := range all {
		if w := len(strconv.Itoa(sl.Number)); w > numWidth {
			numWidth = w
		}
		if w := len([]rune(sl.DisplayName())); w > nameWidth {
			nameWidth = w
		}
	}
	return numWidth, nameWidth
}

// plural returns the "s" for a count.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
