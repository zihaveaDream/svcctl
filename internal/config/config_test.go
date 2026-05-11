package config

import (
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
	assert.Equal(t, []int{1080}, hy.Ports)
	assert.Equal(t, "socks5://127.0.0.1:1080", hy.Proxy)
	assert.Equal(t, "/Users/r3d/App/hysteria/helen.yaml", hy.ConfigPath)
}

func TestRead_MinimalConfigUsesDefaults(t *testing.T) {
	cfg, err := Read(filepath.Join("testdata", "minimal.toml"))
	require.NoError(t, err)

	assert.Equal(t, 2*time.Second, cfg.RefreshInterval, "default refresh_interval")
	assert.Equal(t, 5, cfg.LogPreviewLines, "default log_preview_lines")
	require.Len(t, cfg.Services, 1)
	assert.Equal(t, "com.r3d.only", cfg.Services[0].Label)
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
