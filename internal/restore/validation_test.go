package restore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

const legacyData = `{"user/alpha":{"target":{"Domain":0,"Label":"alpha"},"plist_path":"","was_enabled":false,"was_running":false,"saved_at":"2026-12-12T12:00:00+08:00"}}`

func TestStoreRejectsDamagedRecordsWithoutOverwriting(t *testing.T) {
	for name, data := range map[string]string{
		"empty":           "",
		"null":            "null",
		"truncated":       legacyData[:len(legacyData)-1],
		"missing label":   strings.Replace(legacyData, `,"Label":"alpha"`, "", 1),
		"missing domain":  strings.Replace(legacyData, `"Domain":0,`, "", 1),
		"missing enabled": strings.Replace(legacyData, `"was_enabled":false,`, "", 1),
		"missing running": strings.Replace(legacyData, `"was_running":false,`, "", 1),
		"null enabled":    strings.Replace(legacyData, `"was_enabled":false`, `"was_enabled":null`, 1),
		"missing time":    strings.Replace(legacyData, `,"saved_at":"2026-12-12T12:00:00+08:00"`, "", 1),
		"missing path":    strings.Replace(legacyData, `"plist_path":"",`, "", 1),
		"unknown domain":  strings.Replace(legacyData, `"Domain":0`, `"Domain":9`, 1),
		"wrong key":       strings.Replace(legacyData, "user/", "system/", 1),
	} {
		t.Run(name, func(t *testing.T) {
			store := New(filepath.Join(t.TempDir(), "restore.json"))
			require.NoError(t, os.WriteFile(store.Path, []byte(data), 0600))
			err := store.Put(Record{Target: launchd.UserTarget("beta")})
			require.ErrorContains(t, err, store.Path)
			_, _, err = store.Get(launchd.UserTarget("alpha"))
			require.ErrorContains(t, err, store.Path)
			require.ErrorContains(t, store.Delete(launchd.UserTarget("alpha")), store.Path)
			got, err := os.ReadFile(store.Path)
			require.NoError(t, err)
			require.Equal(t, data, string(got))
		})
	}
}

func TestStoreReadIsPassiveAndCompatible(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "svcctl")
	store := New(filepath.Join(dir, "restore.json"))
	target := launchd.UserTarget("alpha")
	_, ok, err := store.Get(target)
	require.NoError(t, err)
	require.False(t, ok)
	require.NoDirExists(t, dir)
	require.NoError(t, os.Mkdir(dir, 0700))
	require.NoError(t, os.WriteFile(store.Path, []byte(legacyData), 0644))
	record, ok, err := store.Get(target)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, target, record.Target)
	require.False(t, record.WasEnabled)
	require.False(t, record.WasRunning)
	require.Empty(t, record.PlistPath)
	require.Equal(t, record.Target, record.LaunchdRecord().Target)
	old, err := os.Stat(store.Path)
	require.NoError(t, err)
	require.NoError(t, store.Put(Record{Target: launchd.SystemTarget("alpha")}))
	newFile, err := os.Stat(store.Path)
	require.NoError(t, err)
	require.False(t, os.SameFile(old, newFile))
	require.Equal(t, os.FileMode(0600), newFile.Mode().Perm())
}

func TestStoreInvalidTargets(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "restore.json"))
	for _, target := range []launchd.Target{launchd.UserTarget(" "), {Label: "alpha", Domain: 12}} {
		require.Error(t, store.Put(Record{Target: target}))
		_, _, err := store.Get(target)
		require.Error(t, err)
		require.Error(t, store.Delete(target))
	}
	require.NoFileExists(t, store.Path)
}

func TestStoreMissingPathHasNoSideEffects(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	store := New("")
	target := launchd.UserTarget("alpha")
	_, _, err := store.Get(target)
	require.Error(t, err)
	require.Error(t, store.Put(Record{Target: target}))
	unlock, err := store.LockTarget(target)
	if unlock != nil {
		unlock()
	}
	require.Error(t, err)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}
