package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/buildinfo"
)

func TestMain_InvalidInitCannotWrite(t *testing.T) {
	if os.Getenv("SVCCTL_TEST_BAD_INIT") != "" && os.Getenv("SVCCTL_TEST_BAD_INIT") == os.Getenv("HOME") {
		os.Args = []string{"svcctl", "--init", "--extra"}
		main()
		return
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	cmd := exec.Command(os.Args[0], "-test.run=^TestMain_InvalidInitCannotWrite$")
	cmd.Env = append(os.Environ(), "SVCCTL_TEST_BAD_INIT="+dir)
	out, err := cmd.CombinedOutput()
	require.NoFileExists(t, filepath.Join(dir, ".config", "svcctl", "config.toml"))
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 2, exit.ExitCode())
	require.Contains(t, string(out), "Usage:")
}

func TestCLI_HelpListsOptions(t *testing.T) {
	for _, option := range []string{"--init", "--selftest", "--offline", "--version", "--power", "--help", "LaunchDaemons", "proxy", "-h", "-v"} {
		require.Contains(t, usage, option)
	}
}

func TestCLI_FullArgumentValidation(t *testing.T) {
	for _, args := range [][]string{{"--typo"}, {"--offline"}, {"--init", "ignored"}, {"-v", "-h"}, {"--version", "--init"}, {"--help", "ignored"}, {"--selftest", "--init"}, {"--init", "--offline"}, {"--offline", "--selftest"}, {"--selftest", "--offline", "ignored"}, {"--power", "--power"}, {""}} {
		var stdout, stderr bytes.Buffer
		code := executeCLI(args, &stdout, &stderr, func(command) error { t.Fatalf("handler invoked for %v", args); return nil })
		require.Equal(t, 2, code, "args: %v", args)
		require.Empty(t, stdout.String())
		require.Contains(t, stderr.String(), "Usage:")
	}
}

func TestCLI_ValidCommandsAndExitCodes(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		want  command
		print string
	}{
		{nil, command{}, ""}, {[]string{"--init"}, command{name: "--init"}, ""},
		{[]string{"--selftest"}, command{name: "--selftest"}, ""},
		{[]string{"--selftest", "--offline"}, command{name: "--selftest", offline: true}, ""},
		{[]string{"--power"}, command{name: "--power"}, ""},
		{[]string{"--version"}, command{}, buildinfo.String()}, {[]string{"-v"}, command{}, buildinfo.String()},
		{[]string{"--help"}, command{}, usage}, {[]string{"-h"}, command{}, usage},
	} {
		var stdout, stderr bytes.Buffer
		var calls []command
		code := executeCLI(tc.args, &stdout, &stderr, func(c command) error { calls = append(calls, c); return nil })
		require.Zero(t, code)
		require.Empty(t, stderr.String())
		if tc.print != "" {
			require.Empty(t, calls)
			require.Equal(t, tc.print+"\n", stdout.String())
		} else {
			require.Equal(t, []command{tc.want}, calls)
		}
	}
	var stderr bytes.Buffer
	require.Equal(t, 1, executeCLI([]string{"--power"}, io.Discard, &stderr, func(command) error { return errors.New("pmset failed") }))
	require.Contains(t, stderr.String(), "svcctl --power: pmset failed")
}

func TestCLI_MissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	require.Error(t, runInit(io.Discard, io.Discard))
	require.Error(t, runSelftest(io.Discard, true))
	require.Error(t, run())
}

func TestCLI_PreservesConfigurationFailures(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".config", "svcctl", "config.toml")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte("refresh_interval='0s'"), 0600))
	require.ErrorContains(t, runSelftest(io.Discard, true), "refresh_interval")
	require.ErrorContains(t, run(), "refresh_interval")
}
