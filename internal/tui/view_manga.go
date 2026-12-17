package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// updateChapters handles keys on the chapter listing.
func (m *modelImpl) updateChapters(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "left" || keyMsg.String() == "right" {
			return m, nil
		}
		if !m.chapterList.SettingFilter() {
			if handled, cmd := m.handleListJump(keyMsg, m.chapterJumpFind, m.chapterList.Select); handled {
				return m, cmd
			}
			if n := len(m.chapterList.VisibleItems()); n > 0 {
				switch keyMsg.String() {
				case "up", "k":
					m.chapterList.Select(m.wrapIndex(m.chapterList.Index(), -1, n))
					return m, nil
				case "down", "j":
					m.chapterList.Select(m.wrapIndex(m.chapterList.Index(), 1, n))
					return m, nil
				}
			}
		}
		switch {
		case keyMsg.String() == "D" && !m.chapterList.SettingFilter():
			return m, m.queueMangaDownloads(m.selectedChapterIndex(), 1)
		case keyMsg.String() == "B" && !m.chapterList.SettingFilter():
			return m, m.queueMangaDownloads(m.selectedChapterIndex(), mangaDLBatch)
		case keyMsg.String() == "d" && !m.chapterList.SettingFilter():
			return m, m.openDownloads()
		case keyMsg.String() == "f" && !m.chapterList.SettingFilter():
			return m, m.toggleWatchlist(m.selectedSeries)
		case key.Matches(keyMsg, m.keys.Select):
			m.autoAdvance = 0
			m.fallbackTried = false
			return m.selectChapter(m.selectedChapterIndex())
		case key.Matches(keyMsg, m.keys.Top):
			if m.chapterList.SettingFilter() {
				break
			}
			m.chapterList.Select(0)
			return m, nil
		case key.Matches(keyMsg, m.keys.Bottom):
			if m.chapterList.SettingFilter() {
				break
			}
			if visible := m.chapterList.VisibleItems(); len(visible) > 0 {
				m.chapterList.Select(len(visible) - 1)
			}
			return m, nil
		case keyMsg.String() == "pgup" || keyMsg.String() == "pgdown" ||
			keyMsg.String() == "ctrl+u" || keyMsg.String() == "ctrl+d":
			step := m.pageStep()
			switch keyMsg.String() {
			case "ctrl+u", "ctrl+d":
				step = max(1, step/2)
			}
			delta := step
			if keyMsg.String() == "pgup" || keyMsg.String() == "ctrl+u" {
				delta = -delta
			}
			m.chapterList.Select(clampIndex(m.chapterList.Index()+delta, len(m.chapterList.Items())))
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.chapterList, cmd = m.chapterList.Update(msg)
	return m, cmd
}

// readerChromeRows reserves the reader's own header + footer rows above
// the page-image box.
const readerChromeRows = 2

// kittyReaderImageID is the stable Kitty slot for reader pages —
// distinct from the poster slots so cleanup targets exactly it.
const kittyReaderImageID uint32 = 3

// readerBGStyle paints header/footer rows opaque black, matching the
// page box so the whole reader ignores terminal transparency.
var readerBGStyle = lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Foreground(lipgloss.Color("#f2f4f8"))

// readerMutedStyle is the muted variant for reader chrome hints.
var readerMutedStyle = lipgloss.NewStyle().Background(lipgloss.Color("#000000")).Foreground(lipgloss.Color("#8d8d8d"))

// renderReaderFullscreen renders the reader at full terminal size,
// bypassing the app chrome so transparent terminal backgrounds never
// show around the page. Total output is exactly m.height lines.
func (m *modelImpl) renderReaderFullscreen() string {
	width := max(20, m.width)
	boxH := max(5, m.height-readerChromeRows)

	title := ""
	if m.selectedSeries != nil {
		title = m.selectedSeries.Title
	}
	chapter := ""
	if m.selectedChapter != nil {
		chapter = m.selectedChapter.DisplayLabel()
	}
	pageInfo := ""
	if len(m.pages) > 0 {
		pageInfo = fmt.Sprintf("Page %d/%d", m.readerPage+1, len(m.pages))
		if m.readerPageBookmarked() {
			pageInfo = "★ " + pageInfo
		}
	}

	header := padBG(readerBGStyle.Render(shorten(title+" · "+chapter, width)), width)
	footerText := fmt.Sprintf("%s%s · %s", pageInfo, m.readerLoadAllHint(), m.readerFooterHint())
	if m.showHelp {
		footerText = "? / esc close help"
	}
	if !m.showHelp {
		ready := false
		if m.readerVertical {
			ready = m.strip[m.readerPage] != nil
		} else {
			_, ready = m.readerRender[m.readerPage]
		}
		if m.loading && !ready {
			footerText += " · loading…"
		}
	}
	footer := padBG(readerMutedStyle.Render(shorten(footerText, width)), width)

	var page string
	if m.showHelp {
		// The reader bypasses the main view, so ? used to toggle a flag
		// that swallowed reader input without drawing anything. Render
		// the overlay in the page slot instead.
		page = fitReaderBlock(m.renderHelpOverlayContent(width, m.currentAccent()), width, boxH)
	} else if m.readerVertical && m.stripFrame != "" {
		page = m.stripFrame
	} else if m.readerVertical && !m.readerUnavailable {
		page = readerBGStyle.Render(lipgloss.Place(width, boxH, lipgloss.Center, lipgloss.Center, "Loading page…"))
	} else if rendered, ok := m.readerRender[m.readerPage]; ok {
		// A rendered current page stays on screen even while prefetch loads
		// ahead in the background. The old `&& !m.loading` guard hid it
		// behind "Loading page…", and since the Kitty placement then kept
		// showing the previous page's image, every prefetch read as stuck.
		page = rendered
	} else if m.readerUnavailable {
		page = readerBGStyle.Render(lipgloss.Place(width, boxH, lipgloss.Center, lipgloss.Center, "Page unavailable"))
	} else {
		page = readerBGStyle.Render(lipgloss.Place(width, boxH, lipgloss.Center, lipgloss.Center, "Loading page…"))
	}

	return strings.Join([]string{header, page, footer}, "\n")
}

// fitReaderBlock clamps a pre-rendered block (the help overlay) to the
// reader's page box and centers it. The reader promises exactly m.height
// lines, so an oversized block must be truncated rather than allowed to
// push the footer off screen.
func fitReaderBlock(block string, width, height int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Top, strings.Join(lines, "\n"))
}

