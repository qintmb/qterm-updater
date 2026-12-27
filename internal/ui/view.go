package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// View renders the screen: the panes under the status bar, with any open
// overlay drawn over both.
func (a App) View() string {
	if a.quitting {
		return ""
	}
	if a.width == 0 || a.height == 0 {
		return "loading…"
	}
	body := a.body()
	parts := []string{body}
	if h := a.progressHeight(); h > 0 {
		parts = append(parts, a.progressView(a.width, h))
	}
	parts = append(parts, a.statusBar())
	screen := lipgloss.JoinVertical(lipgloss.Left, parts...)
	screen = clipLines(screen, a.height)

	switch {
	case a.updateRelease != nil:
		screen = a.over(screen, a.updateView())
	case a.themes != nil:
		screen = a.over(screen, a.themes.view(a.st, a.width))
	case a.deleteRow != nil:
		screen = a.over(screen, a.deleteView())
	case a.help:
		screen = a.over(screen, a.helpView(a.width, a.height))
	case a.confirmQuit:
		screen = a.over(screen, a.quitView())
	case a.mode == modeCommand && len(a.cmd.items) > 0:
		screen = a.over(screen, a.cmd.popup(a.st, a.width))
	}
	return screen
}

// body is the area above the status bar.
func (a App) body() string {
	h := a.bodyHeight()
	sideW := min(max(a.width/6, 20), 28)
	listW := max((a.width-sideW)*45/100, 28)
	detailW := a.width - sideW - listW
	if !a.hasDetails() || detailW < 24 {
		listW = a.width - sideW
		detailW = 0
	}
	parts := []string{pane(a.st, "qterm-updater", a.sidebarView(), sideW, h, a.focus == colSidebar)}
	switch a.entryView() {
	case viewHome:
		parts = append(parts, pane(a.st, "Home", a.homeView(sideW+listW+detailW), a.width-sideW, h, a.focus == colList))
	default:
		parts = append(parts, pane(a.st, entries[a.sel].label, a.listView(listW), listW, h, a.focus == colList))
		if detailW > 0 {
			parts = append(parts, pane(a.st, "Details", a.detailsView(detailW), detailW, h, a.focus == colDetails))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

// bodyHeight is the space above the status bar.
func (a App) bodyHeight() int { return max(a.height-1-a.progressHeight(), 3) }

// clipLines keeps at most the first n lines of s.
func clipLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[:min(len(lines), max(n, 0))], "\n")
}

func (a App) quitView() string {
	return box(a.st.P.Mauve).Render(strings.Join([]string{
		a.st.Title.Bold(true).Render("Quit qterm-updater?"),
		"",
		a.st.Muted.Render("y/enter confirm · n/esc cancel"),
	}, "\n"))
}

// over draws pop centered over the existing screen.
func (a App) over(screen, pop string) string {
	h := lipgloss.Height(screen)
	ph := lipgloss.Height(pop)
	pw := lipgloss.Width(pop)
	y := max((h-ph)/2, 0)
	x := max((a.width-pw)/2, 0)
	lines := strings.Split(screen, "\n")
	box := strings.Split(pop, "\n")
	for i, l := range box {
		row := i + y
		if row >= len(lines) {
			break
		}
		lw := ansi.StringWidth(l)
		l += strings.Repeat(" ", max(pw-lw, 0))
		bg := ansi.Truncate(lines[row], a.width, "")
		if ansi.StringWidth(bg) < a.width {
			bg += strings.Repeat(" ", a.width-ansi.StringWidth(bg))
		}
		lines[row] = ansi.Cut(bg, 0, x) + l + ansi.Cut(bg, x+pw, a.width)
	}
	return strings.Join(lines, "\n")
}
