package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"kari/internal/calendar"
	"kari/internal/history"
	"kari/internal/library"
	"kari/internal/mangadl"
	"kari/internal/provider"
)

// Per-section row caps keep the dashboard to one screen on a typical
// 40-row terminal; each list stays complete in its own screen (History,
// Calendar) for anything beyond.
const (
	dashContinueMax  = 4
	dashAiringMax    = 4
	dashWatchlistMax = 5
	dashRecentMax    = 5
)

// dashKind says what activating a dashboard row does.
type dashKind int

const (
	dashContinue dashKind = iota
	dashAiring
	dashWatchlist
	dashRecent
	dashSaved
	dashNewChapters
	dashDiscover
	dashBookmark
)

// DashItem is one selectable Home dashboard row. Only the field matching
// Kind is set besides Title and Detail.
type DashItem struct {
	Kind     dashKind
	Title    string
	Detail   string
	group    history.Group
	release  calendar.ReleaseItem
	saved    library.Item
	offline  mangadl.Series
	update   mangaUpdate
	pick     discoverItem
	bookmark library.Bookmark
}

// DashSection is a titled run of dashboard rows.
type DashSection struct {
	Title string
	Items []DashItem
}

// dashAiringMsg carries the quietly fetched weekly schedule for the
// dashboard's "Airing today" section. Errors are dropped: the section
// simply stays hidden.
type dashAiringMsg struct {
	schedule calendar.WeeklySchedule
	ok       bool
}

// dashboardSections builds the Home dashboard for the active mode, in
// display order. Sections with nothing to show are omitted.
func (m *modelImpl) dashboardSections() []DashSection {
	mode := m.appMode
	var sections []DashSection

	if items := m.dashContinueItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Continue watching", Items: items})
		if mode == provider.ModeManga {
			sections[len(sections)-1].Title = "Continue reading"
		}
	}
	if items := m.dashNewChapterItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "New chapters", Items: items})
	}
	if items := m.dashAiringItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Airing today", Items: items})
	}
	if items := m.dashBookmarkItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Bookmarks", Items: items})
	}
	if items := m.dashSavedItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Downloaded (offline)", Items: items})
	}
	if items := m.dashWatchlistItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Watchlist", Items: items})
	}
	if items := m.dashRecentItems(mode); len(items) > 0 {
		sections = append(sections, DashSection{Title: "Recent searches", Items: items})
	}
	sections = append(sections, m.dashDiscoverSections(mode)...)
	return sections
}

func (m *modelImpl) dashContinueItems(mode provider.ContentType) []DashItem {
	if m.historyStore == nil {
		return nil
	}
	continued, _ := splitHistoryGroups(history.BuildGroups(m.historyStore.All()))
	sort.SliceStable(continued, func(i, j int) bool {
		return continued[i].LastPlayed.WatchedAt.After(continued[j].LastPlayed.WatchedAt)
	})
	var items []DashItem
	for _, group := range continued {
		if historyModeForGroup(group) != mode {
			continue
		}
		items = append(items, DashItem{
			Kind:   dashContinue,
			Title:  group.Title,
			Detail: historyRowStatus(group, false),
			group:  group,
		})
		if len(items) == dashContinueMax {
			break
		}
	}
	return items
}

func (m *modelImpl) dashAiringItems(mode provider.ContentType) []DashItem {
	if mode != provider.ModeAnime && mode != provider.ModeTV {
		return nil
	}
	var releases []calendar.ReleaseItem
	for _, r := range m.dashAiring {
		if r.Release.Mode == mode {
			releases = append(releases, r)
		}
	}
	// Shows the viewer follows first, then by air time.
	sort.SliceStable(releases, func(i, j int) bool {
		if releases[i].InHistory != releases[j].InHistory {
			return releases[i].InHistory
		}
		return releases[i].Release.AiringAt.Before(releases[j].Release.AiringAt)
	})
	var items []DashItem
	for _, r := range releases {
		items = append(items, DashItem{
			Kind:    dashAiring,
			Title:   r.Release.Title,
			Detail:  airingDetail(r, time.Now()),
			release: r,
		})
		if len(items) == dashAiringMax {
			break
		}
	}
	return items
}

// airingDetail summarizes a release row: episode, air time, and whether
// the viewer is following it.
func airingDetail(r calendar.ReleaseItem, now time.Time) string {
	parts := []string{}
	if r.Release.Episode > 0 {
		parts = append(parts, fmt.Sprintf("Ep %d", r.Release.Episode))
	}
	at := r.Release.AiringAt.Local()
	if at.After(now) {
		parts = append(parts, "airs "+at.Format("15:04"))
	} else {
		parts = append(parts, "aired "+at.Format("15:04"))
	}
	switch r.Status {
	case calendar.StatusNewToday:
		parts = append(parts, "new for you")
	case calendar.StatusBehind:
		parts = append(parts, fmt.Sprintf("%d behind", max(1, r.UnwatchedCount)))
	}
	return strings.Join(parts, " · ")
}

