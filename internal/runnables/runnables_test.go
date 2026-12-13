package runnables

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestOutputIsCutBetweenCharacters(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command is written for sh")
	}
	// Two-byte characters, offset by one byte so that the limit falls inside one.
	r := run(context.Background(), t.TempDir(), "long", `printf 'x'; i=0; while [ $i -lt 400 ]; do printf 'éééééééééééééééééééééééééééééé'; i=$((i+1)); done`)
	if r.Error != "" || !utf8.ValidString(r.Output) || !strings.Contains(r.Output, "output truncated") {
		t.Fatalf("output valid=%v, error %q, ends %q", utf8.ValidString(r.Output), r.Error, r.Output[max(0, len(r.Output)-60):])
	}
}

func TestATimedOutRunnableDoesNotLeaveItsChildrenRunning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command is written for sh")
	}
	dir := t.TempDir()
	mark := filepath.Join(dir, "still-running")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// The shell starts a child that would write the file after the runnable was stopped.
	r := run(ctx, dir, "slow", `(sleep 1; echo alive > still-running) & wait`)
	if r.Error == "" {
		t.Fatalf("the runnable was not stopped: %+v", r)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("a child of the stopped runnable kept running")
	}
}
