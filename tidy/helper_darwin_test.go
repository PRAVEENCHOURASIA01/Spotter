package tidy

import "testing"

func startsWithComputer(t *testing.T) bool {
	path, err := agentFile()
	if err != nil {
		t.Fatal(err)
	}
	return exists(path)
}

func forget(*testing.T) { launchctl("bootout", service()) }
