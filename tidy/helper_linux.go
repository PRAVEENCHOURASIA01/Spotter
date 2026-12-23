package tidy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Tests use another name, so they never touch the real helper.
var helperName = "spotter-background"

func startupFile() (string, error) {
	settings, err := os.UserConfigDir()
	return filepath.Join(settings, "autostart", helperName+".desktop"), err
}

// These characters mean something else in a .desktop file.
var desktopText = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`)

func startupEntry(program string) string {
	command := ""
	for _, arg := range append([]string{program}, helperArgs...) {
		command += ` "` + desktopText.Replace(arg) + `"`
	}
	return "[Desktop Entry]\nType=Application\nName=Spotter\nComment=Keeps Downloads tidy in the background\nExec=" + command[1:] + "\nIcon=spotter\nNoDisplay=true\n"
}

func startWithComputer(program string, changed, running bool) error {
	path, err := startupFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(startupEntry(program)), 0o644); err != nil {
		return err
	}
	if running && !changed {
		return nil
	}
	command := exec.Command(program, helperArgs...)
	// Closing the terminal the app was started from would otherwise stop the helper too.
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}

func stopWithComputer() error {
	path, err := startupFile()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
