package tidy

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// Cleanup lists files the user may not need any more. A file is only ever in one of the lists.
type Cleanup struct {
	Copies     [][]string `json:"copies"`
	Installers []string   `json:"installers"`
	Big        []string   `json:"big"`
}

const (
	oldInstaller = 14 * 24 * time.Hour
	forgotten    = 90 * 24 * time.Hour
	bigFile      = 100e6
)

var installers = map[string]bool{"dmg": true, "pkg": true, "msi": true, "msix": true, "appx": true}

// Some Windows programs run straight from their .exe, so only the ones that say "setup" or "install" count.
var setupName = regexp.MustCompile(`(?i)setup|install`)

func (l *Library) Cleanup(now time.Time) (Cleanup, error) {
	c := Cleanup{Copies: [][]string{}, Installers: []string{}, Big: []string{}}
	files, err := l.Files()
	if err != nil {
		return c, err
	}
	if c.Copies, err = l.Duplicates(); err != nil {
		return c, err
	}
	taken := map[string]bool{}
	for _, group := range c.Copies {
		for _, name := range group[1:] {
			taken[name] = true
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Size > files[j].Size })
	for _, f := range files {
		path := filepath.Join(l.Downloads, f.Name)
		info, err := os.Lstat(path)
		if err != nil || f.Folder || taken[f.Name] {
			continue
		}
		age := now.Sub(lastTouched(info))
		installer := installers[f.Format] || f.Format == "exe" && setupName.MatchString(f.Name)
		switch {
		case f.Kind == "installer" && isThisApp(path):
		case installer && age >= oldInstaller:
			c.Installers = append(c.Installers, f.Name)
		case f.Size >= bigFile && age >= forgotten:
			c.Big = append(c.Big, f.Name)
		}
	}
	return c, nil
}
