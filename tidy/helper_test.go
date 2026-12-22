package tidy

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The computer starts this test program with these arguments, the way it starts the real app with --background.
func TestAsHelper(t *testing.T) {
	if flag.NArg() != 2 {
		t.Skip("only runs as the background helper")
	}
	a := &Auto{Library: &Library{Downloads: flag.Arg(0)}, Folder: flag.Arg(1), Every: 50 * time.Millisecond}
	if err := a.Help(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRealHelper(t *testing.T) {
	if os.Getenv("CI") == "" && os.Getenv("TIDY_REAL_HELPER") == "" {
		t.Skip("starts a real background program")
	}
	a, _, documents := startAuto(t, "old.pdf")
	name, args := helperName, helperArgs
	helperName, helperArgs = "tidy-downloads-test", []string{"-test.run=^TestAsHelper$", "--", a.Library.Downloads, a.Folder}
	t.Cleanup(func() {
		a.SetBackground(false)
		if err := a.SyncHelper(); err != nil {
			t.Error(err)
		}
		waitFor(t, "the helper to stop", func() bool { return !a.helperRunning() })
		forget(t)
		helperName, helperArgs = name, args
	})
	rule(t, a, "pdf", documents, "old.pdf")
	a.update(func(s *settings) error { s.Wait = 0; return nil })
	if err := a.SyncHelper(); err != nil {
		t.Fatal(err)
	}
	same(t, startsWithComputer(t), true)
	download := func(name string) {
		write(t, filepath.Join(a.Library.Downloads, name), name)
		waitFor(t, name+" to move", func() bool { return exists(filepath.Join(documents, name)) })
	}
	download("a.pdf")
	same(t, a.SyncHelper(), nil)

	// After an update the old helper leaves and a new one takes over.
	a.update(func(s *settings) error { s.Version = "older"; return nil })
	waitFor(t, "the old helper to leave", func() bool { return !a.helperRunning() })
	same(t, a.SyncHelper(), nil)
	download("b.pdf")

	a.SetBackground(false)
	same(t, a.SyncHelper(), nil)
	waitFor(t, "the helper to stop", func() bool { return !a.helperRunning() })
	same(t, startsWithComputer(t), false)
	a.SetBackground(true)
	same(t, a.SyncHelper(), nil)
	download("c.pdf")
	same(t, exists(filepath.Join(a.Library.Downloads, "old.pdf")), true)
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for start := time.Now(); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 20*time.Second {
			t.Fatal("gave up waiting for " + what)
		}
	}
}
