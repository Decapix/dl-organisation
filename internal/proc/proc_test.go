package proc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOutputReturnsStdout(t *testing.T) {
	out, err := Output(context.Background(), "", "sh", "-c", "echo hello; echo noise >&2")
	if err != nil {
		t.Fatal(err)
	}
	if out != "hello\n" {
		t.Fatalf("out = %q, want only stdout", out)
	}
}

func TestOutputReportsTheLastLineOfStderrOnFailure(t *testing.T) {
	_, err := Output(context.Background(), "", "sh", "-c", "echo context >&2; echo 'the real reason' >&2; exit 3")
	if err == nil || !strings.Contains(err.Error(), "the real reason") {
		t.Fatalf("err = %v, want the last stderr line", err)
	}
}

// The deadline must hold even when the child has a child of its own holding
// the output pipe — the shape of a script running ssh.
func TestOutputHonoursTheDeadlineThroughGrandchildren(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Output(ctx, "", "sh", "-c", "sleep 30 & sleep 30")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want a timeout", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Output took %v; the deadline did not hold", took)
	}
}

func TestStartDoesNotWait(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "done")
	start := time.Now()
	if err := Start(dir, "sh", "-c", "sleep 0.3; touch done"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("Start waited %v for the child", took)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the started command never ran to completion")
}
