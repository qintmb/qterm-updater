package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type upgradePhase string

const (
	phaseStarting    upgradePhase = "Starting"
	phaseDownloading upgradePhase = "Downloading"
	phaseInstalling  upgradePhase = "Installing"
	phaseFinalizing  upgradePhase = "Finalizing"
	phaseCompleted   upgradePhase = "Completed"
	phaseFailed      upgradePhase = "Failed"
)

func upgradePhaseRank(phase upgradePhase) int {
	switch phase {
	case phaseDownloading:
		return 1
	case phaseInstalling:
		return 2
	case phaseFinalizing:
		return 3
	case phaseCompleted, phaseFailed:
		return 4
	default:
		return 0
	}
}

func detectUpgradePhase(line string) (upgradePhase, bool) {
	line = strings.ToLower(line)
	switch {
	case strings.Contains(line, "download"), strings.Contains(line, "fetch"), strings.Contains(line, "retriev"):
		return phaseDownloading, true
	case strings.Contains(line, "install"), strings.Contains(line, "build"), strings.Contains(line, "setup"):
		return phaseInstalling, true
	case strings.Contains(line, "moving"), strings.Contains(line, "linking"), strings.Contains(line, "pouring"), strings.Contains(line, "finaliz"), strings.Contains(line, "finish"):
		return phaseFinalizing, true
	}
	return "", false
}

func sanitizeUpgradeLine(line string) string {
	line = ansi.Strip(line)
	line = strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, line)
	return strings.TrimSpace(line)
}

func formatElapsed(d time.Duration) string {
	seconds := max(int(d/time.Second), 0)
	if seconds >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds%3600/60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

// progressView renders the bottom upgrade panel.
func (a App) progressView(w, h int) string {
	phase := a.runPhase
	if phase == "" {
		phase = phaseStarting
	}
	elapsed := "elapsed " + formatElapsed(a.progressElapsed())
	var header string
	switch {
	case a.running:
		header = spinner(a.frame) + " " + a.st.Info.Render(string(phase)) + " · " + a.st.Muted.Render(elapsed)
	case phase == phaseFailed:
		header = a.st.Err.Render("✗ "+string(phase)) + " · " + a.st.Muted.Render(elapsed)
	default:
		header = a.st.OK.Render("✓ "+string(phase)) + " · " + a.st.Muted.Render(elapsed)
	}

	lines := []string{header}
	if len(a.runErrors) > 0 {
		for _, failure := range a.runErrors {
			lines = append(lines, a.st.Err.Render("✗ "+failure))
		}
	} else if a.runErr != "" {
		lines = append(lines, a.st.Err.Render(a.runErr))
	}
	for _, line := range a.runOutput {
		lines = append(lines, a.st.Muted.Render("> ")+a.st.Text.Render(line))
	}
	_, ih := paneInner(w, h)
	if len(lines) > ih {
		maxScroll := len(lines) - ih
		scroll := min(max(a.progressScroll, 0), maxScroll)
		end := len(lines) - scroll
		lines = lines[max(end-ih, 0):end]
	}

	title := fmt.Sprintf("%s %s/%s", a.runTitle, a.runRow.Manager, a.runRow.Pkg)
	return pane(a.st, title, strings.Join(lines, "\n"), w, h, false)
}

// progressHeight reserves space for the bottom upgrade panel.
func (a App) progressHeight() int {
	if !a.showUpgrade || a.height < 8 {
		return 0
	}
	available := max(a.height-1, 0)
	panel := max(available*35/100, 5)
	panel = min(panel, available-3)
	if panel < 4 {
		return 0
	}
	return panel
}

func (a App) progressElapsed() time.Duration {
	if a.runStarted.IsZero() {
		return 0
	}
	end := a.runEnded
	if end.IsZero() {
		end = time.Now()
	}
	return end.Sub(a.runStarted)
}
