package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"kari/internal/mangadl"
	"kari/internal/provider"
	"kari/internal/service"

	tea "github.com/charmbracelet/bubbletea"
)

// downloadTab is one category tab of the Downloads screen.
type downloadTab struct {
	Label    string
	Category string // "" = every category
}

// downloadTabs is the Downloads screen's tab order; keys 1-7 jump to them.
var downloadTabs = []downloadTab{
	{"All", ""},
	{"Anime", service.CategoryAnime},
	{"Manga", "manga"},
	{"Movies", service.CategoryMovies},
	{"Series", service.CategoryTV},
	{"Cartoon", service.CategoryCartoon},
	{"Other", service.CategoryOther},
}

// downloadCategoryForMode maps a content mode to its category folder.
func downloadCategoryForMode(mode provider.ContentType) string {
	switch mode {
	case provider.ModeAnime:
		return service.CategoryAnime
	case provider.ModeManga:
		return "manga"
	case provider.ModeMovies:
		return service.CategoryMovies
	case provider.ModeTV:
		return service.CategoryTV
	case provider.ModeCartoon:
		return service.CategoryCartoon
	}
	return service.CategoryOther
}

// downloadTabFor returns the tab index that shows category.
func downloadTabFor(category string) int {
	for i, t := range downloadTabs {
		if t.Category != "" && t.Category == category {
			return i
		}
	}
	return len(downloadTabs) - 1 // live, stremio, jellyfin... go under Other
}

// downloadTabMatches reports whether an item of category shows on tab.
// Files from before category folders ("" category) only show under All.
func downloadTabMatches(tab int, category string) bool {
	if tab <= 0 || tab >= len(downloadTabs) {
		return true
	}
	if category == "" {
		return false
	}
	return downloadTabFor(category) == tab
}

// openDownloads opens the Downloads screen on the tab for the current
// mode, so d from a manga chapter list lands on the Manga tab.
func (m *modelImpl) openDownloads() tea.Cmd {
	m.downloadsTab = downloadTabFor(downloadCategoryForMode(m.appMode))
	m.downloadsIndex = 0
	if m.activeView != viewDownloads {
		m.pushView(viewDownloads)
	}
	m.ensureMangaLibrary()
	return m.mangaDLTick()
}

// setDownloadsTab switches the Downloads tab and resets the cursor.
func (m *modelImpl) setDownloadsTab(tab int) {
	n := len(downloadTabs)
	m.downloadsTab = ((tab % n) + n) % n
	m.downloadsIndex = 0
}

// downloadsTabKey handles 1-7 and tab/shift+tab on the Downloads screen.
func (m *modelImpl) downloadsTabKey(key string) bool {
	switch key {
	case "tab", "right", "l":
		m.setDownloadsTab(m.downloadsTab + 1)
		return true
	case "shift+tab", "left":
		m.setDownloadsTab(m.downloadsTab - 1)
		return true
	}
	if len(key) == 1 && key[0] >= '1' && int(key[0]-'1') < len(downloadTabs) {
		m.setDownloadsTab(int(key[0] - '1'))
		return true
	}
	return false
}

// filterDownloads keeps the items for the selected tab and counts every
// tab. Video downloads always come before manga ones in Active, so the
// index-based cancel logic for batches keeps working on a filtered list.
func (m *modelImpl) filterDownloads(active []ActiveDownload, done []DoneDownload) ([]ActiveDownload, []DoneDownload, []int) {
	counts := make([]int, len(downloadTabs))
	for _, a := range active {
		counts[0]++
		if a.Category != "" {
			counts[downloadTabFor(a.Category)]++
		}
	}
	for _, d := range done {
		counts[0]++
		if d.Category != "" {
			counts[downloadTabFor(d.Category)]++
		}
	}
	tab := m.downloadsTab
	if tab <= 0 || tab >= len(downloadTabs) {
		return active, done, counts
	}
	var fa []ActiveDownload
	for _, a := range active {
		if downloadTabMatches(tab, a.Category) {
			fa = append(fa, a)
		}
	}
	var fd []DoneDownload
	for _, d := range done {
		if downloadTabMatches(tab, d.Category) {
			fd = append(fd, d)
		}
	}
	return fa, fd, counts
}

// activeVideoCategory is the category of the running video download.
func (m *modelImpl) activeVideoCategory() string {
	if m.batchInProgress && m.batchMode != "" {
		return downloadCategoryForMode(m.batchMode)
	}
	if m.singleResolved != nil {
		return service.DownloadCategory(*m.singleResolved)
	}
	if m.pendingDownload != nil && m.pendingDownload.Mode != "" {
		return downloadCategoryForMode(m.pendingDownload.Mode)
	}
	return downloadCategoryForMode(m.appMode)
}

// mangaDLProgress counts the pages saved of the chapter being saved; the
// save goroutine writes it and the Downloads screen reads it.
type mangaDLProgress struct {
	done, total atomic.Int32
}

// mangaDLTickMsg refreshes the Downloads screen while a chapter saves.
type mangaDLTickMsg struct{}

// mangaDLTick schedules a refresh while the Downloads screen shows a
// chapter being saved. Only one tick runs at a time.
func (m *modelImpl) mangaDLTick() tea.Cmd {
	if m.mangaDLTicking || m.mangaDLActive == nil || m.activeView != viewDownloads {
		return nil
	}
	m.mangaDLTicking = true
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return mangaDLTickMsg{} })
}

func (m *modelImpl) onMangaDLTick() tea.Cmd {
	m.mangaDLTicking = false
	return m.mangaDLTick()
}

// ensureMangaLibrary loads the saved-manga index once.
func (m *modelImpl) ensureMangaLibrary() {
	if !m.mangaSavedLoaded {
		m.mangaSavedLoaded = true
		m.refreshMangaLibrary()
	}
}

