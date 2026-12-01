# Upgrade Progress Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show live package upgrade output, phase, elapsed time, and final status in a bottom split panel, with selected, global-all, and active-view upgrade commands.

**Architecture:** A package manager process writes stdout and stderr into a Bubble Tea message channel. The model advances one queued package at a time, classifies output into coarse phases, and renders recent output plus elapsed time in a full-width lower pane. Existing theme styles and pane helpers remain the visual foundation.

**Tech Stack:** Go 1.27.3, Bubble Tea v1.3.10, Lip Gloss v1.1.0, `github.com/charmbracelet/x/ansi`, Go standard library.

**Spec:** `docs/superpowers/specs/2026-11-27-upgrade-progress-design.md`

## Global Constraints

- Do not add dependencies.
- Do not run upgrades in parallel.
- Do not add cancellation, resume, percentage progress, or estimated remaining time.
- Preserve existing package manager command mapping.
- Preserve existing successful-package removal and history persistence behavior.
- Keep raw manager output visible as source of truth; phase labels are heuristics only.
- Use existing theme colors and `pane` helper. Do not add decorative colors, shadows, gradients, or new animation types.
- Spinner is functional loading feedback and remains the only looping motion.
- Bulk `U` includes every outdated row from all managers. Bulk `A` includes only active view rows.
- `Enter` toggles selected package mark in list or details. `Enter` on sidebar opens list.
- `Esc` closes completed progress panel. It never cancels a running process.
- Do not commit unless user explicitly requests it.

## Review Focus

- A manager writes output without a trailing newline: final output token must still reach panel.
- A manager writes only to stderr: stderr must appear as live output.
- Process start fails: panel must show `Failed`, not hang in `Starting`.
- One package fails inside bulk queue: next package must still start.
- Terminal is too short for split panel: upper body must retain usable space and total output must not overflow.

---

### Task 1: Streaming Process, Phase Detection, and UI Event Wiring

**Files:**
- Create: `internal/ui/progress.go`
- Create: `internal/ui/progress_test.go`
- Create: `internal/ui/actions_test.go`
- Modify: `internal/ui/actions.go:16-95`
- Modify: `internal/ui/app.go:85-126,260-318`
- Modify: `cmd/qterm-updater/main.go:47-56`

**Interfaces:**
- Produces: `type upgradePhase string` with `phaseStarting`, `phaseDownloading`, `phaseInstalling`, `phaseFinalizing`, `phaseCompleted`, `phaseFailed`.
- Produces: `func detectUpgradePhase(line string) (upgradePhase, bool)`.
- Produces: `func sanitizeUpgradeLine(line string) string`.
- Produces: `func formatElapsed(d time.Duration) string`.
- Produces: `type upgradeOutputMsg struct { line string }`.
- Produces: `func doUpgrade(r scan.Row, send func(tea.Msg)) tea.Cmd`.
- Produces: `func (a App) prepareUpgrade(r scan.Row) App`.
- Produces: `func (a *App) SetProgram(p *tea.Program)`.
- Consumes: existing `scan.Row`, `upgradeCmd`, `state.AppendHistory`, and `tea.Program.Send`.

- [ ] **Step 1: Write failing phase, sanitizer, and elapsed tests**

Create table tests in `internal/ui/progress_test.go`:

- `TestDetectUpgradePhase`: assert `Downloading package` becomes `phaseDownloading`, `Installing package` becomes `phaseInstalling`, `Moving package` becomes `phaseFinalizing`, and unrelated text returns `false`.
- `TestSanitizeUpgradeLine`: assert ANSI escape and carriage-return content becomes plain trimmed text.
- `TestFormatElapsed`: assert `42*time.Second` becomes `00:42` and `3661*time.Second` becomes `01:01:01`.

Run:

```bash
go test ./internal/ui -run 'TestDetectUpgradePhase|TestSanitizeUpgradeLine|TestFormatElapsed' -count=1
```

Expected: compile failure because new interfaces do not exist.

- [ ] **Step 2: Implement phase, sanitizer, and elapsed helpers**

Create `internal/ui/progress.go` with exact constants and signatures above.

Rules:

- Match lowercase output containing `download`, `fetch`, or `retriev` as downloading.
- Match `install`, `build`, or `setup` as installing.
- Match `moving`, `linking`, `pouring`, `finaliz`, or `finish` as finalizing.
- Strip ANSI through `ansi.Strip`, remove control characters except tab, trim surrounding whitespace, and return empty for empty output.
- Format under one hour as `MM:SS`; format one hour or longer as `HH:MM:SS`.

