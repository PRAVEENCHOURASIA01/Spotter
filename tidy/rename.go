package tidy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// These names don't work on Windows. Refusing them on a Mac too keeps files usable after they are shared.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\..*)?$`)

// Rename gives a file or folder another name in the same place. Undo works as it does for a move.
func (l *Library) Rename(id, name string) (Result, error) {
	result := Result{ID: time.Now().UnixNano() / 1000, Problems: []Problem{}}
	from, err := l.Path(id)
	if err != nil {
		return result, errors.New(Reason(err))
	}
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return result, errors.New("Type a name.")
	case strings.HasPrefix(name, "."):
		return result, errors.New("A name can't start with a dot, because the file would be hidden.")
	case strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }):
		return result, errors.New(`A name can't contain / \ : * ? " < > or |`)
	case strings.HasSuffix(name, "."):
		return result, errors.New("A name can't end with a dot.")
	case reserved.MatchString(name):
		return result, errors.New("Windows doesn't allow this name. Choose another one.")
	}
	to := filepath.Join(filepath.Dir(from), name)
	result.Renamed = to
	if !filepath.IsAbs(id) {
		result.Renamed = name
	}
	if from == to {
		return result, nil
	}
	if sameName(from, to) {
		err = os.Rename(from, to)
	} else if exists(to) {
		err = fs.ErrExist
	} else {
		err = renameWithoutReplacing(from, to)
	}
	if errors.Is(err, fs.ErrExist) {
		return result, errors.New("Something with this name is already there. Choose another one.")
	}
	if err != nil {
		return result, errors.New(Reason(err))
	}
	result.Moved = 1
	l.remember(result.ID, []move{{from, to, false}})
	return result, nil
}

// sameName is true when both paths are one file, as "photo.png" and "Photo.png" are on most computers.
func sameName(from, to string) bool {
	return filepath.Dir(from) == filepath.Dir(to) && strings.EqualFold(norm.NFC.String(filepath.Base(from)), norm.NFC.String(filepath.Base(to))) && sameFile(from, to)
}
