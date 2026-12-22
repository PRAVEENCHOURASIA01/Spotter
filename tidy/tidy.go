package tidy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Item struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
}

type Problem struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Result struct {
	Moved    int       `json:"moved"`
	Problems []Problem `json:"problems"`
}

type Tidier struct {
	Dir     string
	History string
}

type entry struct {
	Op   string `json:"op"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

func (t Tidier) Scan() ([]Item, error) {
	files, err := os.ReadDir(t.Dir)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, f := range files {
		names[strings.ToLower(f.Name())] = true
	}
	items := []Item{}
	for _, f := range files {
		name := f.Name()
		if !f.Type().IsRegular() || skip(name, names) {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		items = append(items, Item{Name: name, Category: CategoryOf(name), Size: info.Size()})
	}
	return items, nil
}

func skip(name string, names map[string]bool) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || lower == "desktop.ini" || lower == "thumbs.db" {
		return true
	}
	if unfinished[filepath.Ext(lower)] {
		return true
	}
	for ext := range unfinished {
		if names[lower+ext] {
			return true
		}
	}
	return false
}

func (t Tidier) Apply(names []string) (Result, error) {
	result := Result{Problems: []Problem{}}
	items, err := t.Scan()
	if err != nil {
		return result, err
	}
	available := map[string]Item{}
	for _, item := range items {
		available[item.Name] = item
	}
	if err := os.MkdirAll(t.History, 0o700); err != nil {
		return result, err
	}
	path := filepath.Join(t.History, fmt.Sprintf("%020d.jsonl", time.Now().UnixNano()))
	log, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return result, err
	}
	defer func() {
		log.Close()
		if result.Moved == 0 {
			os.Remove(path)
		}
	}()

	for _, name := range names {
		item, ok := available[name]
		if !ok {
			result.Problems = append(result.Problems, Problem{name, "It is no longer in the folder."})
			continue
		}
		delete(available, name)
		folder := filepath.Join(t.Dir, item.Category)
		if err := os.Mkdir(folder, 0o755); err == nil {
			if err := record(log, entry{Op: "folder", To: folder}); err != nil {
				return result, err
			}
		} else if !errors.Is(err, fs.ErrExist) {
			result.Problems = append(result.Problems, Problem{name, reason(err)})
			continue
		}
		_, err := move(filepath.Join(t.Dir, name), filepath.Join(folder, name), log)
		if err != nil {
			result.Problems = append(result.Problems, Problem{name, reason(err)})
			continue
		}
		result.Moved++
	}
	return result, nil
}

func (t Tidier) CanUndo() bool {
	return t.latest() != ""
}

func (t Tidier) Undo() (Result, error) {
	result := Result{Problems: []Problem{}}
	path := t.latest()
	if path == "" {
		return result, nil
	}
	moves, folders, err := readHistory(path)
	if err != nil {
		return result, err
	}
	left := []entry{}
	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		name := filepath.Base(m.To)
		if _, err := os.Lstat(m.To); errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Lstat(m.From); err != nil {
				result.Problems = append(result.Problems, Problem{name, "It was moved, renamed or deleted after tidying."})
			}
			continue
		}
		if _, err := move(m.To, m.From, nil); err != nil {
			result.Problems = append(result.Problems, Problem{name, reason(err)})
			left = append([]entry{m}, left...)
			continue
		}
		result.Moved++
	}
	if len(left) > 0 {
		return result, rewrite(path, folders, left)
	}
	for _, f := range folders {
		os.Remove(f.To)
	}
	return result, os.Remove(path)
}

func (t Tidier) latest() string {
	files, _ := filepath.Glob(filepath.Join(t.History, "*.jsonl"))
	if len(files) == 0 {
		return ""
	}
	sort.Strings(files)
	return files[len(files)-1]
}

func move(from, to string, log *os.File) (string, error) {
	ext := filepath.Ext(to)
	stem := strings.TrimSuffix(to, ext)
	for n := 1; n < 10000; n++ {
		target := to
		if n > 1 {
			target = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		if _, err := os.Lstat(target); err == nil {
			continue
		}
		if log != nil {
			if err := record(log, entry{Op: "move", From: from, To: target}); err != nil {
				return "", err
			}
		}
		err := renameWithoutReplacing(from, target)
		if err == nil {
			return target, nil
		}
		if log != nil {
			if err := record(log, entry{Op: "cancel", To: target}); err != nil {
				return "", err
			}
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("too many files share this name")
}

func record(log *os.File, e entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = log.Write(append(line, '\n'))
	return err
}

func readHistory(path string) (moves, folders []entry, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var e entry
		if json.Unmarshal(scanner.Bytes(), &e) != nil {
			continue
		}
		switch e.Op {
		case "move":
			moves = append(moves, e)
		case "folder":
			folders = append(folders, e)
		case "cancel":
			if n := len(moves); n > 0 && moves[n-1].To == e.To {
				moves = moves[:n-1]
			}
		}
	}
	return moves, folders, scanner.Err()
}

func rewrite(path string, groups ...[]entry) error {
	temp := path + ".new"
	file, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	for _, group := range groups {
		for _, e := range group {
			if err := record(file, e); err != nil {
				file.Close()
				return err
			}
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func reason(err error) string {
	var linkErr *os.LinkError
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "The file is open in another app, or you don't have permission to move it."
	case errors.As(err, &linkErr):
		return linkErr.Err.Error()
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	}
	return err.Error()
}
