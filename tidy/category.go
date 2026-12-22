package tidy

import (
	"path/filepath"
	"strings"
)

const Other = "Other"

var Categories = []string{"Images", "Documents", "Videos", "Audio", "Archives", "Installers", Other}

var extensions = map[string]string{
	"Images":     "jpg jpeg png gif webp heic heif bmp tif tiff svg avif ico raw cr2 nef arw dng psd",
	"Documents":  "pdf doc docx txt rtf odt pages md xls xlsx csv ods numbers ppt pptx odp key epub mobi",
	"Videos":     "mp4 mov mkv avi webm m4v wmv flv mpg mpeg",
	"Audio":      "mp3 wav m4a flac aac ogg opus aiff wma",
	"Archives":   "zip rar 7z tar gz tgz bz2 xz zst",
	"Installers": "dmg pkg exe msi msix appx deb rpm appimage apk iso",
}

var byExtension = func() map[string]string {
	m := map[string]string{}
	for category, list := range extensions {
		for _, ext := range strings.Fields(list) {
			m[ext] = category
		}
	}
	return m
}()

func CategoryOf(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if category, ok := byExtension[ext]; ok {
		return category
	}
	return Other
}

var unfinished = map[string]bool{
	".crdownload": true, ".part": true, ".partial": true, ".download": true, ".opdownload": true, ".tmp": true, ".aria2": true,
}
