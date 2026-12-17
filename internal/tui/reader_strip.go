package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"kari/internal/termimg"
)

// The vertical (webtoon) reader stacks a chapter's pages top to bottom
// and scrolls through them by rows, with the mouse wheel or the arrow
// keys, instead of showing one fitted page at a time. Position is kept
// as (anchor page, row inside it) rather than one global offset, so a
// page above the viewport that finishes loading with a different height
// never shifts what is on screen.
const (
	// stripPrefetchAhead pages below the anchor are fetched ahead.
	stripPrefetchAhead = 3
	// stripKeepBehind / stripKeepAhead bound the decoded pages kept in
	// memory around the anchor; webtoon strips are large images.
	stripKeepBehind = 3
	stripKeepAhead  = 6
	// stripEndRows is the end-of-chapter band after the last page.
	stripEndRows = 3
	// stripCrossPause is how long scrolling must pause at the end of a
	// chapter before the next scroll crosses into the neighbouring one,
	// so wheel momentum never skips a chapter by itself.
	stripCrossPause = 300 * time.Millisecond
	// kittyStripImageBase is the first Kitty slot of the vertical reader;
	// one slot per visible page band, stripMaxSlots in all.
	kittyStripImageBase uint32 = 70
	stripMaxSlots              = 8
)

// stripPageMsg carries one page prepared for the vertical reader.
type stripPageMsg struct {
	opID    int
	chapter int
	index   int
	cols    int
	page    *termimg.StripPage
	err     error
}

// stripFrameMsg carries a composed vertical-reader frame for pixel
// protocols, rendered off the Update goroutine.
type stripFrameMsg struct {
	opID  int
	key   string
	frame string
}

// stripSeg is one horizontal band of the viewport: rows [r0, r1) of a
// page, a placeholder for a page still loading, or the end band.
type stripSeg struct {
	page   int // -1 for the end-of-chapter band
	r0, r1 int
	ready  *termimg.StripPage
	label  string
}

func stripSlotID(i int) uint32 { return kittyStripImageBase + uint32(i) }

// stripCols is the strip width: about a portrait screen's worth, like
// webtoon sites use on desktop, never wider than the terminal.
func (m *modelImpl) stripColsFor() int {
	boxW, boxH := m.readerDims()
	cw, ch := termimg.CellSize(m.width, m.height)
	cols := int(float64(boxH) * float64(ch) / float64(cw) * 0.9 * float64(m.stripScalePct()) / 100)
	return min(boxW, max(min(20, boxW), cols))
}

const (
	stripScaleMin  = 40
	stripScaleMax  = 300
	stripScaleStep = 10
)

func (m *modelImpl) stripScalePct() int {
	if m.stripScale <= 0 {
		return 100
	}
	return min(stripScaleMax, max(stripScaleMin, m.stripScale))
}

// zoomStrip widens (+) or narrows (-) the vertical reader's pages,
// keeping the current page at the top, and remembers the width.
func (m *modelImpl) zoomStrip(dir int) tea.Cmd {
	before := m.stripColsFor()
	pct := min(stripScaleMax, max(stripScaleMin, m.stripScalePct()+dir*stripScaleStep))
	m.stripScale = pct
	m.saveSettings()
	after := m.stripColsFor()
	status := m.setStatusTimed(statusInfo, fmt.Sprintf("Page width %d%%", pct))
	if after == before {
		if boxW, _ := m.readerDims(); dir > 0 && after >= boxW {
			status = m.setStatusTimed(statusInfo, "Pages already fill the terminal width")
		}
		return status
	}
	return tea.Batch(status, m.stripGotoPage(m.readerPage))
}

// resetStrip drops every vertical-reader page and frame and bumps its op
// ID so in-flight work for the old chapter or size is discarded.
func (m *modelImpl) resetStrip() {
	m.stripOpID = m.newOpID()
	m.strip = make(map[int]*termimg.StripPage)
	m.stripLoading = make(map[int]bool)
	m.stripFailed = make(map[int]bool)
	m.stripCols, m.stripW, m.stripH = 0, 0, 0
	m.stripAnchor, m.stripRow = 0, 0
	m.stripFrame, m.stripFrameKey = "", ""
}

