package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
	"kari/internal/termimg"
)

// readerTestModel opens a three-page chapter (the first of two) in the
// reader with every page already rendered, so page turns need no I/O.
func readerTestModel() *modelImpl {
	return &modelImpl{
		activeView:    viewReader,
		keys:          defaultKeyMap(),
		width:         120,
		height:        40,
		imgProtocol:   termimg.ProtocolKitty,
		imagesEnabled: true,
		chapters:      []provider.MangaChapter{{ID: "c1"}, {ID: "c2"}},
		chapterIndex:  0,
		pages:         make([]provider.MangaPage, 3),
		readerCols:    120,
		readerRows:    38,
		readerRender:  map[int]string{0: "P0", 1: "P1", 2: "P2"},
	}
}

func pressKey(m *modelImpl, msg tea.KeyMsg) {
	m.Update(msg)
}

func TestReaderRTLFlipsHorizontalKeys(t *testing.T) {
	m := readerTestModel()
	m.readerRTL = true
	m.readerPage = 1

	pressKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.readerPage != 2 {
		t.Fatalf("RTL ← should turn forward to page 2, got %d", m.readerPage)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.readerPage != 1 {
		t.Fatalf("RTL → should turn back to page 1, got %d", m.readerPage)
	}
	// Space and ↓ read forward whatever the direction.
	pressKey(m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	if m.readerPage != 2 {
		t.Fatalf("space should turn forward in RTL, got %d", m.readerPage)
	}
}

func TestReaderLastPageArmsThenCrossesChapter(t *testing.T) {
	m := readerTestModel()
	m.readerPage = 2

	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.readerEdge != 1 || m.chapterIndex != 0 {
		t.Fatalf("first turn past the end must only arm: edge=%d chapter=%d", m.readerEdge, m.chapterIndex)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.chapterIndex != 1 {
		t.Fatalf("second turn past the end should open chapter 2, got index %d", m.chapterIndex)
	}
	if m.readerEdge != 0 {
		t.Errorf("crossing a chapter must disarm the edge, got %d", m.readerEdge)
	}
}

func TestReaderTurningBackDisarmsEdge(t *testing.T) {
	m := readerTestModel()
	m.readerPage = 2

	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	pressKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.readerEdge != 0 || m.readerPage != 1 {
		t.Fatalf("turning back should disarm and move to page 1: edge=%d page=%d", m.readerEdge, m.readerPage)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.chapterIndex != 0 || m.readerEdge != 1 {
		t.Fatalf("one turn to the end then one past it should only arm: chapter=%d edge=%d", m.chapterIndex, m.readerEdge)
	}
}

func TestReaderLastChapterDoesNotArm(t *testing.T) {
	m := readerTestModel()
	m.chapterIndex = 1
	m.readerPage = 2

	pressKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.readerEdge != 0 {
		t.Fatalf("no next chapter: edge must stay disarmed, got %d", m.readerEdge)
	}
	if m.statusText == "" {
		t.Error("expected a last-chapter notice")
	}
}

func TestReaderJumpToPage(t *testing.T) {
	m := readerTestModel()

	pressKey(m, runeKey("3"))
	if m.readerJump != "3" {
		t.Fatalf("digit should start a jump, got %q", m.readerJump)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.readerPage != 2 || m.readerJump != "" {
		t.Fatalf("enter should jump to page 3 (index 2): page=%d jump=%q", m.readerPage, m.readerJump)
	}

	pressKey(m, runeKey("9"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.readerPage != 2 {
		t.Errorf("out-of-range jump must not move, got page %d", m.readerPage)
	}
}

func TestReaderEscCancelsJumpWithoutLeaving(t *testing.T) {
	m := readerTestModel()
	pressKey(m, runeKey("2"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.readerJump != "" {
		t.Fatalf("esc should clear the pending jump, got %q", m.readerJump)
	}
	if m.activeView != viewReader {
		t.Fatalf("esc with a pending jump must stay in the reader, got %v", m.activeView)
	}
}

func TestReaderLeadingZeroIgnored(t *testing.T) {
	m := readerTestModel()
	pressKey(m, runeKey("0"))
	if m.readerJump != "" {
		t.Errorf("a leading zero should not start a jump, got %q", m.readerJump)
	}
}
