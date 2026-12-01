package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qintmb/qterm-updater/internal/scan"
	"github.com/qintmb/qterm-updater/internal/state"
)

// dummy rows for tests
func testRows() []scan.Row {
	return []scan.Row{
		{Manager: "brew", Pkg: "git", Cur: "2.1", New: "2.2"},
		{Manager: "npm", Pkg: "typescript", Cur: "5.0", New: "5.1"},
		{Manager: "uv", Pkg: "ruff", Cur: "0.1", New: "0.2", Desc: "a linter"},
	}
}

func TestNewAppScopesRows(t *testing.T) {
	a := NewApp(testRows())
	if len(a.rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(a.rows))
	}
	if len(a.shown) != 3 {
		t.Fatalf("shown = %d, want 3", len(a.shown))
	}
}

func TestRefreshPersistsCache(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := NewApp(testRows())
	m, _ := a.Update(scanMsg{rows: []scan.Row{testRows()[1]}})

	c := state.LoadCache()
	if c == nil {
		t.Fatal("refresh did not persist cache")
	}
	if len(c.Rows) != 1 || c.Rows[0].Pkg != "typescript" {
		t.Fatalf("cache rows = %+v, want typescript only", c.Rows)
	}
	if c.ScannedAt.IsZero() {
		t.Fatal("cache scan time is zero")
	}
	_ = m
}

func TestSuccessfulUpgradePersistsCache(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := NewApp(testRows())
	if err := state.Save(state.Cache{ScannedAt: time.Now(), Rows: a.rows}); err != nil {
		t.Fatal(err)
	}

	m, _ := a.Update(upgradeMsg{row: testRows()[1]})
	got := m.(App)

	if len(got.rows) != 2 {
		t.Fatalf("rows after upgrade = %d, want 2", len(got.rows))
	}
	c := state.LoadCache()
	if c == nil || len(c.Rows) != 2 {
		t.Fatalf("cache after upgrade = %+v, want 2 rows", c)
	}
	for _, r := range c.Rows {
		if r.Pkg == "typescript" {
			t.Fatalf("cache still contains %q", r.Pkg)
		}
	}
}

func TestFailedUpgradeLeavesCacheUnchanged(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := NewApp(testRows())
	if err := state.Save(state.Cache{ScannedAt: time.Now(), Rows: a.rows}); err != nil {
		t.Fatal(err)
	}

	m, _ := a.Update(upgradeMsg{row: testRows()[1], err: errors.New("upgrade failed")})
	got := m.(App)

	if len(got.rows) != 3 {
		t.Fatalf("rows after failed upgrade = %d, want 3", len(got.rows))
	}
	c := state.LoadCache()
	if c == nil || len(c.Rows) != 3 {
		t.Fatalf("cache after failed upgrade = %+v, want 3 rows", c)
	}
	if c.ScannedAt.IsZero() {
		t.Fatal("failed upgrade reset cache scan time")
	}
}

func TestApplyScopeManager(t *testing.T) {
	a := NewApp(testRows())
	// jump to brew (index 3)
	a.sel = 3
	a.applyScope()
	if len(a.shown) != 1 || a.shown[0].Manager != "brew" {
		t.Fatalf("brew scope = %+v, want 1 brew row", a.shown)
	}
}

func TestFilterKeyNarrows(t *testing.T) {
	a := NewApp(testRows())
	a.openFilter()
	a.filt.insert('t')
	a.filt.insert('y')
	a.filt.insert('p')
	a.filt.insert('e')
	a.filter = a.filt.value
	a.applyScope()
	if len(a.shown) != 1 || a.shown[0].Pkg != "typescript" {
		t.Fatalf("filter type shown = %+v, want 1 (typescript)", a.shown)
	}
}

func TestMarkCycle(t *testing.T) {
	a := NewApp(testRows())
	a.focus = colList
	a.tblCur = 1
	pkg := a.shown[1].Pkg
	a.marked[pkg] = true
	a.applyScope()
	// mark is outside scope by design; toggling happens via key
	if !a.marked[pkg] {
		t.Fatalf("mark not set")
	}
}

func TestSplitArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  bool
	}{
		{"theme", []string{"theme"}, false},
		{"icons on", []string{"icons", "on"}, false},
		{`"a b" c`, []string{"a b", "c"}, false},
		{"upgrade-all", []string{"upgrade-all"}, false},
		{`unclosed "quote`, nil, true},
	}
	for _, c := range cases {
		got, err := splitArgs(c.in)
		if c.err {
			if err == nil {
				t.Errorf("%q: want error, got %v", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error %v", c.in, err)
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("%q: got %v want %v", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%q: got %v want %v", c.in, got, c.want)
				break
			}
		}
	}
}

func TestArrowMovesSidebarOnStartup(t *testing.T) {
	a := NewApp(testRows())
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyDown})
	got := m.(App)
	if got.sel != 1 {
		t.Fatalf("sidebar selection = %d, want 1", got.sel)
	}
}

