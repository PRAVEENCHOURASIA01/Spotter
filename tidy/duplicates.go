package tidy

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// What browsers, Finder and File Explorer add to the name of another copy.
var copyMark = regexp.MustCompile(`^(.+?)(?: ?\(\d+\)| - copy(?: ?\(\d+\))?| copy(?: \d+)?)$`)

// Safari and Finder can add only a number. People do that too ("Invoice-2"), so it counts only when the plain name is there.
var numberMark = regexp.MustCompile(`^(.+)[- ]\d{1,3}$`)

// Duplicates returns groups of files in Downloads with the same name and exactly the same content.
// The first name in each group is the one worth keeping.
func (l *Library) Duplicates() ([][]string, error) {
	l.scanning.Lock()
	defer l.scanning.Unlock()
	files, err := l.Files()
	if err != nil {
		return nil, err
	}
	bySize := map[int64][]File{}
	for _, f := range files {
		if !f.Folder && f.Size > 0 {
			bySize[f.Size] = append(bySize[f.Size], f)
		}
	}
	// Reading every byte is slow, so remember the answer until a file changes.
	hashes := map[string][]byte{}
	groups := [][]File{}
	for _, sameSize := range bySize {
		if len(sameSize) < 2 {
			continue
		}
		byContent := map[string][]File{}
		for _, f := range sameSize {
			key := fmt.Sprint(f.Name, "/", f.Size, "/", f.Modified)
			sum := l.hashes[key]
			if sum == nil {
				if sum, err = hash(filepath.Join(l.Downloads, f.Name)); err != nil {
					continue
				}
			}
			hashes[key] = sum
			byContent[string(sum)] = append(byContent[string(sum)], f)
		}
		for _, group := range byContent {
			groups = append(groups, splitByName(group)...)
		}
	}
	l.hashes = hashes
	wasted := func(g []File) int64 { return g[0].Size * int64(len(g)-1) }
	sort.Slice(groups, func(i, j int) bool {
		if a, b := wasted(groups[i]), wasted(groups[j]); a != b {
			return a > b
		}
		return groups[i][0].Name < groups[j][0].Name
	})
	names := [][]string{}
	for _, group := range groups {
		list := []string{}
		for _, f := range group {
			list = append(list, f.Name)
		}
		names = append(names, list)
	}
	return names, nil
}

// splitByName splits files with equal content into groups that also share a name, best one to keep first.
func splitByName(files []File) [][]File {
	names := map[string]bool{}
	for _, f := range files {
		names[original(f.Name)] = true
	}
	byName := map[string][]File{}
	for _, f := range files {
		name := original(f.Name)
		stem, ext := split(name)
		if m := numberMark.FindStringSubmatch(stem); m != nil && names[m[1]+ext] {
			name = m[1] + ext
		}
		byName[name] = append(byName[name], f)
	}
	groups := [][]File{}
	for name, group := range byName {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			a, b := group[i], group[j]
			if plain := strings.ToLower(a.Name) == name; plain != (strings.ToLower(b.Name) == name) {
				return plain
			}
			if a.Modified != b.Modified {
				return a.Modified < b.Modified
			}
			return a.Name < b.Name
		})
		groups = append(groups, group)
	}
	return groups
}

// original turns "Photo (1).png" into "photo.png".
func original(name string) string {
	stem, ext := split(strings.ToLower(name))
	for m := copyMark.FindStringSubmatch(stem); m != nil; m = copyMark.FindStringSubmatch(stem) {
		stem = m[1]
	}
	return stem + ext
}

func split(name string) (stem, ext string) {
	ext = filepath.Ext(name)
	stem = strings.TrimSuffix(name, ext)
	if strings.HasSuffix(stem, ".tar") {
		return strings.TrimSuffix(stem, ".tar"), ".tar" + ext
	}
	return stem, ext
}
