// Package notes is dl's side of the notes vault: a directory tree where every
// page is a directory holding a note.md.
//
//	~/notes/note.md                  the root page
//	~/notes/total/note.md            page "total"
//	~/notes/total/étape 2/note.md    page "total/étape 2"
//
// The format is not dl's own. The user's Vim plugin and their memoire tool
// read and write the same tree, so dl follows their rules rather than
// inventing any: a page links to a direct sub-page with [[name]] or
// [[name|text]], a name never contains a slash, and spaces and accents are
// fine. dl only ever creates pages, adds lines to them and reads them; it
// never deletes or rewrites one.
//
// The package knows nothing about slots. It deals in page paths — "total",
// "total/étape 2" — relative to the vault root, always with forward slashes.
package notes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FileName is the file that makes a directory a page.
const FileName = "note.md"

// rootTitle is the heading a fresh root page gets.
const rootTitle = "Notes"

// Vault is a notes directory on disk.
type Vault struct {
	Root string
}

// DefaultRoot is where the vault lives: $DL_NOTES, then $NOTES_DIR (what the
// Vim plugin reads, so that setting one place is enough), then ~/notes.
func DefaultRoot(getenv func(string) string, home string) string {
	for _, key := range []string{"DL_NOTES", "NOTES_DIR"} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			if v == "~" {
				return home
			}
			if strings.HasPrefix(v, "~/") {
				return filepath.Join(home, v[2:])
			}
			return v
		}
	}
	return filepath.Join(home, "notes")
}

// Page is one page as the rest of dl sees it: where it is, what it says and
// which sub-pages hang under it.
type Page struct {
	Path     string   // relative to the vault, e.g. "total/étape 2"
	Text     string   // the whole note.md, "" when there is none
	SubPages []string // direct sub-page names, in reading order
}

// HasNote reports whether the page says anything. See HasContent.
func (p Page) HasNote() bool { return HasContent(p.Text) }

// HasContent reports whether a page's text carries anything beyond its title.
//
// A page dl creates starts as "# <name>" and a blank line. Counting that as a
// note would put a note marker on every slot that was ever opened in the
// editor and closed again without writing, which is exactly the "is there
// something here?" question the marker exists to answer.
func HasContent(text string) bool {
	titleSeen := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if !titleSeen && strings.HasPrefix(t, "# ") {
			titleSeen = true
			continue
		}
		return true
	}
	return false
}

// CleanPage checks a page path typed by a user and returns it in canonical
// form: components trimmed, joined by single slashes.
//
// It refuses what would escape the vault or hide from the tools that share
// it: "..", ".", and names starting with a dot (".git" is the vault's own
// repository). An empty path is refused too, because the root page is the
// vault's index, not a project.
func CleanPage(p string) (string, error) {
	var parts []string
	for _, c := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if strings.HasPrefix(c, ".") {
			return "", fmt.Errorf("a page name cannot start with a dot: %q", c)
		}
		parts = append(parts, c)
	}
	if len(parts) == 0 {
		return "", errors.New("a page path cannot be empty")
	}
	return strings.Join(parts, "/"), nil
}

// File is the note.md of a page. The empty path is the root page.
func (v Vault) File(page string) string {
	return filepath.Join(v.Root, filepath.FromSlash(page), FileName)
}

// Exists reports whether the page has a note.md.
func (v Vault) Exists(page string) bool {
	fi, err := os.Stat(v.File(page))
	return err == nil && fi.Mode().IsRegular()
}

// Read returns a page's text. A page that does not exist yet reads as empty:
// a slot's page is created on first write, so "no file" is the normal state
// of most of them.
func (v Vault) Read(page string) (string, error) {
	raw, err := os.ReadFile(v.File(page))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read page %s: %w", page, err)
	}
	return string(raw), nil
}

// Load reads a page and lists its sub-pages.
func (v Vault) Load(page string) (Page, error) {
	text, err := v.Read(page)
	if err != nil {
		return Page{Path: page}, err
	}
	return Page{Path: page, Text: text, SubPages: v.subPages(page, text)}, nil
}

// SubPages lists a page's direct sub-pages.
func (v Vault) SubPages(page string) []string {
	text, _ := v.Read(page)
	return v.subPages(page, text)
}

