package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"svcctl/internal/buildinfo"
)

func (a *App) compactMain() bool {
	return a.width > 0 && a.width < 54 || a.height > 0 && a.height < 16
}

// One service and its complete target have priority when a second column
// would leave too little room to identify the selected job.
func (a *App) renderCompactMain() string {
	width := max(1, a.width-styleApp.GetHorizontalFrameSize())
	height := max(1, a.height-styleApp.GetVerticalFrameSize())
	heading := buildinfo.String() + " · " + a.keyModeLabel()
	if len(a.cfg.Warnings) > 0 {
		heading += " · ! ?"
	}
	lines := []string{heading}
	if s := a.current(); s != nil {
		lines = append(lines, s.Display)
		lines = append(lines, wrapListHint(cleanProxyText(serviceKey(s)), width, 2)...)
		lines = append(lines, a.statusSummary(s))
		if op := a.serviceOperation; op != nil && op.key == serviceKey(s) {
			lines = append(lines, op.status)
		}
		lines = append(lines, a.serviceIssues(s)...)
		lines = append(lines, a.recoveryLines(s)...)
		if text := s.DescriptionFor(a.cfg.Language); text != "" {
			lines = append(lines, text)
		}
	} else {
		lines = append(lines, a.emptyLines()...)
	}
	var footer []string
	if a.toast != "" {
		footer = append(footer, a.localizeToast(a.toast))
	}
	if hint := a.filterHint(); hint != "" {
		footer = append(footer, hint)
	}
	footer = append(footer, a.compactKeys())
	count := max(0, height-len(footer))
	if len(lines) > count {
		lines = lines[:count]
		if count > 4 {
			lines[count-1] = a.tr("… ? End 查看详情", "… ? End for details")
		}
	}
	for len(lines) < count {
		lines = append(lines, "")
	}
	lines = append(lines, footer...)
	for i, text := range lines {
		lines[i] = truncate(cleanProxyText(text), width)
	}
	return a.renderFrame(strings.Join(lines[:height], "\n"))
}

func (a *App) compactKeys() string {
	if a.searching {
		return a.tr("Enter 应用 · Esc 取消", "Enter apply · Esc cancel")
	}
	switch a.keyMode {
	case KeyModeControl:
		return a.tr("R 恢复 E 配置 H 筛选 ? 帮助 Esc", "R restore E edit H hide ? Esc")
	case KeyModeJump:
		return a.tr("/ 筛选 n/p 排序 Enter 控制 ?", "/ filter n/p sort Enter ctrl ?")
	default:
		return a.tr("f 跳转 c 控制 H 筛选 ? 帮助 q", "f jump c ctrl H hide ? help q")
	}
}

func (a *App) panelWidths() (int, int) {
	if a.width <= 0 {
		return 46, 74
	}
	if a.width < 96 {
		available := max(2, a.width-styleApp.GetHorizontalFrameSize()-
			styleListBox.GetHorizontalBorderSize()-styleDetailBox.GetHorizontalBorderSize()-1)
		list := max(1, available*2/5)
		return list, available - list
	}
	available := a.width - 12
	if available < 126 {
		list := 42
		return list, available - list - 1
	}
	list := 50
	detail := available - list - 1
	if detail > 88 {
		detail = 88
	}
	return list, detail
}

func (a *App) renderFrame(content string) string {
	content = styleApp.Render(content)
	if a.width <= 0 || a.height <= 0 {
		return content
	}
	contentWidth := lipgloss.Width(content)
	contentHeight := lipgloss.Height(content)
	placeWidth := a.width
	placeHeight := a.height
	horizontal := lipgloss.Center
	if contentWidth >= placeWidth {
		placeWidth = contentWidth
		horizontal = lipgloss.Left
	}
	if contentHeight >= placeHeight {
		placeHeight = contentHeight
	}
	return lipgloss.Place(placeWidth, placeHeight, horizontal, lipgloss.Top, content)
}

