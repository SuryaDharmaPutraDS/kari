package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Episode and chapter lists wrap around with the arrow keys (↑ on the
// first row jumps to the last, ↓ on the last back to the first) and
// accept a typed number to jump straight to that episode or chapter.
// Mouse-wheel scrolling never wraps; see FilterScrollInput.

// listJumpMax bounds typed jump digits.
const listJumpMax = 5

// wrapIndex steps idx by delta inside n rows, wrapping at both ends
// unless the input came from the mouse wheel.
func (m *modelImpl) wrapIndex(idx, delta, n int) int {
	if n <= 0 {
		return 0
	}
	next := idx + delta
	if next < 0 {
		if m.lastInputWheel {
			return 0
		}
		return n - 1
	}
	if next >= n {
		if m.lastInputWheel {
			return n - 1
		}
		return 0
	}
	return next
}

// handleListJump collects digits typed on the episode or chapter list and
// moves the cursor to the first row with that number as you type.
// Backspace edits the number; Esc (see handleGlobalKeys) and Enter clear
// it, Enter then opening the row as usual.
func (m *modelImpl) handleListJump(keyMsg tea.KeyMsg, find func(n string) (int, bool), move func(int)) (bool, tea.Cmd) {
	s := keyMsg.String()
	if len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		if len(m.listJump) < listJumpMax && (m.listJump != "" || s != "0") {
			m.listJump += s
		}
		return true, m.applyListJump(find, move)
	}
	if m.listJump == "" {
		return false, nil
	}
	switch s {
	case "backspace":
		m.listJump = m.listJump[:len(m.listJump)-1]
		if m.listJump == "" {
			m.clearStatus()
			return true, nil
		}
		return true, m.applyListJump(find, move)
	case "enter":
		m.listJump = ""
		m.clearStatus()
		return false, nil
	}
	// Any other key ends the jump and keeps its normal meaning.
	m.listJump = ""
	return false, nil
}

func (m *modelImpl) applyListJump(find func(n string) (int, bool), move func(int)) tea.Cmd {
	noun := "episode"
	if m.activeView == viewChapters {
		noun = "chapter"
	}
	if idx, ok := find(m.listJump); ok {
		move(idx)
		m.setStatus(statusInfo, fmt.Sprintf("Go to %s %s_ · enter open · esc cancel", noun, m.listJump))
		return nil
	}
	m.setStatus(statusWarn, fmt.Sprintf("No %s %s_ · keep typing or backspace", noun, m.listJump))
	return nil
}

// numberMatches reports whether a row's number equals the typed one,
// ignoring leading zeros and trailing ".0".
func numberMatches(rowNumber, typed string) bool {
	rowNumber = strings.TrimSpace(rowNumber)
	if rowNumber == "" {
		return false
	}
	if rowNumber == typed {
		return true
	}
	a, err1 := strconv.ParseFloat(rowNumber, 64)
	b, err2 := strconv.ParseFloat(typed, 64)
	return err1 == nil && err2 == nil && a == b
}

// episodeJumpFind locates an episode number in the season on screen,
// returning its row in the season list.
func (m *modelImpl) episodeJumpFind(n string) (int, bool) {
	seasonEps, _ := m.currentSeasonEpisodes()
	for i, ep := range seasonEps {
		if numberMatches(strconv.Itoa(ep.Episode), n) {
			return i, true
		}
	}
	// Providers without per-episode numbers: fall back to position.
	if k, err := strconv.Atoi(n); err == nil && k >= 1 && k <= len(seasonEps) {
		allZero := true
		for _, ep := range seasonEps {
			if ep.Episode != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			return k - 1, true
		}
	}
	return 0, false
}

// chapterJumpFind locates a chapter number among the visible list rows.
func (m *modelImpl) chapterJumpFind(n string) (int, bool) {
	for i, it := range m.chapterList.VisibleItems() {
		row, ok := it.(rowItem)
		if !ok || row.index < 0 || row.index >= len(m.chapters) {
			continue
		}
		if numberMatches(m.chapters[row.index].Number, n) {
			return i, true
		}
	}
	return 0, false
}
