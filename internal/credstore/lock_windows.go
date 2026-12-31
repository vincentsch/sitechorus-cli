//go:build windows

package credstore

import (
	"os"

	"golang.org/x/sys/windows"
)

// tryLockFile takes an exclusive lock on file without waiting. It reports
// false when someone else holds the lock.
func tryLockFile(file *os.File) (bool, error) {
	var ol windows.Overlapped
	err := windows.LockFileEx(
		windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		&ol,
	)
	if err == nil {
		return true, nil
	}
	if err == windows.ERROR_LOCK_VIOLATION || err == windows.ERROR_SHARING_VIOLATION {
		return false, nil
	}
	return false, err
}

// unlockFile releases a lock taken with tryLockFile.
func unlockFile(file *os.File) error {
	var ol windows.Overlapped
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &ol)
}
