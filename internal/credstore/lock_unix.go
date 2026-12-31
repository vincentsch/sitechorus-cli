//go:build !windows

package credstore

import (
	"os"

	"golang.org/x/sys/unix"
)

// tryLockFile takes an exclusive lock on file without waiting. It reports
// false when someone else holds the lock.
func tryLockFile(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if err == unix.EWOULDBLOCK || err == unix.EAGAIN {
		return false, nil
	}
	return false, err
}

// unlockFile releases a lock taken with tryLockFile.
func unlockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_UN)
}
