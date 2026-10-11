// Package upgrade rebuilds dl from the latest source and replaces the running
// binary. dl has no release artifacts, so "go install" is the update path, the
// same one the README gives for installing it in the first place.
package upgrade

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Module is the import path of the dl binary.
const Module = "github.com/Decapix/dl-organisation"

// target names the main branch rather than @latest: the repository has no
// tags, and @latest through the proxy can lag the newest commit.
const target = Module + "/cmd/dl@main"

// fallbackGo is where the official tarball installs Go. It is tried when go
// is not on PATH, which is the usual state of a non-interactive ssh session.
var fallbackGo = []string{"/usr/local/go/bin/go"}

// Plan is the command Run executes, split out so it can be checked without
// touching the network.
type Plan struct {
	Go   string   // the go binary
	Args []string // its arguments
	Env  []string // the environment, os.Environ plus overrides
	Dir  string   // the directory the new binary lands in
	Exe  string   // the binary being replaced
}

// NewPlan builds the install command that replaces exe in place.
func NewPlan(exe string, environ []string, lookPath func(string) (string, error)) (Plan, error) {
	// go install names the binary after the package directory, so a dl
	// renamed to something else would be left untouched beside a new one.
	if name := strings.TrimSuffix(filepath.Base(exe), ".exe"); name != "dl" {
		return Plan{}, fmt.Errorf("upgrade replaces a binary named dl, and this one is %q", filepath.Base(exe))
	}
	goBin, err := findGo(environ, lookPath)
	if err != nil {
		return Plan{}, err
	}
	dir := filepath.Dir(exe)
	env := append(append([]string(nil), environ...),
		// Install next to the running binary, not wherever GOBIN points,
		// so the dl on PATH is the one that changes.
		"GOBIN="+dir,
		// Fetch from GitHub directly: the proxy and checksum database only
		// learn about a commit some time after it is pushed.
		"GOPROXY=direct",
		"GONOSUMDB="+Module,
		// A GOFLAGS such as -mod=vendor would break a module-mode install.
		"GOFLAGS=",
	)
	return Plan{
		Go:   goBin,
		Args: []string{"install", target},
		Env:  env,
		Dir:  dir,
		Exe:  exe,
	}, nil
}

// findGo locates the go command: PATH, then $GOROOT/bin/go, then the
// standard install location.
func findGo(environ []string, lookPath func(string) (string, error)) (string, error) {
	if p, err := lookPath("go"); err == nil {
		return p, nil
	}
	var candidates []string
	for _, kv := range environ {
		if root, ok := strings.CutPrefix(kv, "GOROOT="); ok && root != "" {
			candidates = append(candidates, filepath.Join(root, "bin", "go"))
		}
	}
	candidates = append(candidates, fallbackGo...)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("upgrade needs Go, and no go command was found (install it from https://go.dev/dl)")
}

// Run executes the plan, streaming go's output, then reports the version now
// installed. before is the version of the binary doing the upgrade.
func Run(p Plan, before string, out, errw io.Writer) error {
	fmt.Fprintf(out, "upgrading %s from %s ...\n", p.Exe, target)
	cmd := exec.Command(p.Go, p.Args...)
	cmd.Env = p.Env
	cmd.Stdout, cmd.Stderr = errw, errw
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go install failed: %w", err)
	}

	after := "unknown"
	if v, err := exec.Command(p.Exe, "--version").Output(); err == nil {
		after = strings.TrimPrefix(strings.TrimSpace(string(v)), "dl ")
	}
	if after == before {
		fmt.Fprintf(out, "dl is already up to date (%s)\n", after)
		return nil
	}
	fmt.Fprintf(out, "dl upgraded: %s -> %s\n", before, after)
	return nil
}
