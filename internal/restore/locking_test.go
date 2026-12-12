package restore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestStoreDeleteIfUnchanged(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "restore.json"))
	other := New(store.Path)
	target := launchd.UserTarget("alpha")
	require.NoError(t, store.Put(Record{Target: target, PlistPath: "alpha.plist"}))
	old, ok, err := store.Get(target)
	require.NoError(t, err)
	require.True(t, ok)

	// A new save with identical state and path must survive cleanup.
	require.NoError(t, other.Put(old))
	current, ok, err := store.Get(target)
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, old.SavedAt.Equal(current.SavedAt))
	withPath, withEnabled, withRunning := current, current, current
	withPath.PlistPath = "different.plist"
	withEnabled.WasEnabled = true
	withRunning.WasRunning = true
	for _, stale := range []Record{old, withPath, withEnabled, withRunning} {
		deleted, err := store.DeleteIfUnchanged(stale)
		require.NoError(t, err)
		require.False(t, deleted)
		record, ok, err := other.Get(target)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, current, record)
	}
	deleted, err := store.DeleteIfUnchanged(current)
	require.NoError(t, err)
	require.True(t, deleted)
	deleted, err = store.DeleteIfUnchanged(current)
	require.NoError(t, err)
	require.False(t, deleted)
}

func TestStoreConcurrentUpdates(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "restore.json"))
	const writers = 10
	start := make(chan struct{})
	errs := make(chan error, writers)
	for i := range writers {
		go func() {
			<-start
			errs <- New(store.Path).Put(Record{Target: launchd.UserTarget(fmt.Sprint(i))})
		}()
	}
	close(start)
	for range writers {
		require.NoError(t, <-errs)
	}
	for i := range writers {
		_, ok, err := store.Get(launchd.UserTarget(fmt.Sprint(i)))
		require.NoError(t, err)
		require.True(t, ok)
	}
}

func TestStoreCrossProcess(t *testing.T) {
	held := launchd.UserTarget("alpha")
	targets := []launchd.Target{launchd.UserTarget("beta"), launchd.SystemTarget("alpha")}
	if path := os.Getenv("SVCCTL_TEST_RESTORE_PATH"); path != "" {
		ready := os.NewFile(3, "ready")
		start := os.NewFile(4, "start")
		require.NotNil(t, ready)
		require.NotNil(t, start)
		defer ready.Close()
		defer start.Close()
		store := New(path)
		_, err := store.LockTarget(held)
		require.ErrorIs(t, err, ErrTargetBusy)
		target := targets[0]
		if os.Getenv("SVCCTL_TEST_RESTORE_TARGET") == targets[1].Key() {
			target = targets[1]
		}
		unlock, err := store.LockTarget(target)
		require.NoError(t, err)
		defer unlock()
		_, err = ready.Write([]byte{1})
		require.NoError(t, err)
		_, err = io.ReadFull(start, make([]byte, 1))
		require.NoError(t, err)
		require.NoError(t, store.Put(Record{Target: target, PlistPath: target.Label + ".plist"}))
		return
	}
	store := New(filepath.Join(t.TempDir(), "restore.json"))
	unlock, err := store.LockTarget(held)
	require.NoError(t, err)
	t.Cleanup(unlock)
	_, err = New(store.Path).LockTarget(held)
	require.ErrorIs(t, err, ErrTargetBusy)
	readyRead, readyWrite, err := os.Pipe()
	require.NoError(t, err)
	defer readyRead.Close()
	defer readyWrite.Close()
	startRead, startWrite, err := os.Pipe()
	require.NoError(t, err)
	defer startRead.Close()
	defer startWrite.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// Both workers must hold their own target locks before either can write.
	results := make(chan error, len(targets))
	for _, target := range targets {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStoreCrossProcess$")
		cmd.Env = append(os.Environ(), "SVCCTL_TEST_RESTORE_PATH="+store.Path, "SVCCTL_TEST_RESTORE_TARGET="+target.Key())
		cmd.ExtraFiles = []*os.File{readyWrite, startRead}
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		require.NoError(t, cmd.Start())
		go func() {
			err := cmd.Wait()
			if err != nil {
				err = fmt.Errorf("%w: %s", err, output.String())
			}
			results <- err
		}()
	}
	require.NoError(t, readyWrite.Close())
	require.NoError(t, startRead.Close())
	_, readyErr := io.ReadFull(readyRead, make([]byte, len(targets)))
	_, startErr := startWrite.Write(make([]byte, len(targets)))
	for range targets {
		require.NoError(t, <-results)
	}
	require.NoError(t, readyErr)
	require.NoError(t, startErr)
	for _, target := range targets {
		record, ok, err := store.Get(target)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, target, record.Target)
	}
	unlock()
	again, err := New(store.Path).LockTarget(held)
	require.NoError(t, err)
	again()
}
