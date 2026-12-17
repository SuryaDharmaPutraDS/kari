package tui

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/calendar"
	"kari/internal/history"
	"kari/internal/mangadl"
	"kari/internal/provider"
)

func savedChapterFixture(t *testing.T, root string) {
	t.Helper()
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	fetch := func(context.Context, provider.MangaPage) ([]byte, error) { return b.Bytes(), nil }
	for _, n := range []string{"1", "2"} {
		if _, err := mangadl.Save(context.Background(), root, provider.SearchResult{Title: "Kingdom", Provider: "weebcentral"},
			provider.MangaChapter{Number: n}, make([]provider.MangaPage, 3), fetch, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSavedChaptersMarkedAndReadOffline(t *testing.T) {
	m := mangaTestModel()
	m.mangaDLRoot = t.TempDir()
	savedChapterFixture(t, m.mangaDLRoot)
	m.selectedSeries = &provider.SearchResult{Title: "Kingdom", Provider: "weebcentral"}
	m.chapters = []provider.MangaChapter{{ID: "c1", Number: "1"}, {ID: "c3", Number: "3"}}
	items := m.chapterItems()
	if !strings.Contains(items[0].(rowItem).title, "⤓") || strings.Contains(items[1].(rowItem).title, "⤓") {
		t.Fatalf("saved marker wrong: %q / %q", items[0].(rowItem).title, items[1].(rowItem).title)
	}
	msg := m.pagesCmd(7, m.chapters[0])().(pagesDoneMsg)
	if msg.err != nil || len(msg.pages) != 3 || !mangadl.IsSavedPage(msg.pages[0].URL) {
		t.Fatalf("saved chapter should read from archive: %+v", msg)
	}
}

func TestDashboardOpensSavedSeries(t *testing.T) {
	m := dashboardTestModel(t)
	m.appMode = provider.ModeManga
	m.mangaDLRoot = t.TempDir()
	m.chapterList = mangaTestModel().chapterList
	savedChapterFixture(t, m.mangaDLRoot)
	var saved *DashItem
	for _, s := range m.dashboardSections() {
		if s.Title == "Downloaded (offline)" {
			saved = &s.Items[0]
		}
	}
	if saved == nil || saved.Title != "Kingdom" || !strings.Contains(saved.Detail, "2 chapters") {
		t.Fatalf("offline section missing: %+v", saved)
	}
	m.activateDashItem(*saved)
	if m.activeView != viewChapters || len(m.chapters) != 2 || !strings.HasPrefix(m.chapters[0].ID, offlineChapterPrefix) {
		t.Fatalf("saved series should open offline chapters: view=%s chapters=%+v", m.activeView, m.chapters)
	}
}

func TestChapterDownloadKeysQueue(t *testing.T) {
	m := mangaTestModel()
	m.mangaDLRoot = t.TempDir()
	m.activeView = viewChapters
	m.selectedSeries = &provider.SearchResult{Title: "Kingdom"}
	m.chapters = make([]provider.MangaChapter, 15)
	for i := range m.chapters {
		m.chapters[i] = provider.MangaChapter{ID: "c", Number: strings.Repeat("1", 1) + string(rune('a'+i))}
	}
	m.chapterList.SetItems(m.chapterItems())
	m.updateChapters(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("B")})
	if m.mangaDLActive == nil || len(m.mangaDLQueue) != mangaDLBatch-1 {
		t.Fatalf("B should queue %d chapters, active=%v queued=%d", mangaDLBatch, m.mangaDLActive != nil, len(m.mangaDLQueue))
	}
	m.updateChapters(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("D")})
	if len(m.mangaDLQueue) != mangaDLBatch-1 {
		t.Fatalf("D on an already queued chapter must not queue it twice, queued=%d", len(m.mangaDLQueue))
	}
}

func TestNewChaptersCount(t *testing.T) {
	chapters := []provider.MangaChapter{{Number: "1130"}, {Number: "1129"}, {Number: "1128.5"}, {Number: "1128"}, {Number: "extra"}}
	first, count, latest := newChapters(chapters, "1128")
	if count != 3 || latest != "1130" || chapters[first].Number != "1128.5" {
		t.Fatalf("first=%d count=%d latest=%s", first, count, latest)
	}
	if _, c, _ := newChapters(chapters, "1130"); c != 0 {
		t.Fatalf("caught up should have 0 new, got %d", c)
	}
}

func TestRecentMangaEntriesLatestPerSeries(t *testing.T) {
	now := time.Now()
	entries := []history.Entry{
		{Title: "A", Mode: "manga", MangaChapter: "3", WatchedAt: now.Add(-time.Hour)},
		{Title: "A", Mode: "manga", MangaChapter: "5", WatchedAt: now},
		{Title: "B", Mode: "manga", MangaChapter: "1", WatchedAt: now.Add(-2 * time.Hour)},
		{Title: "C", Mode: "anime", Episode: 1, WatchedAt: now},
	}
	got := recentMangaEntries(entries, 6)
	if len(got) != 2 || got[0].Title != "A" || got[0].MangaChapter != "5" {
		t.Fatalf("got %+v", got)
	}
}

func TestDashboardShowsUpdatesAndDiscover(t *testing.T) {
	m := dashboardTestModel(t)
	m.appMode = provider.ModeManga
	m.chapterList = mangaTestModel().chapterList
	m.mangaUpdates = []mangaUpdate{{
		entry:    history.Entry{Title: "One Piece", MangaChapter: "1127"},
		series:   provider.SearchResult{Title: "One Piece"},
		chapters: []provider.MangaChapter{{Number: "1129"}, {Number: "1128"}, {Number: "1127"}},
		first:    1, newCount: 2, latest: "1129",
	}}
	m.onDiscover(discoverMsg{mode: provider.ModeManga, lists: []calendar.DiscoverList{{Title: "Trending manga", Items: []calendar.DiscoverItem{{Title: "Sakamoto Days", Score: 8.2}}}}})
	var titles []string
	var update DashItem
	for _, s := range m.dashboardSections() {
		titles = append(titles, s.Title)
		if s.Title == "New chapters" {
			update = s.Items[0]
		}
	}
	joined := strings.Join(titles, "|")
	if !strings.Contains(joined, "New chapters") || !strings.Contains(joined, "Trending manga") {
		t.Fatalf("sections = %v", titles)
	}
	if !strings.Contains(update.Detail, "2 new") || !strings.Contains(update.Detail, "up to ch 1129") {
		t.Errorf("detail = %q", update.Detail)
	}
	m.activateDashItem(update)
	if m.activeView != viewChapters || m.selectedChapterIndex() != 1 {
		t.Fatalf("update should open chapters on the first new one, view=%s idx=%d", m.activeView, m.selectedChapterIndex())
	}
}
