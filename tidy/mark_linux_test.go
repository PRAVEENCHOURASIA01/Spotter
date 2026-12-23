package tidy

import (
	"testing"

	"golang.org/x/sys/unix"
)

func markFromInternet(t *testing.T, path string) {
	t.Helper()
	if err := unix.Setxattr(path, "user.xdg.origin.url", []byte("https://example.com"), 0); err != nil {
		t.Fatal(err)
	}
}

func isFromInternet(path string) bool {
	size, err := unix.Getxattr(path, "user.xdg.origin.url", nil)
	return err == nil && size > 0
}