func (m *modelImpl) dashWatchlistItems(mode provider.ContentType) []DashItem {
	var items []DashItem
	for _, saved := range m.library.Watchlist(string(mode)) {
		detail := "saved " + relativeTime(saved.AddedAt)
		if saved.Year != "" {
			detail = saved.Year + " · " + detail
		}
		items = append(items, DashItem{Kind: dashWatchlist, Title: saved.Title, Detail: detail, saved: saved})
		if len(items) == dashWatchlistMax {
			break
		}
	}
	return items
}

func (m *modelImpl) dashRecentItems(mode provider.ContentType) []DashItem {
	var items []DashItem
	for _, q := range m.library.Recent(string(mode)) {
		items = append(items, DashItem{Kind: dashRecent, Title: q})
		if len(items) == dashRecentMax {
			break
		}
	}
	return items
}

// dashboardFlat lists every selectable dashboard row in display order,
// the index space of dashIndex.
func dashboardFlat(sections []DashSection) []DashItem {
	var flat []DashItem
	for _, s := range sections {
		flat = append(flat, s.Items...)
	}
	return flat
}

// clampDashIndex keeps the dashboard cursor on an existing row after the
// list shrank (a removal, a mode switch).
func (m *modelImpl) clampDashIndex(n int) {
	if m.dashIndex >= n {
		m.dashIndex = n - 1
	}
}

// updateDashboardKeys handles Home dashboard navigation while the search
// box is blurred. It reports false for keys the dashboard does not own so
// the old Home shortcuts keep working.
func (m *modelImpl) updateDashboardKeys(keyMsg tea.KeyMsg) (bool, tea.Model, tea.Cmd) {
	flat := dashboardFlat(m.dashboardSections())
	m.clampDashIndex(len(flat))
	if len(flat) == 0 {
		return false, m, nil
	}
	switch keyMsg.String() {
	case "down", "j":
		m.dashIndex = min(m.dashIndex+1, len(flat)-1)
		return true, m, nil
	case "up", "k":
		if m.dashIndex <= 0 {
			// Moving above the first row returns to the search box.
			m.dashIndex = -1
			m.queryInput.Focus()
			return true, m, nil
		}
		m.dashIndex--
		return true, m, nil
	case "enter":
		if m.dashIndex < 0 {
			return false, m, nil
		}
		mdl, cmd := m.activateDashItem(flat[m.dashIndex])
		return true, mdl, cmd
	case "backspace", "delete":
		if m.dashIndex < 0 {
			return false, m, nil
		}
		return true, m, m.removeDashItem(flat[m.dashIndex])
	}
	return false, m, nil
}

// activateDashItem opens a dashboard row: resume for history, the
// calendar's own flow for releases, and a search for saved titles and
// recent queries (provider-agnostic, like history resume).
func (m *modelImpl) activateDashItem(item DashItem) (tea.Model, tea.Cmd) {
	switch item.Kind {
	case dashContinue:
		return m.playHistoryGroup(item.group.Key.String())
	case dashAiring:
		return m.activateCalendarRelease(item.release)
	case dashSaved:
		m.dashIndex = -1
		return m.openSavedSeries(item.offline)
	case dashNewChapters:
		m.dashIndex = -1
		return m.openMangaUpdate(item.update)
	case dashBookmark:
		m.dashIndex = -1
		return m.openBookmark(item.bookmark)
	default:
		m.dashIndex = -1
		m.queryInput.SetValue(item.Title)
		return m.startSearchFromInput()
	}
}

// removeDashItem deletes a watchlist title or a recent query. History and
// schedule rows are not removable here; their own screens own that.
func (m *modelImpl) removeDashItem(item DashItem) tea.Cmd {
	var err error
	switch item.Kind {
	case dashWatchlist:
		err = m.library.Remove(item.saved.Mode, item.saved.Title)
	case dashRecent:
		err = m.library.RemoveRecent(string(m.appMode), item.Title)
	case dashSaved:
		return m.setStatusTimed(statusInfo, "Delete saved chapters in "+item.offline.Dir())
	case dashBookmark:
		err = m.library.RemoveBookmark(item.bookmark)
	default:
		return m.setStatusTimed(statusInfo, "Remove this from History (h)")
	}
	if err != nil {
		return m.setStatusTimed(statusError, "Could not update library: "+err.Error())
	}
	m.clampDashIndex(len(dashboardFlat(m.dashboardSections())))
	return m.setStatusTimed(statusInfo, fmt.Sprintf("Removed %q", item.Title))
}

