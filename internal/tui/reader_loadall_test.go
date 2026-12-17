package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
	"kari/internal/termimg"
)

func TestReaderLoadAllPageMode(t *testing.T) {
	m := &modelImpl{
		activeView:    viewReader,
		keys:          defaultKeyMap(),
		width:         120,
		height:        40,
		imgProtocol:   termimg.ProtocolKitty,
		imagesEnabled: true,
		chapters:      []provider.MangaChapter{{ID: "c1"}},
		pages:         make([]provider.MangaPage, 10),
		readerRender:  map[int]string{},
	}
	m.gotoReaderPage(0)
	if len(m.readerInFlight) != readerPrefetch+1 {
		t.Fatalf("default window should fetch %d pages, got %d", readerPrefetch+1, len(m.readerInFlight))
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if !m.readerLoadAll {
		t.Fatal("a should turn load all on")
	}
	if len(m.readerInFlight) != readerLoadAllWorkers {
		t.Fatalf("load all should keep %d fetches in flight, got %d", readerLoadAllWorkers, len(m.readerInFlight))
	}
	// Each finished page starts the next missing one until all are done.
	for i := 0; i < len(m.pages); i++ {
		var idx = -1
		for k := range m.readerInFlight {
			idx = k
			break
		}
		if idx < 0 {
			break
		}
		m.onReaderPage(readerPageMsg{chapter: 0, index: idx, cols: m.readerCols, rows: m.readerRows, render: "P", opID: m.readerOpID})
	}
	for len(m.readerInFlight) > 0 {
		for k := range m.readerInFlight {
			m.onReaderPage(readerPageMsg{chapter: 0, index: k, cols: m.readerCols, rows: m.readerRows, render: "P", opID: m.readerOpID})
			break
		}
	}
	if len(m.readerRender) != len(m.pages) {
		t.Fatalf("load all should render every page, got %d/%d", len(m.readerRender), len(m.pages))
	}
	if got := m.readerLoadAllHint(); got != " · all pages loaded" {
		t.Errorf("hint = %q", got)
	}
}

func TestReaderLoadAllVerticalKeepsPages(t *testing.T) {
	m := stripTestModel(t)
	m.pages = make([]provider.MangaPage, 12)
	m.stripLoading = map[int]bool{}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if len(m.stripLoading) < readerLoadAllWorkers-1 {
		t.Fatalf("load all should fetch more pages at once, in flight %d", len(m.stripLoading))
	}
	// Far pages must not be evicted while load all is on.
	m.strip[11] = m.strip[0]
	m.stripLoadPages()
	if m.strip[11] == nil {
		t.Fatal("load all must keep pages far from the viewport")
	}
}
