package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// readerLoadAllWorkers bounds concurrent page fetches while loading a
// whole chapter, so image hosts are not hit with every page at once.
const readerLoadAllWorkers = 4

// toggleReaderLoadAll switches between loading the whole chapter and the
// default window around the current page.
func (m *modelImpl) toggleReaderLoadAll() tea.Cmd {
	if len(m.pages) == 0 {
		return nil
	}
	m.readerLoadAll = !m.readerLoadAll
	if !m.readerLoadAll {
		return m.setStatusTimed(statusInfo, "Load all off: pages load as you read")
	}
	status := m.setStatusTimed(statusInfo, fmt.Sprintf("Loading all %d pages…", len(m.pages)))
	if m.readerVertical {
		return tea.Batch(status, m.stripLoadPages())
	}
	return tea.Batch(append(m.readerLoadAllCmds(), status)...)
}

// readerLoadAllCmds tops up page-mode fetches to readerLoadAllWorkers,
// current page first and then forward from it, wrapping to the start.
func (m *modelImpl) readerLoadAllCmds() []tea.Cmd {
	if !m.readerLoadAll || len(m.pages) == 0 || m.readerCols == 0 {
		return nil
	}
	if m.readerInFlight == nil {
		m.readerInFlight = make(map[int]bool)
		m.readerLoadFailed = make(map[int]bool)
	}
	var cmds []tea.Cmd
	for k := 0; k < len(m.pages) && len(m.readerInFlight) < readerLoadAllWorkers; k++ {
		i := (m.readerPage + k) % len(m.pages)
		if _, ok := m.readerRender[i]; ok || m.readerInFlight[i] || m.readerLoadFailed[i] {
			continue
		}
		m.readerInFlight[i] = true
		cmds = append(cmds, m.readerPageCmd(m.readerOpID, i, m.readerCols, m.readerRows, m.width, m.height))
	}
	return cmds
}

// readerLoadedCount reports how many pages of the chapter are ready in
// the active reader mode.
func (m *modelImpl) readerLoadedCount() int {
	if m.readerVertical {
		return len(m.strip)
	}
	return len(m.readerRender)
}

// readerLoadAllHint is the footer note while load all is on.
func (m *modelImpl) readerLoadAllHint() string {
	if !m.readerLoadAll {
		return ""
	}
	n := m.readerLoadedCount()
	if n >= len(m.pages) {
		return " · all pages loaded"
	}
	return fmt.Sprintf(" · loading all %d/%d", n, len(m.pages))
}
