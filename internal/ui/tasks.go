package ui

import (
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

// Bubble Tea can dispatch a command after the event loop starts shutting
// down. Admit and count it under the same lock that closes admission.
type tasks struct {
	mu     sync.Mutex
	closed bool
	active sync.WaitGroup
}

func (j *tasks) command(cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		j.mu.Lock()
		if j.closed {
			j.mu.Unlock()
			return nil
		}
		j.active.Add(1)
		j.mu.Unlock()
		defer j.active.Done()
		return cmd()
	}
}

func (a *App) Close() {
	a.jobs.mu.Lock()
	a.jobs.closed = true
	a.jobs.mu.Unlock()
	a.cancel()
	a.cancelPortProbe()
	a.cancelProxyTest()

	if a.mode == ModePower {
		a.handlePowerKey(tea.KeyMsg{Type: tea.KeyEsc})
	}
	a.exitLogs()
	a.jobs.active.Wait()
}
