package tidy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// It makes a small script the usual app for text files and folders, and looks at what that script is given.
func TestRealOpen(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("changes which app opens files")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "It's 100% é")
	file, unknown, seen, script := filepath.Join(folder, "a b.txt"), filepath.Join(folder, "a.pdf"), filepath.Join(t.TempDir(), "seen"), filepath.Join(t.TempDir(), "viewer")
	write(t, file, "hello")
	write(t, unknown, "%PDF-1.4")
	write(t, script, "#!/bin/sh\necho \"$1\" >>'"+seen+"'\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(home, ".local", "share", "applications", "spotter-test.desktop")
	defaults := filepath.Join(home, ".config", "mimeapps.list")
	if exists(defaults) {
		t.Fatal("this computer already has its own choices")
	}
	t.Cleanup(func() { os.Remove(app); os.Remove(defaults) })
	write(t, app, "[Desktop Entry]\nType=Application\nName=Test\nExec="+script+" %f\nMimeType=text/plain;inode/directory;\n")
	write(t, defaults, "[Default Applications]\ntext/plain=spotter-test.desktop\ninode/directory=spotter-test.desktop\n")
	opened := func(want string) func() bool {
		return func() bool {
			data, _ := os.ReadFile(seen)
			return strings.HasSuffix(string(data), want+"\n")
		}
	}
	same(t, Open(file), nil)
	waitFor(t, "the file to open", opened(file))
	same(t, Reveal(file), nil)
	waitFor(t, "its folder to open", opened(folder))
	if err := Open(unknown); err == nil {
		t.Fatal("there is no app for this file, so it should say so")
	}
}