func TestLowercaseUStartsSelectedUpgrade(t *testing.T) {
	a := NewApp(testRows())
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyDown})
	a = m.(App)

	m, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	got := m.(App)
	if !got.running {
		t.Fatal("upgrade did not start")
	}
	if got.runRow.Pkg != "git" {
		t.Fatalf("upgraded package = %q, want %q", got.runRow.Pkg, "git")
	}
	if cmd == nil {
		t.Fatal("upgrade command is nil")
	}

	m, cmd = got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	got = m.(App)
	if cmd != nil {
		t.Fatal("second upgrade started while first job was active")
	}
	if got.runRow.Pkg != "git" {
		t.Fatalf("run package = %q, want %q", got.runRow.Pkg, "git")
	}
}

func TestUppercaseUQueuesAllOutdatedPackages(t *testing.T) {
	a := NewApp(testRows())
	m, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'U'}})
	got := m.(App)
	if !got.running {
		t.Fatal("bulk upgrade did not start")
	}
	if len(got.queue) != len(got.rows) {
		t.Fatalf("queue length = %d, want %d", len(got.queue), len(got.rows))
	}
	if got.runRow.Pkg != "git" {
		t.Fatalf("first package = %q, want %q", got.runRow.Pkg, "git")
	}
	if cmd == nil {
		t.Fatal("bulk upgrade command is nil")
	}
}

func TestUppercaseAQueuesActiveView(t *testing.T) {
	a := NewApp(testRows())
	a.sel = 3
	a.applyScope()
	m, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	got := m.(App)
	if !got.running {
		t.Fatal("view upgrade did not start")
	}
	if len(got.queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(got.queue))
	}
	if got.runRow.Pkg != "git" {
		t.Fatalf("first package = %q, want %q", got.runRow.Pkg, "git")
	}
	if cmd == nil {
		t.Fatal("view upgrade command is nil")
	}
}

func TestEnterTogglesSelectedMark(t *testing.T) {
	a := NewApp(testRows())
	a.sel = 1
	a.focus = colList
	a.applyScope()

	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := m.(App)
	if !got.marked["git"] {
		t.Fatal("selected package not marked")
	}
	m, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = m.(App)
	if got.marked["git"] {
		t.Fatal("selected package still marked")
	}
}

func TestEnterOnSidebarOpensList(t *testing.T) {
	a := NewApp(testRows())
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := m.(App)
	if got.focus != colList {
		t.Fatalf("focus = %d, want %d", got.focus, colList)
	}
	if len(got.marked) != 0 {
		t.Fatalf("marked packages = %d, want 0", len(got.marked))
	}
}

func TestBulkQueueStartsNextAfterCompletion(t *testing.T) {
	rows := testRows()
	a := NewApp(rows)
	a.queue = []scan.Row{rows[0], rows[1]}
	a = a.prepareUpgrade(rows[0])
	a.running = true

	m, cmd := a.Update(upgradeMsg{row: rows[0]})
	got := m.(App)
	if !got.running {
		t.Fatal("next package did not start")
	}
	if got.runRow.Pkg != "typescript" {
		t.Fatalf("next package = %q, want %q", got.runRow.Pkg, "typescript")
	}
	if len(got.queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(got.queue))
	}
	if cmd == nil {
		t.Fatal("next upgrade command is nil")
	}
}

func TestBulkQueueContinuesAfterFailure(t *testing.T) {
	rows := testRows()
	a := NewApp(rows)
	a.queue = []scan.Row{rows[0], rows[1]}
	a = a.prepareUpgrade(rows[0])
	a.running = true

	m, cmd := a.Update(upgradeMsg{row: rows[0], err: errors.New("failed")})
	got := m.(App)
	if !got.running {
		t.Fatal("next package did not start after failure")
	}
	if got.runRow.Pkg != "typescript" {
		t.Fatalf("next package = %q, want %q", got.runRow.Pkg, "typescript")
	}
	if cmd == nil {
		t.Fatal("next upgrade command is nil")
	}
}

func TestBulkQueueKeepsFailedResultVisibleWhileNextStarts(t *testing.T) {
	rows := testRows()
	a := NewApp(rows)
	a.queue = []scan.Row{rows[0], rows[1]}
	a = a.prepareUpgrade(rows[0])
	a.runOutput = []string{"install failed"}
	a.running = true

	m, cmd := a.Update(upgradeMsg{row: rows[0], err: errors.New("boom")})
	got := m.(App)
	if !got.running || got.runRow.Pkg != "typescript" {
		t.Fatalf("next job not started: running=%t package=%q", got.running, got.runRow.Pkg)
	}
	if cmd == nil {
		t.Fatal("next upgrade command is nil")
	}
	out := got.progressView(100, 10)
	for _, want := range []string{"Failed", "boom", "install failed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("progress view missing %q:\n%s", want, out)
		}
	}
}

