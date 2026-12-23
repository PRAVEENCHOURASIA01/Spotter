package tidy

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// FromStore says whether this copy was installed by the Microsoft Store.
var FromStore = sync.OnceValue(func() bool {
	var length uint32
	code, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName").Call(uintptr(unsafe.Pointer(&length)), 0)
	return syscall.Errno(code) == windows.ERROR_INSUFFICIENT_BUFFER
})

const (
	startupTaskID         = "SpotterSignIn" // the same as in AppxManifest.xml
	multithreaded         = 1
	taskEnabled           = 2
	taskEnabledByPolicy   = 4
	operationStarted      = 0
	operationDone         = 1
	longestStartupRequest = 10 * time.Second
)

// startAtSignIn does for a Store app what the Run key in the registry does for the others. Windows ignores that key in a Store app.
func startAtSignIn(on bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ole.RoInitialize(multithreaded) == nil {
		defer ole.CoUninitialize()
	}
	tasks, err := ole.RoGetActivationFactory("Windows.ApplicationModel.StartupTask", ole.NewGUID("{EE5B60BD-A148-41A7-B26E-E8B88A1E62F8}"))
	if err != nil {
		return err
	}
	defer tasks.Release()
	id, err := ole.NewHString(startupTaskID)
	if err != nil {
		return err
	}
	defer ole.DeleteHString(id)
	const getAsync, requestEnableAsync, disable = 7, 6, 7
	var task *ole.IInspectable
	if err := wait(tasks, getAsync, uintptr(id), unsafe.Pointer(&task)); err != nil {
		return err
	}
	defer task.Release()
	if !on {
		return method(task, disable)
	}
	var state int32
	if err := wait(task, requestEnableAsync, 0, unsafe.Pointer(&state)); err != nil {
		return err
	}
	if state != taskEnabled && state != taskEnabledByPolicy {
		return errors.New("Windows is stopping Spotter from starting when you sign in. You can allow it in Settings > Apps > Startup.")
	}
	return nil
}

// wait calls a method that answers later, and puts the answer in result.
func wait(object *ole.IInspectable, index int, id uintptr, result unsafe.Pointer) error {
	var operation *ole.IInspectable
	var err error
	if id == 0 {
		err = method(object, index, uintptr(unsafe.Pointer(&operation)))
	} else {
		err = method(object, index, id, uintptr(unsafe.Pointer(&operation)))
	}
	if err != nil {
		return err
	}
	defer operation.Release()
	found, err := operation.QueryInterface(ole.NewGUID("{00000036-0000-0000-C000-000000000046}"))
	if err != nil {
		return err
	}
	info := (*ole.IInspectable)(unsafe.Pointer(found))
	defer info.Release()
	const getStatus, getResults = 7, 8
	status := int32(operationStarted)
	for start := time.Now(); status == operationStarted; time.Sleep(10 * time.Millisecond) {
		if err := method(info, getStatus, uintptr(unsafe.Pointer(&status))); err != nil {
			return err
		}
		if time.Since(start) > longestStartupRequest {
			return errors.New("Windows didn't answer.")
		}
	}
	if status != operationDone {
		return errors.New("Windows couldn't change what starts when you sign in.")
	}
	return method(operation, getResults, uintptr(result))
}

// method calls a Windows Runtime method by its place in the object's table.
// The next line keeps Go from moving what the arguments point to during the call.
//
//go:uintptrescapes
func method(object *ole.IInspectable, index int, args ...uintptr) error {
	table := (*[16]uintptr)(unsafe.Pointer(object.RawVTable))
	code, _, _ := syscall.SyscallN(table[index], append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	if int32(code) < 0 {
		return ole.NewError(uintptr(uint32(code)))
	}
	return nil
}
