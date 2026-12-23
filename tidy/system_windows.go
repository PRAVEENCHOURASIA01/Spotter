package tidy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const FileManager = "File Explorer"

var otherDrive = windows.ERROR_NOT_SAME_DEVICE

func renameWithoutReplacing(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(source, target, 0); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func Places() (downloads string, places []Place, err error) {
	downloads, err = windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return "", nil, err
	}
	for _, known := range []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{
		{"Pictures", windows.FOLDERID_Pictures}, {"Documents", windows.FOLDERID_Documents}, {"Desktop", windows.FOLDERID_Desktop},
		{"Videos", windows.FOLDERID_Videos}, {"Music", windows.FOLDERID_Music},
	} {
		if path, err := windows.KnownFolderPath(known.id, 0); err == nil {
			places = append(places, Place{Name: known.name, Path: path})
		}
	}
	return downloads, places, nil
}

var askFirst = map[string]bool{}

var systemFolders = []string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData")}

func Open(path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	folder, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return err
	}
	const noAppForIt = syscall.Errno(31)
	err = windows.ShellExecute(0, nil, file, nil, folder, windows.SW_SHOWNORMAL)
	switch {
	case errors.Is(err, noAppForIt) || errors.Is(err, windows.ERROR_NO_ASSOCIATION):
		return errors.New("No app on this computer can open it.")
	case errors.Is(err, windows.ERROR_CANCELLED):
		return nil
	}
	return err
}

func Reveal(path string) error {
	command := exec.Command("explorer.exe")
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return command.Start()
}
