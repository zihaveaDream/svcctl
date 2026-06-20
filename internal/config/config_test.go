package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_FullConfig(t *testing.T) {
	cfg, err := Read(filepath.Join("testdata", "full.toml"))
	require.NoError(t, err)

	assert.Equal(t, 3*time.Second, cfg.RefreshInterval)
	assert.Equal(t, 8, cfg.LogPreviewLines)
	require.Len(t, cfg.Services, 2)

	hy := cfg.Services[0]
	assert.Equal(t, "com.r3d.hysteria", hy.Label)
	assert.Equal(t, "Hysteria", hy.Display)
	assert.Empty(t, hy.Description)
	assert.Equal(t, []int{1080}, hy.Ports)
	assert.Equal(t, "socks5://127.0.0.1:1080", hy.Proxy)
	assert.Equal(t, "/Users/r3d/App/hysteria/helen.yaml", hy.ConfigPath)
}

func TestRead_MinimalConfigUsesDefaults(t *testing.T) {
	cfg, err := Read(filepath.Join("testdata", "minimal.toml"))
	require.NoError(t, err)

	assert.Equal(t, 2*time.Second, cfg.RefreshInterval, "default refresh_interval")
	assert.Equal(t, 5, cfg.LogPreviewLines, "default log_preview_lines")
	assert.True(t, cfg.ShowUnregistered, "default show_unregistered")
	assert.NotEmpty(t, cfg.ScanDirs, "default scan_dirs populated")
	assert.Contains(t, cfg.ScanDirs, "/Library/LaunchAgents", "default scan_dirs contains global LaunchAgents")
	assert.Contains(t, cfg.ScanDirs, "/Library/LaunchDaemons", "default scan_dirs contains global LaunchDaemons")
	assert.NotEmpty(t, cfg.ExcludePrefixes, "default exclude_prefixes populated")
	assert.Contains(t, cfg.ExcludePrefixes, "com.apple.")
	require.Len(t, cfg.Services, 1)
	assert.Equal(t, "com.r3d.only", cfg.Services[0].Label)
}

func TestRead_ExplicitScanAndExcludeOverrideDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	src := &Config{
		ScanDirs:         []string{"/tmp/agents"},
		ExcludePrefixes:  []string{"net.example."},
		ShowUnregistered: false,
	}
	require.NoError(t, Write(path, src))

	cfg, err := Read(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"/tmp/agents"}, cfg.ScanDirs)
	assert.Equal(t, []string{"net.example."}, cfg.ExcludePrefixes)
	assert.False(t, cfg.ShowUnregistered)
}

func TestRead_BadIntervalReturnsError(t *testing.T) {
	_, err := Read(filepath.Join("testdata", "bad-interval.toml"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refresh_interval")
}

func TestRead_MissingFileReturnsErrNotExist(t *testing.T) {
	_, err := Read(filepath.Join("testdata", "does-not-exist.toml"))
	require.Error(t, err)
	assert.True(t, isNotExist(err))
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("HOME", "/tmp/test-home")
	p, err := DefaultPath()
	require.NoError(t, err)
	assert.Equal(t, "/tmp/test-home/.config/svcctl/config.toml", p)
}

func TestWrite_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	src := &Config{
		RefreshInterval:  4 * time.Second,
		LogPreviewLines:  7,
		ScanDirs:         []string{"/a", "/b"},
		ExcludePrefixes:  []string{"net.example.", "io.foo."},
		ShowUnregistered: false,
		Services: []Service{
			{Label: "com.r3d.foo", Display: "Foo", Description: "Example service", Ports: []int{1, 2}, Proxy: "p", ConfigPath: "/x"},
		},
	}
	require.NoError(t, Write(path, src))

	got, err := Read(path)
	require.NoError(t, err)
	assert.Equal(t, src.RefreshInterval, got.RefreshInterval)
	assert.Equal(t, src.LogPreviewLines, got.LogPreviewLines)
	assert.Equal(t, src.ScanDirs, got.ScanDirs)
	assert.Equal(t, src.ExcludePrefixes, got.ExcludePrefixes)
	assert.Equal(t, src.ShowUnregistered, got.ShowUnregistered)
	assert.Equal(t, src.Services, got.Services)
}

func TestWrite_CreatesParentDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "deeper", "config.toml")
	require.NoError(t, Write(path, &Config{}))
	_, err := os.Stat(path)
	require.NoError(t, err)
}
