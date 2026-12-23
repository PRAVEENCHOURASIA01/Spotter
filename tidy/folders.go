package tidy

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Folders are the ones the user can look into: Downloads, the usual ones, and those they added.
type Folders struct {
	Downloads string
	Usual     []Place
	File      string

	mu     sync.Mutex
	loaded bool
	saved  struct {
		Opened []string `json:"opened"`
		Added  []string `json:"added"`
	}
}

type Listing struct {
	Path  string  `json:"path"`
	Trail []Place `json:"trail"`
	Files []File  `json:"files"`
}

var errTopFolder = errors.New("This is one of your main folders, so it stays where it is.")

func (f *Folders) load() {
	if f.loaded {
		return
	}
	f.loaded = true
	if data, err := os.ReadFile(f.File); err == nil {
		json.Unmarshal(data, &f.saved)
	}
}

func (f *Folders) save() error {
	data, err := json.Marshal(f.saved)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.File), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(f.File+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(f.File+".new", f.File)
}

// All lists the folders in the order of the sidebar. Downloads comes first.
func (f *Folders) All() []Place {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	all := []Place{{Name: "Downloads", Path: f.Downloads}}
	for _, p := range f.Usual {
		if info, err := os.Stat(p.Path); err != nil || !info.IsDir() {
			continue
		}
		p.Ask = askFirst[p.Name] && !slices.Contains(f.saved.Opened, p.Path)
		all = append(all, p)
	}
	for _, path := range f.saved.Added {
		all = append(all, Place{Name: filepath.Base(path), Path: path, Added: true})
	}
	return all
}

func (f *Folders) Add(path string) error {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch {
	case !info.IsDir() || !filepath.IsAbs(path):
		return errors.New("That is not a folder.")
	case within(home, path):
		return errors.New("This folder has your whole computer in it. Choose a folder inside it, such as the one with your projects.")
	case within(path, filepath.Join(home, "Library")) || within(path, filepath.Join(home, "AppData")) || slices.ContainsFunc(systemFolders, func(s string) bool { return within(path, s) }):
		return errors.New("Apps keep their own files there, so it is safer not to add it.")
	}
	for _, p := range f.All() {
		if sameFile(p.Path, path) {
			return errors.New(p.Name + " is already in the sidebar.")
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved.Added = append(f.saved.Added, path)
	return f.save()
}

func (f *Folders) Remove(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	f.saved.Added = slices.DeleteFunc(f.saved.Added, func(p string) bool { return p == path })
	return f.save()
}

// opened remembers that the user has let the app look into a folder, so searching it brings up no surprise question.
func (f *Folders) opened(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	if slices.Contains(f.saved.Opened, path) {
		return nil
	}
	f.saved.Opened = append(f.saved.Opened, path)
	return f.save()
}

// OpenAll makes macOS ask for every folder it hasn't asked about yet. It returns the names of those that stay closed.
func (f *Folders) OpenAll() ([]string, error) {
	closed := []string{}
	for _, p := range f.All() {
		if !p.Ask {
			continue
		}
		if _, err := os.ReadDir(p.Path); errors.Is(err, fs.ErrPermission) {
			closed = append(closed, p.Name)
		} else if err != nil {
			return closed, err
		} else if err := f.opened(p.Path); err != nil {
			return closed, err
		}
	}
	return closed, nil
}

// Browse lists one folder, with the way to it from the sidebar.
func (l *Library) Browse(id string) (Listing, error) {
	listing := Listing{Path: id, Trail: []Place{}, Files: []File{}}
	all := l.Folders.All()
	top := slices.ContainsFunc(all, func(p Place) bool { return p.Path == id })
	if !top {
		path, err := l.Path(id)
		if err != nil {
			return listing, err
		}
		listing.Path = path
	}
	files, err := l.Inside(listing.Path)
	if err != nil {
		return listing, err
	}
	listing.Files = files
	if top && askFirst[filepath.Base(id)] {
		if err := l.Folders.opened(id); err != nil {
			return listing, err
		}
	}
	listing.Trail = trail(all, listing.Path)
	return listing, nil
}

// trail starts at the closest folder in the sidebar.
func trail(all []Place, path string) []Place {
	var from Place
	for _, p := range all {
		if within(path, p.Path) && len(p.Path) > len(from.Path) {
			from = p
		}
	}
	steps := []Place{{Name: from.Name, Path: from.Path}}
	rest, err := filepath.Rel(from.Path, path)
	if err != nil || rest == "." {
		return steps
	}
	at := from.Path
	for _, name := range strings.Split(rest, string(filepath.Separator)) {
		at = filepath.Join(at, name)
		steps = append(steps, Place{Name: name, Path: at})
	}
	return steps
}

func (f *Folders) path(path string) (string, error) {
	if f == nil || path != filepath.Clean(path) {
		return "", fs.ErrNotExist
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", fs.ErrNotExist
	}
	// A link in the middle of the path could lead out of the folder.
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	all := f.All()
	if slices.ContainsFunc(all, func(p Place) bool { return sameFile(p.Path, path) }) {
		return "", errTopFolder
	}
	for _, p := range all {
		if root, err := filepath.EvalSymlinks(p.Path); err == nil && within(path, p.Path) && within(parent, root) {
			return path, nil
		}
	}
	return "", fs.ErrNotExist
}

// within is true when path is folder itself or anything in it.
func within(path, folder string) bool {
	rest, err := filepath.Rel(folder, path)
	return err == nil && rest != ".." && !strings.HasPrefix(rest, ".."+string(filepath.Separator))
}
