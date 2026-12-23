package pdf

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Some PDFs name a font without including it. PDFium looks for those in the places Linux keeps fonts,
// so this file system shows the font folders of this computer there, and nothing else.
type fontFolders map[string]string

func fonts() fontFolders {
	home, _ := os.UserHomeDir()
	folders := []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	switch runtime.GOOS {
	case "linux":
		folders = []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local", "share", "fonts")}
	case "windows":
		folders = []string{filepath.Join(os.Getenv("WINDIR"), "Fonts"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts")}
	}
	found := fontFolders{}
	for i, folder := range folders {
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			found[[]string{"usr/share/fonts", "usr/local/share/fonts", "usr/share/X11/fonts/TTF"}[i]] = folder
		}
	}
	return found
}

func (f fontFolders) Open(name string) (fs.File, error) {
	for place, folder := range f {
		if name == place {
			return os.DirFS(folder).Open(".")
		}
		if inner, found := strings.CutPrefix(name, place+"/"); found {
			return os.DirFS(folder).Open(inner)
		}
		// PDFium gives up on a folder when it can't see the one above it, so any folder will do there.
		if name == "." || strings.HasPrefix(place, name+"/") {
			return os.DirFS(folder).Open(".")
		}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