func (a *App) mainFooterHeight() int {
	left, right := a.panelWidths()
	width := left + right + 1 + styleListBox.GetHorizontalBorderSize() + styleDetailBox.GetHorizontalBorderSize()
	return lipgloss.Height(a.renderFooter(width))
}

func (a *App) footerWidth(width int) int {
	if a.width > 0 {
		available := max(1, a.width-styleApp.GetHorizontalFrameSize())
		if width <= 0 || available < width {
			return available
		}
	}
	return width
}

// renderStatusBarContent wraps complete hints so later commands remain discoverable.
func (a *App) renderStatusBarContent(width int) string {
	width = a.footerWidth(width)
	if a.height > 0 && a.height < 20 {
		return styleStatusBar.Render(truncate(a.keyModeLabel()+" · "+a.compactKeys(), max(1, width-styleStatusBar.GetHorizontalFrameSize())))
	}
	contentWidth := 0
	if width > 0 {
		contentWidth = max(1, width-styleStatusBar.GetHorizontalFrameSize())
	}
	parts := []string{
		styleModeBadge.Render(a.keyModeLabel()) + " " + styleModeText.Render(a.tr("排序:", "sort:")+a.sortLabel()),
	}
	for _, key := range a.modeKeyHints() {
		parts = append(parts, styleKeyCap.Render(key.Key)+styleKeyText.Render(key.Action))
	}
	return styleStatusBar.Render(wrapHintParts(parts, contentWidth))
}

func wrapKeyHints(keys []keyHint, width int) string {
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleKeyCap.Render(key.Key)+styleKeyText.Render(key.Action))
	}
	return wrapHintParts(parts, width)
}

func wrapHintParts(parts []string, width int) string {
	if width <= 0 {
		return strings.Join(parts, "  ")
	}
	var lines []string
	line := ""
	for _, part := range parts {
		if line != "" && lipgloss.Width(line)+2+lipgloss.Width(part) <= width {
			line += "  " + part
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		wrapped := strings.Split(ansi.Hardwrap(part, width, true), "\n")
		lines = append(lines, wrapped[:len(wrapped)-1]...)
		line = wrapped[len(wrapped)-1]
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (a *App) mainBodyHeight(footerHeight int) int {
	if a.height <= 0 {
		return 0
	}
	height := a.height - styleApp.GetVerticalFrameSize() - footerHeight
	if height < 3 {
		return 0
	}
	return height
}

func fixedPanelStyle(style lipgloss.Style, renderedHeight int) lipgloss.Style {
	contentHeight := fixedPanelContentHeight(style, renderedHeight)
	if contentHeight <= 0 {
		return style
	}
	return style.Height(contentHeight).AlignVertical(lipgloss.Top)
}

func fixedPanelContentHeight(style lipgloss.Style, renderedHeight int) int {
	if renderedHeight <= 0 {
		return 0
	}
	height := renderedHeight - style.GetVerticalBorderSize() - style.GetVerticalMargins()
	if height < 1 {
		return 0
	}
	return height
}

func fitPanelLines(lines []string, height int) []string {
	if height <= 0 || len(lines) <= height {
		return lines
	}
	return lines[:height]
}

func fitText(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = truncate(s, width)
	padding := width - lipgloss.Width(s)
	if padding <= 0 {
		return s
	}
	return s + strings.Repeat(" ", padding)
}

func wrapIndented(s string, width int, indent string) string {
	if width <= 0 || lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	lineWidth := 0
	for _, r := range s {
		if r == '\n' {
			b.WriteString("\n")
			b.WriteString(indent)
			lineWidth = 0
			continue
		}
		part := string(r)
		partWidth := lipgloss.Width(part)
		if lineWidth > 0 && lineWidth+partWidth > width {
			b.WriteString("\n")
			b.WriteString(indent)
			lineWidth = 0
			if r == ' ' {
				continue
			}
		}
		b.WriteRune(r)
		lineWidth += partWidth
	}
	return b.String()
}
