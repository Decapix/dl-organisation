package notes

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testVault(t *testing.T) Vault {
	t.Helper()
	return Vault{Root: filepath.Join(t.TempDir(), "notes")}
}

// write puts text into a page's note.md, creating directories as needed.
func write(t *testing.T, v Vault, page, text string) {
	t.Helper()
	f := v.File(page)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, v Vault, page string) string {
	t.Helper()
	raw, err := os.ReadFile(v.File(page))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestDefaultRoot(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{}, "/home/u/notes"},
		{map[string]string{"DL_NOTES": "/srv/n"}, "/srv/n"},
		{map[string]string{"DL_NOTES": "~/vault"}, "/home/u/vault"},
		{map[string]string{"NOTES_DIR": "/vim/n"}, "/vim/n"},
		// dl's own variable wins over the Vim plugin's.
		{map[string]string{"DL_NOTES": "/a", "NOTES_DIR": "/b"}, "/a"},
	}
	for _, c := range cases {
		got := DefaultRoot(func(k string) string { return c.env[k] }, "/home/u")
		if got != c.want {
			t.Errorf("DefaultRoot(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestFileLaysPagesOutAsDirectories(t *testing.T) {
	v := Vault{Root: "/n"}
	cases := map[string]string{
		"":              "/n/note.md",
		"total":         "/n/total/note.md",
		"total/étape 2": "/n/total/étape 2/note.md",
	}
	for page, want := range cases {
		if got := v.File(page); got != want {
			t.Errorf("File(%q) = %q, want %q", page, got, want)
		}
	}
}

func TestCleanPage(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"total", "total", true},
		{" total / étape 2 ", "total/étape 2", true},
		{"total//étape 2/", "total/étape 2", true},
		{"", "", false},
		{"/", "", false},
		{"../etc", "", false},
		{"total/./x", "", false},
		{".git", "", false},
	}
	for _, c := range cases {
		got, err := CleanPage(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("CleanPage(%q) = %q, %v; want %q, ok=%v", c.in, got, err, c.want, c.ok)
		}
	}
}