// mangaActiveDownloads lists the chapter being saved and the queue.
func (m *modelImpl) mangaActiveDownloads() []ActiveDownload {
	var out []ActiveDownload
	if j := m.mangaDLActive; j != nil {
		item := ActiveDownload{
			Title:    j.series.Title + " — " + j.chapter.DisplayLabel(),
			Quality:  "cbz",
			Category: "manga",
			manga:    1,
		}
		if p := m.mangaDLProg; p != nil {
			done, total := p.done.Load(), p.total.Load()
			if total > 0 {
				item.Progress = float64(done) / float64(total)
				item.Speed = fmt.Sprintf("%d/%d pages", done, total)
			} else {
				item.Speed = "listing pages…"
			}
		}
		out = append(out, item)
	}
	for i, j := range m.mangaDLQueue {
		out = append(out, ActiveDownload{
			Title:    j.series.Title + " — " + j.chapter.DisplayLabel(),
			Quality:  "cbz",
			Queued:   true,
			Category: "manga",
			manga:    i + 2,
		})
	}
	return out
}

// mangaDoneDownloads lists each saved manga series as one done row.
func (m *modelImpl) mangaDoneDownloads() []DoneDownload {
	m.ensureMangaLibrary()
	var out []DoneDownload
	for i := range m.mangaSaved {
		s := m.mangaSaved[i]
		if len(s.Chapters) == 0 {
			continue
		}
		first, last := s.Chapters[0].Number, s.Chapters[len(s.Chapters)-1].Number
		size := fmt.Sprintf("%d ch · %s", len(s.Chapters), first)
		if last != first {
			size += "–" + last
		}
		out = append(out, DoneDownload{
			Title:    s.Title,
			Quality:  "cbz",
			Size:     size,
			Path:     s.Dir(),
			Category: "manga",
			manga:    &s,
		})
	}
	return out
}

// cancelMangaDownload drops a queued chapter or stops the one saving.
func (m *modelImpl) cancelMangaDownload(item ActiveDownload) tea.Cmd {
	if item.manga == 1 {
		if m.mangaDLCancel != nil {
			m.mangaDLCancel()
		}
		return m.setToast("cancelling "+item.Title, ToastInfo)
	}
	if i := item.manga - 2; i >= 0 && i < len(m.mangaDLQueue) {
		m.mangaDLQueue = append(m.mangaDLQueue[:i], m.mangaDLQueue[i+1:]...)
	}
	return m.setToast("cancelled "+item.Title, ToastInfo)
}

// deleteSavedManga removes a saved series' folder from disk.
func (m *modelImpl) deleteSavedManga(s mangadl.Series) tea.Cmd {
	dir := s.Dir()
	root := m.mangaDLRoot
	if dir == "" || root == "" {
		return nil
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return m.setToast("refusing to delete outside the manga folder", ToastError)
	}
	if err := os.RemoveAll(dir); err != nil {
		return m.setToast("delete failed: "+err.Error(), ToastError)
	}
	m.refreshMangaLibrary()
	return m.setToast("deleted "+s.Title+" from disk", ToastInfo)
}

// downloadsFolder is the folder o opens for the selected tab.
func (m *modelImpl) downloadsFolder() string {
	if m.downloadService == nil {
		return ""
	}
	root := m.downloadService.OutputDir()
	if m.downloadsTab <= 0 || m.downloadsTab >= len(downloadTabs) {
		return root
	}
	if downloadTabs[m.downloadsTab].Category == "manga" && m.mangaDLRoot != "" {
		return m.mangaDLRoot
	}
	return filepath.Join(root, downloadTabs[m.downloadsTab].Category)
}

// mangaDLCancelled reports a save stopped from the Downloads screen.
func mangaDLCancelled(err error) bool {
	return errors.Is(err, context.Canceled)
}

// textEntryActive reports whether a text field or list filter owns the
// keyboard, so single-letter shortcuts must not fire.
func (m *modelImpl) textEntryActive() bool {
	return m.queryInput.Focused() || m.authInput.Focused() || m.hexInput.Focused() || m.addonInputOpen ||
		m.historyFiltering || m.calendarFiltering || m.episodeFiltering || m.resultsFiltering ||
		m.seriesList.SettingFilter() || m.episodeList.SettingFilter() || m.chapterList.SettingFilter()
}

// goHome returns to the home dashboard from any screen, unwinding the
// back stack so every screen's own cleanup runs.
func (m *modelImpl) goHome() {
	for m.activeView != viewSearch && m.goBackOne() {
	}
	if m.activeView == viewPreview {
		m.clearPreviewPoster()
	}
	if m.activeView == viewReader {
		m.readerOpID = m.newOpID()
		m.readerRender = make(map[int]string)
		m.resetStrip()
	}
	m.activeView = viewSearch
	m.backStack = nil
	m.loading = false
	m.loadingText = ""
	m.showHelp = false
	m.listJump = ""
	m.readerJump = ""
	m.cancelSubtitleAdds()
	m.loadedSubtitlePaths = nil
	m.hotAddPendingPath = ""
	m.clearStatus()
}

// downloadPathCategory is the category folder a downloaded file sits in.
func (m *modelImpl) downloadPathCategory(path string) string {
	if path == "" || m.downloadService == nil {
		return ""
	}
	rel, err := filepath.Rel(m.downloadService.OutputDir(), path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	first, _, ok := strings.Cut(filepath.ToSlash(rel), "/")
	if !ok {
		return ""
	}
	for _, t := range downloadTabs {
		if t.Category != "" && t.Category == first {
			return first
		}
	}
	switch first {
	case "live", "stremio", "jellyfin":
		return first
	}
	return ""
}
