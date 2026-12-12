package discover

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePlist_Hysteria(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.hysteria.plist"))
	require.NoError(t, err)
	assert.Equal(t, "com.r3d.hysteria", p.Label)
	assert.Equal(t, "/Users/r3d/App/hysteria/hysteria", p.Program)
	assert.Equal(t, []string{"client", "-c", "/Users/r3d/App/hysteria/helen.yaml"}, p.Args)
	assert.Equal(t, "/Users/r3d/App/hysteria", p.WorkDir)
	assert.Equal(t, "/Users/r3d/Library/Logs/hysteria.log", p.StdoutLog)
	assert.Equal(t, "/Users/r3d/Library/Logs/hysteria.err.log", p.StderrLog)
	assert.Equal(t, "/Users/r3d/App/hysteria/helen.yaml", p.ConfigPath, "auto-detect -c")
}

func TestParsePlist_XrayLongFlag(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.xray.plist"))
	require.NoError(t, err)
	assert.Equal(t, "/Users/r3d/App/Xray/config.json", p.ConfigPath, "auto-detect --config")
}

func TestParsePlist_NoConfigArg(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.no-config.plist"))
	require.NoError(t, err)
	assert.Empty(t, p.ConfigPath)
}

func TestParsePlist_Broken(t *testing.T) {
	_, err := ParsePlist(filepath.Join("testdata", "broken.plist"))
	require.Error(t, err)
}

func TestConfigArgumentPaths(t *testing.T) {
	for _, tc := range []struct {
		prog, wd string
		args     []string
		path     string
		warn     bool
	}{
		{"tool", "/work", []string{"--config=dir/a b.yaml"}, "/work/dir/a b.yaml", false},
		{"tool", "/work", []string{"-config", "file.yaml"}, "/work/file.yaml", false},
		{"tool", "/work", []string{"-c", "/a b.yaml"}, "/a b.yaml", false},
		{"tool", "/work", []string{"--config", "-d", "--config=/last"}, "/last", false},
		{"tool", "", []string{"-c", "file.yaml"}, "", true},
		{"tool", "relative", []string{"--config=foo.json"}, "", true},
		{"tool", "/work", []string{"-config"}, "", true},
		{"tool", "/work", []string{"-c", "--next"}, "", true},
		{"tool", "/work", []string{"--config="}, "", true},
		{"tool", "/work", []string{"-c", "echo hi; date"}, "", true},
		{"/bin/sh", "/work", []string{"-c", "/bin/true"}, "", true},
		{"/bin/zsh", "/work", []string{"-c", "echo hi"}, "", true},
		{"/usr/bin/python3", "/work", []string{"-c", "print('hi')"}, "", true},
		{"/usr/bin/env", "/real", []string{"bash", "-c", "/usr/local/bin/sync --task demo"}, "", true},
		{"/usr/bin/env", "/real", []string{"python3", "-c", "import os.path"}, "", true},
		{"/usr/bin/env", "/real", []string{"/usr/bin/env", "-i", "VAR=value", "/bin/bash", "-c", "/bin/demo"}, "", true},
		{"/usr/bin/env", "/real", []string{"-u", "VAR", "python3.12", "-c", "import os.path"}, "", true},
		{"/usr/bin/env", "/real", []string{"VAR=value", "tool", "-c", "a b.yaml"}, "/real/a b.yaml", false},
		{"tool", "/work", []string{"-v"}, "", false},
	} {
		path, warn := resolveConfigPath(tc.prog, tc.wd, tc.args)
		require.Equal(t, tc.path, path, "%v", tc)
		require.Equal(t, tc.warn, warn != "", "%v", tc)
		if tc.warn {
			require.Contains(t, warn, "config_path")
		}
	}
}
