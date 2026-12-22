package tidy

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const FileManager = "File Explorer"

func cloneFile(from, to string) (bool, error) {
	return false, nil
}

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
			places = append(places, Place{known.name, path})
		}
	}
	return downloads, places, nil
}

func Reveal(path string) error {
	command := exec.Command("explorer.exe")
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return command.Start()
}
