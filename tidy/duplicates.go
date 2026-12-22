package tidy

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var copyMark = regexp.MustCompile(`(?i)( ?\(\d+\)| - copy( ?\(\d+\))?| copy( \d+)?)$`)

// Duplicates returns groups of files in Downloads with exactly the same content.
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
			if len(group) > 1 {
				sort.Slice(group, func(i, j int) bool { return better(group[i], group[j]) })
				groups = append(groups, group)
			}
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

// better prefers "photo.png" over "photo (1).png", then the older file.
func better(a, b File) bool {
	marked := func(f File) bool { return copyMark.MatchString(strings.TrimSuffix(f.Name, filepath.Ext(f.Name))) }
	if marked(a) != marked(b) {
		return !marked(a)
	}
	if a.Modified != b.Modified {
		return a.Modified < b.Modified
	}
	if len(a.Name) != len(b.Name) {
		return len(a.Name) < len(b.Name)
	}
	return a.Name < b.Name
}