// subPages lists the directories under a page that are pages themselves.
//
// The order is the page's own: sub-pages it links to come first, in the
// order the links appear, because that is the order the user wrote the steps
// in. Sub-pages nobody links to follow, sorted, so they are not hidden just
// because a link was deleted.
func (v Vault) subPages(page, text string) []string {
	entries, err := os.ReadDir(filepath.Join(v.Root, filepath.FromSlash(page)))
	if err != nil {
		return nil
	}
	present := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if v.Exists(joinPage(page, name)) {
			present[name] = true
		}
	}
	var out []string
	for _, name := range Links(text) {
		if present[name] {
			out = append(out, name)
			delete(present, name)
		}
	}
	var rest []string
	for name := range present {
		rest = append(rest, name)
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// linkRe matches [[name]] and [[name|text]].
var linkRe = regexp.MustCompile(`\[\[([^\]|]+)(\|[^\]]*)?\]\]`)

// Links returns the sub-page names a page's text links to, in order, without
// repeats.
func Links(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range linkRe.FindAllStringSubmatch(text, -1) {
		name := strings.TrimSpace(m[1])
		if name == "" || strings.Contains(name, "/") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// Ensure makes sure a page exists, creating it — and any missing parent —
// with a title line. created reports whether the page itself was new.
//
// A page dl creates is linked from its parent, so it can be reached from the
// root by following links in the editor, which is how the user moves around
// the vault. An existing page is left alone, links and all: if the user
// removed a link, that was on purpose.
func (v Vault) Ensure(page, title string) (created bool, err error) {
	if err := v.ensureFile("", rootTitle); err != nil {
		return false, err
	}
	parts := strings.Split(page, "/")
	for i, name := range parts {
		p := strings.Join(parts[:i+1], "/")
		t := name
		if i == len(parts)-1 && strings.TrimSpace(title) != "" {
			t = title
		}
		if v.Exists(p) {
			continue
		}
		if err := v.ensureFile(p, t); err != nil {
			return false, err
		}
		if err := v.Link(strings.Join(parts[:i], "/"), name); err != nil {
			return false, err
		}
		if i == len(parts)-1 {
			created = true
		}
	}
	return created, nil
}

// errNoRoot guards every write: a Vault left zero-valued would otherwise
// write its pages into whatever the current directory happens to be.
var errNoRoot = errors.New("no notes directory is set")

// ensureFile writes "# title" into a page's note.md if there is none.
func (v Vault) ensureFile(page, title string) error {
	if v.Root == "" {
		return errNoRoot
	}
	if v.Exists(page) {
		return nil
	}
	file := v.File(page)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("create page %s: %w", page, err)
	}
	// O_EXCL: if another program created it a moment ago, theirs wins.
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create page %s: %w", page, err)
	}
	_, werr := fmt.Fprintf(f, "# %s\n\n", title)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("write page %s: %w", page, werr)
	}
	return nil
}

// Link adds "- [[child]]" to the end of a page unless it already links to
// child, in either link form.
func (v Vault) Link(parent, child string) error {
	text, err := v.Read(parent)
	if err != nil {
		return err
	}
	for _, name := range Links(text) {
		if name == child {
			return nil
		}
	}
	return v.appendRaw(parent, text, "- [["+child+"]]\n")
}

// Append adds text as a new line at the end of a page, creating the page
// first if it has to. It never replaces anything: the page may hold the
// links to its sub-pages, and those must survive a one-line note.
func (v Vault) Append(page, title, text string) error {
	if _, err := v.Ensure(page, title); err != nil {
		return err
	}
	cur, err := v.Read(page)
	if err != nil {
		return err
	}
	return v.appendRaw(page, cur, strings.TrimRight(text, " \t\r\n")+"\n")
}

// Import puts a note carried over from slots.json into a page. A new page
// gets the note under its title; a page that already exists — typically
// created by the same migration on the other machine and pulled since —
// keeps what it had and gets the note in a section saying where it came
// from, so two machines' notes for one project end up side by side rather
// than one overwriting the other.
//
// Either way the page's top-level component is linked from the root page,
// which is the project index.
func (v Vault) Import(page, title, note, host, date string) error {
	existed := v.Exists(page)
	if _, err := v.Ensure(page, title); err != nil {
		return err
	}
	cur, err := v.Read(page)
	if err != nil {
		return err
	}
	note = strings.Trim(note, "\r\n")
	block := note + "\n"
	if existed {
		block = fmt.Sprintf("\n## Importé de %s le %s\n\n%s\n", host, date, note)
	}
	if err := v.appendRaw(page, cur, block); err != nil {
		return err
	}
	top := strings.SplitN(page, "/", 2)[0]
	return v.Link("", top)
}

// FreshPage returns base itself when no page of that name exists, otherwise
// the first of "base-2", "base-3"… that is free.
func (v Vault) FreshPage(base string) string {
	if !v.Exists(base) {
		return base
	}
	for i := 2; ; i++ {
		p := base + "-" + strconv.Itoa(i)
		if !v.Exists(p) {
			return p
		}
	}
}

// appendRaw appends block to a page whose current text is cur, first ending
// cur's last line if it was left open.
func (v Vault) appendRaw(page, cur, block string) error {
	if v.Root == "" {
		return errNoRoot
	}
	if cur != "" && !strings.HasSuffix(cur, "\n") {
		block = "\n" + block
	}
	file := v.File(page)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("create page %s: %w", page, err)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open page %s: %w", page, err)
	}
	_, werr := f.WriteString(block)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("write page %s: %w", page, werr)
	}
	return nil
}

// joinPage joins a page path and a sub-page name.
func joinPage(page, name string) string {
	if page == "" {
		return name
	}
	return page + "/" + name
}

// Importer binds Import to this machine's name and today's date, which is
// the shape slots.MigratePages asks for.
type Importer struct {
	Vault Vault
	Host  string
	Date  string // YYYY-MM-DD
}

// Import implements slots.PageImporter.
func (i Importer) Import(page, title, note string) error {
	return i.Vault.Import(page, title, note, i.Host, i.Date)
}

// Body is a page's text as dl prints it: without the "# title" line it
// starts with, and without blank lines at either end. Every place dl shows a
// page already names the slot it belongs to, so the title would only say it
// twice.
func Body(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "# ") {
			lines = lines[i+1:]
		}
		break
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n\r\t ")
}
