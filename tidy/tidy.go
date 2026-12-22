package tidy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type File struct {
	Name     string   `json:"name"`
	Format   string   `json:"format"`
	Kind     string   `json:"kind"`
	Size     int64    `json:"size"`
	Modified int64    `json:"modified"`
	CopiedTo []string `json:"copiedTo"`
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
	Copied   int       `json:"copied"`
	Already  int       `json:"already"`
	Deleted  int       `json:"deleted"`
	Problems []Problem `json:"problems"`
}

type Library struct {
	Downloads string
	History   string
}

type sent struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Copy     string `json:"copy"`
}

var unfinished = map[string]bool{
	".crdownload": true, ".part": true, ".partial": true, ".download": true, ".opdownload": true, ".tmp": true, ".aria2": true,
}

func (l Library) Files() ([]File, error) {
	entries, err := os.ReadDir(l.Downloads)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[strings.ToLower(e.Name())] = true
	}
	copies := map[string][]sent{}
	for _, s := range l.read() {
		copies[s.Name] = append(copies[s.Name], s)
	}
	files := []File{}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || skip(name, names) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		file := File{Name: name, Size: info.Size(), Modified: info.ModTime().UnixMilli(), CopiedTo: []string{}}
		file.Format, file.Kind = classify(name)
		for _, s := range copies[name] {
			if s.matches(info) && exists(s.Copy) {
				file.CopiedTo = append(file.CopiedTo, filepath.Dir(s.Copy))
			}
		}
		files = append(files, file)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })
	return files, nil
}

func skip(name string, names map[string]bool) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || lower == "desktop.ini" || lower == "thumbs.db" || unfinished[filepath.Ext(lower)] {
		return true
	}
	for ext := range unfinished {
		if names[lower+ext] {
			return true
		}
	}
	return false
}

func (l Library) Path(name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return "", fs.ErrNotExist
	}
	path := filepath.Join(l.Downloads, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fs.ErrNotExist
	}
	return path, nil
}

func (l Library) Copy(names []string, folder string) (Result, error) {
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
	history := l.read()
	for _, name := range names {
		copied, err := l.copyOne(name, folder)
		if err != nil {
			result.Problems = append(result.Problems, Problem{name, reason(err)})
			continue
		}
		if copied == nil {
			result.Already++
			continue
		}
		copied.ID = result.ID
		history = append(history, *copied)
		result.Copied++
	}
	if result.Copied == 0 {
		return result, nil
	}
	return result, l.write(history)
}

func (l Library) copyOne(name, folder string) (*sent, error) {
	from, err := l.Path(name)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(from)
	if err != nil {
		return nil, err
	}
	record := &sent{Name: name, Size: info.Size(), Modified: info.ModTime().UnixNano()}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 10000; n++ {
		target := filepath.Join(folder, name)
		if n > 1 {
			target = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", stem, n, ext))
		}
		if there, err := os.Lstat(target); err == nil {
			if record.matches(there) {
				return nil, nil
			}
			continue
		}
		err := copyFile(from, target, info)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		record.Copy = target
		return record, err
	}
	return nil, errors.New("Too many files there share this name.")
}

func copyFile(from, to string, info fs.FileInfo) error {
	if done, err := cloneFile(from, to); done {
		return err
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	temp, err := os.CreateTemp(filepath.Dir(to), ".tidy-copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = io.Copy(temp, source)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Chtimes(temp.Name(), info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return renameWithoutReplacing(temp.Name(), to)
}

func (l Library) Undo(id int64) (Result, error) {
	result := Result{ID: id, Problems: []Problem{}}
	left := []sent{}
	for _, s := range l.read() {
		if s.ID != id {
			left = append(left, s)
			continue
		}
		original, originalErr := os.Stat(filepath.Join(l.Downloads, s.Name))
		copied, err := os.Lstat(s.Copy)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case originalErr != nil || !s.matches(original):
			result.Problems = append(result.Problems, Problem{s.Name, "The copy was kept because the original in Downloads has changed or is gone."})
			left = append(left, s)
		case err != nil || !s.matches(copied):
			result.Problems = append(result.Problems, Problem{s.Name, "The copy was kept because it has changed."})
			left = append(left, s)
		default:
			if err := os.Remove(s.Copy); err != nil {
				result.Problems = append(result.Problems, Problem{s.Name, reason(err)})
				left = append(left, s)
				continue
			}
			result.Copied++
		}
	}
	return result, l.write(left)
}

var trash = moveToTrash

func (l Library) Delete(names []string) Result {
	result := Result{Problems: []Problem{}}
	for _, name := range names {
		path, err := l.Path(name)
		if err == nil {
			err = trash(path)
		}
		if err != nil {
			result.Problems = append(result.Problems, Problem{name, reason(err)})
			continue
		}
		result.Deleted++
	}
	return result
}

func (s sent) matches(info fs.FileInfo) bool {
	gap := info.ModTime().UnixNano() - s.Modified
	return info.Mode().IsRegular() && info.Size() == s.Size && gap > -int64(2*time.Second) && gap < int64(2*time.Second)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (l Library) read() []sent {
	list := []sent{}
	data, err := os.ReadFile(l.History)
	if err != nil || json.Unmarshal(data, &list) != nil {
		return []sent{}
	}
	return list
}

func (l Library) write(list []sent) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.History), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(l.History+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(l.History+".new", l.History)
}

func reason(err error) string {
	var linkErr *os.LinkError
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "It is in use, or you don't have permission to save there."
	case errors.Is(err, fs.ErrNotExist):
		return "It is no longer in Downloads."
	case errors.As(err, &linkErr):
		return linkErr.Err.Error()
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	}
	return err.Error()
}
