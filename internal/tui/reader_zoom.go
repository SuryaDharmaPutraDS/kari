package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// Page-mode zoom limits, in percent of the page fitted to the screen.
const (
	readerZoomMin  = 40
	readerZoomMax  = 300
	readerZoomStep = 10
)

// pageZoomed records how a rendered page fits the screen when zoomed.
type pageZoomed struct {
	cropped bool    // part of the page is off screen; ↑/↓ pan it
	visible float64 // share of the page height on screen
}

func (m *modelImpl) readerZoomPct() int {
	if m.readerZoom <= 0 {
		return 100
	}
	return min(readerZoomMax, max(readerZoomMin, m.readerZoom))
}

// noteReaderRender remembers the pan and fit a cached page was made at.
func (m *modelImpl) noteReaderRender(msg readerPageMsg) {
	if m.readerRenderPan == nil {
		m.readerRenderPan = make(map[int]float64)
		m.readerRenderView = make(map[int]pageZoomed)
	}
	m.readerRenderPan[msg.index] = msg.pan
	m.readerRenderView[msg.index] = msg.view
}

// dropStalePan forgets a cached page rendered at another pan than the
// one about to show, so it is rendered again at the right band.
func (m *modelImpl) dropStalePan(idx int) {
	if pan, ok := m.readerRenderPan[idx]; ok && pan != m.readerPanY {
		delete(m.readerRender, idx)
	}
}

// zoomReader sets the page-mode zoom (dir +1/-1, or 0 to reset) and
// re-renders the current page from its top.
func (m *modelImpl) zoomReader(dir int) tea.Cmd {
	pct := 100
	if dir != 0 {
		pct = min(readerZoomMax, max(readerZoomMin, m.readerZoomPct()+dir*readerZoomStep))
	}
	if pct == m.readerZoomPct() {
		return m.setStatusTimed(statusInfo, fmt.Sprintf("Zoom %d%%", pct))
	}
	m.readerZoom = pct
	m.saveSettings()
	m.readerRenderPan = nil
	m.readerRenderView = nil
	status := m.setStatusTimed(statusInfo, fmt.Sprintf("Zoom %d%%", pct))
	return tea.Batch(status, m.gotoReaderPageAt(m.readerPage, 0))
}

// readerZoomKey handles +, -, 0 and panning in page mode. It reports
// false for keys it leaves to the normal page-turn handling.
func (m *modelImpl) readerZoomKey(s string) (bool, tea.Model, tea.Cmd) {
	switch s {
	case "+", "=":
		return true, m, m.zoomReader(1)
	case "-", "_":
		return true, m, m.zoomReader(-1)
	case "0":
		return true, m, m.zoomReader(0)
	}
	view, ok := m.readerRenderView[m.readerPage]
	if !ok || !view.cropped || m.readerZoomPct() <= 100 {
		return false, m, nil
	}
	step := 0.0
	switch s {
	case "down", "j", " ", "space", "pgdown":
		step = 1
	case "up", "k", "pgup":
		step = -1
	default:
		return false, m, nil
	}
	if (step > 0 && m.readerPanY >= 1) || (step < 0 && m.readerPanY <= 0) {
		// At the page's edge: turn the page, entering the next one from
		// its top and the previous one from its bottom.
		target := m.readerPage + int(step)
		if target < 0 || target >= len(m.pages) {
			mdl, cmd := m.turnReaderPage(int(step))
			return true, mdl, cmd
		}
		pan := 0.0
		if step < 0 {
			pan = 1
		}
		return true, m, m.gotoReaderPageAt(target, pan)
	}
	// Half a screen per press, as a share of the scrollable range.
	v := min(0.95, max(0.05, view.visible))
	delta := 0.5 * v / (1 - v)
	if s == " " || s == "space" || s == "pgdown" || s == "pgup" {
		delta *= 2
	}
	pan := min(1, max(0, m.readerPanY+step*delta))
	m.readerPanY = pan
	m.readerInFlight[m.readerPage] = true
	return true, m, m.readerPageCmd(m.readerOpID, m.readerPage, m.readerCols, m.readerRows, m.width, m.height)
}

// resetStrip100 puts the vertical reader back at 100% page width.
func (m *modelImpl) resetStrip100() tea.Cmd {
	if m.stripScalePct() == 100 {
		return m.setStatusTimed(statusInfo, "Page width 100%")
	}
	before := m.stripColsFor()
	m.stripScale = 100
	m.saveSettings()
	status := m.setStatusTimed(statusInfo, "Page width 100%")
	if m.stripColsFor() == before {
		return status
	}
	return tea.Batch(status, m.stripGotoPage(m.readerPage))
}
