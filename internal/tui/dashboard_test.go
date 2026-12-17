package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"kari/internal/calendar"
	"kari/internal/history"
	"kari/internal/library"
	"kari/internal/model"
	"kari/internal/provider"
)

// dashboardTestModel is an anime-mode Home screen backed by real (temp)
// history and library stores.
func dashboardTestModel(t *testing.T) *modelImpl {
	t.Helper()
	dir := t.TempDir()
	hist, err := history.NewStore(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatalf("history store: %v", err)
	}
	t.Cleanup(hist.Close)
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	ti := textinput.New()
	ti.Blur()
	return &modelImpl{
		appCtx:       context.Background(),
		activeView:   viewSearch,
		appMode:      provider.ModeAnime,
		queryInput:   ti,
		keys:         defaultKeyMap(),
		historyStore: hist,
		library:      lib,
		dashIndex:    -1,
		width:        120,
		height:       40,
	}
}

func TestDashboardSectionsPerMode(t *testing.T) {
	m := dashboardTestModel(t)
	_ = m.historyStore.Upsert(history.Entry{
		Key:   history.EntryKey{Title: "Frieren", Mode: "anime", MediaType: "anime", Season: 1, Episode: 5},
		Title: "Frieren", Mode: "anime", MediaType: "anime", Season: 1, Episode: 5,
		PositionSecs: 600, DurationSecs: 1440, WatchedAt: time.Now(),
	})
	_, _ = m.library.Toggle(library.Item{Title: "Dandadan", Mode: "anime"})
	_, _ = m.library.Toggle(library.Item{Title: "Dune", Mode: "movies"})
	_ = m.library.AddRecent("anime", "shikimori")

	sections := m.dashboardSections()
	var titles []string
	for _, s := range sections {
		titles = append(titles, s.Title)
	}
	if strings.Join(titles, ",") != "Continue watching,Watchlist,Recent searches" {
		t.Fatalf("sections = %v", titles)
	}
	for _, item := range dashboardFlat(sections) {
		if item.Title == "Dune" {
			t.Error("a movies watchlist title leaked into the anime dashboard")
		}
	}
}

func TestDashboardEmptyKeepsPlainHome(t *testing.T) {
	m := dashboardTestModel(t)
	out := RenderSearchScreen(m.collectSearchData(100, 30, ResolveAccent(model.KindAnime, "Auto")))
	if out != "› search anime…" {
		t.Fatalf("empty dashboard should render the input alone, got:\n%s", out)
	}
}

