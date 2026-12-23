package tidy

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Index remembers the names of all files in the user's folders, so searching is instant. It never reads what is inside a file.
type Index struct {
	Folders *Folders

	mu       sync.Mutex
	items    []item
	places   []shelf
	blocked  []string
	full     bool
	ready    bool
	running  bool
	stale    bool
	finished time.Time
	took     time.Duration
}

type item struct {
	File
	key   string
	shelf int
}

type shelf struct {
	path  string
	where string
	key   string
	// deep is false for the folders in the sidebar themselves.
	deep bool
}

type Search struct {
	Files   []File   `json:"files"`
	Total   int      `json:"total"`
	Count   int      `json:"count"`
	Ready   bool     `json:"ready"`
	Busy    bool     `json:"busy"`
	Full    bool     `json:"full"`
	Trimmed bool     `json:"trimmed"`
	Ask     []string `json:"ask"`
	Blocked []string `json:"blocked"`
}

const (
	mostFiles     = 400_000
	mostResults   = 200
	mostRecent    = 120
	mostPerFolder = 8
)

// These hold thousands of files that programmers' tools made. Nobody looks for one of them by name.
var machineMade = map[string]bool{"node_modules": true, "__pycache__": true}

// Refresh makes the next search look at the folders again.
func (x *Index) Refresh() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.stale = true
}

func (x *Index) keepFresh(now time.Time) {
	// Looking again takes longer when there are more files, so then it happens less often.
	pause := max(10*time.Second, 30*x.took)
	if x.running || x.ready && !x.stale && now.Sub(x.finished) < pause {
		return
	}
	x.running, x.stale = true, false
	go x.scan()
}

func (x *Index) scan() {
	start := time.Now()
	s := scanner{}
	all := x.Folders.All()
	for i, p := range all {
		// A folder inside another one from the list is looked through together with that one.
		covered := slices.ContainsFunc(all, func(other Place) bool { return !other.Ask && other.Path != p.Path && within(p.Path, other.Path) })
		if !p.Ask && !covered && slices.IndexFunc(all, func(other Place) bool { return other.Path == p.Path }) == i {
			s.walk(p.Path, p.Name, false)
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.items, x.places, x.blocked, x.full = s.items, s.places, s.blocked, s.full
	x.ready, x.running, x.finished, x.took = true, false, time.Now(), time.Since(start)
}

type scanner struct {
	items   []item
	places  []shelf
	blocked []string
	full    bool
}

func (s *scanner) walk(path, where string, deep bool) {
	files, err := read(path)
	if err != nil {
		if !deep && errors.Is(err, fs.ErrPermission) {
			s.blocked = append(s.blocked, where)
		}
		return
	}
	at := len(s.places)
	s.places = append(s.places, shelf{path, where, fold(where), deep})
	for _, f := range files {
		if precious(f.Name) {
			continue
		}
		if len(s.items) >= mostFiles {
			s.full = true
			return
		}
		s.items = append(s.items, item{f, fold(f.Name), at})
		// Listing a folder that is only in the cloud would download it.
		if f.Folder && !f.Whole && !f.Cloud && !machineMade[f.Name] {
			s.walk(filepath.Join(path, f.Name), where+" › "+f.Name, true)
		}
	}
}

// fold makes "Résumé" and "resume" the same.
func fold(text string) string {
	plain := true
	for i := 0; i < len(text) && plain; i++ {
		plain = text[i] < 0x80
	}
	if plain {
		return strings.ToLower(text)
	}
	return strings.ToLower(norm.NFC.String(strings.Map(func(r rune) rune {
		if r >= 0x300 && r <= 0x36f {
			return -1
		}
		return r
	}, norm.NFD.String(text))))
}

type hit struct{ rank, at int }

// Find returns the files whose names have all the words, best match first. Without words it returns the newest files.
func (x *Index) Find(words, kind string, since int64, now time.Time) Search {
	x.mu.Lock()
	x.keepFresh(now)
	result := Search{Files: []File{}, Count: len(x.items), Ready: x.ready, Busy: x.running, Full: x.full, Ask: []string{}, Blocked: append([]string{}, x.blocked...)}
	// A scan replaces these lists and never changes them, so they can be read without the lock.
	items, places := x.items, x.places
	x.mu.Unlock()

	for _, p := range x.Folders.All() {
		if p.Ask {
			result.Ask = append(result.Ask, p.Name)
		}
	}
	phrase := strings.Join(strings.Fields(fold(words)), " ")
	list := strings.Fields(phrase)
	recent := phrase == "" && kind == "" && since == 0
	hits := []hit{}
	for i := range items {
		it := &items[i]
		if kind != "" && it.Kind != kind || it.Time < since || phrase == "" && kind != "folder" && it.Kind == "folder" {
			continue
		}
		if rank := it.rank(phrase, list, places[it.shelf].key); rank >= 0 {
			hits = append(hits, hit{rank, i})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(items[b.at].Time, items[a.at].Time), cmp.Compare(a.at, b.at))
	})
	result.Total = len(hits)
	most := mostResults
	if recent {
		most = mostRecent
	}
	fromHere := map[int]int{}
	for _, h := range hits {
		if len(result.Files) == most {
			break
		}
		f, p := items[h.at].File, places[items[h.at].shelf]
		// Unpacking one big folder would otherwise push everything else off the page.
		if recent && p.deep && fromHere[items[h.at].shelf] == mostPerFolder {
			result.Trimmed = true
			continue
		}
		f.ID, f.Where = filepath.Join(p.path, f.Name), p.where
		// It may have been moved or deleted since the last look.
		if _, err := os.Lstat(f.ID); err != nil {
			result.Total--
			continue
		}
		fromHere[items[h.at].shelf]++
		result.Files = append(result.Files, f)
	}
	return result
}

// rank is lower for a better match and -1 for none.
func (it *item) rank(phrase string, words []string, where string) int {
	if phrase == "" {
		return 0
	}
	stem, _ := split(it.key)
	switch at := strings.Index(it.key, phrase); {
	case stem == phrase || it.key == phrase:
		return 0
	case at == 0:
		return 1
	case at > 0 && startsWord(it.key, at):
		return 2
	case at > 0:
		return 3
	}
	inName := 0
	for _, word := range words {
		if strings.Contains(it.key, word) {
			inName++
		} else if !strings.Contains(where, word) {
			return -1
		}
	}
	switch inName {
	case 0:
		return -1
	case len(words):
		return 3
	}
	return 4
}

func startsWord(text string, at int) bool {
	before := []rune(text[:at])
	last := before[len(before)-1]
	return !unicode.IsLetter(last) && !unicode.IsDigit(last) && !unicode.IsMark(last)
}
