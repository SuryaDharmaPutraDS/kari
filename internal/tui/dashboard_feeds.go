package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/calendar"
	"kari/internal/history"
	"kari/internal/provider"
)

const (
	// mangaUpdateTitles bounds how many recently read series are checked
	// for new chapters; each check is a search plus a chapter listing.
	mangaUpdateTitles  = 6
	mangaUpdateWorkers = 3
	mangaUpdateTimeout = 60 * time.Second
	dashNewChaptersMax = 4
	dashDiscoverMax    = 5
	discoverTimeout    = 20 * time.Second
)

// mangaUpdate is a series you read that has chapters past your saved one.
type mangaUpdate struct {
	entry    history.Entry
	series   provider.SearchResult
	chapters []provider.MangaChapter
	first    int // index of the first new chapter
	newCount int
	latest   string
}

type mangaUpdatesMsg struct{ updates []mangaUpdate }

// discoverItem is a popular-now title shown on the dashboard.
type discoverItem = calendar.DiscoverItem

type discoverMsg struct {
	mode  provider.ContentType
	lists []calendar.DiscoverList
}

// syncDashboardFeeds starts the quiet dashboard fetches for the mode on
// screen, each once per session.
func (m *modelImpl) syncDashboardFeeds() tea.Cmd {
	var cmds []tea.Cmd
	if m.appMode == provider.ModeManga && !m.mangaUpdatesStarted {
		m.mangaUpdatesStarted = true
		cmds = append(cmds, m.mangaUpdatesCmd())
	}
	if m.discoverStarted == nil {
		m.discoverStarted = make(map[provider.ContentType]bool)
	}
	if !m.discoverStarted[m.appMode] && m.calendarClient != nil {
		m.discoverStarted[m.appMode] = true
		cmds = append(cmds, m.discoverCmd(m.appMode))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *modelImpl) discoverCmd(mode provider.ContentType) tea.Cmd {
	client := m.calendarClient
	parent := m.appCtx
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, discoverTimeout)
		defer cancel()
		lists, err := client.Discover(ctx, mode, time.Now())
		if err != nil {
			tuiLog.Debug("discover unavailable", "mode", mode, "err", err)
		}
		return discoverMsg{mode: mode, lists: lists}
	}
}

func (m *modelImpl) onDiscover(msg discoverMsg) {
	if m.discover == nil {
		m.discover = make(map[provider.ContentType][]calendar.DiscoverList)
	}
	m.discover[msg.mode] = msg.lists
}

func (m *modelImpl) dashDiscoverSections(mode provider.ContentType) []DashSection {
	var out []DashSection
	for _, list := range m.discover[mode] {
		var items []DashItem
		for _, it := range list.Items {
			items = append(items, DashItem{Kind: dashDiscover, Title: it.Title, Detail: discoverDetail(it), pick: it})
			if len(items) == dashDiscoverMax {
				break
			}
		}
		if len(items) > 0 {
			out = append(out, DashSection{Title: list.Title, Items: items})
		}
	}
	return out
}

func discoverDetail(it calendar.DiscoverItem) string {
	var parts []string
	if it.Year > 0 {
		parts = append(parts, fmt.Sprint(it.Year))
	}
	if it.Format != "" {
		parts = append(parts, strings.ReplaceAll(it.Format, "_", " "))
	}
	if it.Score > 0 {
		parts = append(parts, fmt.Sprintf("★ %.1f", it.Score))
	}
	return strings.Join(parts, " · ")
}