// stripEnsureGeometry invalidates prepared pages when the terminal size
// (and so the strip width) changed.
func (m *modelImpl) stripEnsureGeometry() {
	cols := m.stripColsFor()
	if m.strip != nil && cols == m.stripCols && m.width == m.stripW && m.height == m.stripH {
		return
	}
	anchor := m.stripAnchor
	m.resetStrip()
	m.stripAnchor = anchor
	m.stripCols, m.stripW, m.stripH = cols, m.width, m.height
}

// stripPageRows is page i's height in rows: exact once prepared, from the
// provider's image size when known, otherwise the average loaded page.
func (m *modelImpl) stripPageRows(i int) int {
	if p := m.strip[i]; p != nil {
		return p.Rows
	}
	cw, ch := termimg.CellSize(m.width, m.height)
	if i >= 0 && i < len(m.pages) && m.pages[i].Width > 0 && m.pages[i].Height > 0 {
		return termimg.StripRows(m.pages[i].Width, m.pages[i].Height, m.stripCols, cw, ch)
	}
	total, n := 0, 0
	for _, p := range m.strip {
		total += p.Rows
		n++
	}
	if n > 0 {
		return max(1, total/n)
	}
	_, boxH := m.readerDims()
	return boxH
}

// stripRemaining counts rows from the current position to the end of the
// end band, and whether every page below is prepared (exact).
func (m *modelImpl) stripRemaining() (rows int, exact bool) {
	exact = true
	rows = stripEndRows - m.stripRow
	for i := m.stripAnchor; i < len(m.pages); i++ {
		rows += m.stripPageRows(i)
		if m.strip[i] == nil {
			exact = false
		}
	}
	return rows, exact
}

// stripNormalize moves the anchor so stripRow lies inside it, and keeps
// the last page's bottom from scrolling above the viewport's bottom once
// the remaining heights are exact.
func (m *modelImpl) stripNormalize() {
	if len(m.pages) == 0 {
		m.stripAnchor, m.stripRow = 0, 0
		return
	}
	m.stripAnchor = min(max(0, m.stripAnchor), len(m.pages)-1)
	for m.stripRow >= m.stripPageRows(m.stripAnchor) && m.stripAnchor < len(m.pages)-1 {
		m.stripRow -= m.stripPageRows(m.stripAnchor)
		m.stripAnchor++
	}
	_, boxH := m.readerDims()
	if last := len(m.pages) - 1; m.stripAnchor == last && m.stripRow >= m.stripPageRows(last) {
		m.stripRow = max(0, m.stripPageRows(last)+stripEndRows-boxH)
	}
	if rest, exact := m.stripRemaining(); exact && rest < boxH {
		m.stripRow -= boxH - rest
	}
	for m.stripRow < 0 && m.stripAnchor > 0 {
		m.stripAnchor--
		m.stripRow += m.stripPageRows(m.stripAnchor)
	}
	if m.stripRow < 0 {
		m.stripRow = 0
	}
}

func (m *modelImpl) stripAtTop() bool { return m.stripAnchor == 0 && m.stripRow == 0 }

func (m *modelImpl) stripAtBottom() bool {
	_, boxH := m.readerDims()
	rest, exact := m.stripRemaining()
	return exact && rest <= boxH
}

// stripLayout splits the viewport into page bands from the anchor down.
func (m *modelImpl) stripLayout() []stripSeg {
	_, boxH := m.readerDims()
	var segs []stripSeg
	left := boxH
	row := m.stripRow
	for i := m.stripAnchor; i < len(m.pages) && left > 0; i++ {
		h := m.stripPageRows(i)
		n := min(left, h-row)
		if n > 0 {
			seg := stripSeg{page: i, r0: row, r1: row + n, ready: m.strip[i]}
			if seg.ready == nil {
				seg.label = fmt.Sprintf("Loading page %d…", i+1)
				if m.stripFailed[i] {
					seg.label = fmt.Sprintf("Page %d unavailable", i+1)
				}
			}
			segs = append(segs, seg)
			left -= n
		}
		row = 0
	}
	if left > 0 {
		segs = append(segs, stripSeg{page: -1, r0: 0, r1: left, label: m.stripEndLabel()})
	}
	return segs
}

