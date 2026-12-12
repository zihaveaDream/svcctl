package restore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestStoreAtomicWriteFailures(t *testing.T) {
	failure := errors.New("disk failure")
	for _, stage := range []string{"write", "sync", "close", "rename", "sync directory"} {
		t.Run(stage, func(t *testing.T) {
			store := New(filepath.Join(t.TempDir(), "restore.json"))
			target := launchd.UserTarget("alpha")
			require.NoError(t, store.Put(Record{Target: target}))
			before, err := os.ReadFile(store.Path)
			require.NoError(t, err)

			ops := defaultFileOps()
			switch stage {
			case "write":
				ops.write = func(f *os.File, data []byte) (int, error) {
					n, err := f.Write(data[:len(data)/2])
					require.NoError(t, err)
					return n, failure
				}
			case "sync":
				ops.sync = func(*os.File) error { return failure }
			case "close":
				ops.close = func(f *os.File) error { require.NoError(t, f.Close()); return failure }
			case "rename":
				ops.rename = func(string, string) error { return failure }
			case "sync directory":
				ops.sync = func(f *os.File) error {
					if f.Name() == filepath.Dir(store.Path) {
						return failure
					}
					return f.Sync()
				}
			}
			store.ops = &ops
			err = store.Put(Record{Target: target, WasEnabled: true})
			require.ErrorIs(t, err, failure)
			require.ErrorContains(t, err, store.Path)
			after, readErr := os.ReadFile(store.Path)
			require.NoError(t, readErr)
			record, ok, readErr := store.Get(target)
			require.NoError(t, readErr)
			require.True(t, ok)
			if stage == "sync directory" {
				require.ErrorIs(t, err, ErrDurabilityUncertain)
				require.True(t, record.WasEnabled)
			} else {
				require.Equal(t, before, after)
				require.False(t, record.WasEnabled)
				deleted, err := store.DeleteIfUnchanged(record)
				require.ErrorIs(t, err, failure)
				require.False(t, deleted)
				data, readErr := os.ReadFile(store.Path)
				require.NoError(t, readErr)
				require.Equal(t, before, data)
			}
			entries, err := os.ReadDir(filepath.Dir(store.Path))
			require.NoError(t, err)
			require.Len(t, entries, 2, "only restore.json and the stable lock may remain")
		})
	}
}
