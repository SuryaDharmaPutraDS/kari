package tui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
	"kari/internal/termimg"
)

func stripTestImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	return img
}

// stripTestModel opens a three-page chapter (the first of two) in the
// vertical reader with every page prepared, so scrolling needs no I/O.
// Block art keeps frames synchronous.
func stripTestModel(t *testing.T) *modelImpl {
	t.Helper()
	m := &modelImpl{
		activeView:     viewReader,
		keys:           defaultKeyMap(),
		width:          100,
		height:         32,
		imgProtocol:    termimg.ProtocolSextants,
		imagesEnabled:  true,
		readerVertical: true,
		chapters:       []provider.MangaChapter{{ID: "c1"}, {ID: "c2"}},
		pages:          make([]provider.MangaPage, 3),
		readerRender:   map[int]string{},
	}
	m.stripEnsureGeometry()
	for i := range m.pages {
		p, err := termimg.PrepareStripPage(stripTestImage(400, 600), m.imgProtocol, m.stripCols, m.width, m.height)
		if err != nil {
			t.Fatal(err)
		}
		m.strip[i] = p
	}
	m.stripGotoPage(0)
	return m
}

func TestStripFrameFillsReaderBox(t *testing.T) {
	m := stripTestModel(t)
	_, boxH := m.readerDims()
	if m.stripFrame == "" {
		t.Fatal("expected a composed frame")
	}
	if got := strings.Count(m.stripFrame, "\n") + 1; got != boxH {
		t.Fatalf("frame has %d lines, want %d", got, boxH)
	}
	out := m.renderReaderFullscreen()
	if got := strings.Count(out, "\n") + 1; got != m.height {
		t.Fatalf("reader has %d lines, want %d", got, m.height)
	}
}

func TestStripScrollsDownAcrossPages(t *testing.T) {
	m := stripTestModel(t)
	rows := m.strip[0].Rows
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.stripAnchor != 0 || m.stripRow == 0 {
		t.Fatalf("↓ should scroll inside page 1: anchor=%d row=%d", m.stripAnchor, m.stripRow)
	}
	for i := 0; i < 50 && m.stripAnchor == 0; i++ {
		pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.stripAnchor != 1 {
		t.Fatalf("scrolling past %d rows should reach page 2, anchor=%d", rows, m.stripAnchor)
	}
	if m.readerPage < 1 {
		t.Errorf("readerPage should follow the scroll, got %d", m.readerPage)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.stripAnchor != 0 {
		t.Fatalf("↑ should scroll back into page 1, anchor=%d", m.stripAnchor)
	}
}

func TestStripMouseWheelScrolls(t *testing.T) {
	m := stripTestModel(t)
	msg := FilterScrollInput(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if msg == nil {
		t.Fatal("wheel event was dropped")
	}
	m.Update(msg)
	if m.stripRow == 0 {
		t.Fatal("wheel down should scroll the vertical reader")
	}
}

func TestStripEndNeedsPauseToCrossChapter(t *testing.T) {
	m := stripTestModel(t)
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	if !m.stripAtBottom() {
		t.Fatal("G should reach the end of the chapter")
	}
	if m.readerPage != 2 {
		t.Fatalf("at the end the last page is current, got %d", m.readerPage)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.readerEdge != 1 || m.chapterIndex != 0 {
		t.Fatalf("first scroll past the end must only arm: edge=%d chapter=%d", m.readerEdge, m.chapterIndex)
	}
	// Continuous scrolling (wheel momentum) must not cross.
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.chapterIndex != 0 {
		t.Fatal("uninterrupted scrolling crossed into the next chapter")
	}
	m.stripLastScroll = time.Now().Add(-time.Second)
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.chapterIndex != 1 {
		t.Fatalf("a scroll after a pause should open chapter 2, got %d", m.chapterIndex)
	}
}

func TestStripToggleKeepsPage(t *testing.T) {
	m := readerTestModel()
	m.readerPage = 1
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if !m.readerVertical {
		t.Fatal("v should switch to vertical mode")
	}
	if m.stripAnchor != 1 {
		t.Fatalf("vertical mode should open at the current page, anchor=%d", m.stripAnchor)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if m.readerVertical {
		t.Fatal("v again should return to page mode")
	}
}

func TestStripKittyFrameUsesSlots(t *testing.T) {
	p, err := termimg.PrepareStripPage(stripTestImage(400, 600), termimg.ProtocolKitty, 40, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	segs := []stripSeg{
		{page: 0, r0: p.Rows - 5, r1: p.Rows, ready: p},
		{page: 1, r0: 0, r1: 10, ready: p},
		{page: 2, r0: 0, r1: 5, label: "Loading page 3…"},
	}
	frame := composeStripFrame(segs, termimg.ProtocolKitty, 60, 0, 0)
	if got := strings.Count(frame, "\n") + 1; got != 20 {
		t.Fatalf("frame has %d lines, want 20", got)
	}
	for _, id := range []string{"i=70", "i=71"} {
		if !strings.Contains(frame, id) {
			t.Errorf("frame should place slot %s", id)
		}
	}
	if !strings.Contains(frame, "Loading page 3") {
		t.Error("frame should show the loading placeholder")
	}
}

func TestStripZoomChangesWidth(t *testing.T) {
	m := stripTestModel(t)
	before := m.stripCols
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-")})
	if m.stripCols >= before || m.stripScale != 90 {
		t.Fatalf("- should narrow pages: cols %d -> %d, scale %d", before, m.stripCols, m.stripScale)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("+")})
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("+")})
	if m.stripCols <= before {
		t.Fatalf("+ should widen pages: %d -> %d", before, m.stripCols)
	}
}
