package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (a *App) panelWidths() (int, int) {
	if a.width <= 0 {
		return 46, 74
	}
	available := a.width - 12
	if available < 84 {
		list := 34
		detail := available - list - 1
		if detail < 42 {
			detail = 42
		}
		return list, detail
	}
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
	if a.toast == "" {
		return 1
	}
	return 2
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