Run targeted tests. Expected: PASS.

- [ ] **Step 3: Write failing streaming process tests**

Create `internal/ui/actions_test.go` with a helper that writes an executable fake `brew` into `t.TempDir()` and prepends it to `PATH` using `t.Setenv`.

Tests:

- `TestDoUpgradeStreamsOutputBeforeCompletion`: fake manager writes `Downloading package` to stdout, `Installing package` to stderr, then exits. Injected `send` callback pushes messages into a buffered channel. Assert an `upgradeOutputMsg` arrives before `upgradeMsg`, both output lines are present, and final error is nil.
- `TestDoUpgradeHandlesStartFailure`: point `PATH` at an empty directory. Assert final `upgradeMsg` has non-nil error.
- `TestDoUpgradeKeepsFinalLineWithoutNewline`: fake manager writes `finished` without newline. Assert `finished` appears in output messages.

Run:

```bash
go test ./internal/ui -run 'TestDoUpgrade' -count=1
```

Expected: compile failure because `doUpgrade` still has old signature and no output messages.

- [ ] **Step 4: Replace blocking output capture with streamed output**

Modify `internal/ui/actions.go`:

- Change `doUpgrade` to `func doUpgrade(r scan.Row, send func(tea.Msg)) tea.Cmd`.
- Keep `upgradeCmd` mapping unchanged.
- Start `exec.Command` with separate stdout and stderr pipes.
- Scan both pipes concurrently. Send every non-empty sanitized line as `upgradeOutputMsg{line: line}`.
- Collect raw output for `state.AppendHistory`.
- After both scanners finish and `cmd.Wait()` returns, send final `upgradeMsg{row: r, err: err}` through the same sender.
- If process start fails, send final `upgradeMsg` with that error.
- Never return `CombinedOutput` from the command path.
- If `send` is nil, return a final error message without starting the process.

Run `TestDoUpgrade*`. Expected: PASS.

- [ ] **Step 5: Add upgrade progress state and event handling**

Modify `internal/ui/app.go`:

- Add `upgradeOutputMsg` type beside `upgradeMsg`.
- Add fields: `send func(tea.Msg)`, `runStarted time.Time`, `runEnded time.Time`, `runPhase upgradePhase`, `runOutput []string`, `runErr string`, `showUpgrade bool`.
- Add `func (a *App) SetProgram(p *tea.Program)` setting `a.send = p.Send`.
- Add `func (a App) prepareUpgrade(r scan.Row) App`. It sets `runRow`, `runStarted = time.Now()`, `runPhase = phaseStarting`, clears `runOutput` and `runErr`, and sets `showUpgrade = true`.
- On `upgradeOutputMsg`, append sanitized line, cap retained lines at 200, and advance phase only when detected phase is later than current phase.
- On `upgradeMsg`, set final phase to `phaseCompleted` or `phaseFailed`, set `runEnded`, preserve error text, and keep panel visible.
- Update existing `upgradeSelected`, `upgradeAll`, and `upgradeMarked` call sites to call `prepareUpgrade`, then use `doUpgrade(row, a.send)` so the package still compiles before queue refactoring.

Keep phase monotonic. A later `Downloading` line must not regress `Installing` to `Downloading`.

Run targeted progress and streaming tests. Expected: PASS.

- [ ] **Step 6: Wire Bubble Tea program sender**

Modify `cmd/qterm-updater/main.go`:

```go
app := ui.NewApp(cache.Rows)
program := tea.NewProgram(&app, tea.WithAltScreen())
app.SetProgram(program)
out, err := program.Run()
```

Use pointer model so `SetProgram` updates the model instance owned by Bubble Tea. Do not change CLI flags, scan flow, cache flow, or exit behavior.

Run:

```bash
go test ./... -count=1
```

Expected: PASS.

---

### Task 2: Selected, Global-All, View-All, and Mark Key Behavior

**Files:**
- Modify: `internal/ui/app.go:324-407`
- Modify: `internal/ui/actions.go:53-91`
- Modify: `internal/ui/app_test.go:105-170`
- Modify: `internal/ui/help.go:22-39`
- Modify: `internal/ui/status.go:45-57`

**Interfaces:**
- Consumes: `upgradeSelected`, `upgradeCmd`, `doUpgrade`, progress state from Task 1.
- Produces: `func (a App) upgradeRows(rows []scan.Row) (tea.Model, tea.Cmd)`.
- Produces: `func (a App) startNextUpgrade() (tea.Model, tea.Cmd)`.
- Produces: `func (a App) toggleSelectedMark() (tea.Model, tea.Cmd)`.
- App field: `queue []scan.Row`.

