package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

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
