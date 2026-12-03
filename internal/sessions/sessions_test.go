package sessions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sampleTSV = "running\tnightly\tid-1\t/srv/total\t2026-12-01\ttotal\tfix the nightly build\n" +
	"stopped\tstep2\tid-2\t/srv/total/api\t2026-11-20\ttotal/étape 2\trewrite the API client\n" +
	"running\tloose\tid-3\t/srv/total/web\t2026-12-02\t\t\n" +
	"broken line without tabs\n" +
	"stopped\tdeep\tid-4\t/srv/total\t2026-11-02\ttotal/étape 2/tests/\tflaky tests\n" +
	"running\tother\tid-5\t/srv/other\t2026-12-03\tother\tnot ours\n"

func TestParseTSV(t *testing.T) {
	got := ParseTSV(sampleTSV)
	if len(got) != 5 {
		t.Fatalf("parsed %d sessions, want 5 (the broken line skipped): %+v", len(got), got)
	}
	want := Session{
		Name: "step2", Running: false, ID: "id-2", Dir: "/srv/total/api",
		Created: "2026-11-20", Page: "total/étape 2", Description: "rewrite the API client",
	}
	if got[1] != want {
		t.Errorf("second session = %+v, want %+v", got[1], want)
	}
	if !got[0].Running {
		t.Error("a running session parsed as stopped")
	}
	if got[2].Page != "" || got[2].Description != "" {
		t.Errorf("empty fields = %+v", got[2])
	}
	if got[3].Page != "total/étape 2/tests" {
		t.Errorf("a trailing slash was kept: %q", got[3].Page)
	}
}