- [ ] **Step 1: Write failing key and queue tests**

Add tests in `internal/ui/app_test.go`:

- `TestLowercaseUStartsSelectedUpgrade`: after moving to package view, `u` starts cursor package.
- `TestUppercaseUQueuesAllOutdatedPackages`: `U` sets queue length to `len(a.rows)` and starts first row.
- `TestUppercaseAQueuesActiveView`: select `brew` view, then `A` queues only brew rows.
- `TestEnterTogglesSelectedMark`: in list focus, `Enter` toggles selected package in `a.marked`; second `Enter` clears it.
- `TestEnterOnSidebarOpensList`: `Enter` on sidebar changes focus to list and does not mark a package.
- `TestBulkQueueStartsNextAfterCompletion`: handle `upgradeMsg` for first queued row, assert next row becomes `runRow`, `running` stays true, and command is non-nil.
- `TestBulkQueueContinuesAfterFailure`: handle failed `upgradeMsg`, assert next row still starts.
- `TestBulkCommandDoesNotOverlapRunningJob`: while `running`, `U` does not replace queue or run row.
- `TestEscClosesOnlyCompletedPanel`: while running, `Esc` keeps panel; after completion, `Esc` hides panel.

Run:

```bash
go test ./internal/ui -run 'TestLowercaseU|TestUppercaseU|TestUppercaseA|TestEnter|TestBulk|TestEsc' -count=1
```

Expected: failures for missing key behavior and queue transitions.

- [ ] **Step 2: Implement sequential queue transitions**

Modify `internal/ui/actions.go` and `internal/ui/app.go`:

- `upgradeRows` copies rows into `a.queue`, then calls `startNextUpgrade`.
- `startNextUpgrade` refuses to run when `a.running` or queue is empty. It removes first row from queue, calls `prepareUpgrade`, sets `running = true`, and returns `tea.Batch(doUpgrade(row, a.send), tick())`.
- `upgradeMsg` handling preserves current success/error behavior, then calls `startNextUpgrade` when queue remains.
- A failed package does not stop the queue.
- `u` uses selected row directly without adding unrelated rows. It remains unavailable on Home and History because those views have no package selection.
- `U` uses a copy of `a.rows` from any view.
- `A` uses a copy of `a.shown` only when `hasDetails()` is true. Home and History do not trigger view-all upgrade.
- Remove old `upgradeMarked` path because `U` now means global all and no key invokes marked-only upgrade.

Run queue and key tests. Expected: PASS.

- [ ] **Step 3: Implement Enter mark and Esc close behavior**

Modify `normalKey` in `internal/ui/app.go`:

- On `enter` with `colSidebar`, focus list.
- On `enter` with `colList` or `colDetails`, call `toggleSelectedMark`.
- Keep `l`, `right`, and `tab` for focus movement.
- On `esc`, hide `showUpgrade` only when `running` is false.
- Remove `enter` from generic focus-movement switch.

`toggleSelectedMark` must no-op when selected package is nil, toggle map value by package name, and call `applyScope` after change.

Run key tests. Expected: PASS.

- [ ] **Step 4: Update visible key hints**

Modify `internal/ui/help.go` and `internal/ui/status.go`:

- Sidebar help keeps `Enter` as `go to list`.
- List/details help shows `Enter mark`.
- Global hints show `u selected`, `U all`, `A view`.
- Remove `space mark` and `U marked` copy.
- Status hints match the same key map.
- Running status continues to show spinner and active package.

Run key tests plus `go test ./... -count=1`. Expected: PASS.

---

### Task 3: Bottom Split Progress Panel

**Files:**
- Modify: `internal/ui/progress.go`
- Modify: `internal/ui/view.go:12-58`
- Modify: `internal/ui/status.go:33-43`
- Create or modify: `internal/ui/viewsmoke_test.go`

**Interfaces:**
- Consumes: progress fields and phase constants from Task 1.
- Produces: `func (a App) progressView(w, h int) string`.
- Produces: `func (a App) progressHeight() int`.
- Existing `pane(st, title, body, w, h, focused)` renders the bordered lower pane.

- [ ] **Step 1: Write failing panel rendering tests**

Add view tests:

