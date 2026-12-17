package tui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/history"
	"kari/internal/provider"
)

func TestEpisodeArrowsWrapAndWheelClamps(t *testing.T) {
	m := episodesTestModel()
	seasonEps, _ := m.currentSeasonEpisodes()
	last := len(seasonEps) - 1
	m.seasonEpisodeIndex = 0
	m.updateEpisodes(tea.KeyMsg{Type: tea.KeyUp})
	if m.seasonEpisodeIndex != last {
		t.Fatalf("↑ on the first episode should wrap to the last, got %d", m.seasonEpisodeIndex)
	}
	m.updateEpisodes(tea.KeyMsg{Type: tea.KeyDown})
	if m.seasonEpisodeIndex != 0 {
		t.Fatalf("↓ on the last episode should wrap to the first, got %d", m.seasonEpisodeIndex)
	}
	if msg := FilterScrollInput(m, tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress}); msg != nil {
		m.Update(msg)
	}
	if m.seasonEpisodeIndex != 0 {
		t.Fatalf("wheel up at the top must not wrap, got %d", m.seasonEpisodeIndex)
	}
}

func TestEpisodeNumberJump(t *testing.T) {
	m := episodesTestModel()
	m.episodeResults = make([]provider.Episode, 40)
	for i := range m.episodeResults {
		m.episodeResults[i] = provider.Episode{Season: 1, Episode: i + 1}
	}
	m.currentSeasonEpisodes()
	m.updateEpisodes(runeKey("3"))
	m.updateEpisodes(runeKey("0"))
	if m.seasonEpisodeIndex != 29 || m.listJump != "30" {
		t.Fatalf("typing 30 should land on episode 30, idx=%d jump=%q", m.seasonEpisodeIndex, m.listJump)
	}
	m.updateEpisodes(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.seasonEpisodeIndex != 2 {
		t.Fatalf("backspace to 3 should land on episode 3, got %d", m.seasonEpisodeIndex)
	}
	m.handleGlobalKeys(tea.KeyMsg{Type: tea.KeyEsc})
	if m.listJump != "" {
		t.Fatal("esc should cancel the jump")
	}
}

func TestChapterArrowsWrapAndNumberJump(t *testing.T) {
	m := mangaTestModel()
	m.activeView = viewChapters
	m.selectedSeries = &provider.SearchResult{Title: "Nisekoi"}
	for _, n := range []string{"1", "2", "3", "224", "229"} {
		m.chapters = append(m.chapters, provider.MangaChapter{ID: "c" + n, Number: n})
	}
	m.chapterList.SetItems(chaptersToItems(m.chapters, history.Entry{}))
	m.chapterList.Select(0)
	m.updateChapters(tea.KeyMsg{Type: tea.KeyUp})
	if got := m.chapterList.Index(); got != 4 {
		t.Fatalf("↑ on chapter 1 should wrap to the latest, got row %d", got)
	}
	m.updateChapters(tea.KeyMsg{Type: tea.KeyDown})
	if got := m.chapterList.Index(); got != 0 {
		t.Fatalf("↓ on the last chapter should wrap to chapter 1, got row %d", got)
	}
	for _, d := range "224" {
		m.updateChapters(runeKey(string(d)))
	}
	if got := m.chapters[m.selectedChapterIndex()].Number; got != "224" {
		t.Fatalf("typing 224 should select chapter 224, got %s (%s)", got, fmt.Sprint(m.listJump))
	}
}

func TestChapterDownloadKeyThroughUpdate(t *testing.T) {
	m := mangaTestModel()
	m.mangaDLRoot = t.TempDir()
	m.activeView = viewChapters
	m.selectedSeries = &provider.SearchResult{Title: "Nisekoi"}
	m.chapters = []provider.MangaChapter{{ID: "c1", Number: "1"}}
	m.chapterList.SetItems(chaptersToItems(m.chapters, history.Entry{}))
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("D")})
	if m.mangaDLActive == nil {
		t.Fatal("D through the full key path should start saving the chapter")
	}
}