func (m *modelImpl) stripEndLabel() string {
	if m.chapterIndex+1 >= len(m.chapters) {
		return "— last chapter —"
	}
	if m.readerEdge > 0 {
		return "end of chapter · scroll down again for the next chapter"
	}
	return "end of chapter"
}

// stripFrameKeyFor identifies what a frame shows, so unchanged frames are
// never re-encoded.
func (m *modelImpl) stripFrameKeyFor(segs []stripSeg) string {
	var b strings.Builder
	boxW, boxH := m.readerDims()
	fmt.Fprintf(&b, "%d|%s|%dx%d|%d", m.stripOpID, m.effectiveImgProtocol(), boxW, boxH, m.stripCols)
	for _, s := range segs {
		fmt.Fprintf(&b, "|%d:%d-%d:%t:%s", s.page, s.r0, s.r1, s.ready != nil, s.label)
	}
	return b.String()
}

// composeStripFrame renders the bands into exactly boxH lines. It reads
// only immutable StripPages, so it is safe off the Update goroutine.
func composeStripFrame(segs []stripSeg, protocol termimg.Protocol, boxW int, termW, termH int) string {
	parts := make([]string, 0, len(segs)+1)
	slot := 0
	for _, s := range segs {
		if s.ready != nil {
			out, err := s.ready.RenderRows(protocol, s.r0, s.r1, boxW, stripSlotID(slot), termW, termH)
			if err == nil && slot < stripMaxSlots {
				slot++
				parts = append(parts, out)
				continue
			}
		}
		parts = append(parts, termimg.StripFiller(s.r1-s.r0, boxW, s.label))
	}
	frame := strings.Join(parts, "\n")
	if protocol == termimg.ProtocolKitty {
		// Bands that scrolled away leave their slots placed; drop them.
		var del strings.Builder
		for i := slot; i < stripMaxSlots; i++ {
			del.WriteString(termimg.DeleteKitty(stripSlotID(i)))
		}
		frame = del.String() + frame
	}
	return frame
}

// stripRefresh (re)builds the frame for the current position. Block art
// composes synchronously; pixel protocols render in the background with
// at most one render in flight, and the latest position wins.
func (m *modelImpl) stripRefresh() tea.Cmd {
	segs := m.stripLayout()
	k := m.stripFrameKeyFor(segs)
	if k == m.stripFrameKey && m.stripFrame != "" {
		return nil
	}
	proto := m.effectiveImgProtocol()
	boxW, _ := m.readerDims()
	termW, termH := m.width, m.height
	if termimg.IsBlockProtocol(proto) {
		m.stripFrame = composeStripFrame(segs, proto, boxW, termW, termH)
		m.stripFrameKey = k
		return nil
	}
	if m.stripRendering {
		return nil
	}
	m.stripRendering = true
	opID := m.stripOpID
	return func() tea.Msg {
		return stripFrameMsg{opID: opID, key: k, frame: composeStripFrame(segs, proto, boxW, termW, termH)}
	}
}

func (m *modelImpl) onStripFrame(msg stripFrameMsg) (tea.Model, tea.Cmd) {
	m.stripRendering = false
	if msg.opID == m.stripOpID && m.readerVertical {
		m.stripFrame = msg.frame
		m.stripFrameKey = msg.key
	}
	if !m.readerVertical || m.activeView != viewReader {
		return m, nil
	}
	return m, m.stripRefresh()
}