// padBG pads a chrome row with black-background spaces to full width.
// lipgloss.Width measures visible cells, so escape-wrapped rows pad
// exactly to the edge.
func padBG(row string, width int) string {
	if gap := width - lipgloss.Width(row); gap > 0 {
		row += readerBGStyle.Render(strings.Repeat(" ", gap))
	}
	return row
}

// updateReader handles page-turning and chapter-stepping keys.
func (m *modelImpl) updateReader(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if keyMsg.String() == "0" && m.readerJump == "" {
		if m.readerVertical {
			return m, m.resetStrip100()
		}
		return m, m.zoomReader(0)
	}
	if handled, cmd := m.handleReaderJump(keyMsg); handled {
		return m, cmd
	}
	if keyMsg.String() == "v" {
		return m, m.toggleReaderVertical()
	}
	if keyMsg.String() == "a" {
		return m, m.toggleReaderLoadAll()
	}
	if keyMsg.String() == "b" {
		return m, m.toggleReaderBookmark()
	}
	if m.readerVertical {
		if handled, mdl, cmd := m.updateReaderStrip(keyMsg); handled {
			return mdl, cmd
		}
	}
	if handled, mdl, cmd := m.readerZoomKey(keyMsg.String()); handled {
		return mdl, cmd
	}
	switch {
	case keyMsg.String() == "r":
		m.readerRTL = !m.readerRTL
		m.saveSettings()
		if m.readerRTL {
			return m, m.setStatusTimed(statusInfo, "Right-to-left: ← turns to the next page")
		}
		return m, m.setStatusTimed(statusInfo, "Left-to-right: → turns to the next page")
	case key.Matches(keyMsg, m.keys.ReaderNextChapter), keyMsg.String() == "]":
		return m.stepReaderChapter(1)
	case key.Matches(keyMsg, m.keys.ReaderPrevChapter), keyMsg.String() == "[":
		return m.stepReaderChapter(-1)
	case key.Matches(keyMsg, m.keys.Top):
		return m, m.gotoReaderPage(0)
	case key.Matches(keyMsg, m.keys.Bottom):
		return m, m.gotoReaderPage(len(m.pages) - 1)
	}
	if step := m.readerStep(keyMsg); step != 0 {
		return m.turnReaderPage(step)
	}
	return m, nil
}