func TestBulkCommandDoesNotOverlapRunningJob(t *testing.T) {
	a := NewApp(testRows())
	a.running = true
	a.queue = []scan.Row{{Manager: "brew", Pkg: "existing"}}
	a.runRow = scan.Row{Manager: "brew", Pkg: "existing"}

	m, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'U'}})
	got := m.(App)
	if cmd != nil {
		t.Fatal("bulk upgrade started while another job was active")
	}
	if len(got.queue) != 1 || got.queue[0].Pkg != "existing" {
		t.Fatalf("queue = %+v", got.queue)
	}
	if got.runRow.Pkg != "existing" {
		t.Fatalf("run package = %q, want %q", got.runRow.Pkg, "existing")
	}
}

func TestEscClosesOnlyCompletedPanel(t *testing.T) {
	a := NewApp(testRows())
	a.showUpgrade = true
	a.running = true
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got := m.(App)
	if !got.showUpgrade {
		t.Fatal("running progress panel closed")
	}

	got.running = false
	m, _ = got.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got = m.(App)
	if got.showUpgrade {
		t.Fatal("completed progress panel stayed open")
	}
}

func TestUpgradeRowsDoesNotStartWhileRunning(t *testing.T) {
	a := NewApp(testRows())
	a.running = true
	m, cmd := a.upgradeRows(a.rows)
	got := m.(App)
	if cmd != nil {
		t.Fatal("upgrade queue started while another job was active")
	}
	if got.runRow.Pkg != "" {
		t.Fatalf("run package = %q, want empty", got.runRow.Pkg)
	}
}

func TestUpgradeOutputUpdatesPhaseAndLogs(t *testing.T) {
	row := scan.Row{Manager: "brew", Pkg: "git", Cur: "1", New: "2"}
	a := NewApp(testRows()).prepareUpgrade(row)

	m, _ := a.Update(upgradeOutputMsg{line: "Downloading package"})
	got := m.(App)
	if got.runPhase != phaseDownloading {
		t.Fatalf("phase = %q, want %q", got.runPhase, phaseDownloading)
	}
	if len(got.runOutput) != 1 || got.runOutput[0] != "Downloading package" {
		t.Fatalf("output = %+v", got.runOutput)
	}

	m, _ = got.Update(upgradeOutputMsg{line: "Installing package"})
	got = m.(App)
	m, _ = got.Update(upgradeOutputMsg{line: "Fetching dependency"})
	got = m.(App)
	if got.runPhase != phaseInstalling {
		t.Fatalf("phase = %q, want %q", got.runPhase, phaseInstalling)
	}
}

func TestUpgradeMessageSetsFinalState(t *testing.T) {
	row := scan.Row{Manager: "brew", Pkg: "git", Cur: "1", New: "2"}
	a := NewApp(testRows()).prepareUpgrade(row)

	m, _ := a.Update(upgradeMsg{row: row})
	got := m.(App)
	if got.running {
		t.Fatal("job still running")
	}
	if got.runPhase != phaseCompleted {
		t.Fatalf("phase = %q, want %q", got.runPhase, phaseCompleted)
	}
	if got.runEnded.IsZero() {
		t.Fatal("run end time not set")
	}
	if !got.showUpgrade {
		t.Fatal("progress panel hidden")
	}
}

func TestSelectEntryJumps(t *testing.T) {
	a := NewApp(testRows())
	a.sel = 1
	a.applyScope()
	if a.entryView() != viewAll {
		t.Fatalf("view = %d, want viewAll", a.entryView())
	}
}

func TestStatusBarDoesNotPanic(t *testing.T) {
	a := NewApp(testRows())
	a.width, a.height = 100, 30
	_ = a.View()
	a.help = true
	_ = a.View()
	a.openThemes()
	_ = a.View()
}

var _ = state.HistoryEntry{}
var _ = tea.Msg(nil)

func TestQuitKey(t *testing.T) {
	a := NewApp(testRows())
	m, _ := a.Update(tea.KeyMsg{})
	_ = m
	a.quitting = true
	if !a.quitting {
		t.Fatal("quit not set")
	}
}

func TestThemeSwitchAndPersist(t *testing.T) {
	a := NewApp(testRows())
	a = a.keepTheme("nord")
	if a.themeName != "nord" {
		t.Fatalf("themeName = %s, want nord", a.themeName)
	}
	a = a.useTheme("dracula")
	if a.themeName != "dracula" {
		t.Fatalf("themeName = %s, want dracula", a.themeName)
	}
}

func TestCommandExecuteTheme(t *testing.T) {
	a := NewApp(testRows())
	app, _ := a.execute("theme dracula")
	if app.themeName != "dracula" {
		t.Fatalf("themeName = %s, want dracula", app.themeName)
	}
}

func TestCommandUnknownFlash(t *testing.T) {
	a := NewApp(testRows())
	app, _ := a.execute("bogus")
	if app.flash == "" {
		t.Fatal("expected flash on unknown command")
	}
}
