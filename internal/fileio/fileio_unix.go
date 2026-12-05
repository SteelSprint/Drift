//go:build !windows

package fileio

import (
	"os"

	"golang.org/x/sys/unix"
)

// d~start(+fsysu, :fileio.platform_syscalls)

// lockFileExclusive acquires an exclusive advisory lock on the file using
// flock (Unix). Blocks until acquired. The lock is released when the file
// descriptor is closed.
func lockFileExclusive(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX)
}

// lockFileShared acquires a shared (read) advisory lock on the file using
// flock (Unix). Blocks until acquired. Many shared holders may hold it at
// once; it excludes an exclusive holder. The lock is released when the file
// descriptor is closed.
func lockFileShared(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_SH)
}

// unlockFile releases the advisory lock and closes the file descriptor.
func unlockFile(f *os.File) error {
	if err := unix.Flock(int(f.Fd()), unix.LOCK_UN); err != nil {
		return err
	}
	return f.Close()
}

// d~end(+fsysu)
