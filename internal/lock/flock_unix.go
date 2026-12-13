//go:build unix

package lock

import (
	"os"

	"golang.org/x/sys/unix"
)

// flock takes a blocking exclusive advisory lock on path (creating it) and
// returns a release func that drops the lock and closes the file. The lock is
// also released by the OS if the process exits, so a crash can't wedge it.
func flock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		_ = f.Close()
	}, nil
}
