package ui

import (
	"testing"
	"time"
)

func TestDetectUpgradePhase(t *testing.T) {
	cases := []struct {
		line string
		want upgradePhase
		ok   bool
	}{
		{"Downloading package", phaseDownloading, true},
		{"Fetching package", phaseDownloading, true},
		{"Installing package", phaseInstalling, true},
		{"Building package", phaseInstalling, true},
		{"Moving package", phaseFinalizing, true},
		{"Preparing upgrade", "", false},
	}
	for _, tc := range cases {
		got, ok := detectUpgradePhase(tc.line)
		if got != tc.want || ok != tc.ok {
			t.Errorf("detectUpgradePhase(%q) = %q, %t; want %q, %t", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSanitizeUpgradeLine(t *testing.T) {
	got := sanitizeUpgradeLine("\x1b[31mDownloading\x1b[0m\r")
	if got != "Downloading" {
		t.Fatalf("sanitizeUpgradeLine() = %q, want %q", got, "Downloading")
	}
}

func TestFormatElapsed(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{42 * time.Second, "00:42"},
		{3661 * time.Second, "01:01:01"},
	}
	for _, tc := range cases {
		if got := formatElapsed(tc.d); got != tc.want {
			t.Errorf("formatElapsed(%s) = %q, want %q", tc.d, got, tc.want)
		}
	}
}
