package tidy

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func renameWithoutReplacing(from, to string) error {
	if err := unix.RenamexNp(from, to, unix.RENAME_EXCL); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func DownloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}
