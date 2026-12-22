package tidy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const Trash = "Recycle Bin"

const (
	deleteFile        = 3
	noProgress        = 0x4
	noConfirmation    = 0x10
	allowUndo         = 0x40
	noErrorWindow     = 0x400
	warnBeforeErasing = 0x4000
)

type fileOperation struct {
	window   uintptr
	action   uint32
	from     *uint16
	to       *uint16
	flags    uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

var (
	shellFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")
	copyFile           = windows.NewLazySystemDLL("kernel32.dll").NewProc("CopyFileW")
)

func copyItem(from, to string) error {
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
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
			return os.Mkdir(target, 0o755)
		case entry.Type().IsRegular():
			return copyOne(path, target)
		}
		return errors.New("It contains a link that can't be copied to another drive.")
	})
}

// CopyFileW also copies the hidden "downloaded from the internet" mark. Reading and writing the bytes would lose it.
func copyOne(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	const failIfExists = 1
	done, _, err := copyFile.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(target)), failIfExists)
	if done == 0 {
		return &os.LinkError{Op: "copy", Old: from, New: to, Err: err}
	}
	return nil
}

func moveToTrash(path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0)
	operation := fileOperation{action: deleteFile, from: &from[0], flags: noProgress | noConfirmation | allowUndo | noErrorWindow | warnBeforeErasing}
	code, _, _ := shellFileOperation.Call(uintptr(unsafe.Pointer(&operation)))
	runtime.KeepAlive(from)
	if operation.aborted != 0 {
		return errors.New("It was kept.")
	}
	if code != 0 {
		return errors.New("It could not be moved to the Recycle Bin. It may be open in another app.")
	}
	return nil
}
