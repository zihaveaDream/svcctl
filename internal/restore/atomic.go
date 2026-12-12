package restore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrDurabilityUncertain means rename succeeded, but persistence of the
// directory entry could not be verified. Read the file before retrying.
var ErrDurabilityUncertain = errors.New("restore file replaced, durability uncertain")

type fileOps struct {
	write  func(*os.File, []byte) (int, error)
	sync   func(*os.File) error
	close  func(*os.File) error
	rename func(string, string) error
}

func defaultFileOps() fileOps {
	return fileOps{write: (*os.File).Write, sync: (*os.File).Sync, close: (*os.File).Close, rename: os.Rename}
}

func (s *Store) replace(ctx context.Context, data []byte) error {
	ops := defaultFileOps()
	if s.ops != nil {
		ops = *s.ops
	}
	dir, err := os.Open(filepath.Dir(s.Path))
	if err != nil {
		return err
	}
	defer dir.Close()
	temp, err := os.CreateTemp(dir.Name(), ".restore-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		// After rename the temporary name no longer belongs to this write.
		if temp != nil {
			os.Remove(temp.Name())
		}
	}()
	n, err := ops.write(temp, data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		temp.Close()
		return fmt.Errorf("write: %w", err)
	}
	if err := ops.sync(temp); err != nil {
		temp.Close()
		return fmt.Errorf("sync: %w", err)
	}
	if err := ops.close(temp); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	// After rename the new state is visible, so always finish syncing it.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ops.rename(temp.Name(), s.Path); err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	temp = nil
	if err := ops.sync(dir); err != nil {
		return fmt.Errorf("%w: %w", ErrDurabilityUncertain, err)
	}
	return nil
}