- `TestProgressViewShowsJobPhaseElapsedAndOutput`: set active progress state, assert rendered text contains `Upgrade brew/git`, `Downloading`, `elapsed 00:01`, and `Downloading package`.
- `TestProgressViewShowsCompletedState`: assert final success renders `Completed` and check mark.
- `TestProgressViewShowsFailedState`: assert final failure renders `Failed`, error text, and failure mark.
- `TestProgressPanelReducesUpperBody`: with terminal height 24 and visible panel, assert `bodyHeight()` leaves at least 3 rows above panel and panel height stays within terminal.
- `TestProgressPanelClipsVerySmallTerminal`: terminal height 5 must not produce output taller than 5 lines.

Run:

```bash
go test ./internal/ui -run 'TestProgress' -count=1
```

Expected: compile failure because progress view helpers do not exist.

- [ ] **Step 2: Implement progress panel rendering**

In `internal/ui/progress.go`:

- `progressView` uses existing `pane` helper, title `Upgrade <manager>/<package>`.
- First body line contains spinner while running, phase text, and `elapsed MM:SS`.
- Completed uses existing OK style and `✓`; failed uses existing Err style and `✗`.
- Each output line uses `> ` prefix.
- Show newest output lines that fit available pane height.
- Use existing `Info`, `OK`, `Err`, `Muted`, and `Text` styles. Do not add palette colors.

Run panel tests. Expected: PASS.

- [ ] **Step 3: Integrate split into main view**

Modify `internal/ui/view.go`:

- `progressHeight` returns zero when panel is hidden.
- Otherwise reserve about 35% of available terminal height, with minimum useful body area of 3 rows above panel.
- `bodyHeight` subtracts progress height from space above status bar.
- `View` joins upper body, progress pane, and status bar vertically.
- Keep theme, help, theme picker, and command completion overlays above the split.
- Ensure rendered height never exceeds `a.height`.

Run view and smoke tests. Expected: PASS.

- [ ] **Step 4: Verify live redraw behavior**

Use a fake manager that prints one line every 100ms. Through a PTY test, assert panel changes from `Starting` to `Downloading` to `Installing` before final `Completed`, and elapsed time appears. Use isolated `XDG_STATE_HOME` and fake manager executable. Do not upgrade real packages.

---

### Task 4: Documentation, Full Verification, and Installed Binary

**Files:**
- Modify: `README.md:51-70`
- Modify: `PLAN.md:19-21`
- Modify: `internal/ui/help.go`
- Modify: `internal/ui/status.go`

**Interfaces:**
- Consumes: completed key map and panel behavior from Tasks 1-3.
- Produces: user-facing documentation matching actual behavior.

- [ ] **Step 1: Update key documentation**

Update `README.md` and `PLAN.md`:

- `u`: upgrade selected package.
- `U`: upgrade all outdated packages globally, sequentially.
- `A`: upgrade all packages in active view, sequentially.
- `Enter`: toggle selected package mark in list/details.
- `Esc`: close completed progress panel.
- Describe bottom split panel, live output, phase, and elapsed time.
- Remove claims that `space` marks packages or `U` upgrades only marked packages.

Search stale text:

```bash
rg -n 'space|upgrade marked|Upgrade marked' README.md PLAN.md internal/ui
```

Expected: no stale key claims.

- [ ] **Step 2: Run complete verification**

Run fresh:

```bash
gofmt -d internal/ui cmd/qterm-updater
git diff --check
go vet ./...
go test ./... -count=1
go build ./...
```

Expected: no formatting diff, no diff-check errors, vet clean, all tests pass, build succeeds.

- [ ] **Step 3: Run isolated PTY end-to-end check**

Use fake `brew` executable and isolated `XDG_STATE_HOME`. Verify:

- Startup arrow still moves sidebar selection.
- `u` starts selected fake upgrade.
- Bottom panel appears before completion.
- Fake stdout and stderr lines appear live.
- Phase and elapsed time are visible.
- Second `u` while running does not overlap.
- `U` queues multiple fake packages and starts next after first completes.
- `Enter` toggles mark.
- Completed panel closes with `Esc`.
- No real package manager command runs.

Expected: end-to-end PASS.

- [ ] **Step 4: Install active binary**

Run:

```bash
make install
~/.local/bin/qterm-updater -version
```

Expected: installed binary reports current dirty version. Do not run a real upgrade.

- [ ] **Step 5: Review final diff**

Run:

```bash
git status --short
git diff --stat
git diff --check
```

Expected: only intended source, test, and documentation files changed. Do not commit unless user explicitly requests it.