// A description with a tab in it — claude-session strips them, but a hand
// edit might not — stays whole.
func TestParseTSVKeepsTheRestOfTheLineAsTheDescription(t *testing.T) {
	got := ParseTSV("running\tn\tid\t/d\t2026-12-01\tp\tone\ttwo\n")
	if len(got) != 1 || got[0].Description != "one\ttwo" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTmuxAndMerge(t *testing.T) {
	tmux := ParseTmux("nightly\t/srv/total\nscratch\t/srv/total/web\n\n")
	if len(tmux) != 2 || !tmux[1].Running || tmux[1].Dir != "/srv/total/web" {
		t.Fatalf("ParseTmux = %+v", tmux)
	}
	merged := Merge(ParseTSV(sampleTSV), tmux)
	var names []string
	for _, s := range merged {
		names = append(names, s.Name)
	}
	// nightly is already in the registry, which has more to say about it.
	want := []string{"nightly", "step2", "loose", "deep", "other", "scratch"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Merge = %q, want %q", names, want)
	}
}

func TestBelongs(t *testing.T) {
	cases := []struct {
		name  string
		s     Session
		local bool
		want  bool
	}{
		{"same page", Session{Page: "total"}, true, true},
		{"a step", Session{Page: "total/étape 2"}, true, true},
		{"a deeper step", Session{Page: "total/a/b"}, false, true},
		{"a page that merely starts the same", Session{Page: "totally"}, true, false},
		{"another project", Session{Page: "other"}, true, false},
		// A page decides, even when the directory would say otherwise.
		{"page wins over dir", Session{Page: "other", Dir: "/srv/total"}, true, false},
		{"no page, the slot's dir", Session{Dir: "/srv/total"}, true, true},
		{"no page, below the slot's dir", Session{Dir: "/srv/total/web"}, true, true},
		{"no page, a sibling dir", Session{Dir: "/srv/total-old"}, true, false},
		// Directories are another machine's: they prove nothing here.
		{"no page, remote", Session{Dir: "/srv/total"}, false, false},
	}
	for _, c := range cases {
		if got := Belongs(c.s, "total", "/srv/total", c.local); got != c.want {
			t.Errorf("%s: Belongs = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestForSlotGroupsByStep(t *testing.T) {
	l := Listing{Sessions: Merge(ParseTSV(sampleTSV), ParseTmux("scratch\t/srv/total/web\n"))}
	groups := ForSlot(l, "total", "/srv/total", []string{"étape 1", "étape 2"})

	type shape struct {
		page     string
		sessions []string
	}
	var got []shape
	for _, g := range groups {
		sh := shape{page: g.Page}
		for _, s := range g.Sessions {
			sh.sessions = append(sh.sessions, s.Name)
		}
		got = append(got, sh)
	}
	want := []shape{
		// The project page first, with the sessions matched by directory.
		{"total", []string{"nightly", "loose", "scratch"}},
		// Every step is listed, even one nobody is working on.
		{"total/étape 1", nil},
		// Running before stopped would apply here; both are stopped, so
		// the registry's order stands. deep sits two levels down.
		{"total/étape 2", []string{"step2", "deep"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ForSlot =\n%+v\nwant\n%+v", got, want)
	}
	if d := Detail(groups[2], groups[2].Sessions[1]); d != "tests" {
		t.Errorf("Detail = %q, want %q", d, "tests")
	}
	if names := len(Flatten(groups)); names != 5 {
		t.Errorf("Flatten has %d sessions, want 5", names)
	}
}

func TestForSlotPutsRunningSessionsFirst(t *testing.T) {
	l := Listing{Sessions: []Session{
		{Name: "a", Page: "p"}, {Name: "b", Page: "p", Running: true}, {Name: "c", Page: "p"},
	}}
	g := ForSlot(l, "p", "", nil)[0]
	var names []string
	for _, s := range g.Sessions {
		names = append(names, s.Name)
	}
	if want := []string{"b", "a", "c"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("order = %q, want %q", names, want)
	}
}

// A session on a step with no page yet still shows, under its own heading.
func TestForSlotAddsAStepThatOnlyASessionKnows(t *testing.T) {
	l := Listing{Sessions: []Session{{Name: "a", Page: "total/étape 3"}}}
	groups := ForSlot(l, "total", "", []string{"étape 1"})
	if len(groups) != 3 || groups[2].Name != "étape 3" || len(groups[2].Sessions) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestForSlotIgnoresRemoteDirectories(t *testing.T) {
	l := Listing{Host: "fugax", Sessions: []Session{{Name: "a", Dir: "/srv/total"}}}
	if n := len(Flatten(ForSlot(l, "total", "/srv/total", nil))); n != 0 {
		t.Fatalf("a remote session matched by directory (%d)", n)
	}
}

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		"nightly":       "nightly",
		"total/étape 2": "'total/étape 2'",
		"it's":          `'it'\''s'`,
		"":              "''",
		"a;rm -rf ~":    "'a;rm -rf ~'",
	}
	for in, want := range cases {
		if got := ShellQuote(in); got != want {
			t.Errorf("ShellQuote(%q) = %s, want %s", in, got, want)
		}
	}
}

// fakeRunner answers by program name and records the calls.
type fakeRunner struct {
	out     map[string]string
	err     map[string]error
	missing map[string]bool
	calls   [][]string
}

func (f *fakeRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	key := filepath.Base(name)
	return f.out[key], f.err[key]
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if f.missing[name] {
		return "", errors.New("not found")
	}
	return "/usr/bin/" + name, nil
}

func TestListRemote(t *testing.T) {
	r := &fakeRunner{out: map[string]string{"ssh": sampleTSV}}
	l := Source{Host: "fugax", Self: "saevissima", Run: r}.List()
	if l.Err != nil || l.Host != "fugax" || len(l.Sessions) != 5 {
		t.Fatalf("List = %+v", l)
	}
	want := []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=3", "fugax", ".local/bin/claude-session ls --tsv"}
	if len(r.calls) != 1 || !reflect.DeepEqual(r.calls[0], want) {
		t.Fatalf("calls = %q, want only %q", r.calls, want)
	}
}

func TestListRemoteUnreachable(t *testing.T) {
	r := &fakeRunner{err: map[string]error{"ssh": errors.New("ssh timed out")}}
	l := Source{Host: "fugax", Self: "saevissima", Run: r}.List()
	if l.Err == nil || l.Err.Error() != "sessions: fugax unreachable" {
		t.Fatalf("Err = %v", l.Err)
	}
}

// On the server itself, with the same DL_SESSIONS_HOST as the laptop, the
// sessions are local: no ssh to oneself.
func TestListOnTheSessionsHostItselfIsLocal(t *testing.T) {
	for _, host := range []string{"fugax", "FUGAX", "me@fugax", "fugax.lan"} {
		r := &fakeRunner{out: map[string]string{"claude-session": sampleTSV, "tmux": "scratch\t/srv/x\n"}}
		l := Source{Host: host, Self: "fugax", Run: r}.List()
		if l.Remote() || l.Err != nil {
			t.Fatalf("host %q: List = %+v, want local", host, l)
		}
		if len(l.Sessions) != 6 {
			t.Fatalf("host %q: %d sessions, want the registry's 5 plus tmux's 1", host, len(l.Sessions))
		}
		for _, c := range r.calls {
			if c[0] == "ssh" {
				t.Fatalf("host %q: ssh was run: %q", host, c)
			}
		}
	}
}

func TestListLocalWithoutClaudeSessionOrTmux(t *testing.T) {
	r := &fakeRunner{missing: map[string]bool{"claude-session": true, "tmux": true}}
	l := Source{Self: "x", Home: t.TempDir(), Run: r}.List()
	if l.Err != nil || len(l.Sessions) != 0 || len(r.calls) != 0 {
		t.Fatalf("List = %+v, calls %q; want an empty, quiet listing", l, r.calls)
	}
}

// claude-session is in ~/.local/bin but that is not on PATH, as in a shell
// not started as a login shell.
func TestListFindsClaudeSessionInLocalBin(t *testing.T) {
	home := t.TempDir()
	script := filepath.Join(home, ".local", "bin", "claude-session")
	os.MkdirAll(filepath.Dir(script), 0o755)
	os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755)

	r := &fakeRunner{missing: map[string]bool{"claude-session": true, "tmux": true},
		out: map[string]string{"claude-session": sampleTSV}}
	l := Source{Self: "x", Home: home, Run: r}.List()
	if len(l.Sessions) != 5 || r.calls[0][0] != script {
		t.Fatalf("List = %+v, calls %q", l, r.calls)
	}
}

// tmux with no server running exits non-zero; that is "no sessions".
func TestListTreatsNoTmuxServerAsNoSessions(t *testing.T) {
	r := &fakeRunner{
		out: map[string]string{"claude-session": sampleTSV},
		err: map[string]error{"tmux": errors.New("no server running")},
	}
	l := Source{Self: "x", Run: r}.List()
	if l.Err != nil || len(l.Sessions) != 5 {
		t.Fatalf("List = %+v", l)
	}
}

func TestSetPageRemoteQuotesForTheRemoteShell(t *testing.T) {
	r := &fakeRunner{}
	if err := (Source{Host: "fugax", Self: "saevissima", Run: r}).SetPage("nightly", "total/étape 2"); err != nil {
		t.Fatal(err)
	}
	last := r.calls[0]
	if got, want := last[len(last)-1], ".local/bin/claude-session page nightly 'total/étape 2'"; got != want {
		t.Fatalf("remote command = %q, want %q", got, want)
	}
}

func TestSetPageLocal(t *testing.T) {
	r := &fakeRunner{}
	if err := (Source{Self: "x", Run: r}).SetPage("nightly", "total/étape 2"); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/claude-session", "page", "nightly", "total/étape 2"}
	if !reflect.DeepEqual(r.calls[0], want) {
		t.Fatalf("call = %q, want %q", r.calls[0], want)
	}
}

func TestOpenerArgv(t *testing.T) {
	found := func(string) (string, error) { return "/home/u/.local/bin/open-session", nil }
	cases := []struct {
		cmd  string
		want []string
	}{
		{"", []string{"/home/u/.local/bin/open-session", "night ly"}},
		{"kitty -e cs go %s", []string{"sh", "-c", "kitty -e cs go 'night ly'"}},
		{"my-opener", []string{"sh", "-c", "my-opener 'night ly'"}},
	}
	for _, c := range cases {
		got := Opener{Cmd: c.cmd, LookPath: found}.Argv("night ly")
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Argv with %q = %q, want %q", c.cmd, got, c.want)
		}
	}
}

func TestOpenStartsDetached(t *testing.T) {
	var started []string
	o := Opener{
		LookPath: func(string) (string, error) { return "/bin/open-session", nil },
		Start: func(name string, args ...string) error {
			started = append([]string{name}, args...)
			return nil
		},
	}
	if err := o.Open("nightly"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/bin/open-session", "nightly"}; !reflect.DeepEqual(started, want) {
		t.Fatalf("started %q, want %q", started, want)
	}
}

func TestOpenWithoutAnOpenerSaysWhatToDo(t *testing.T) {
	o := Opener{
		Home:     t.TempDir(),
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
		Start: func(name string, args ...string) error {
			t.Fatalf("started %s %q with no opener installed", name, args)
			return nil
		},
	}
	err := o.Open("nightly")
	if err == nil || !strings.Contains(err.Error(), "DL_OPEN_CMD") {
		t.Fatalf("err = %v, want a pointer at DL_OPEN_CMD", err)
	}
}
