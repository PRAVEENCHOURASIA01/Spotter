package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Auto moves new downloads by type. It only touches files that arrive after a rule was switched on.
type Auto struct {
	Library *Library
	Folder  string
	Every   time.Duration

	// How many checks in a row found a file unchanged. Kept in memory, so time spent asleep or closed doesn't count.
	steady  map[string]int
	working sync.Mutex
}

type waiting struct {
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Since    int64  `json:"since"`
	Retry    int64  `json:"retry"`
	Why      string `json:"why"`
}

type Moved struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Time     int64  `json:"time"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	File     string `json:"file"`
	Already  bool   `json:"already"`
	Undone   bool   `json:"undone"`
	Temp     string `json:"temp,omitempty"`
}

type Waiting struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Folder  string `json:"folder"`
	Seconds int64  `json:"seconds"`
	Why     string `json:"why"`
}

type Automatic struct {
	Rules      map[string]string `json:"rules"`
	Wait       int64             `json:"wait"`
	Background bool              `json:"background"`
	Running    bool              `json:"running"`
	Trouble    map[string]string `json:"trouble"`
	Blocked    string            `json:"blocked"`
	Problem    string            `json:"problem"`
	Waiting    []Waiting         `json:"waiting"`
	Moved      []Moved           `json:"moved"`
}

const (
	checksBeforeMoving = 3
	keepInList         = 300
	retryAfter         = 5 * time.Minute
)

// NoPermission is what Blocked says when Downloads can't be opened.
const NoPermission = "permission"

var waits = map[int64]bool{60: true, 300: true, 3600: true, 86400: true}

func (a *Auto) View(now time.Time) (Automatic, error) {
	s, err := a.load()
	view := Automatic{Rules: s.Rules, Wait: s.Wait, Background: s.Background, Running: a.helperRunning(), Trouble: map[string]string{}, Blocked: s.Blocked, Waiting: []Waiting{}, Moved: s.Moved}
	for kind, folder := range s.Rules {
		if err := a.usable(folder); err != nil {
			view.Trouble[kind] = err.Error()
		}
	}
	if view.Moved == nil {
		view.Moved = []Moved{}
	}
	for name, w := range s.Waiting {
		_, kind := classify(name, false)
		folder := s.Rules[kind]
		if folder == "" || !exists(filepath.Join(a.Library.Downloads, name)) {
			continue
		}
		left := max(w.Since/1000+s.Wait, w.Retry/1000) - now.Unix()
		view.Waiting = append(view.Waiting, Waiting{name, kind, folder, max(left, 0), w.Why})
	}
	sort.Slice(view.Waiting, func(i, j int) bool {
		a, b := view.Waiting[i], view.Waiting[j]
		if a.Seconds != b.Seconds {
			return a.Seconds < b.Seconds
		}
		return a.Name < b.Name
	})
	return view, err
}

// SetRule sends new files of one kind to a folder, or leaves them in Downloads if folder is "".
// It returns the files of that kind that were already there. They stay until the user moves them.
func (a *Auto) SetRule(kind, folder string) ([]string, error) {
	if kinds[kind] == "" {
		return nil, errors.New("Files of this type can't be moved automatically.")
	}
	here := []string{}
	if folder == "" {
		_, err := a.update(func(s *settings) error {
			delete(s.Rules, kind)
			for name := range s.Waiting {
				if _, k := classify(name, false); k == kind {
					delete(s.Waiting, name)
				}
			}
			return nil
		})
		return here, err
	}
	if err := a.usable(folder); err != nil {
		return nil, err
	}
	// Writing something now makes macOS ask for permission while the user is looking, not later in the background.
	if err := tryWriting(folder); err != nil {
		return nil, err
	}
	files, err := a.Library.Files()
	if err != nil {
		return nil, err
	}
	_, err = a.update(func(s *settings) error {
		isNew := s.Rules[kind] == ""
		s.Rules[kind] = folder
		for _, f := range files {
			if f.Kind != kind || f.Folder {
				continue
			}
			if isNew {
				s.Stay[f.Name] = fileID(filepath.Join(a.Library.Downloads, f.Name))
			}
			if _, stays := s.Stay[f.Name]; stays {
				here = append(here, f.Name)
			}
		}
		return nil
	})
	return here, err
}

func (a *Auto) SetWait(seconds int64) error {
	if !waits[seconds] {
		return errors.New("That waiting time is not available.")
	}
	_, err := a.update(func(s *settings) error { s.Wait = seconds; return nil })
	return err
}

// Keep leaves files in Downloads for good.
func (a *Auto) Keep(names []string) error {
	_, err := a.update(func(s *settings) error {
		for _, name := range names {
			if path, err := a.Library.Path(name); err == nil {
				s.Stay[name] = fileID(path)
				delete(s.Waiting, name)
			}
		}
		return nil
	})
	return err
}

func (a *Auto) usable(folder string) error {
	info, err := os.Stat(folder)
	if err != nil || !filepath.IsAbs(folder) || !info.IsDir() {
		return errors.New("This folder isn't there right now. Connect its drive or choose another folder.")
	}
	if downloads, err := os.Stat(a.Library.Downloads); err == nil && os.SameFile(info, downloads) {
		return errors.New("These files are already in Downloads. Choose a different folder.")
	}
	return nil
}

func tryWriting(folder string) error {
	file, err := os.CreateTemp(folder, ".tidy-check-")
	if err != nil {
		return err
	}
	file.Close()
	return os.Remove(file.Name())
}

// Tick looks at Downloads once and moves what is due. Only the program holding the worker lock may call it.
func (a *Auto) Tick(now time.Time) {
	s, err := a.load()
	if err != nil {
		return
	}
	if s.Moving != nil && a.finishInterrupted() != nil {
		return
	}
	if len(s.Rules) == 0 {
		a.steady = nil
		return
	}
	files, problem := a.Library.Files()
	due := []File{}
	steady := map[string]int{}
	_, err = a.update(func(s *settings) error {
		s.Blocked = ""
		if errors.Is(problem, fs.ErrPermission) {
			s.Blocked = NoPermission
		} else if problem != nil {
			s.Blocked = Reason(problem)
		}
		if problem != nil {
			return nil
		}
		due = a.look(s, files, steady, now)
		return nil
	})
	if err != nil {
		return
	}
	a.steady = steady
	for _, f := range due {
		a.move(f, now)
	}
}

func (a *Auto) look(s *settings, files []File, steady map[string]int, now time.Time) []File {
	due := []File{}
	stayed := map[string]bool{}
	for _, id := range s.Stay {
		stayed[id] = true
	}
	seen := map[string]bool{}
	for _, f := range files {
		path := filepath.Join(a.Library.Downloads, f.Name)
		// An empty file is often a placeholder for a download that hasn't started yet.
		_, stays := s.Stay[f.Name]
		if stays || s.Rules[f.Kind] == "" || f.Folder || f.Size == 0 || f.Kind == "installer" && isThisApp(path) {
			continue
		}
		w, known := s.Waiting[f.Name]
		if !known {
			// A file that was told to stay is still that file after the user renames it.
			id := fileID(path)
			if stayed[id] {
				s.Stay[f.Name] = id
			}
			if id == "" || stayed[id] {
				continue
			}
		}
		if !known || w.Size != f.Size || w.Modified != f.Modified || w.Since > now.UnixMilli() {
			w = waiting{Size: f.Size, Modified: f.Modified, Since: now.UnixMilli()}
		}
		s.Waiting[f.Name] = w
		seen[f.Name] = true
		key := fmt.Sprint(f.Name, "/", f.Size, "/", f.Modified)
		steady[key] = a.steady[key] + 1
		if now.UnixMilli()-w.Since >= s.Wait*1000 && now.UnixMilli() >= w.Retry && steady[key] >= checksBeforeMoving {
			due = append(due, f)
		}
	}
	for name := range s.Waiting {
		if !seen[name] {
			delete(s.Waiting, name)
		}
	}
	for name := range s.Stay {
		if !exists(filepath.Join(a.Library.Downloads, name)) {
			delete(s.Stay, name)
		}
	}
	return due
}

func (a *Auto) move(f File, now time.Time) {
	// Copying to another drive takes a while, so the rule or the file may have changed since the last look.
	s, err := a.load()
	w, isWaiting := s.Waiting[f.Name]
	folder := s.Rules[f.Kind]
	if err != nil || !isWaiting || folder == "" {
		return
	}
	if a.usable(folder) != nil {
		return
	}
	from, err := a.Library.Path(f.Name)
	if err != nil {
		return
	}
	info, err := os.Lstat(from)
	if err != nil || info.Size() != w.Size || info.ModTime().UnixMilli() != w.Modified {
		return
	}
	m := Moved{ID: now.UnixNano() / 1000, Name: f.Name, Kind: f.Kind, Time: now.UnixMilli(), Size: f.Size, Modified: f.Modified, File: fileID(from)}
	for _, old := range s.Moved {
		m.ID = max(m.ID, old.ID+1)
	}
	for n := 1; n < 10000; n++ {
		m.Path = numbered(folder, f.Name, false, n)
		if there, err := os.Lstat(m.Path); err == nil {
			if !sameContent(from, info, m.Path, there) {
				continue
			}
			// The same file is there already. Deleting one is the user's choice, so this one stays.
			m.Already = true
			a.update(func(s *settings) error {
				s.Stay[f.Name] = m.File
				delete(s.Waiting, f.Name)
				s.add(m)
				return nil
			})
			return
		}
		// Write down where the file is going before it goes, so it can always be found again.
		m.Temp = hiddenName(m.Path)
		if _, err := a.update(func(s *settings) error { s.Moving = &m; return nil }); err != nil {
			return
		}
		err := relocateThrough(m.Temp, from, m.Path)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			a.update(func(s *settings) error {
				s.Moving = nil
				if w, ok := s.Waiting[f.Name]; ok {
					w.Why, w.Retry = Reason(err), now.Add(retryAfter).UnixMilli()
					s.Waiting[f.Name] = w
				}
				return nil
			})
			return
		}
		m.File, m.Temp = fileID(m.Path), ""
		a.update(func(s *settings) error { s.arrived(m); return nil })
		return
	}
}

func (s *settings) arrived(m Moved) {
	s.Moving = nil
	delete(s.Waiting, m.Name)
	s.Thanks.Sorted++
	s.add(m)
}

func (s *settings) add(m Moved) {
	s.Moved = append([]Moved{m}, s.Moved...)
	if len(s.Moved) > keepInList {
		s.Moved = s.Moved[:keepInList]
	}
}

// finishInterrupted sorts out a move that a crash or power cut stopped half way.
func (a *Auto) finishInterrupted() error {
	_, err := a.update(func(s *settings) error {
		if s.Moving == nil {
			return nil
		}
		m := *s.Moving
		s.Moving = nil
		if m.Temp != "" {
			os.RemoveAll(m.Temp)
			m.Temp = ""
		}
		there, err := os.Lstat(m.Path)
		if err == nil && there.Size() == m.Size && !exists(filepath.Join(a.Library.Downloads, m.Name)) {
			m.File = fileID(m.Path)
			s.arrived(m)
		}
		return nil
	})
	return err
}

// Undo brings automatically moved files back. They then stay in Downloads.
func (a *Auto) Undo(ids []int64) Result {
	result := Result{Problems: []Problem{}}
	for _, id := range ids {
		s, err := a.load()
		if err != nil {
			result.Problems = append(result.Problems, Problem{"Undo", Reason(err)})
			break
		}
		for _, m := range s.Moved {
			if m.ID != id || m.Already || m.Undone {
				continue
			}
			if err := a.bringBack(m); err != nil {
				result.Problems = append(result.Problems, Problem{m.Name, err.Error()})
			} else {
				result.Moved++
			}
		}
	}
	return result
}

func (a *Auto) bringBack(m Moved) error {
	folder := filepath.Base(filepath.Dir(m.Path))
	info, err := os.Lstat(m.Path)
	if err != nil {
		return errors.New("It is no longer in " + folder + ".")
	}
	if fileID(m.Path) != m.File && (info.Size() != m.Size || info.ModTime().UnixMilli() != m.Modified) {
		return errors.New("There is a different file with this name in " + folder + " now, so it was left alone.")
	}
	back := filepath.Join(a.Library.Downloads, m.Name)
	if exists(back) {
		return errors.New(newFileIn(a.Library.Downloads))
	}
	if _, err := a.update(func(s *settings) error { s.Stay[m.Name] = m.File; return nil }); err != nil {
		return errors.New(Reason(err))
	}
	if err := relocate(m.Path, back); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return errors.New(newFileIn(a.Library.Downloads))
		}
		return errors.New(Reason(err))
	}
	a.update(func(s *settings) error {
		s.Stay[m.Name] = fileID(back)
		s.Thanks.Sorted = max(s.Thanks.Sorted-1, 0)
		for i := range s.Moved {
			if s.Moved[i].ID == m.ID {
				s.Moved[i].Undone = true
			}
		}
		return nil
	})
	return nil
}

// numbered gives "photo.png", then "photo (2).png" and so on.
func numbered(folder, name string, isFolder bool, n int) string {
	if n == 1 {
		return filepath.Join(folder, name)
	}
	ext := filepath.Ext(name)
	if isFolder {
		ext = ""
	}
	return filepath.Join(folder, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext))
}

func isThisApp(path string) bool {
	program, err := os.Executable()
	if err != nil {
		return false
	}
	a, errA := os.Stat(program)
	b, errB := os.Stat(path)
	return errA == nil && errB == nil && os.SameFile(a, b)
}