func TestDashboardDownFromEmptyInputEntersList(t *testing.T) {
	m := dashboardTestModel(t)
	_ = m.library.AddRecent("anime", "frieren")
	m.queryInput.Focus()

	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.queryInput.Focused() || m.dashIndex != 0 {
		t.Fatalf("↓ on an empty box should select the first row: focused=%v index=%d", m.queryInput.Focused(), m.dashIndex)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if !m.queryInput.Focused() || m.dashIndex != -1 {
		t.Fatalf("↑ on the first row should return to the search box: focused=%v index=%d", m.queryInput.Focused(), m.dashIndex)
	}
}

func TestDashboardEnterOnRecentRunsSearch(t *testing.T) {
	m := dashboardTestModel(t)
	_ = m.library.AddRecent("anime", "shikimori")
	m.dashIndex = 0

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.searchQuery != "shikimori" || !m.loading {
		t.Fatalf("enter on a recent search should start that search: query=%q loading=%v", m.searchQuery, m.loading)
	}
}

func TestDashboardEnterWithoutSelectionKeepsOldBehavior(t *testing.T) {
	m := dashboardTestModel(t)
	_ = m.library.AddRecent("anime", "shikimori")

	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.queryInput.Focused() || m.loading {
		t.Fatal("enter with no dashboard row chosen should still focus the search box")
	}
}

func TestDashboardDeleteRemovesSavedTitle(t *testing.T) {
	m := dashboardTestModel(t)
	_, _ = m.library.Toggle(library.Item{Title: "Dandadan", Mode: "anime"})
	m.dashIndex = 0

	m.Update(tea.KeyMsg{Type: tea.KeyDelete})
	if m.library.Saved("anime", "Dandadan") {
		t.Fatal("del should remove the highlighted watchlist title")
	}
	if m.dashIndex != -1 {
		t.Errorf("cursor should clamp after the list emptied, got %d", m.dashIndex)
	}
}

func TestWatchlistToggleFromResults(t *testing.T) {
	m := dashboardTestModel(t)
	m.seriesResults = []provider.SearchResult{{Title: "Shikimori's Not Just a Cutie", ID: "130298", Year: "2022"}}
	m.seriesList = list.New(seriesToItems(m.seriesResults), list.NewDefaultDelegate(), 80, 16)

	m.Update(runeKey("f"))
	saved := m.library.Watchlist("anime")
	if len(saved) != 1 || saved[0].AniListID != 130298 || saved[0].Year != "2022" {
		t.Fatalf("f should save the selected result with its AniList id, got %+v", saved)
	}
	m.Update(runeKey("f"))
	if m.library.Saved("anime", "Shikimori's Not Just a Cutie") {
		t.Fatal("a second f should unsave")
	}
}

func TestRecentSearchOnlyWhenFound(t *testing.T) {
	m := dashboardTestModel(t)
	m.recordRecentSearch("typo", 0)
	m.recordRecentSearch("frieren", 3)
	if got := m.library.Recent("anime"); len(got) != 1 || got[0] != "frieren" {
		t.Fatalf("recent = %v, want only the query that found results", got)
	}
}

func TestDashboardAiringShowsFollowedFirst(t *testing.T) {
	m := dashboardTestModel(t)
	now := time.Now()
	m.dashAiring = []calendar.ReleaseItem{
		{Release: calendar.Release{Title: "Other", Mode: provider.ModeAnime, AiringAt: now.Add(-time.Hour)}},
		{Release: calendar.Release{Title: "Followed", Mode: provider.ModeAnime, AiringAt: now.Add(time.Hour), Episode: 6}, InHistory: true, Status: calendar.StatusNewToday},
		{Release: calendar.Release{Title: "A TV show", Mode: provider.ModeTV, AiringAt: now}},
	}
	items := m.dashAiringItems(provider.ModeAnime)
	if len(items) != 2 || items[0].Title != "Followed" {
		t.Fatalf("airing = %+v, want the followed show first and no TV rows", items)
	}
	if !strings.Contains(items[0].Detail, "new for you") || !strings.Contains(items[0].Detail, "Ep 6") {
		t.Errorf("detail = %q", items[0].Detail)
	}
	if m.dashAiringItems(provider.ModeMovies) != nil {
		t.Error("movies mode has no schedule")
	}
}

func TestDashboardRenderFitsWidthAndHeight(t *testing.T) {
	m := dashboardTestModel(t)
	for i := range 8 {
		_, _ = m.library.Toggle(library.Item{Title: strings.Repeat("Very long saved title ", 4) + string(rune('A'+i)), Mode: "anime", Year: "2024"})
		_ = m.library.AddRecent("anime", strings.Repeat("query ", 10)+string(rune('a'+i)))
	}
	m.dashIndex = 2
	for _, size := range []struct{ w, h int }{{60, 12}, {100, 30}, {40, 6}} {
		out := RenderSearchScreen(m.collectSearchData(size.w, size.h, ResolveAccent(model.KindAnime, "Auto")))
		lines := strings.Split(out, "\n")
		if len(lines) > size.h {
			t.Errorf("%dx%d: %d lines exceed height", size.w, size.h, len(lines))
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > size.w {
				t.Errorf("%dx%d: line %d is %d wide: %q", size.w, size.h, i, w, line)
			}
		}
	}
}
