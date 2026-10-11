package upgrade

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func noGoOnPath(string) (string, error) { return "", errors.New("not found") }

func TestPlanInstallsNextToTheRunningBinary(t *testing.T) {
	look := func(string) (string, error) { return "/opt/go/bin/go", nil }
	p, err := NewPlan("/home/u/go/bin/dl", []string{"GOBIN=/elsewhere", "GOFLAGS=-mod=vendor"}, look)
	if err != nil {
		t.Fatal(err)
	}
	if p.Go != "/opt/go/bin/go" {
		t.Errorf("Go = %q", p.Go)
	}
	if !slices.Equal(p.Args, []string{"install", Module + "/cmd/dl@main"}) {
		t.Errorf("Args = %q", p.Args)
	}
	// Later entries win in exec's environment, so the overrides must come last.
	last := func(key string) string {
		v := ""
		for _, kv := range p.Env {
			if rest, ok := strings.CutPrefix(kv, key+"="); ok {
				v = rest
			}
		}
		return v
	}
	for key, want := range map[string]string{
		"GOBIN": "/home/u/go/bin", "GOPROXY": "direct", "GONOSUMDB": Module, "GOFLAGS": "",
	} {
		if got := last(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestPlanFallsBackToGOROOT(t *testing.T) {
	root := t.TempDir()
	goBin := filepath.Join(root, "bin", "go")
	if err := os.MkdirAll(filepath.Dir(goBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goBin, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := NewPlan("/x/dl", []string{"GOROOT=" + root}, noGoOnPath)
	if err != nil {
		t.Fatal(err)
	}
	if p.Go != goBin {
		t.Errorf("Go = %q, want %q", p.Go, goBin)
	}
}

func TestPlanWithoutGoFails(t *testing.T) {
	saved := fallbackGo
	fallbackGo = nil
	t.Cleanup(func() { fallbackGo = saved })
	if _, err := NewPlan("/x/dl", nil, noGoOnPath); err == nil {
		t.Fatal("expected an error when no go command exists")
	}
}

func TestPlanRefusesARenamedBinary(t *testing.T) {
	look := func(string) (string, error) { return "/usr/bin/go", nil }
	if _, err := NewPlan("/x/dl-old", nil, look); err == nil {
		t.Fatal("expected an error for a binary not named dl")
	}
}
