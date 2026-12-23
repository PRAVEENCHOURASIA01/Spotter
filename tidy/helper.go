package tidy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Work checks Downloads until ctx ends. The window and the helper both call it, but only the one with the lock moves files.
func (a *Auto) Work(ctx context.Context) {
	a.work(ctx, func() bool { return true })
}

func (a *Auto) work(ctx context.Context, goOn func() bool) {
	var unlock func()
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	for goOn() {
		if unlock == nil {
			unlock, _ = tryLock(a.path("worker.lock"))
		}
		if unlock != nil {
			a.working.Lock()
			a.Tick(time.Now())
			a.working.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.Every):
		}
	}
}

var helperArgs = []string{"--background"}

// Finish waits for a move in progress and stops new ones from starting.
func (a *Auto) Finish() { a.working.Lock() }

// Help keeps working after the window is closed. It ends by itself when it is switched off, updated or deleted.
func (a *Auto) Help(ctx context.Context) error {
	if err := os.MkdirAll(a.Folder, 0o700); err != nil {
		return err
	}
	program, err := thisProgram()
	if err != nil {
		return err
	}
	version, missing := programVersion(program), 0
	if FromStore() {
		// The Store puts each version in a new folder, and at sign-in Windows starts the new one before the app has been opened.
		if _, err := a.update(func(s *settings) error { s.Helper, s.Version = program, version; return nil }); err != nil {
			return err
		}
	}
	// After an update the old helper is still there until it notices.
	unlock, err := lock(a.path("helper.lock"), 2*time.Minute)
	if err != nil {
		return err
	}
	defer unlock()
	a.work(ctx, func() bool {
		for ctx.Err() == nil {
			s, err := a.load()
			if err == nil && !(s.needsHelper() && (s.Helper == "" || s.Helper == program && s.Version == version)) {
				return false
			}
			if exists(program) {
				missing = 0
				return true
			}
			// An update removes the old app for a moment, so only a longer absence means it was deleted.
			if missing++; missing > 6 {
				// After a Store update this would switch off the new version too. Windows clears up after a Store app itself.
				if !FromStore() {
					stopWithComputer()
				}
				return false
			}
			time.Sleep(a.Every)
		}
		return false
	})
	return nil
}

func (s settings) needsHelper() bool { return s.Background && len(s.Rules) > 0 }

func (a *Auto) helperRunning() bool {
	unlock, err := tryLock(a.path("helper.lock"))
	if err == nil {
		unlock()
	}
	return errors.Is(err, errLocked)
}

func (a *Auto) SetBackground(on bool) error {
	_, err := a.update(func(s *settings) error { s.Background = on; return nil })
	return err
}

// SyncHelper starts or stops the helper to match the settings.
func (a *Auto) SyncHelper() error {
	program, err := thisProgram()
	if err != nil {
		return err
	}
	changed := false
	s, err := a.update(func(s *settings) error {
		if version := programVersion(program); s.needsHelper() {
			changed = s.Helper != program || s.Version != version
			s.Helper, s.Version = program, version
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !s.needsHelper() {
		return stopWithComputer()
	}
	if err := startWithComputer(program, changed, a.helperRunning()); err != nil {
		return err
	}
	for start := time.Now(); !a.helperRunning(); time.Sleep(100 * time.Millisecond) {
		if time.Since(start) > 15*time.Second {
			return errors.New("It could not start in the background. Switch this off and on to try again.")
		}
	}
	return nil
}

func programVersion(program string) string {
	info, err := os.Stat(program)
	if err != nil {
		return ""
	}
	return fmt.Sprint(fileID(program), "-", info.Size(), "-", info.ModTime().UnixMilli())
}

func thisProgram() (string, error) {
	program, err := os.Executable()
	// Windows doesn't let apps look into the folder that holds the Store apps, so following links fails there.
	if err != nil || FromStore() {
		return program, err
	}
	return filepath.EvalSymlinks(program)
}
