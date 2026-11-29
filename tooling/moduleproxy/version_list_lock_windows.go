package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func acquireVersionListLock(file *os.File) (func() error, error) {
	const lockLength = 1
	handle := windows.Handle(file.Fd())
	offset := new(windows.Overlapped)
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, lockLength, 0, offset); err != nil {
		return nil, err
	}
	return func() error { return windows.UnlockFileEx(handle, 0, lockLength, 0, offset) }, nil
}
