package tidy

import (
	"errors"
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

var shellFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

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
