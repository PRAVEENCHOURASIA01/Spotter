package tidy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const FileManager = "Finder"

var otherDrive = unix.EXDEV

func renameWithoutReplacing(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
	// USB sticks formatted as exFAT or FAT32 don't support RENAME_EXCL.
	if errors.Is(err, unix.ENOTSUP) && !exists(to) {
		return os.Rename(from, to)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func Places() (downloads string, places []Place, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	for _, name := range []string{"Pictures", "Documents", "Desktop", "Movies", "Music"} {
		places = append(places, Place{Name: name, Path: filepath.Join(home, name)})
	}
	return filepath.Join(home, "Downloads"), places, nil
}

// macOS asks the user before an app may look into these, so the app waits until the user wants to see them.
var askFirst = map[string]bool{"Desktop": true, "Documents": true}

var systemFolders = []string{"/System", "/Library", "/usr", "/bin", "/sbin", "/Applications"}

func Open(path string) error {
	if err := exec.Command("/usr/bin/open", path).Run(); err != nil {
		return errors.New("No app on this Mac can open it.")
	}
	return nil
}

func Reveal(path string) error {
	return exec.Command("/usr/bin/open", "-R", path).Run()
}
