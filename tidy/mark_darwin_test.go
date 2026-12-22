package tidy

import (
	"testing"

	"golang.org/x/sys/unix"
)

func markFromInternet(t *testing.T, path string) {
	t.Helper()
	if err := unix.Setxattr(path, "com.apple.quarantine", []byte("0081;00000000;Safari;"), 0); err != nil {
		t.Fatal(err)
	}
}

func isFromInternet(path string) bool {
	size, err := unix.Getxattr(path, "com.apple.quarantine", nil)
	return err == nil && size > 0
}
