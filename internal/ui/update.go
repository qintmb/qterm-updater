package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/qintmb/qterm-updater/internal/selfupdate"
)

func (a App) selfUpdateKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "n", "q":
		a.updateRelease = nil
		a.updateErr = ""
		return a, nil
	case "y", "enter", "d":
		if a.updateBusy {
			return a, nil
		}
		release := a.updateRelease
		install := a.installRelFn
		a.updateBusy = true
		return a, func() tea.Msg {
			if install == nil {
				install = selfupdate.Install
			}
			err := install(context.Background(), release)
			return selfUpdateMsg{err: err}
		}
	}
	return a, nil
}

func (a App) updateView() string {
	if a.updateRelease == nil {
		return ""
	}
	release := a.updateRelease
	lines := []string{
		a.st.Accent.Bold(true).Render("qterm-updater update available"),
		"",
		"Current: " + a.st.Muted.Render(a.version),
		"Latest:  " + a.st.OK.Render(release.Version),
		"",
	}
	if a.updateBusy {
		lines = append(lines, a.st.Info.Render("Downloading and installing update…"))
	} else if a.updateErr != "" {
		lines = append(lines, a.st.Err.Render("✗ "+a.updateErr))
	} else {
		lines = append(lines, a.st.Text.Render("Download and install the latest release now?"))
	}
	lines = append(lines, "", a.st.Muted.Render("y/enter update · d download/install · n/esc later"))
	body := lipgloss.NewStyle().Width(min(max(a.width-8, 32), 70)).Render(strings.Join(lines, "\n"))
	return box(a.st.P.Mauve).Render(body)
}
