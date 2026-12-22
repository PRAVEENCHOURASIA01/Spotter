package tidy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const FileManager = "Finder"

func cloneFile(from, to string) (bool, error) {
	err := unix.Clonefile(from, to, unix.CLONE_NOFOLLOW)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return false, nil
	}
	if err != nil {
		return true, &os.LinkError{Op: "copy", Old: from, New: to, Err: err}
	}
	return true, nil
}

func renameWithoutReplacing(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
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
		places = append(places, Place{name, filepath.Join(home, name)})
	}
	return filepath.Join(home, "Downloads"), places, nil
}

func Reveal(path string) error {
	return exec.Command("/usr/bin/open", "-R", path).Run()
}
