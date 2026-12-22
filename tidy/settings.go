package tidy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

type settings struct {
	Rules      map[string]string  `json:"rules"`
	Wait       int64              `json:"wait"`
	Background bool               `json:"background"`
	Helper     string             `json:"helper"`
	Version    string             `json:"version"`
	Stay       map[string]string  `json:"stay"`
	Waiting    map[string]waiting `json:"waiting"`
	Blocked    string             `json:"blocked"`
	Moving     *Moved             `json:"moving"`
	Moved      []Moved            `json:"moved"`
	Thanks     thanks             `json:"thanks"`
}

func (a *Auto) path(name string) string { return filepath.Join(a.Folder, name) }

func (a *Auto) read() (settings, error) {
	s := settings{Wait: 300, Background: true}
	data, err := os.ReadFile(a.path("settings.json"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	if err == nil && json.Unmarshal(data, &s) != nil {
		// Without readable rules nothing may be moved, so start again with none and keep the old file.
		s = settings{Wait: 300, Background: true}
		os.Rename(a.path("settings.json"), a.path("settings.broken.json"))
	}
	for _, m := range []*map[string]string{&s.Rules, &s.Stay} {
		if *m == nil {
			*m = map[string]string{}
		}
	}
	if s.Waiting == nil {
		s.Waiting = map[string]waiting{}
	}
	return s, nil
}

func (a *Auto) load() (settings, error) {
	return a.update(func(*settings) error { return nil })
}

// update is the only way to change the settings. The window and the background helper are separate programs, so it locks the file first.
func (a *Auto) update(change func(*settings) error) (settings, error) {
	if err := os.MkdirAll(a.Folder, 0o700); err != nil {
		return settings{}, err
	}
	unlock, err := lock(a.path("settings.lock"), 5*time.Second)
	if err != nil {
		return settings{}, err
	}
	defer unlock()
	s, err := a.read()
	if err != nil {
		return s, err
	}
	before, _ := json.Marshal(s)
	if err := change(&s); err != nil {
		return s, err
	}
	after, err := json.Marshal(s)
	if err != nil || bytes.Equal(before, after) {
		return s, err
	}
	return s, a.write(after)
}

func (a *Auto) write(data []byte) error {
	temp := a.path("settings.new")
	file, err := os.Create(temp)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closed := file.Close(); err == nil {
		err = closed
	}
	// An antivirus can hold a new file for a moment on Windows.
	for i := 0; err == nil; i++ {
		if err = os.Rename(temp, a.path("settings.json")); err == nil {
			return nil
		}
		if i < 20 {
			time.Sleep(50 * time.Millisecond)
			err = nil
		}
	}
	os.Remove(temp)
	return err
}

// lock waits for its turn. tryLock gives up at once if another program holds the lock.
func lock(path string, patience time.Duration) (func(), error) {
	for start := time.Now(); ; {
		unlock, err := tryLock(path)
		if err == nil {
			return unlock, nil
		}
		if !errors.Is(err, errLocked) || time.Since(start) > patience {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

var errLocked = errors.New("Another copy of Tidy Downloads is busy. Try again in a moment.")
