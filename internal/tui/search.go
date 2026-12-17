package tui

import (
	"github.com/charmbracelet/lipgloss"

	"kari/internal/provider"
)

// SearchData contains state needed to render the Search (Home) screen.
type SearchData struct {
	Modes        []provider.ContentType
	ActiveMode   provider.ContentType
	InputView    string
	InputFocused bool
	// Loading/LoadingText/SpinnerFrame are kept for the screen contract
	// but render nothing: loading feedback lives in the fixed row above
	// the footer (see renderMainView), never inline here, so its
	// appearance shifts nothing.
	Loading      bool
	LoadingText  string
	SpinnerFrame string
	Width        int
	Accent       lipgloss.AdaptiveColor
	// Height is the body height available below the header; the
	// dashboard is clipped to it. Zero renders the input alone.
	Height int
	// Sections is the Home dashboard (continue, airing, watchlist,
	// recent searches); DashCursor indexes its rows, -1 for none.
	Sections   []DashSection
	DashCursor int
}

// RenderSearchScreen renders the Search Home screen per KARI_TUI_SPEC §4.1,
// with the dashboard under the search box when there is anything to show.
func RenderSearchScreen(data SearchData) string {
	if len(data.Sections) == 0 || data.Height < 4 {
		return data.InputView
	}
	st := NewStyles(data.Accent)
	focused := !data.InputFocused && data.DashCursor >= 0
	dash := renderDashboard(data.Sections, data.DashCursor, data.Width, data.Height-2, focused, st)
	return data.InputView + "\n\n" + dash
}
