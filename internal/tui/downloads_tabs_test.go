package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/provider"
	"kari/internal/service"
)

func downloadsTabsModel(t *testing.T) *modelImpl {
	t.Helper()
	m := mangaTestModel()
	m.activeView = viewDownloads
	m.mangaDLRoot = t.TempDir()
	savedChapterFixture(t, m.mangaDLRoot)
	m.doneDownloads = []DoneDownload{
		{Title: "Frieren — E01", Category: service.CategoryAnime},
		{Title: "Dune", Category: service.CategoryMovies},
		{Title: "Old file"},
	}
	return m
}

func TestDownloadsTabsFilterByCategory(t *testing.T) {
	m := downloadsTabsModel(t)
	data := m.collectDownloadsData(120, 30, m.currentAccent())
	if len(data.Done) != 4 || data.TabCounts[0] != 4 {
		t.Fatalf("All should list every download: %+v counts=%v", data.Done, data.TabCounts)
	}
	if data.TabCounts[1] != 1 || data.TabCounts[2] != 1 || data.TabCounts[3] != 1 {
		t.Fatalf("tab counts wrong: %v", data.TabCounts)
	}
	m.updateDownloads(runeKey("3"))
	data = m.collectDownloadsData(120, 30, m.currentAccent())
	if m.downloadsTab != 2 || len(data.Done) != 1 || data.Done[0].Title != "Kingdom" || data.Done[0].manga == nil {
		t.Fatalf("Manga tab should show the saved series: tab=%d %+v", m.downloadsTab, data.Done)
	}
	if !strings.Contains(data.Done[0].Size, "2 ch") {
		t.Fatalf("saved series should show its chapter count: %q", data.Done[0].Size)
	}
	m.updateDownloads(tea.KeyMsg{Type: tea.KeyTab})
	data = m.collectDownloadsData(120, 30, m.currentAccent())
	if m.downloadsTab != 3 || len(data.Done) != 1 || data.Done[0].Title != "Dune" {
		t.Fatalf("tab should move to Movies: tab=%d %+v", m.downloadsTab, data.Done)
	}
	view := RenderDownloadsScreen(data)
	if !strings.Contains(view, "[ 4 Movies 1 ]") || !strings.Contains(view, "3 Manga 1") {
		t.Fatalf("tab row missing:\n%s", view)
	}
}

func TestDownloadsMangaEnterOpensChaptersAndDelete(t *testing.T) {
	m := downloadsTabsModel(t)
	m.setDownloadsTab(2)
	m.updateDownloads(tea.KeyMsg{Type: tea.KeyEnter})
	if m.activeView != viewChapters || len(m.chapters) != 2 {
		t.Fatalf("enter should open the saved chapters: view=%s n=%d", m.activeView, len(m.chapters))
	}
	m.goBackOne()
	if m.activeView != viewDownloads {
		t.Fatalf("esc should return to downloads, got %s", m.activeView)
	}
	m.updateDownloads(runeKey("x"))
	m.updateDownloads(runeKey("x"))
	if _, err := os.Stat(filepath.Join(m.mangaDLRoot, "Kingdom")); !os.IsNotExist(err) {
		entries, _ := os.ReadDir(m.mangaDLRoot)
		if len(entries) != 0 {
			t.Fatalf("x x should delete the saved series, left %v", entries)
		}
	}
	if len(m.mangaSaved) != 0 {
		t.Fatalf("library should be empty after delete: %+v", m.mangaSaved)
	}
}

func TestDownloadsMangaQueueShownAndCancelled(t *testing.T) {
	m := downloadsTabsModel(t)
	job := mangaDLJob{series: provider.SearchResult{Title: "Berserk"}, chapter: provider.MangaChapter{Number: "5"}}
	m.mangaDLActive = &job
	m.mangaDLProg = &mangaDLProgress{}
	m.mangaDLProg.done.Store(3)
	m.mangaDLProg.total.Store(12)
	m.mangaDLQueue = []mangaDLJob{{series: job.series, chapter: provider.MangaChapter{Number: "6"}}}
	m.setDownloadsTab(2)
	data := m.collectDownloadsData(120, 30, m.currentAccent())
	if len(data.Active) != 2 || data.Active[0].Progress != 0.25 || !data.Active[1].Queued {
		t.Fatalf("manga saves should be listed: %+v", data.Active)
	}
	m.downloadsIndex = 1
	m.updateDownloads(runeKey("x"))
	m.updateDownloads(runeKey("x"))
	if len(m.mangaDLQueue) != 0 {
		t.Fatalf("x x should drop the queued chapter: %+v", m.mangaDLQueue)
	}
}

func TestChapterListDOpensMangaDownloads(t *testing.T) {
	m := mangaTestModel()
	m.appMode = provider.ModeManga
	m.activeView = viewChapters
	m.selectedSeries = &provider.SearchResult{Title: "Kingdom"}
	m.chapters = []provider.MangaChapter{{ID: "c1", Number: "1"}}
	m.chapterList.SetItems(m.chapterItems())
	m.updateChapters(runeKey("d"))
	if m.activeView != viewDownloads || downloadTabs[m.downloadsTab].Category != "manga" {
		t.Fatalf("d should open Downloads on the Manga tab: view=%s tab=%d", m.activeView, m.downloadsTab)
	}
}

func TestHomeKeyFromAnywhere(t *testing.T) {
	m := mangaTestModel()
	m.keys = defaultKeyMap()
	m.activeView = viewSearch
	m.pushView(viewChapters)
	m.pushView(viewReader)
	if _, handled := m.handleGlobalKeys(runeKey("H")); !handled || m.activeView != viewSearch || len(m.backStack) != 0 {
		t.Fatalf("H should go home: handled=%v view=%s stack=%v", handled, m.activeView, m.backStack)
	}
	m.queryInput = textinput.New()
	m.queryInput.Focus()
	if _, handled := m.handleGlobalKeys(runeKey("H")); handled {
		t.Fatal("H must type into the search box")
	}
	m.queryInput.Blur()
	if _, handled := m.handleGlobalKeys(runeKey("h")); !handled {
		t.Fatal("h should still open history")
	}
}
