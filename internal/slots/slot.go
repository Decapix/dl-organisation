// Package slots owns dl's data: the Slot type, the on-disk store, reference
// resolution, and the one-shot import of the legacy ~/.cdl layout. It knows
// nothing about the command line or about rendering.
package slots

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MinSlot and MaxSlot bound the slot numbers a user may address.
const (
	MinSlot = 1
	MaxSlot = 1000
)

// Slot is one bookmarked directory.
//
// Number is the key and is not serialised: it is the map key in the store
// file. Name is an optional short label that doubles as a reference, so
// `dl exam42` works.
//
// The note — the whole point of the tool — no longer lives here but in the
// notes vault, as a page: Page is that page's path, relative to the vault
// ("total", "total/étape 2"). It is empty until the note is first written,
// and until then the slot's page is its default one: see Store.Pages.
//
// Note is the note as older versions stored it. MigratePages moves it into
// the vault on the first run and empties it; nothing reads it after that.
type Slot struct {
	Number  int       `json:"-"`
	Name    string    `json:"name,omitempty"`
	Path    string    `json:"path"`
	Note    string    `json:"note,omitempty"`
	Page    string    `json:"page,omitempty"`
	Updated time.Time `json:"updated"`
}

// DisplayName is what the user sees in a listing. An unnamed slot falls back
// to the directory's base name so that no row is ever unlabelled.
func (s Slot) DisplayName() string {
	if s.Name != "" {
		return s.Name
	}
	return filepath.Base(s.Path)
}

// HasNote reports whether the slot still carries a note in the old, inline
// form, i.e. one MigratePages has yet to move into the vault. Whitespace
// left behind by an aborted edit does not count.
func (s Slot) HasNote() bool {
	return strings.TrimSpace(s.Note) != ""
}

// DefaultPage is the page a slot gets when none was set: its name, or else
// its directory's base name — the label the listing shows for it.
//
// A page name is a directory in the vault and a [[link]] in its parent, so
// it cannot hold a slash, and must not start with a dot (the vault is a git
// repository; ".git" is taken). A label that is nothing but those falls
// back to "slot-<number>".
func (s Slot) DefaultPage() string {
	p := strings.NewReplacer("/", "-", "\\", "-").Replace(s.DisplayName())
	p = strings.TrimLeft(strings.TrimSpace(p), ".")
	p = strings.TrimSpace(p)
	if p == "" || p == "-" {
		return "slot-" + strconv.Itoa(s.Number)
	}
	return p
}

// Exists reports whether the slot still points at a real directory. A path
// that has been deleted, or replaced by a regular file, is dead.
func (s Slot) Exists() bool {
	fi, err := os.Stat(s.Path)
	return err == nil && fi.IsDir()
}

// ShortPath renders p with the home directory collapsed to "~". The prefix
// must end at a separator, so /home/user2 is not shortened against /home/u.
func ShortPath(p, home string) string {
	if home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
