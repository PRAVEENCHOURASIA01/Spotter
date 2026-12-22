package tidy

// #cgo LDFLAGS: -framework Foundation
// #include <stdlib.h>
// char *trashFile(const char *path);
import "C"

import (
	"errors"
	"unsafe"
)

const Trash = "Trash"

func moveToTrash(path string) error {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	message := C.trashFile(name)
	if message == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(message))
	return errors.New(C.GoString(message))
}
