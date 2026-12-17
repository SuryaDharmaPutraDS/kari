package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/history"
	"kari/internal/mangadl"
	"kari/internal/provider"
)

// mangaDLBatch is how many chapters B queues from the selected one.
const mangaDLBatch = 10

// mangaDLTimeout bounds saving one chapter.
const mangaDLTimeout = 10 * time.Minute

// mangaDLJob is one chapter waiting to be saved for offline reading.
type mangaDLJob struct {
	series  provider.SearchResult
	chapter provider.MangaChapter
}

// mangaDLDoneMsg reports one saved (or failed) chapter.
type mangaDLDoneMsg struct {
	job  mangaDLJob
	path string
	err  error
}

// mangaDLRoot is where chapters are saved: <download dir>/manga.
func mangaDLRoot(downloadDir string) string {
	if strings.TrimSpace(downloadDir) == "" {
		return ""
	}
	return filepath.Join(downloadDir, "manga")
}

// offlineChapterPrefix marks chapters listed from saved archives.
const offlineChapterPrefix = "offline:"

// queueMangaDownloads adds chapters [from, from+count) of the listing to
// the save queue, skipping ones already saved or queued.
func (m *modelImpl) queueMangaDownloads(from, count int) tea.Cmd {
	if m.selectedSeries == nil || from < 0 || from >= len(m.chapters) {
		return nil
	}
	if m.mangaDLRoot == "" {
		return m.setStatusTimed(statusWarn, "No download folder configured")
	}
	saved, _ := mangadl.Lookup(m.mangaDLRoot, m.selectedSeries.Title)
	added := 0
	for i := from; i < min(len(m.chapters), from+count); i++ {
		ch := m.chapters[i]
		if _, ok := saved.Find(ch.Number); ok || m.mangaDLQueued(ch) {
			continue
		}
		m.mangaDLQueue = append(m.mangaDLQueue, mangaDLJob{series: *m.selectedSeries, chapter: ch})
		added++
	}
	if added == 0 {
		return m.setStatusTimed(statusInfo, "Already downloaded")
	}
	cmd := m.startNextMangaDL()
	return tea.Batch(cmd, m.setStatusTimed(statusInfo, m.mangaDLStatus()))
}

func (m *modelImpl) mangaDLQueued(ch provider.MangaChapter) bool {
	same := func(j mangaDLJob) bool {
		return strings.EqualFold(j.series.Title, m.selectedSeries.Title) && j.chapter.Number == ch.Number
	}
	if m.mangaDLActive != nil && same(*m.mangaDLActive) {
		return true
	}
	for _, j := range m.mangaDLQueue {
		if same(j) {
			return true
		}
	}
	return false
}

func (m *modelImpl) mangaDLStatus() string {
	if m.mangaDLActive == nil {
		return ""
	}
	s := fmt.Sprintf("⤓ Saving %s %s", m.mangaDLActive.series.Title, m.mangaDLActive.chapter.DisplayLabel())
	if n := len(m.mangaDLQueue); n > 0 {
		s += fmt.Sprintf(" · %d more queued", n)
	}
	return s
}

// startNextMangaDL starts the next queued save unless one is running.
func (m *modelImpl) startNextMangaDL() tea.Cmd {
	if m.mangaDLActive != nil || len(m.mangaDLQueue) == 0 {
		return nil
	}
	job := m.mangaDLQueue[0]
	m.mangaDLQueue = m.mangaDLQueue[1:]
	m.mangaDLActive = &job
	root, svc, client := m.mangaDLRoot, m.mangaService, m.mangaClient
	parent := m.appCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, mangaDLTimeout)
	m.mangaDLCancel = cancel
	prog := &mangaDLProgress{}
	m.mangaDLProg = prog
	return tea.Batch(m.mangaDLTick(), func() tea.Msg {
		defer cancel()
		if svc == nil || client == nil {
			return mangaDLDoneMsg{job: job, err: context.Canceled}
		}
		pages, err := svc.FetchPages(ctx, job.chapter)
		if err != nil {
			return mangaDLDoneMsg{job: job, err: err}
		}
		prog.total.Store(int32(len(pages)))
		path, err := mangadl.Save(ctx, root, job.series, job.chapter, pages, client.FetchBytes, func(done, total int) {
			prog.done.Store(int32(done))
			prog.total.Store(int32(total))
		})
		return mangaDLDoneMsg{job: job, path: path, err: err}
	})
}

func (m *modelImpl) onMangaDLDone(msg mangaDLDoneMsg) (tea.Model, tea.Cmd) {
	m.mangaDLActive = nil
	m.mangaDLProg = nil
	m.mangaDLCancel = nil
	m.refreshMangaLibrary()
	var status tea.Cmd
	label := msg.job.series.Title + " " + msg.job.chapter.DisplayLabel()
	if msg.err != nil && mangaDLCancelled(msg.err) && m.appCtx != nil && m.appCtx.Err() == nil {
		status = m.setStatusTimed(statusInfo, "Cancelled saving "+label)
	} else if msg.err != nil {
		tuiLog.Warn("manga chapter save failed", "title", msg.job.series.Title, "chapter", msg.job.chapter.Number, "err", msg.err)
		status = m.setStatusTimed(statusError, fmt.Sprintf("Could not save %s: %v", label, msg.err))
	} else if len(m.mangaDLQueue) == 0 {
		status = m.setStatusTimed(statusSuccess, "⤓ Saved "+label+" for offline reading")
	}
	if m.activeView == viewChapters && m.selectedSeries != nil && strings.EqualFold(m.selectedSeries.Title, msg.job.series.Title) {
		idx := m.chapterList.Index()
		m.chapterList.SetItems(m.chapterItems())
		m.chapterList.Select(idx)
	}
	next := m.startNextMangaDL()
	if next != nil {
		status = m.setStatusTimed(statusInfo, m.mangaDLStatus())
	}
	return m, tea.Batch(status, next)
}

