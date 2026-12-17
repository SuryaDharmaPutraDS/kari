package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/history"
	"kari/internal/library"
	"kari/internal/provider"
)

// dashBookmarksMax caps the dashboard's bookmark section.
const dashBookmarksMax = 5

// currentBookmark describes the reader's current page as a bookmark.
func (m *modelImpl) currentBookmark() (library.Bookmark, bool) {
	if m.selectedSeries == nil || m.selectedChapter == nil || len(m.pages) == 0 {
		return library.Bookmark{}, false
	}
	s := m.selectedSeries
	return library.Bookmark{
		Title: s.Title, Provider: s.Provider, SeriesID: s.ID, MediaType: s.MediaType, AniListID: s.AniListID,
		Chapter: strings.TrimSpace(m.selectedChapter.Number), Page: m.readerPage + 1, Pages: len(m.pages),
	}, true
}

// toggleReaderBookmark bookmarks (or un-bookmarks) the page on screen.
func (m *modelImpl) toggleReaderBookmark() tea.Cmd {
	b, ok := m.currentBookmark()
	if !ok {
		return nil
	}
	if m.library == nil {
		return m.setStatusTimed(statusWarn, "Bookmarks unavailable (library.json could not be opened)")
	}
	on, err := m.library.ToggleBookmark(b)
	if err != nil {
		return m.setStatusTimed(statusError, "Could not save bookmark: "+err.Error())
	}
	if on {
		return m.setStatusTimed(statusSuccess, fmt.Sprintf("★ Bookmarked ch %s page %d", b.Chapter, b.Page))
	}
	return m.setStatusTimed(statusInfo, fmt.Sprintf("Bookmark removed (ch %s page %d)", b.Chapter, b.Page))
}

// readerPageBookmarked reports whether the page on screen is bookmarked.
func (m *modelImpl) readerPageBookmarked() bool {
	b, ok := m.currentBookmark()
	return ok && m.library.HasBookmark(b.Title, b.Chapter, b.Page)
}

func (m *modelImpl) dashBookmarkItems(mode provider.ContentType) []DashItem {
	if mode != provider.ModeManga {
		return nil
	}
	var items []DashItem
	for _, b := range m.library.Bookmarks() {
		detail := fmt.Sprintf("ch %s · page %d", b.Chapter, b.Page)
		if b.Pages > 0 {
			detail += fmt.Sprintf("/%d", b.Pages)
		}
		detail += " · " + relativeTime(b.AddedAt)
		items = append(items, DashItem{Kind: dashBookmark, Title: b.Title, Detail: detail, bookmark: b})
		if len(items) == dashBookmarksMax {
			break
		}
	}
	return items
}

// openBookmark opens the bookmarked chapter straight at its page.
func (m *modelImpl) openBookmark(b library.Bookmark) (tea.Model, tea.Cmd) {
	if b.Provider == "" {
		m.queryInput.SetValue(b.Title)
		return m.startSearchFromInput()
	}
	if !m.guardLoad() {
		return m, nil
	}
	series := provider.SearchResult{Title: b.Title, Provider: b.Provider, ID: b.SeriesID, MediaType: b.MediaType, AniListID: b.AniListID}
	entry := history.Entry{Title: b.Title, EpisodeTitle: b.Chapter, PositionSecs: float64(b.Page)}
	return m.resumeMangaSeries(entry, series)
}