// toggleWatchlist saves or unsaves series for the active mode.
func (m *modelImpl) toggleWatchlist(series *provider.SearchResult) tea.Cmd {
	if series == nil {
		return nil
	}
	if m.library == nil {
		return m.setStatusTimed(statusWarn, "Watchlist unavailable (library.json could not be opened)")
	}
	item := library.Item{
		Title:     series.Title,
		Mode:      string(m.appMode),
		MediaType: series.MediaType,
		Year:      series.Year,
		TMDBID:    series.TMDBID,
		AniListID: series.AniListID,
	}
	if item.AniListID == 0 && (m.appMode == provider.ModeAnime || m.appMode == provider.ModeManga) {
		// Anime providers catalog by AniList id; history resume matches on it.
		if id, err := strconv.Atoi(strings.TrimSpace(series.ID)); err == nil {
			item.AniListID = id
		}
	}
	saved, err := m.library.Toggle(item)
	if err != nil {
		return m.setStatusTimed(statusError, "Could not update watchlist: "+err.Error())
	}
	if saved {
		return m.setStatusTimed(statusSuccess, fmt.Sprintf("★ %s saved to watchlist", series.Title))
	}
	return m.setStatusTimed(statusInfo, fmt.Sprintf("%s removed from watchlist", series.Title))
}

// recordRecentSearch remembers a query that found something, so typos
// that return nothing never clutter the list.
func (m *modelImpl) recordRecentSearch(query string, found int) {
	if found == 0 || strings.TrimSpace(query) == "" || m.appMode == provider.ModeLive {
		return
	}
	if err := m.library.AddRecent(string(m.appMode), query); err != nil {
		tuiLog.Warn("recent search not saved", "err", err)
	}
}

// dashAiringCmd fetches this week's schedule once, silently, for the
// dashboard. It reuses the calendar client's cache, so opening the
// calendar later is instant.
func (m *modelImpl) dashAiringCmd() tea.Cmd {
	if m.calendarClient == nil || m.dashAiringLoaded {
		return nil
	}
	m.dashAiringLoaded = true
	client, store, ctx := m.calendarClient, m.historyStore, m.appCtx
	return func() tea.Msg {
		now := time.Now()
		weekStart := calendar.StartOfWeek(now)
		releases, err := client.FetchWeekReleases(ctx, weekStart, false)
		if err != nil {
			tuiLog.Debug("dashboard schedule unavailable", "err", err)
			return dashAiringMsg{}
		}
		return dashAiringMsg{schedule: calendar.BuildWeeklySchedule(releases, store, weekStart, now), ok: true}
	}
}

// onDashAiring keeps today's releases for the dashboard and, if the
// calendar screen has not loaded yet, hands it the same schedule.
func (m *modelImpl) onDashAiring(msg dashAiringMsg) {
	if !msg.ok {
		return
	}
	for _, day := range msg.schedule.Days {
		if day.IsToday {
			m.dashAiring = day.Releases
		}
	}
	if !m.calendarLoaded && len(msg.schedule.Days) > 0 {
		m.calendarSchedule = msg.schedule
		m.calendarLoaded = true
		for i, day := range m.calendarSchedule.Days {
			if day.IsToday {
				m.calendarDayIndex = i
				break
			}
		}
	}
}

// renderDashboard draws the dashboard sections under the search box,
// clipped to height lines. cursor is the flat index of the highlighted
// row, or -1.
func renderDashboard(sections []DashSection, cursor, width, height int, focused bool, st Styles) string {
	if len(sections) == 0 || height <= 0 {
		return ""
	}
	var lines []string
	flat := 0
	for si, section := range sections {
		if si > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, st.Bold.Render(section.Title))
		col := dashTitleColumn(section.Items, width)
		for _, item := range section.Items {
			lines = append(lines, renderDashRow(item, flat == cursor && focused, col, width, st))
			flat++
		}
	}
	hint := "↓ choose · enter open · f on a title saves it · del remove"
	if focused {
		hint = "↑↓ move · enter open · del remove saved / recent · ↑ at top: search"
	}
	lines = append(lines, "", st.Dim.Render(truncate(hint, width)))

	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// dashTitleColumn is the width titles are padded to within a section so
// the details line up, capped so long titles never squeeze details out.
func dashTitleColumn(items []DashItem, width int) int {
	col := 0
	for _, item := range items {
		col = max(col, lipgloss.Width(item.Title))
	}
	return min(col, max(12, width*55/100))
}

func renderDashRow(item DashItem, selected bool, col, width int, st Styles) string {
	marker := "  "
	if selected {
		marker = st.Cursor.Render("› ")
	}
	detail := ""
	if item.Detail != "" {
		detail = "  " + item.Detail
	}
	titleW := min(col, width-2)
	if width-2-titleW-lipgloss.Width(detail) < 0 {
		// Not enough room: shorten the detail first, then drop it.
		room := width - 2 - titleW
		if room >= 8 {
			detail = truncate(detail, room)
		} else {
			detail = ""
			titleW = width - 2
		}
	}
	title := truncate(item.Title, titleW)
	title += strings.Repeat(" ", max(0, titleW-lipgloss.Width(title)))
	if selected {
		title = st.Current.Render(title)
	}
	if detail != "" {
		detail = st.Dim.Render(detail)
	}
	return marker + title + detail
}
