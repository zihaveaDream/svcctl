package logtail

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTailFullChannelCancellationReapsProcess(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	path := filepath.Join(t.TempDir(), "full.log")
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("line\n", 512)), 0600))
	cmd := exec.CommandContext(ctx, "tail", "-n", "200", "-F", path)
	stream, err := run(ctx, cmd)
	require.NoError(t, err)
	require.Equal(t, 64, cap(stream.Lines))
	timeout := time.After(3 * time.Second)
	for len(stream.Lines) != cap(stream.Lines) {
		select {
		case <-timeout:
			t.Fatal("line queue never filled")
		default:
			runtime.Gosched()
		}
	}
	cancel()
	select {
	case <-stream.Done:
	case <-time.After(2 * time.Second):
		t.Fatal("tail not reaped")
	}
	require.ErrorIs(t, stream.Err(), context.Canceled)
	require.NotNil(t, cmd.ProcessState)
	for range stream.Lines {
	}
}

func TestTailNonzeroExitAndMissingPath(t *testing.T) {
	_, err := Open(t.Context(), filepath.Join(t.TempDir(), "missing"), 200)
	require.ErrorIs(t, err, os.ErrNotExist)
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo test-failure >&2; printf '%5000s' 'x' >&2; exit 7")
	stream, err := run(t.Context(), cmd)
	require.NoError(t, err)
	<-stream.Done
	require.ErrorContains(t, stream.Err(), "test-failure")
	require.ErrorContains(t, stream.Err(), "exit status 7")
	require.Less(t, len(stream.Err().Error()), 2048)
}

func TestTailFollowsRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "service.log")
	require.NoError(t, os.WriteFile(path, []byte("old\n"), 0600))
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	stream, err := Open(ctx, path, 200)
	require.NoError(t, err)
	defer func() { cancel(); <-stream.Done }()
	require.Equal(t, "old", <-stream.Lines)
	require.NoError(t, os.Rename(path, path+".1"))
	require.NoError(t, os.WriteFile(path, []byte("new\n"), 0600))
	require.Equal(t, "new", <-stream.Lines)
}

func TestReadLinesReportsReadErrorAfterPartialLine(t *testing.T) {
	failure := errors.New("read failure")
	out := make(chan string, 2)
	err := readLines(t.Context(), io.MultiReader(strings.NewReader("first\r\npartial"), iotest.ErrReader(failure)), out)
	require.ErrorIs(t, err, failure)
	require.Len(t, out, 2)
	require.Equal(t, "first", <-out)
	require.Equal(t, "partial", <-out)
}
