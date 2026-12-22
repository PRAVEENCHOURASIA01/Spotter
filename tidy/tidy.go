package tidy

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type File struct {
	Name     string `json:"name"`
	Format   string `json:"format"`
	Kind     string `json:"kind"`
	Folder   bool   `json:"folder"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

type Place struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Problem struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Result struct {
	ID       int64     `json:"id"`
	Moved    int       `json:"moved"`
	Already  int       `json:"already"`
	Deleted  int       `json:"deleted"`
	Freed    int64     `json:"freed"`
	Problems []Problem `json:"problems"`
	Back     []string  `json:"-"`
}

type Library struct {
	Downloads string

	moves    map[int64][]move
	scanning sync.Mutex
	hashes   map[string][]byte
}

type move struct {
	name    string
	to      string
	already bool
}

var unfinished = map[string]bool{
	".crdownload": true, ".part": true, ".partial": true, ".download": true, ".opdownload": true, ".tmp": true, ".aria2": true,
}

func (l *Library) Files() ([]File, error) {
	entries, err := os.ReadDir(l.Downloads)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[strings.ToLower(e.Name())] = true
	}
	files := []File{}
	for _, e := range entries {
		if !e.IsDir() && !e.Type().IsRegular() || skip(e.Name(), names) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		file := File{Name: e.Name(), Folder: e.IsDir(), Size: info.Size(), Modified: info.ModTime().UnixMilli()}
		file.Format, file.Kind = classify(file.Name, file.Folder)
		if file.Folder {
			// Adding up a big folder is slow, so the window asks for FolderSize afterwards.
			file.Size = -1
		}
		files = append(files, file)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })
	return files, nil
}

// Describe says about any file what Files says about the ones in Downloads.
func Describe(path string) (File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return File{}, err
	}
	file := File{Name: filepath.Base(path), Folder: info.IsDir(), Size: info.Size(), Modified: info.ModTime().UnixMilli()}
	file.Format, file.Kind = classify(file.Name, file.Folder)
	return file, nil
}

func skip(name string, names map[string]bool) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || lower == "desktop.ini" || lower == "thumbs.db" || unfinished[filepath.Ext(lower)] {
		return true
	}
	// Firefox keeps an empty "film.mp4" beside "film.mp4.part" until the download ends.
	for ext := range unfinished {
		if names[lower+ext] {
			return true
		}
	}
	return false
}

func (l *Library) FolderSize(name string) int64 {
	path, err := l.Path(name)
	if err != nil {
		return 0
	}
	var total int64
	filepath.WalkDir(path, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

// Path only accepts names directly inside Downloads, so nothing outside it can be moved or deleted.
func (l *Library) Path(name string) (string, error) {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return "", fs.ErrNotExist
	}
	path := filepath.Join(l.Downloads, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", fs.ErrNotExist
	}
	return path, nil
}

func (l *Library) Move(names []string, folder string) (Result, error) {
	result := Result{ID: time.Now().UnixNano() / 1000, Problems: []Problem{}}
	target, err := os.Stat(folder)
	if err != nil {
		return result, err
	}
	if !target.IsDir() {
		return result, errors.New("That is not a folder.")
	}
	if downloads, err := os.Stat(l.Downloads); err == nil && os.SameFile(target, downloads) {
		return result, errors.New("These files are already in Downloads. Choose a different folder.")
	}
	done := []move{}
	for _, name := range names {
		m, err := l.moveOne(name, folder)
		if err != nil {
			result.Problems = append(result.Problems, Problem{name, Reason(err)})
			continue
		}
		done = append(done, m)
		if m.already {
			result.Already++
		} else {
			result.Moved++
		}
	}
	if l.moves == nil {
		l.moves = map[int64][]move{}
	}
	l.moves[result.ID] = done
	return result, nil
}

func (l *Library) moveOne(name, folder string) (move, error) {
	from, err := l.Path(name)
	if err != nil {
		return move{}, err
	}
	info, err := os.Lstat(from)
	if err != nil {
		return move{}, err
	}
	if info.IsDir() && inside(folder, info) {
		return move{}, errors.New("A folder can't be moved into itself.")
	}
	for n := 1; n < 10000; n++ {
		target := numbered(folder, name, info.IsDir(), n)
		if there, err := os.Lstat(target); err == nil {
			if sameContent(from, info, target, there) {
				return move{name, target, true}, trash(from)
			}
			continue
		}
		err := relocate(from, target)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return move{name, target, false}, err
	}
	return move{}, errors.New("Too many files there share this name.")
}

func inside(folder string, parent fs.FileInfo) bool {
	for {
		if info, err := os.Stat(folder); err == nil && os.SameFile(info, parent) {
			return true
		}
		up := filepath.Dir(folder)
		if up == folder {
			return false
		}
		folder = up
	}
}

var trash, rename, copying = moveToTrash, renameWithoutReplacing, copyItem

// relocate never replaces what is already at the destination.
func relocate(from, to string) error { return relocateThrough(hiddenName(to), from, to) }

func hiddenName(to string) string {
	return filepath.Join(filepath.Dir(to), fmt.Sprintf(".tidy-%d", time.Now().UnixNano()))
}

func relocateThrough(temp, from, to string) error {
	err := rename(from, to)
	if !errors.Is(err, otherDrive) {
		return err
	}
	before, err := os.Lstat(from)
	if err != nil {
		return err
	}
	// Copy under a hidden name first, so a half-finished copy never looks like the real file.
	defer os.RemoveAll(temp)
	if err := copying(from, temp); err != nil {
		return err
	}
	if after, err := os.Lstat(from); err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return errors.New("It changed while it was being copied. Try again when it is finished.")
	}
	if err := renameWithoutReplacing(temp, to); err != nil {
		return err
	}
	// The original goes to the Trash instead of being erased, in case the other drive is unplugged too early.
	if err := trash(from); err != nil {
		os.RemoveAll(to)
		return err
	}
	return nil
}

// Add puts a finished file or folder into Downloads under a free name and returns that name.
func (l *Library) Add(from, name string) (string, error) {
	info, err := os.Stat(from)
	if err != nil {
		return "", err
	}
	for n := 1; n < 10000; n++ {
		target := numbered(l.Downloads, name, info.IsDir(), n)
		if exists(target) {
			continue
		}
		err := rename(from, target)
		if errors.Is(err, otherDrive) {
			err = copyThrough(hiddenName(target), from, target)
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return filepath.Base(target), err
	}
	return "", errors.New("Too many files there share this name.")
}

func copyThrough(temp, from, to string) error {
	defer os.RemoveAll(temp)
	if err := copying(from, temp); err != nil {
		return err
	}
	return renameWithoutReplacing(temp, to)
}

const newFileInDownloads = "It stayed where it is, because Downloads has a new file with this name."

func (l *Library) Undo(id int64) Result {
	result := Result{ID: id, Problems: []Problem{}}
	left := []move{}
	for _, m := range l.moves[id] {
		back := filepath.Join(l.Downloads, m.name)
		err := error(fs.ErrExist)
		if !exists(back) {
			if m.already {
				err = copyItem(m.to, back)
			} else {
				err = relocate(m.to, back)
			}
		}
		if err != nil {
			why := Reason(err)
			if errors.Is(err, fs.ErrExist) {
				why = newFileInDownloads
			}
			result.Problems = append(result.Problems, Problem{m.name, why})
			left = append(left, m)
			continue
		}
		result.Moved++
		result.Back = append(result.Back, m.name)
	}
	l.moves[id] = left
	return result
}

func (l *Library) Delete(names []string) Result {
	result := Result{Problems: []Problem{}}
	for _, name := range names {
		path, err := l.Path(name)
		var freed int64
		if err == nil {
			if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
				freed = info.Size()
			}
			err = trash(path)
		}
		if err != nil {
			result.Problems = append(result.Problems, Problem{name, Reason(err)})
			continue
		}
		result.Deleted++
		result.Freed += freed
	}
	return result
}

func sameContent(a string, infoA fs.FileInfo, b string, infoB fs.FileInfo) bool {
	if !infoA.Mode().IsRegular() || !infoB.Mode().IsRegular() || infoA.Size() != infoB.Size() {
		return false
	}
	hashA, errA := hash(a)
	hashB, errB := hash(b)
	return errA == nil && errB == nil && bytes.Equal(hashA, hashB)
}

func hash(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return nil, err
	}
	return sum.Sum(nil), nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Reason says in plain words why a file could not be used.
func Reason(err error) string {
	var linkErr *os.LinkError
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, inUse):
		return "It is open in another app."
	case errors.Is(err, fs.ErrPermission):
		return "It is in use, or you don't have permission to move it there."
	case errors.Is(err, fs.ErrNotExist):
		return "It is no longer there."
	case errors.As(err, &linkErr):
		return linkErr.Err.Error()
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	}
	return err.Error()
}
