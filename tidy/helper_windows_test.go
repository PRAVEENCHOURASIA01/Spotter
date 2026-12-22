package tidy

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func startsWithComputer(t *testing.T) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	_, _, err = key.GetStringValue(helperName)
	return err == nil
}

func forget(*testing.T) {}
