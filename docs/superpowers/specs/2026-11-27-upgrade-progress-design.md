# Upgrade progress design

Date: 2026-11-27

## Intent

Make long package upgrades observable. User should know which package runs, current phase, live manager output, elapsed time, and final result without leaving the TUI.

## Decisions

- Use a full-width split panel at the bottom, about 35-40% of terminal height.
- Existing sidebar, list, details, and status bar remain visible above the split.
- Stream stdout and stderr from the package manager as sanitized lines.
- Show spinner, phase, and elapsed time. Do not estimate remaining time.
- Keep completed panel visible until `Esc` closes it.
- Run bulk upgrades sequentially, one package at a time.

## Key map

- `u`: upgrade package under cursor.
- `U`: queue every outdated package globally.
- `A`: upgrade every package in active view.
- `Enter` on list or details: toggle selected package mark.
- `Enter` on sidebar: open list.
- `l`, `right`, `tab`: move focus from list to details.
- `Esc`: close completed progress panel. It does not cancel a running job.

## States

- Starting: process launched, no useful phase output yet.
- Downloading: output mentions download, fetch, or retrieval.
- Installing: output mentions install, build, or setup.
- Finalizing: output mentions moving, linking, pouring, or finishing.
- Completed: process exited successfully.
- Failed: process exited with error. Raw output and error remain visible.

Phase labels are heuristics. Raw manager output remains source of truth.

## Approaches considered

1. Bottom split, selected. Keeps package context while exposing live output.
2. Centered modal. Strong focus, but hides list and details.
3. Full-screen upgrade tab. Maximum log space, but adds navigation mode and loses context.

## Constraints

- No new dependency.
- No parallel package manager processes.
- No cancellation, resume, or percentage estimate.
- Existing history persistence remains unchanged.
- Bulk jobs must not overlap.

## Implementation shape

- Replace `CombinedOutput` command with process pipes and a channel of Bubble Tea messages.
- Feed one queued event at a time into the model. Keep spinner tick independent.
- Store active job, phase, start time, recent output lines, and completed result in app state.
- Queue remaining rows in app state. Start next job only after current process exits.
- Sanitize control sequences before rendering output.
- Resize upper body when panel is visible. Clip log to available panel height.

## Verification

- Phase classifier tests for brew, npm, pnpm, and uv output examples.
- Streaming test proves output arrives before process completion and final state follows.
- Queue test proves global upgrade order and no overlap.
- Key tests prove `u`, `U`, `A`, `Enter`, and `Esc` behavior.
- View test proves split panel contains package, phase, elapsed time, live output, and final state.
- PTY end-to-end test uses a fake package manager. It must not upgrade a real package.
