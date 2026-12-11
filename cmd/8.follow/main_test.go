package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// chanWriter sends every Write to a channel, so the test can wait for output
// without sharing a buffer with the follow goroutine.
type chanWriter chan string

func (c chanWriter) Write(p []byte) (int, error) {
	c <- string(p) // copy: bufio reuses p
	return len(p), nil
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestFollowSurvivesRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	appendTo(t, path, "existing\n") // before we start: must be skipped

	r, err := openRotating(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	ctx, cancel := context.WithCancel(context.Background())
	out := make(chanWriter, 10)
	done := make(chan error, 1)
	go func() { done <- follow(ctx, r, out) }()

	appendTo(t, path, "before rotation\n")
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path+".1", "late write to old file\n") // writer still had the old fd
	appendTo(t, path, "after rotation\n")              // new app.log

	for _, want := range []string{"before rotation\n", "late write to old file\n", "after rotation\n"} {
		select {
		case got := <-out:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