func TestHasContentIgnoresALoneTitle(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"", false},
		{"  \n\n", false},
		{"# total\n\n", false},
		{"# total\n\nfix the loop\n", true},
		{"no title, just a line", true},
		{"# total\n- [[étape 1]]\n", true}, // links are content
		{"## not a title\n", true},
	}
	for _, c := range cases {
		if got := HasContent(c.text); got != c.want {
			t.Errorf("HasContent(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestReadOfAMissingPageIsEmpty(t *testing.T) {
	v := testVault(t)
	text, err := v.Read("nothing/here")
	if err != nil || text != "" {
		t.Fatalf("Read = %q, %v; want empty, nil", text, err)
	}
}

func TestLinks(t *testing.T) {
	text := "see [[étape 1]] then [[étape 2|the second one]]\n[[étape 1]] again, [[a/b]] is not a sub-page"
	want := []string{"étape 1", "étape 2"}
	if got := Links(text); !reflect.DeepEqual(got, want) {
		t.Fatalf("Links = %q, want %q", got, want)
	}
}

// Sub-pages come in the page's own order — the order its links appear in —
// then the unlinked ones, sorted. Hidden directories and directories without
// a note.md are not pages.
func TestSubPagesFollowThePagesOrder(t *testing.T) {
	v := testVault(t)
	write(t, v, "total", "# total\n- [[zeta]]\n- [[alpha|first]]\n- [[missing]]\n")
	write(t, v, "total/alpha", "a")
	write(t, v, "total/zeta", "z")
	write(t, v, "total/orphan", "o")
	write(t, v, "total/.git", "x")
	if err := os.MkdirAll(filepath.Join(v.Root, "total", "just a dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	page, err := v.Load("total")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"zeta", "alpha", "orphan"}
	if !reflect.DeepEqual(page.SubPages, want) {
		t.Fatalf("SubPages = %q, want %q", page.SubPages, want)
	}
}

func TestEnsureCreatesThePageItsParentsAndTheirLinks(t *testing.T) {
	v := testVault(t)
	created, err := v.Ensure("total/étape 2", "Étape deux")
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("created = false for a new page")
	}
	if got := read(t, v, ""); got != "# Notes\n\n- [[total]]\n" {
		t.Errorf("root = %q", got)
	}
	if got := read(t, v, "total"); got != "# total\n\n- [[étape 2]]\n" {
		t.Errorf("total = %q", got)
	}
	if got := read(t, v, "total/étape 2"); got != "# Étape deux\n\n" {
		t.Errorf("étape 2 = %q", got)
	}
}

// An existing page is left exactly as it is, and is not linked again: a
// link the user removed stays removed.
func TestEnsureLeavesAnExistingPageAlone(t *testing.T) {
	v := testVault(t)
	write(t, v, "", "# my index\n")
	write(t, v, "total", "mine")

	created, err := v.Ensure("total", "ignored")
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("created = true for an existing page")
	}
	if got := read(t, v, "total"); got != "mine" {
		t.Errorf("total = %q, want it untouched", got)
	}
	if got := read(t, v, ""); got != "# my index\n" {
		t.Errorf("root = %q, want it untouched", got)
	}
}

// -m appends, it never replaces: the page may hold the links to its steps.
func TestAppendAddsALineAtTheEnd(t *testing.T) {
	v := testVault(t)
	write(t, v, "total", "# total\n- [[étape 1]]") // no final newline
	if err := v.Append("total", "total", "waiting on the API fix\n"); err != nil {
		t.Fatal(err)
	}
	want := "# total\n- [[étape 1]]\nwaiting on the API fix\n"
	if got := read(t, v, "total"); got != want {
		t.Fatalf("page = %q, want %q", got, want)
	}
}

func TestAppendCreatesTheTitledPageFirst(t *testing.T) {
	v := testVault(t)
	if err := v.Append("scraping", "scraping", "p.4"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, v, "scraping"); got != "# scraping\n\np.4\n" {
		t.Fatalf("page = %q", got)
	}
}

func TestImportIntoANewPage(t *testing.T) {
	v := testVault(t)
	if err := v.Import("total/x", "the title", "line one\nline two\n", "saevissima", "2026-12-03"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, v, "total/x"); got != "# the title\n\nline one\nline two\n" {
		t.Errorf("page = %q", got)
	}
	if !strings.Contains(read(t, v, ""), "- [[total]]") {
		t.Errorf("root does not link the project: %q", read(t, v, ""))
	}
}

// The page exists already (the other machine's, copied over): ours goes
// under a heading saying where it came from, and theirs is kept.
func TestImportIntoAnExistingPageAppendsASection(t *testing.T) {
	v := testVault(t)
	write(t, v, "total", "# total\n\nfrom fugax\n")
	write(t, v, "", "# Notes\n\n- [[total|Total project]]\n")

	if err := v.Import("total", "total", "from the laptop", "saevissima", "2026-12-03"); err != nil {
		t.Fatal(err)
	}
	want := "# total\n\nfrom fugax\n\n## Importé de saevissima le 2026-12-03\n\nfrom the laptop\n"
	if got := read(t, v, "total"); got != want {
		t.Errorf("page = %q, want %q", got, want)
	}
	// Already linked, in the [[name|text]] form: not linked twice.
	if got := read(t, v, ""); strings.Count(got, "[[total") != 1 {
		t.Errorf("root = %q, want exactly one link to total", got)
	}
}

func TestFreshPage(t *testing.T) {
	v := testVault(t)
	if got := v.FreshPage("api"); got != "api" {
		t.Errorf("FreshPage on a free name = %q", got)
	}
	write(t, v, "api", "x")
	write(t, v, "api-2", "x")
	if got := v.FreshPage("api"); got != "api-3" {
		t.Errorf("FreshPage = %q, want api-3", got)
	}
}

func TestBody(t *testing.T) {
	cases := map[string]string{
		"# total\n\nfix the loop\n\n- [[étape 1]]\n": "fix the loop\n\n- [[étape 1]]",
		"\n# total\n":           "",
		"no title\nsecond\n":    "no title\nsecond",
		"## a section first\nx": "## a section first\nx",
		"":                      "",
	}
	for in, want := range cases {
		if got := Body(in); got != want {
			t.Errorf("Body(%q) = %q, want %q", in, got, want)
		}
	}
}

// A zero Vault must not write pages into the current directory.
func TestAZeroVaultRefusesToWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := (Vault{}).Append("x", "x", "text"); err == nil {
		t.Fatal("Append on a zero Vault = nil error")
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Fatalf("a zero Vault wrote %d entries into the current directory", len(entries))
	}
}
