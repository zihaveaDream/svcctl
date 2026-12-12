package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
)

func TestInit_ConcurrentExclusiveCreation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := config.DefaultPath()
	require.NoError(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- runInit(io.Discard, io.Discard) }()
	}
	close(start)
	a, b := <-results, <-results
	if a == nil {
		a, b = b, a
	}
	require.NoError(t, b)
	require.ErrorIs(t, a, os.ErrExist)
	require.ErrorContains(t, a, "already exists")
	_, err = config.Read(path)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var out bytes.Buffer
	require.ErrorIs(t, runInit(&out, io.Discard), os.ErrExist)
	require.Empty(t, out.String())
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, data, after)
}

func TestInit_OnlyValidUserServices(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library", "LaunchAgents")
	require.NoError(t, os.MkdirAll(dir, 0700))
	write := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name+".plist"), []byte(body), 0600))
	}
	valid := `<?xml version="1.0"?><plist><dict><key>Label</key><string>demo</string><key>Program</key><string>/bin/demo</string></dict></plist>`
	write("broken", "invalid")
	write("valid", valid)
	write("one", strings.ReplaceAll(valid, "demo", "duplicate"))
	write("two", strings.ReplaceAll(valid, "demo", "duplicate"))
	var stdout, stderr bytes.Buffer
	require.NoError(t, runInit(&stdout, &stderr))
	require.Contains(t, stderr.String(), "broken.plist")
	require.Contains(t, stderr.String(), "one.plist")
	require.Contains(t, stderr.String(), "two.plist")
	require.Contains(t, stdout.String(), "1 services")
	path, err := config.DefaultPath()
	require.NoError(t, err)
	cfg, err := config.Read(path)
	require.NoError(t, err)
	require.Equal(t, []config.Service{{Label: "demo"}}, cfg.Services)
}

type failingConfigFile struct {
	*os.File
	onWrite  func([]byte) (int, error)
	closeErr error
}

func (f failingConfigFile) Write(data []byte) (int, error) { return f.onWrite(data) }
func (f failingConfigFile) Close() error                   { return errors.Join(f.File.Close(), f.closeErr) }

func TestInit_FailedWriteCleansOnlyOwnFile(t *testing.T) {
	for _, mode := range []string{"write", "close", "short", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			fault := errors.New("injected failure")
			err := createConfig(path, []byte("data"), func(f *os.File, data []byte) error {
				file := failingConfigFile{File: f, onWrite: f.Write}
				switch mode {
				case "write":
					file.onWrite = func([]byte) (int, error) { return 0, fault }
				case "close":
					file.closeErr = fault
				case "short":
					file.onWrite = func(data []byte) (int, error) { return f.Write(data[:1]) }
				case "replaced":
					require.NoError(t, os.Rename(path, path+".old"))
					require.NoError(t, os.WriteFile(path, []byte("new"), 0600))
					file.closeErr = fault
				}
				return writeAndClose(file, data)
			})
			if mode == "short" {
				require.ErrorIs(t, err, io.ErrShortWrite)
			} else {
				require.ErrorIs(t, err, fault)
			}
			if mode == "replaced" {
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, "new", string(data))
			} else {
				require.NoFileExists(t, path)
			}
		})
	}
}
