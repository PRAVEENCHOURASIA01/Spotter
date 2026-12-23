package tidy

// #cgo pkg-config: gio-2.0
// #include <stdlib.h>
// #include <gio/gio.h>
//
// static gboolean trashFile(const char *path) {
//   GFile *file = g_file_new_for_path(path);
//   gboolean done = g_file_trash(file, NULL, NULL);
//   g_object_unref(file);
//   return done;
// }
//
// static const GFileCopyFlags everything = G_FILE_COPY_NOFOLLOW_SYMLINKS | G_FILE_COPY_ALL_METADATA;
//
// static char *copyFile(const char *from, const char *to, gboolean onlyDates) {
//   GError *error = NULL;
//   GFile *source = g_file_new_for_path(from), *target = g_file_new_for_path(to);
//   if (onlyDates) g_file_copy_attributes(source, target, everything, NULL, NULL);
//   else g_file_copy(source, target, everything, NULL, NULL, NULL, &error);
//   g_object_unref(source);
//   g_object_unref(target);
//   if (!error) return NULL;
//   char *message = g_strdup(error->message);
//   g_error_free(error);
//   return message;
// }
//
// static gboolean openFile(const char *path) {
//   GFile *file = g_file_new_for_path(path);
//   char *address = g_file_get_uri(file);
//   gboolean done = g_app_info_launch_default_for_uri(address, NULL, NULL);
//   g_free(address);
//   g_object_unref(file);
//   return done;
// }
//
// static gboolean showFile(const char *path) {
//   GDBusConnection *bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, NULL);
//   if (!bus) return FALSE;
//   GFile *file = g_file_new_for_path(path);
//   char *address = g_file_get_uri(file);
//   const char *addresses[] = {address, NULL};
//   GVariant *answer = g_dbus_connection_call_sync(bus, "org.freedesktop.FileManager1", "/org/freedesktop/FileManager1",
//     "org.freedesktop.FileManager1", "ShowItems", g_variant_new("(^ass)", addresses, ""), NULL, G_DBUS_CALL_FLAGS_NONE, 5000, NULL, NULL);
//   gboolean done = answer != NULL;
//   if (answer) g_variant_unref(answer);
//   g_free(address);
//   g_object_unref(file);
//   g_object_unref(bus);
//   return done;
// }
import "C"

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"
)

const (
	FileManager = "folder"
	Trash       = "Trash"
)

func moveToTrash(path string) error {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	if C.trashFile(name) == 0 {
		return errors.New("It could not be moved to the Trash. Its drive may not have one.")
	}
	return nil
}

// copyItem copies a file or folder with its dates, permissions and "downloaded from" mark.
func copyItem(from, to string) error {
	folders := [][2]string{}
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, relative)
		switch {
		case entry.IsDir():
			folders = append(folders, [2]string{path, target})
			return os.Mkdir(target, 0o700)
		case entry.Type().IsRegular() || entry.Type()&fs.ModeSymlink != 0:
			return copyOne(path, target, false)
		}
		return errors.New("It contains something that can't be copied to another drive.")
	})
	// A folder's date changes while it is being filled, so these come last.
	for i := len(folders) - 1; err == nil && i >= 0; i-- {
		err = copyOne(folders[i][0], folders[i][1], true)
	}
	return err
}

func copyOne(from, to string, onlyDates bool) error {
	source, target, dates := C.CString(from), C.CString(to), C.gboolean(0)
	defer C.free(unsafe.Pointer(source))
	defer C.free(unsafe.Pointer(target))
	if onlyDates {
		dates = 1
	}
	message := C.copyFile(source, target, dates)
	if message == nil {
		return nil
	}
	defer C.g_free(C.gpointer(unsafe.Pointer(message)))
	return errors.New(C.GoString(message))
}

func Open(path string) error {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	if C.openFile(name) == 0 {
		return errors.New("No app on this computer can open it.")
	}
	return nil
}

func Reveal(path string) error {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	if C.showFile(name) == 0 {
		return Open(filepath.Dir(path))
	}
	return nil
}

// Places asks the system, because the folders have other names in other languages.
func Places() (downloads string, places []Place, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	folder := func(id C.GUserDirectory, usual string) string {
		// A folder that is switched off is set to the home folder.
		if path := C.GoString(C.g_get_user_special_dir(id)); path != "" && filepath.Clean(path) != home {
			return path
		}
		return filepath.Join(home, usual)
	}
	for _, known := range []struct {
		name string
		id   C.GUserDirectory
	}{
		{"Pictures", C.G_USER_DIRECTORY_PICTURES}, {"Documents", C.G_USER_DIRECTORY_DOCUMENTS}, {"Desktop", C.G_USER_DIRECTORY_DESKTOP},
		{"Videos", C.G_USER_DIRECTORY_VIDEOS}, {"Music", C.G_USER_DIRECTORY_MUSIC},
	} {
		if path := folder(known.id, known.name); exists(path) {
			places = append(places, Place{Name: known.name, Path: path})
		}
	}
	downloads = folder(C.G_USER_DIRECTORY_DOWNLOAD, "Downloads")
	return downloads, places, os.MkdirAll(downloads, 0o755)
}
