package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
	"kari/internal/termimg"
)

func zoomReaderModel() *modelImpl {
	m := &modelImpl{
		activeView:    viewReader,
		keys:          defaultKeyMap(),
		width:         120,
		height:        40,
		imgProtocol:   termimg.ProtocolKitty,
		imagesEnabled: true,
		chapters:      []provider.MangaChapter{{ID: "c1"}},
		pages:         make([]provider.MangaPage, 5),
		readerRender:  map[int]string{},
	}
	m.gotoReaderPage(1)
	return m
}

// land delivers the current page's render as the renderer would.
func land(m *modelImpl, cropped bool) {
	m.onReaderPage(readerPageMsg{index: m.readerPage, cols: m.readerCols, rows: m.readerRows, render: "P",
		opID: m.readerOpID, zoom: m.readerZoomPct(), pan: m.readerPanY, view: pageZoomed{cropped: cropped, visible: 0.5}})
}

func TestReaderPageModeZoomAndReset(t *testing.T) {
	m := zoomReaderModel()
	pressKey(m, runeKey("+"))
	pressKey(m, runeKey("+"))
	if m.readerZoomPct() != 120 || len(m.readerRender) != 0 {
		t.Fatalf("+ should zoom and drop old renders: zoom=%d renders=%d", m.readerZoomPct(), len(m.readerRender))
	}
	pressKey(m, runeKey("0"))
	if m.readerZoomPct() != 100 || m.readerJump != "" {
		t.Fatalf("0 should reset zoom, not start a page jump: zoom=%d jump=%q", m.readerZoomPct(), m.readerJump)
	}
	pressKey(m, runeKey("-"))
	if m.readerZoomPct() != 90 {
		t.Fatalf("- should zoom out: %d", m.readerZoomPct())
	}
}

func TestReaderZoomedPagePansThenTurns(t *testing.T) {
	m := zoomReaderModel()
	m.readerZoom = 200
	m.gotoReaderPageAt(1, 0)
	land(m, true)
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.readerPage != 1 || m.readerPanY != 0.5 {
		t.Fatalf("↓ should scroll within the page: page=%d pan=%v", m.readerPage, m.readerPanY)
	}
	land(m, true)
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	land(m, true)
	if m.readerPanY != 1 {
		t.Fatalf("pan should reach the bottom: %v", m.readerPanY)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.readerPage != 2 || m.readerPanY != 0 {
		t.Fatalf("↓ at the bottom should open the next page at its top: page=%d pan=%v", m.readerPage, m.readerPanY)
	}
	land(m, true)
	pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.readerPage != 1 || m.readerPanY != 1 {
		t.Fatalf("↑ at the top should open the previous page at its bottom: page=%d pan=%v", m.readerPage, m.readerPanY)
	}
	// Page 2 was prefetched at its top; entering it from below must
	// render its bottom band instead of reusing that.
	m.readerPanY = 1
	m.readerRenderPan[2] = 0
	m.readerRender[2] = "top"
	m.gotoReaderPageAt(2, 1)
	if _, cached := m.readerRender[2]; cached {
		t.Fatal("a page cached at another pan must re-render")
	}
}
