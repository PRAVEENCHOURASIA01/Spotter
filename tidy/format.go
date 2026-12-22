package tidy

import (
	"path/filepath"
	"strings"
)

var sameFormat = map[string]string{"jpg": "jpeg", "tif": "tiff", "htm": "html", "mpg": "mpeg"}

var kinds = map[string]string{
	"image":     "jpeg png gif webp heic heif bmp tiff svg avif ico raw cr2 nef arw dng psd",
	"pdf":       "pdf",
	"document":  "doc docx txt rtf odt pages md epub mobi html",
	"sheet":     "xls xlsx csv ods numbers",
	"slides":    "ppt pptx odp key",
	"video":     "mp4 mov mkv avi webm m4v wmv flv mpeg",
	"audio":     "mp3 wav m4a flac aac ogg opus aiff wma",
	"archive":   "zip rar 7z tar gz tgz bz2 xz zst",
	"installer": "dmg pkg exe msi msix appx deb rpm appimage apk iso",
}

var kindOf = func() map[string]string {
	m := map[string]string{}
	for kind, list := range kinds {
		for _, format := range strings.Fields(list) {
			m[format] = kind
		}
	}
	return m
}()

// macOS shows these folders as if they were single files.
var packages = map[string]string{"app": "installer", "pages": "document", "rtfd": "document", "numbers": "sheet", "key": "slides"}

func classify(name string, folder bool) (format, kind string) {
	format = strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if folder {
		if kind, ok := packages[format]; ok {
			return format, kind
		}
		return "", "folder"
	}
	if format == "" || len(format) > 12 || strings.ContainsAny(format, " ()") {
		return "", "other"
	}
	if same, ok := sameFormat[format]; ok {
		format = same
	}
	if kind, ok := kindOf[format]; ok {
		return format, kind
	}
	return format, "other"
}