// readerStep maps a key to a page direction: +1 forward, -1 back, 0 for
// keys that do not turn pages. Only the horizontal keys follow the reading
// direction; space, ↓ and PgDn always read forward.
func (m *modelImpl) readerStep(keyMsg tea.KeyMsg) int {
	switch keyMsg.String() {
	case " ", "space", "down", "pgdown":
		return 1
	case "up", "pgup":
		return -1
	}
	step := 0
	switch {
	case key.Matches(keyMsg, m.keys.ReaderNext):
		step = 1
	case key.Matches(keyMsg, m.keys.ReaderPrev):
		step = -1
	}
	if m.readerRTL {
		step = -step
	}
	return step
}

// turnReaderPage moves one page in direction step. At either end of the
// chapter the first turn only arms readerEdge; a second turn the same way
// opens the neighbouring chapter, so reading flows on without n / p.
func (m *modelImpl) turnReaderPage(step int) (tea.Model, tea.Cmd) {
	if len(m.pages) == 0 {
		return m, nil
	}
	target := m.readerPage + step
	if target >= 0 && target < len(m.pages) {
		return m, m.gotoReaderPage(target)
	}
	if m.readerEdge == step {
		m.readerEdge = 0
		return m.stepReaderChapter(step)
	}
	next := m.chapterIndex + step
	if next < 0 || next >= len(m.chapters) {
		if step > 0 {
			return m, m.setStatusTimed(statusInfo, "Last chapter reached")
		}
		return m, m.setStatusTimed(statusInfo, "This is the first chapter")
	}
	m.readerEdge = step
	return m, nil
}

// handleReaderJump collects typed digits and jumps on Enter. Esc is
// handled in handleGlobalKeys, which runs first and would otherwise treat
// it as "leave the reader".
func (m *modelImpl) handleReaderJump(keyMsg tea.KeyMsg) (bool, tea.Cmd) {
	s := keyMsg.String()
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		if len(m.readerJump) < 4 && (m.readerJump != "" || s != "0") {
			m.readerJump += s
		}
		return true, nil
	}
	if m.readerJump == "" {
		return false, nil
	}
	switch s {
	case "enter":
		page, err := strconv.Atoi(m.readerJump)
		m.readerJump = ""
		if err != nil || page < 1 || page > len(m.pages) {
			return true, m.setStatusTimed(statusWarn, fmt.Sprintf("No page %d in this chapter", page))
		}
		return true, m.gotoReaderPage(page - 1)
	case "backspace":
		m.readerJump = m.readerJump[:len(m.readerJump)-1]
		return true, nil
	}
	return false, nil
}

// readerFooterHint describes the reader's current mode in the footer:
// a status message, a pending page jump, an armed chapter crossing, or the
// page keys.
func (m *modelImpl) readerFooterHint() string {
	switch {
	case m.statusText != "" && m.readerJump == "" && m.readerEdge == 0:
		// The reader bypasses the app chrome, so the status line would
		// otherwise never be seen here.
		return m.statusText
	case m.readerJump != "":
		return fmt.Sprintf("go to page %s_ · enter jump · esc cancel", m.readerJump)
	case m.readerEdge > 0:
		return fmt.Sprintf("end of chapter · %s again for next chapter", m.readerForwardKey())
	case m.readerEdge < 0:
		return fmt.Sprintf("start of chapter · %s again for previous chapter", m.readerBackKey())
	}
	if m.readerVertical {
		if m.readerEdge > 0 {
			return "end of chapter · scroll down again for next chapter"
		}
		if m.readerEdge < 0 {
			return "start of chapter · scroll up again for previous chapter"
		}
		return "scroll/↑↓ read · [ ] chapter · b bookmark · v page mode · ? more · esc back"
	}
	direction := "LTR"
	if m.readerRTL {
		direction = "RTL"
	}
	return fmt.Sprintf("%s/%s pages · [ ] chapters · b bookmark · r %s · v vertical · ? more · esc back", m.readerBackKey(), m.readerForwardKey(), direction)
}

// readerForwardKey and readerBackKey name the arrow that turns forward /
// back under the current reading direction.
func (m *modelImpl) readerForwardKey() string {
	if m.readerRTL {
		return "←"
	}
	return "→"
}

func (m *modelImpl) readerBackKey() string {
	if m.readerRTL {
		return "→"
	}
	return "←"
}
