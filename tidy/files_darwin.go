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

var inUse error = unix.EBUSY

// fileID stays the same when a file is renamed or moved on the same drive.
func fileID(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprint(stat.Ino, "-", stat.Birthtimespec.Sec)
}

// lastTouched is the latest time the file was created, changed, renamed or moved.
func lastTouched(info fs.FileInfo) time.Time {
	latest := info.ModTime()
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		for _, spec := range []syscall.Timespec{stat.Birthtimespec, stat.Ctimespec} {
			if t := time.Unix(spec.Unix()); t.After(latest) {
				latest = t
			}
		}
	}
	return latest
}

func created(_ string, info fs.FileInfo) time.Time {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return time.Unix(stat.Birthtimespec.Unix())
	}
	return info.ModTime()
}

func onlyInCloud(info fs.FileInfo) bool {
	const dataless = 0x40000000
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Flags&dataless != 0
}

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
