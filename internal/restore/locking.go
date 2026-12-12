package restore

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"svcctl/internal/launchd"
)

var ErrTargetBusy = errors.New("service operation already in progress")

// LockTarget reserves a service for the entire operation, including readback
// and cleanup. Take this before calling Put or DeleteIfUnchanged.
func (s *Store) LockTarget(target launchd.Target) (func(), error) {
	if s.Path == "" {
		return nil, errors.New("missing restore path")
	}
	if err := validateTarget(target); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%s.%x.lock", s.Path, sha256.Sum256([]byte(target.Key())))
	unlock, err := lockFile(name, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, fmt.Errorf("%s: %w", target.Key(), ErrTargetBusy)
	}
	return unlock, err
}

// Never remove a lock file. All contenders must lock the same inode even
// while the JSON file is atomically replaced. Closing releases flock.
func lockFile(path string, flags int) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), flags)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() { f.Close() }, nil
}
