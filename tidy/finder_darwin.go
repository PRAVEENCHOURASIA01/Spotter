package tidy

// #cgo LDFLAGS: -framework Foundation
// #include <stdlib.h>
// char *trashFile(const char *path);
// char *copyFile(const char *from, const char *to);
import "C"

import (
	"errors"
	"unsafe"
)

const Trash = "Trash"

func moveToTrash(path string) error {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	return failure(C.trashFile(name))
}

// copyItem copies a file or folder with its dates, tags and "downloaded from the internet" mark.
func copyItem(from, to string) error {
	source, target := C.CString(from), C.CString(to)
	defer C.free(unsafe.Pointer(source))
	defer C.free(unsafe.Pointer(target))
	return failure(C.copyFile(source, target))
}

func failure(message *C.char) error {
	if message == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(message))
	return errors.New(C.GoString(message))
}
