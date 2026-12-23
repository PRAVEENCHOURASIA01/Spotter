package tidy

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// The app used to be called Tidy Downloads. With the same name as before, an update replaces the old entry instead of adding one.
// Tests use another name, so they never touch the real entry.
var helperName = "Tidy Downloads"

func startWithComputer(program string, changed, running bool) error {
	if err := addToStartup(program); err != nil {
		return err
	}
	if running && !changed {
		return nil
	}
	command := exec.Command(program, helperArgs...)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

func addToStartup(program string) error {
	if FromStore() {
		return startAtSignIn(true)
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, startupKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(helperName, windows.ComposeCommandLine(append([]string{program}, helperArgs...)))
}

func stopWithComputer() error {
	if FromStore() {
		return startAtSignIn(false)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(helperName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
