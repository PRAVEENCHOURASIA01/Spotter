package tidy

import (
	"os"
	"testing"
)

func markFromInternet(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isFromInternet(path string) bool {
	data, err := os.ReadFile(path + ":Zone.Identifier")
	return err == nil && len(data) > 0
}
