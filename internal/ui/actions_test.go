package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qintmb/qterm-updater/internal/scan"
)

func fakeManager(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "brew")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_STATE_HOME", t.TempDir())
}

func collectUpgradeMessages(t *testing.T) ([]upgradeOutputMsg, upgradeMsg) {
	t.Helper()
	messages := make(chan tea.Msg, 10)
	send := func(msg tea.Msg) { messages <- msg }
	go doUpgrade(scan.Row{Manager: "brew", Pkg: "git", Cur: "1", New: "2"}, send)()

	var output []upgradeOutputMsg
	for {
		select {
		case msg := <-messages:
			switch msg := msg.(type) {
			case upgradeOutputMsg:
				output = append(output, msg)
			case upgradeMsg:
				return output, msg
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for upgrade messages")
		}
	}
}

func TestDoUpgradeStreamsOutputBeforeCompletion(t *testing.T) {
	fakeManager(t, "printf 'Downloading package\\n'\nprintf 'Installing package\\n' >&2\n")

	output, final := collectUpgradeMessages(t)
	if final.err != nil {
		t.Fatalf("upgrade error = %v", final.err)
	}
	if len(output) != 2 {
		t.Fatalf("output messages = %d, want 2", len(output))
	}
	seen := map[string]bool{}
	for _, msg := range output {
		seen[msg.line] = true
	}
	if !seen["Downloading package"] || !seen["Installing package"] {
		t.Fatalf("output lines = %+v", seen)
	}
}

func TestDoUpgradeHandlesStartFailure(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	_, final := collectUpgradeMessages(t)
	if final.err == nil {
		t.Fatal("expected start error")
	}
}

func TestDoUpgradeKeepsFinalLineWithoutNewline(t *testing.T) {
	fakeManager(t, "printf 'finished'")

	output, final := collectUpgradeMessages(t)
	if final.err != nil {
		t.Fatalf("upgrade error = %v", final.err)
	}
	if len(output) != 1 || output[0].line != "finished" {
		t.Fatalf("output = %+v, want finished", output)
	}
}
