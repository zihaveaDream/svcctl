package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/restore"
)

func TestListViewportFollowsSelectedService(t *testing.T) {
	specs := make([]modeService, 100)
	for i := range specs {
		specs[i] = modeService{label: fmt.Sprintf("item%03d", i), pid: 100 - i}
	}
	a := testModeApp(t, launchd.NewFake(), specs...)
	a.width, a.height = 80, 24
	require.Contains(t, a.renderList(18), "item000")
	for range 99 {
		a.moveSelection(1)
	}
	require.Equal(t, "item099", a.current().Label)
	a.current().Description = strings.Repeat("中文说明", 20)
	for _, height := range []int{4, 5, 6, 12, 18} {
		list := a.renderList(height)
		require.Contains(t, list, "item099")
		require.NotContains(t, list, "item000")
		require.Equal(t, height, lipgloss.Height(list))
	}
	a.applySort(SortPID)
	require.Equal(t, "item099", a.current().Label)
	require.Contains(t, a.renderList(18), "item099")
	require.Contains(t, a.renderDetail(18), "user/item099")
}

func TestListAndDetailLocalizeBuiltinsOnly(t *testing.T) {
	cfg := config.Defaults()
	cfg.Language = "en"
	cfg.Services = []config.Service{{Label: "org.example.sync", Description: "同步服务说明"}}
	services := discover.Merge([]*discover.Plist{
		{Label: "org.example.hysteria", Source: "/demo/hysteria.plist"},
		{Label: "org.example.sync", Source: "/demo/sync.plist"},
	}, cfg)
	app := NewApp(cfg, "", launchd.NewFake(), services)
	app.width, app.height = 120, 24
	for _, render := range []func(int) string{app.renderList, app.renderDetail} {
		app.selectKey("user/org.example.hysteria")
		cfg.Language = "en"
		require.Contains(t, render(20), "Hysteria proxy")
		cfg.Language = "zh"
		require.Contains(t, render(20), "Hysteria 代理")
		app.selectKey("user/org.example.sync")
		require.Contains(t, render(20), "同步服务说明")
		cfg.Language = "en"
		require.Contains(t, render(20), "同步服务说明")
	}
}

func BenchmarkReviewList(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			svcs := make([]*discover.Service, n)
			for i := range svcs {
				svcs[i] = testService(fmt.Sprintf("org.example.Service%04d", i))
			}
			a := NewApp(config.Defaults(), "", launchd.NewFake(), svcs)
			a.width, a.height = 80, 24
			a.restoreStore = restore.New(filepath.Join(b.TempDir(), "restore.json"))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = a.renderList(18)
			}
		})
	}
}
