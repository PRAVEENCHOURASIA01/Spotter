package tidy

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The app used to be called Tidy Downloads. With the same ID as before, an update replaces the old helper instead of adding one.
const bundle = "io.github.praveenchourasia01.tidy-downloads"

// Tests use another name, so they never touch the real helper.
var helperName = bundle + ".helper"

func agentFile() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", helperName+".plist"), err
}

func agent(program string) []byte {
	var b bytes.Buffer
	b.WriteString(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n<plist version=\"1.0\"><dict>\n")
	text := func(s string) {
		b.WriteString("<string>")
		xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>\n")
	}
	b.WriteString("<key>Label</key>")
	text(helperName)
	b.WriteString("<key>AssociatedBundleIdentifiers</key>")
	text(bundle)
	b.WriteString("<key>LimitLoadToSessionType</key>")
	text("Aqua")
	b.WriteString("<key>ProcessType</key>")
	text("Background")
	b.WriteString("<key>RunAtLoad</key><true/>\n<key>ProgramArguments</key><array>\n")
	for _, s := range append([]string{program}, helperArgs...) {
		text(s)
	}
	b.WriteString("</array></dict></plist>\n")
	return b.Bytes()
}

func startWithComputer(program string, changed, running bool) error {
	// macOS runs an app that was not moved out of its download place from a random hidden folder that is gone later.
	if strings.Contains(program, "/AppTranslocation/") || strings.HasPrefix(program, "/Volumes/") {
		return errors.New("Move Spotter to your Applications folder first. Until then it works while this window is open.")
	}
	path, err := agentFile()
	if err != nil {
		return err
	}
	want := agent(program)
	have, _ := os.ReadFile(path)
	loaded := launchctl("print", service()) == nil
	if loaded && !changed && bytes.Equal(have, want) {
		if running {
			return nil
		}
		return launchctl("kickstart", service())
	}
	if loaded {
		launchctl("bootout", service())
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// The old one may still be finishing a move, and until it is gone launchd refuses the new one.
	// It may also remove this file as it leaves, if the app was renamed, so every try writes it again.
	for i := 0; ; i++ {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			return err
		}
		if err = launchctl("bootstrap", domain(), path); err == nil || i == 120 {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func stopWithComputer() error {
	path, err := agentFile()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func domain() string  { return fmt.Sprint("gui/", os.Getuid()) }
func service() string { return domain() + "/" + helperName }

func launchctl(args ...string) error {
	if err := exec.Command("/bin/launchctl", args...).Run(); err != nil {
		return errors.New("Your Mac didn't allow Spotter to keep working in the background.")
	}
	return nil
}
