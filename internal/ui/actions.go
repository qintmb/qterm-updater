package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qintmb/qterm-updater/internal/scan"
	"github.com/qintmb/qterm-updater/internal/state"
	"github.com/qintmb/qterm-updater/internal/theme"
)

// upgradeCmd is the command that upgrades r.
func upgradeCmd(r scan.Row) []string {
	switch r.Manager {
	case "brew":
		return []string{"brew", "upgrade", r.Pkg}
	case "npm":
		return []string{"npm", "install", "-g", r.Pkg + "@latest"}
	case "pnpm":
		return []string{"pnpm", "update", "-g", "--latest", r.Pkg}
	case "uv":
		return []string{"uv", "tool", "upgrade", r.Pkg}
	}
	return nil
}

// doUpgrade runs one upgrade outside the TUI's event loop and streams output.
func doUpgrade(r scan.Row, send func(tea.Msg)) tea.Cmd {
	return func() tea.Msg {
		args := upgradeCmd(r)
		if args == nil {
			msg := upgradeMsg{row: r, err: fmt.Errorf("unknown manager %q", r.Manager)}
			if send == nil {
				return msg
			}
			send(msg)
			return nil
		}
		if send == nil {
			return upgradeMsg{row: r, err: fmt.Errorf("upgrade UI not initialized")}
		}

		started := time.Now()
		cmd := exec.Command(args[0], args[1:]...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			msg := upgradeMsg{row: r, err: err}
			send(msg)
			return nil
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			msg := upgradeMsg{row: r, err: err}
			send(msg)
			return nil
		}
		if err := cmd.Start(); err != nil {
			state.AppendHistory(state.HistoryEntry{
				StartedAt: started,
				EndedAt:   time.Now(),
				Pkg:       r.Pkg,
				Manager:   r.Manager,
				From:      r.Cur,
				To:        r.New,
				OK:        false,
				Output:    err.Error(),
			})
			send(upgradeMsg{row: r, err: err})
			return nil
		}

		var raw bytes.Buffer
		var mu sync.Mutex
		var wg sync.WaitGroup
		scanOutput := func(r io.Reader) {
			defer wg.Done()
			scanner := bufio.NewScanner(r)
			for scanner.Scan() {
				line := scanner.Text()
				mu.Lock()
				raw.WriteString(line)
				raw.WriteByte('\n')
				mu.Unlock()
				if line = sanitizeUpgradeLine(line); line != "" {
					send(upgradeOutputMsg{line: line})
				}
			}
		}
		wg.Add(2)
		go scanOutput(stdout)
		go scanOutput(stderr)
		wg.Wait()
		err = cmd.Wait()

		mu.Lock()
		output := raw.String()
		mu.Unlock()
		state.AppendHistory(state.HistoryEntry{
			StartedAt: started,
			EndedAt:   time.Now(),
			Pkg:       r.Pkg,
			Manager:   r.Manager,
			From:      r.Cur,
			To:        r.New,
			OK:        err == nil,
			Output:    output,
		})
		send(upgradeMsg{row: r, err: err})
		return nil
	}
}

// upgradeSelected upgrades the package under the cursor.
func (a App) upgradeSelected() (tea.Model, tea.Cmd) {
	if a.running || !a.hasDetails() {
		return a, nil
	}
	r := a.selected()
	if r == nil {
		return a, nil
	}
	a = a.resetProgress()
	a = a.prepareUpgrade(*r)
	a.running = true
	return a, tea.Batch(doUpgrade(*r, a.send), tick())
}

// upgradeRows queues packages for sequential upgrades.
func (a App) upgradeRows(rows []scan.Row) (tea.Model, tea.Cmd) {
	if a.running || len(rows) == 0 {
		return a, nil
	}
	a.queue = append([]scan.Row(nil), rows...)
	a = a.resetProgress()
	return a.startNextUpgrade()
}

// startNextUpgrade starts the first queued package when no job is active.
func (a App) startNextUpgrade() (tea.Model, tea.Cmd) {
	if a.running || len(a.queue) == 0 {
		return a, nil
	}
	row := a.queue[0]
	a = a.prepareUpgrade(row)
	a.running = true
	return a, tea.Batch(doUpgrade(row, a.send), tick())
}

// toggleSelectedMark toggles the package under the list cursor.
func (a App) toggleSelectedMark() (tea.Model, tea.Cmd) {
	r := a.selected()
	if r == nil {
		return a, nil
	}
	if a.marked == nil {
		a.marked = map[string]bool{}
	}
	if a.marked[r.Pkg] {
		delete(a.marked, r.Pkg)
	} else {
		a.marked[r.Pkg] = true
	}
	a.applyScope()
	return a, nil
}

// tick re-renders the spinner.
func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

// kv renders aligned "label  value" pairs, skipping empty values.
func kv(st theme.Styles, pairs ...string) string {
	w := 10
	for i := 0; i < len(pairs); i += 2 {
		w = max(w, len(pairs[i])+1)
	}
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			continue
		}
		b.WriteString(st.Muted.Render(padRight(pairs[i]+":", w)))
		b.WriteString(pairs[i+1])
		b.WriteString("\n")
	}
	return b.String()
}

// wrapWords wraps s at w cells, indenting after the first line.
func wrapWords(s string, w int) string {
	var lines []string
	var cur strings.Builder
	for _, word := range strings.Fields(s) {
		if cur.Len() > 0 && cur.Len()+1+len(word) > w {
			lines = append(lines, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteString(" ")
		}
		cur.WriteString(word)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return strings.Join(lines, "\n  ")
}
