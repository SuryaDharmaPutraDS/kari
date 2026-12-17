package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
)

func TestReaderBookmarkShowsOnDashboard(t *testing.T) {
	m := dashboardTestModel(t)
	m.chapterList = mangaTestModel().chapterList
	m.activeView = viewReader
	m.readerRender = map[int]string{}
	m.selectedSeries = &provider.SearchResult{Title: "Nisekoi", Provider: "weebcentral", ID: "abc"}
	m.chapters = []provider.MangaChapter{{ID: "c12", Number: "12"}}
	m.selectedChapter = &m.chapters[0]
	m.pages = make([]provider.MangaPage, 20)
	m.readerPage = 6

	m.updateReader(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if !m.readerPageBookmarked() {
		t.Fatal("b should bookmark the current page")
	}
	if !strings.Contains(m.renderReaderFullscreen(), "★ Page 7/20") {
		t.Error("reader footer should mark the bookmarked page")
	}

	m.activeView = viewSearch
	m.appMode = provider.ModeManga
	var bm *DashItem
	for _, s := range m.dashboardSections() {
		if s.Title == "Bookmarks" {
			bm = &s.Items[0]
		}
	}
	if bm == nil || bm.Title != "Nisekoi" || !strings.Contains(bm.Detail, "ch 12 · page 7/20") {
		t.Fatalf("bookmark row = %+v", bm)
	}
	m.activateDashItem(*bm)
	if m.activeView != viewChapters || m.pendingMangaResume == nil || m.pendingMangaResume.page != 7 || m.pendingMangaResume.number != "12" {
		t.Fatalf("opening a bookmark should resume ch 12 page 7, got view=%s resume=%+v", m.activeView, m.pendingMangaResume)
	}

	m.removeDashItem(*bm)
	if len(m.library.Bookmarks()) != 0 {
		t.Fatal("del on the dashboard should remove the bookmark")
	}
}