// stripLoadPages fetches the pages around the anchor and evicts decoded
// pages far from it.
func (m *modelImpl) stripLoadPages() tea.Cmd {
	if !m.readerLoadAll {
		for i := range m.strip {
			if i < m.stripAnchor-stripKeepBehind || i > m.stripAnchor+stripKeepAhead {
				delete(m.strip, i)
			}
		}
	}
	var cmds []tea.Cmd
	want := func(i int) {
		if i < 0 || i >= len(m.pages) || m.strip[i] != nil || m.stripLoading[i] || m.stripFailed[i] {
			return
		}
		m.stripLoading[i] = true
		cmds = append(cmds, m.stripPageCmd(m.stripOpID, i, m.stripCols))
	}
	for _, s := range m.stripLayout() {
		if s.page >= 0 {
			want(s.page)
		}
	}
	for i := m.stripAnchor - 1; i <= m.stripAnchor+stripPrefetchAhead; i++ {
		want(i)
	}
	if m.readerLoadAll {
		// Top up to a few fetches at a time, forward from the anchor and
		// then the pages above it.
		for k := 0; k < len(m.pages) && len(m.stripLoading) < readerLoadAllWorkers; k++ {
			want((m.stripAnchor + k) % len(m.pages))
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *modelImpl) stripPageCmd(opID, idx, cols int) tea.Cmd {
	page := m.pages[idx]
	chapter := m.chapterIndex
	proto := m.effectiveImgProtocol()
	termW, termH := m.width, m.height
	return func() tea.Msg {
		msg := stripPageMsg{opID: opID, chapter: chapter, index: idx, cols: cols}
		if m.mangaClient == nil {
			msg.err = context.Canceled
			return msg
		}
		parent := m.appCtx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(parent, mangaPageTimeout)
		defer cancel()
		img, err := m.mangaClient.FetchImage(ctx, page)
		if err != nil {
			msg.err = err
			return msg
		}
		msg.page, msg.err = termimg.PrepareStripPage(img, proto, cols, termW, termH)
		return msg
	}
}

func (m *modelImpl) onStripPage(msg stripPageMsg) (tea.Model, tea.Cmd) {
	if msg.opID != m.stripOpID || msg.chapter != m.chapterIndex || msg.cols != m.stripCols {
		return m, nil
	}
	delete(m.stripLoading, msg.index)
	if msg.err != nil {
		m.stripFailed[msg.index] = true
		tuiLog.Debug("vertical reader page failed", "page", msg.index+1, "err", msg.err)
	} else {
		m.strip[msg.index] = msg.page
	}
	m.stripNormalize()
	if !m.stripVisiblePending() {
		m.loading = false
		m.loadingText = ""
	}
	m.stripSyncPage()
	return m, tea.Batch(m.stripLoadPages(), m.stripRefresh())
}

// stripVisiblePending reports whether a page on screen is still loading.
// Only those count as the reader "loading": background prefetch must not
// block chapter steps behind the load guard.
func (m *modelImpl) stripVisiblePending() bool {
	for _, s := range m.stripLayout() {
		if s.page >= 0 && s.ready == nil && !m.stripFailed[s.page] {
			return true
		}
	}
	return false
}

// stripSyncPage sets readerPage to the page under the viewport's middle
// (the last page once the end is reached) and records reading progress
// when it changes.
func (m *modelImpl) stripSyncPage() {
	if len(m.pages) == 0 {
		return
	}
	_, boxH := m.readerDims()
	cur := m.stripAnchor
	if m.stripAtBottom() {
		cur = len(m.pages) - 1
	} else {
		mid := boxH / 2
		for _, s := range m.stripLayout() {
			if s.page < 0 {
				break
			}
			cur = s.page
			mid -= s.r1 - s.r0
			if mid < 0 {
				break
			}
		}
	}
	if cur != m.readerPage || !m.stripViewed {
		m.readerPage = cur
		if m.strip[cur] != nil {
			m.stripViewed = true
			m.markMangaPageViewed(cur)
		} else {
			m.stripViewed = false
		}
	}
}

// stripGotoPage puts the top of page idx at the top of the viewport.
func (m *modelImpl) stripGotoPage(idx int) tea.Cmd {
	if len(m.pages) == 0 {
		return nil
	}
	m.stripEnsureGeometry()
	m.readerUnavailable = false
	m.readerEdge = 0
	m.stripAnchor = min(max(0, idx), len(m.pages)-1)
	m.stripRow = 0
	m.stripNormalize()
	m.stripViewed = false
	m.stripSyncPage()
	load := m.stripLoadPages()
	if m.stripVisiblePending() {
		m.loading = true
		m.loadingText = "Loading page..."
	} else {
		m.loading = false
		m.loadingText = ""
	}
	return tea.Batch(load, m.stripRefresh(), m.spinner.Tick)
}

// stripScroll moves the viewport by delta rows. Past either end of the
// chapter the first scroll only arms readerEdge; after a short pause the
// next scroll the same way opens the neighbouring chapter.
func (m *modelImpl) stripScroll(delta int) (tea.Model, tea.Cmd) {
	now := time.Now()
	paused := now.Sub(m.stripLastScroll) >= stripCrossPause
	m.stripLastScroll = now
	dir := 1
	if delta < 0 {
		dir = -1
	}
	if (dir > 0 && m.stripAtBottom()) || (dir < 0 && m.stripAtTop()) {
		if m.readerEdge == dir && paused {
			m.readerEdge = 0
			return m.stepReaderChapter(dir)
		}
		if m.readerEdge != dir {
			next := m.chapterIndex + dir
			if next < 0 || next >= len(m.chapters) {
				if dir > 0 {
					return m, m.setStatusTimed(statusInfo, "Last chapter reached")
				}
				return m, m.setStatusTimed(statusInfo, "This is the first chapter")
			}
			m.readerEdge = dir
		}
		return m, m.stripRefresh()
	}
	m.readerEdge = 0
	m.stripRow += delta
	m.stripNormalize()
	m.stripSyncPage()
	return m, tea.Batch(m.stripLoadPages(), m.stripRefresh())
}

// updateReaderStrip handles the vertical reader's scroll keys; it
// returns handled=false for keys shared with page mode (chapters, jump,
// mode toggles, esc).
func (m *modelImpl) updateReaderStrip(keyMsg tea.KeyMsg) (bool, tea.Model, tea.Cmd) {
	_, boxH := m.readerDims()
	line := max(2, boxH/6)
	pageStep := max(3, boxH-2)
	switch keyMsg.String() {
	case "down", "j":
		mdl, cmd := m.stripScroll(line)
		return true, mdl, cmd
	case "up", "k":
		mdl, cmd := m.stripScroll(-line)
		return true, mdl, cmd
	case " ", "space", "pgdown", "ctrl+d":
		mdl, cmd := m.stripScroll(pageStep)
		return true, mdl, cmd
	case "pgup", "ctrl+u":
		mdl, cmd := m.stripScroll(-pageStep)
		return true, mdl, cmd
	case "+", "=":
		return true, m, m.zoomStrip(1)
	case "-", "_":
		return true, m, m.zoomStrip(-1)
	case "right", "l":
		return true, m, m.stripGotoPage(m.readerPage + 1)
	case "left", "h":
		return true, m, m.stripGotoPage(m.readerPage - 1)
	}
	switch {
	case key.Matches(keyMsg, m.keys.Top):
		return true, m, m.stripGotoPage(0)
	case key.Matches(keyMsg, m.keys.Bottom):
		cmd := m.stripGotoPage(len(m.pages) - 1)
		m.stripRow = 1 << 30
		m.stripNormalize()
		m.stripSyncPage()
		return true, m, tea.Batch(cmd, m.stripLoadPages(), m.stripRefresh())
	}
	return false, m, nil
}

// toggleReaderVertical switches between page mode and the vertical
// reader, keeping the current page, and remembers the choice.
func (m *modelImpl) toggleReaderVertical() tea.Cmd {
	m.readerVertical = !m.readerVertical
	m.saveSettings()
	page := m.readerPage
	m.readerEdge = 0
	m.resetStrip()
	m.readerRender = make(map[int]string)
	m.readerCols, m.readerRows = 0, 0
	note := "Page mode: one page at a time"
	if m.readerVertical {
		note = "Vertical mode: scroll or ↓ to read down"
	}
	return tea.Batch(m.setStatusTimed(statusInfo, note), m.gotoReaderPage(page))
}
