package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/qintmb/qterm-updater/internal/scan"
	"github.com/qintmb/qterm-updater/internal/state"
)

func (a App) deleteKey(k string) (tea.Model, tea.Cmd) {
	if a.deleteRow == nil {
		return a, nil
	}
	switch k {
	case "esc", "n", "q":
		a.deleteRow = nil
		return a, nil
	case "y", "enter":
		r := *a.deleteRow
		a.deleteRow = nil
		a = a.resetProgress()
		a.runRow = r
		a.runTitle = "Remove"
		a.runStarted = time.Now()
		a.runEnded = time.Time{}
		a.runPhase = phaseStarting
		a.running = true
		a.showUpgrade = true
		return a, tea.Batch(doDelete(r, a.send), tick())
	}
	return a, nil
}

func (a App) deleteView() string {
	if a.deleteRow == nil {
		return ""
	}
	r := a.deleteRow
	inner := max(a.width-8, 28)
	lines := []string{
		a.st.Err.Bold(true).Render("Remove package?"),
		"",
		"Remove " + a.st.Title.Render(ansi.Truncate(r.Pkg, inner, "…")) + "?",
		"Manager: " + r.Manager,
		"",
		a.st.Warn.Render("This cannot be undone."),
		"",
		a.st.Muted.Render("y/enter confirm · n/esc cancel"),
	}
	body := lipgloss.NewStyle().Width(min(inner, 58)).Render(strings.Join(lines, "\n"))
	return box(a.st.P.Mauve).Render(body)
}

func deleteCmd(r scan.Row) []string {
	switch r.Manager {
	case "brew":
		return []string{"brew", "uninstall", r.Pkg}
	case "npm":
		return []string{"npm", "uninstall", "-g", r.Pkg}
	case "pnpm":
		return []string{"pnpm", "remove", "-g", r.Pkg}
	case "uv":
		return []string{"uv", "tool", "uninstall", r.Pkg}
	default:
		return nil
	}
}

func doDelete(r scan.Row, send func(tea.Msg)) tea.Cmd {
	return func() tea.Msg {
		args := deleteCmd(r)
		if args == nil {
			err := fmt.Errorf("unknown manager %q", r.Manager)
			if send == nil {
				return deleteMsg{row: r, err: err}
			}
			send(deleteMsg{row: r, err: err})
			return nil
		}
		started := time.Now()
		out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		if send == nil {
			return deleteMsg{row: r, err: err}
		}
		for _, line := range strings.Split(string(out), "\n") {
			if line = sanitizeUpgradeLine(line); line != "" {
				send(upgradeOutputMsg{line: line})
			}
		}
		state.AppendHistory(state.HistoryEntry{
			StartedAt: started,
			EndedAt:   time.Now(),
			Pkg:       r.Pkg,
			Manager:   r.Manager,
			From:      r.Cur,
			To:        "removed",
			OK:        err == nil,
			Output:    string(out),
		})
		send(deleteMsg{row: r, err: err})
		return nil
	}
}
