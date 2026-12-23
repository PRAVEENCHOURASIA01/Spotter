package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var (
	inUse      error = unix.EBUSY
	otherDrive       = unix.EXDEV
	askFirst         = map[string]bool{}
	// USB drives appear in /run and /media, so those are not here.
	systemFolders = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/sbin", "/sys", "/usr", "/var"}
)

func renameWithoutReplacing(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	// Some kinds of drives, such as network folders, don't support RENAME_NOREPLACE.
	if (errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.ENOTSUP)) && !exists(to) {
		return os.Rename(from, to)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

func birth(path string) (time.Time, bool) {
	var stat unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &stat)
	return time.Unix(stat.Btime.Sec, int64(stat.Btime.Nsec)), err == nil && stat.Mask&unix.STATX_BTIME != 0
}

// fileID stays the same when a file is renamed or moved on the same drive. Linux soon gives the number of a deleted file
// to a new one, so the time it was made is part of it.
func fileID(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	made, _ := birth(path)
	return fmt.Sprint(stat.Dev, "-", stat.Ino, "-", made.UnixNano())
}

// lastTouched is the latest time the file was changed, renamed or moved.
func lastTouched(info fs.FileInfo) time.Time {
	latest := info.ModTime()
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if t := time.Unix(stat.Ctim.Unix()); t.After(latest) {
			latest = t
		}
	}
	return latest
}

func created(path string, info fs.FileInfo) time.Time {
	if made, ok := birth(path); ok {
		return made
	}
	return info.ModTime()
}

func onlyInCloud(fs.FileInfo) bool { return false }

func tryLock(path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errLocked
		}
		return nil, err
	}
	return func() { file.Close() }, nil
}