// refreshMangaLibrary re-reads the saved-manga index for the dashboard.
func (m *modelImpl) refreshMangaLibrary() {
	if m.mangaDLRoot == "" {
		return
	}
	lib, err := mangadl.Library(m.mangaDLRoot)
	if err != nil {
		tuiLog.Debug("saved manga unavailable", "err", err)
	}
	m.mangaSaved = lib
}

// chapterItems renders the chapter listing with reading progress and a
// ⤓ mark on chapters saved for offline reading.
func (m *modelImpl) chapterItems() []list.Item {
	items := chaptersToItems(m.chapters, m.mangaResumeEntry())
	if m.selectedSeries == nil || m.mangaDLRoot == "" {
		return items
	}
	saved, ok := mangadl.Lookup(m.mangaDLRoot, m.selectedSeries.Title)
	if !ok {
		return items
	}
	for i, it := range items {
		row, isRow := it.(rowItem)
		if !isRow || row.index >= len(m.chapters) {
			continue
		}
		if _, ok := saved.Find(m.chapters[row.index].Number); ok {
			row.title += "  ⤓"
			items[i] = row
		}
	}
	return items
}

// savedChapters converts a saved series into a chapter listing that
// reads entirely from its archives.
func savedChapters(s mangadl.Series) []provider.MangaChapter {
	out := make([]provider.MangaChapter, 0, len(s.Chapters))
	for _, c := range s.Chapters {
		out = append(out, provider.MangaChapter{
			ID:       offlineChapterPrefix + c.File,
			Provider: s.Provider,
			Number:   c.Number,
			Volume:   c.Volume,
			Title:    c.Title,
		})
	}
	return out
}

// savedPages returns the archive pages for a chapter of series when it
// was saved, so reading needs no network.
func savedPages(root, seriesTitle string, chapter provider.MangaChapter) ([]provider.MangaPage, bool) {
	if root == "" || seriesTitle == "" {
		return nil, false
	}
	s, ok := mangadl.Lookup(root, seriesTitle)
	if !ok {
		return nil, false
	}
	c, ok := s.Find(chapter.Number)
	if !ok {
		return nil, false
	}
	pages, err := mangadl.Pages(s.Path(c))
	if err != nil {
		tuiLog.Warn("saved chapter unreadable", "file", s.Path(c), "err", err)
		return nil, false
	}
	return pages, true
}

// openSavedSeries opens a saved series' chapter list straight from disk.
func (m *modelImpl) openSavedSeries(s mangadl.Series) (tea.Model, tea.Cmd) {
	series := provider.SearchResult{Title: s.Title, Provider: s.Provider, ID: s.ID, MediaType: s.MediaType, AniListID: s.AniListID}
	m.selectedSeries = &series
	m.chapters = savedChapters(s)
	m.selectedChapter = nil
	m.chapterIndex = 0
	m.autoAdvance = 0
	m.fallbackTried = false
	m.pages = nil
	m.clearReader()
	m.pushView(viewChapters)
	m.chapterList.SetItems(m.chapterItems())
	m.chapterList.Select(0)
	if entry := m.mangaResumeEntry(); entry.Title != "" {
		if idx, ok := mangaChapterIndex(m.chapters, mangaEntryChapter(entry)); ok {
			m.chapterList.Select(idx)
		}
	}
	return m, m.setStatusTimed(statusInfo, fmt.Sprintf("Offline: %d saved chapters", len(m.chapters)))
}

// offlineChaptersFallback swaps in saved chapters when the online
// listing failed, so downloaded manga stays readable without internet.
func (m *modelImpl) offlineChaptersFallback() bool {
	if m.selectedSeries == nil || m.mangaDLRoot == "" {
		return false
	}
	s, ok := mangadl.Lookup(m.mangaDLRoot, m.selectedSeries.Title)
	if !ok {
		return false
	}
	m.chapters = savedChapters(s)
	m.chapterList.SetItems(m.chapterItems())
	m.chapterList.Select(0)
	return true
}

// mangaHistoryEntryFor finds the reading record for a saved series.
func (m *modelImpl) mangaHistoryEntryFor(title string) history.Entry {
	if m.historyStore == nil {
		return history.Entry{}
	}
	var latest history.Entry
	for _, e := range m.historyStore.All() {
		if e.Mode == string(provider.ModeManga) && strings.EqualFold(e.Title, title) && e.WatchedAt.After(latest.WatchedAt) {
			latest = e
		}
	}
	return latest
}

// dashSavedMax caps the dashboard's offline section.
const dashSavedMax = 4

// dashSavedItems lists saved manga on the Manga dashboard, most recently
// saved first.
func (m *modelImpl) dashSavedItems(mode provider.ContentType) []DashItem {
	if mode != provider.ModeManga {
		return nil
	}
	if !m.mangaSavedLoaded {
		m.mangaSavedLoaded = true
		m.refreshMangaLibrary()
	}
	var items []DashItem
	for _, s := range m.mangaSaved {
		first, last := s.Chapters[0].Number, s.Chapters[len(s.Chapters)-1].Number
		detail := fmt.Sprintf("%d chapters · ch %s", len(s.Chapters), first)
		if last != first {
			detail += "–" + last
		}
		items = append(items, DashItem{Kind: dashSaved, Title: s.Title, Detail: detail, offline: s})
		if len(items) == dashSavedMax {
			break
		}
	}
	return items
}
