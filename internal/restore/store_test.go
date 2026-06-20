package restore

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestStore_PutGetDelete(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "restore.json"))
	target := launchd.SystemTarget("com.netease.uuremote.daemon")
	record := Record{
		Target:     target,
		PlistPath:  "/Library/LaunchDaemons/com.netease.uuremote.daemon.plist",
		WasEnabled: true,
		WasRunning: true,
	}

	require.NoError(t, store.Put(record))

	got, ok, err := store.Get(target)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, record.Target, got.Target)
	assert.Equal(t, record.PlistPath, got.PlistPath)
	assert.True(t, got.WasEnabled)
	assert.True(t, got.WasRunning)
	assert.False(t, got.SavedAt.IsZero())

	require.NoError(t, store.Delete(target))
	_, ok, err = store.Get(target)
	require.NoError(t, err)
	assert.False(t, ok)
}
