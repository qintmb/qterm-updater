package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func TestProgressViewShowsJobPhaseElapsedAndOutput(t *testing.T) {
	row := testRows()[0]
	a := NewApp(testRows()).prepareUpgrade(row)
	a.running = true
	a.runStarted = time.Now().Add(-1500 * time.Millisecond)
	a.runPhase = phaseDownloading
	a.runOutput = []string{"Downloading package"}

	out := a.progressView(100, 10)
	for _, want := range []string{"Upgrade brew/git", "Downloading", "elapsed 00:01", "Downloading package"} {
		if !strings.Contains(out, want) {
			t.Fatalf("progress view missing %q:\n%s", want, out)
		}
	}
}

func TestProgressViewShowsCompletedState(t *testing.T) {
	row := testRows()[0]
	a := NewApp(testRows()).prepareUpgrade(row)
	a.runPhase = phaseCompleted

	out := a.progressView(100, 10)
	for _, want := range []string{"Completed", "✓"} {
		if !strings.Contains(out, want) {
			t.Fatalf("progress view missing %q:\n%s", want, out)
		}
	}
}

func TestProgressViewShowsFailedState(t *testing.T) {
	row := testRows()[0]
	a := NewApp(testRows()).prepareUpgrade(row)
	a.runPhase = phaseFailed
	a.runErr = "upgrade failed"

	out := a.progressView(100, 10)
	for _, want := range []string{"Failed", "upgrade failed", "✗"} {
		if !strings.Contains(out, want) {
			t.Fatalf("progress view missing %q:\n%s", want, out)
		}
	}
}

func TestProgressPanelReducesUpperBody(t *testing.T) {
	a := NewApp(testRows())
	a.width, a.height = 120, 24
	fullBody := a.bodyHeight()
	a.showUpgrade = true
	body := a.bodyHeight()
	panel := a.progressHeight()
	if body < 3 {
		t.Fatalf("body height = %d, want at least 3", body)
	}
	if body >= fullBody {
		t.Fatalf("body height = %d, want below %d", body, fullBody)
	}
	if body+panel+1 > a.height {
		t.Fatalf("layout height = %d, want at most %d", body+panel+1, a.height)
	}
}

func TestProgressPanelClipsVerySmallTerminal(t *testing.T) {
	a := NewApp(testRows())
	a.width, a.height = 80, 5
	a.showUpgrade = true
	a.runPhase = phaseDownloading
	a.runOutput = []string{"Downloading package"}

	if height := lipgloss.Height(a.View()); height > a.height {
		t.Fatalf("view height = %d, want at most %d", height, a.height)
	}
}

func TestSmokeViews(t *testing.T) {
	a := NewApp(testRows())
	a.width, a.height = 120, 40
	for i := range entries {
		a.sel = i
		a.applyScope()
		out := a.View()
		if out == "" {
			t.Fatalf("entry %d empty view", i)
		}
		if strings.Contains(out, "loading") {
			t.Fatalf("entry %d stuck loading", i)
		}
	}
	// command popup
	a.openCmdline()
	a.cmd.value = "theme"
	a.cmd.items = suggestions("theme")
	a.cmd.sel = 0
	_ = a.View()
	// filter bar
	a.openFilter()
	_ = a.View()
	// help
	a.help = true
	_ = a.View()
	// theme picker
	a.help = false
	a.openThemes()
	_ = a.View()
	t.Log("smoke OK")
}