// recentMangaEntries returns the latest reading record of each manga
// series, most recently read first.
func recentMangaEntries(entries []history.Entry, limit int) []history.Entry {
	latest := make(map[string]history.Entry)
	for _, e := range entries {
		if e.Mode != string(provider.ModeManga) || strings.TrimSpace(mangaEntryChapter(e)) == "" {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(e.Title))
		if cur, ok := latest[k]; !ok || e.WatchedAt.After(cur.WatchedAt) {
			latest[k] = e
		}
	}
	out := make([]history.Entry, 0, len(latest))
	for _, e := range latest {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WatchedAt.After(out[j].WatchedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// newChapters finds the chapters numbered past saved: the first one's
// index in chapters, how many there are, and the highest number.
func newChapters(chapters []provider.MangaChapter, saved string) (first, count int, latest string) {
	first = -1
	best := saved
	for i, ch := range chapters {
		cmp, ok := compareChapterNumbers(ch.Number, saved)
		if !ok || cmp <= 0 {
			continue
		}
		count++
		if first < 0 {
			first = i
		} else if c, ok := compareChapterNumbers(ch.Number, chapters[first].Number); ok && c < 0 {
			first = i
		}
		if c, ok := compareChapterNumbers(ch.Number, best); ok && c > 0 {
			best = ch.Number
		}
	}
	return first, count, strings.TrimSpace(best)
}

// mangaUpdatesCmd checks recently read series for new chapters in the
// background: search by title, pick the matching result, list chapters.
func (m *modelImpl) mangaUpdatesCmd() tea.Cmd {
	if m.historyStore == nil || m.mediaService == nil || m.mangaService == nil {
		return nil
	}
	entries := recentMangaEntries(m.historyStore.All(), mangaUpdateTitles)
	if len(entries) == 0 {
		return nil
	}
	media, svc := m.mediaService, m.mangaService
	parent := m.appCtx
	if parent == nil {
		parent = context.Background()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, mangaUpdateTimeout)
		defer cancel()
		var (
			mu      sync.Mutex
			wg      sync.WaitGroup
			updates []mangaUpdate
		)
		sem := make(chan struct{}, mangaUpdateWorkers)
		for _, entry := range entries {
			wg.Add(1)
			go func(entry history.Entry) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				results, _, _, err := media.Search(ctx, provider.ModeManga, entry.Title)
				if err != nil || len(results) == 0 {
					return
				}
				series := bestHistorySeriesMatch(results, entry)
				chapters, err := svc.FetchChapters(ctx, series)
				if err != nil {
					return
				}
				first, count, latest := newChapters(chapters, mangaEntryChapter(entry))
				if count == 0 {
					return
				}
				mu.Lock()
				updates = append(updates, mangaUpdate{entry: entry, series: series, chapters: chapters, first: first, newCount: count, latest: latest})
				mu.Unlock()
			}(entry)
		}
		wg.Wait()
		sort.Slice(updates, func(i, j int) bool { return updates[i].entry.WatchedAt.After(updates[j].entry.WatchedAt) })
		return mangaUpdatesMsg{updates: updates}
	}
}

func (m *modelImpl) onMangaUpdates(msg mangaUpdatesMsg) { m.mangaUpdates = msg.updates }

func (m *modelImpl) dashNewChapterItems(mode provider.ContentType) []DashItem {
	if mode != provider.ModeManga {
		return nil
	}
	var items []DashItem
	for _, u := range m.mangaUpdates {
		detail := fmt.Sprintf("%d new", u.newCount)
		if u.newCount == 1 {
			detail = "1 new"
		}
		detail += fmt.Sprintf(" · read ch %s · up to ch %s", mangaEntryChapter(u.entry), u.latest)
		items = append(items, DashItem{Kind: dashNewChapters, Title: u.entry.Title, Detail: detail, update: u})
		if len(items) == dashNewChaptersMax {
			break
		}
	}
	return items
}

// openMangaUpdate opens the series' chapter list with the first new
// chapter selected, reusing the listing fetched by the check.
func (m *modelImpl) openMangaUpdate(u mangaUpdate) (tea.Model, tea.Cmd) {
	series := u.series
	m.selectedSeries = &series
	m.chapters = u.chapters
	m.selectedChapter = nil
	m.chapterIndex = 0
	m.autoAdvance = 0
	m.fallbackTried = false
	m.pages = nil
	m.clearReader()
	m.pushView(viewChapters)
	m.chapterList.SetItems(m.chapterItems())
	m.chapterList.Select(0)
	for i, it := range m.chapterList.Items() {
		if row, ok := it.(rowItem); ok && row.index == u.first {
			m.chapterList.Select(i)
			break
		}
	}
	return m, m.setStatusTimed(statusInfo, fmt.Sprintf("%d new chapters · enter to read", u.newCount))
}
