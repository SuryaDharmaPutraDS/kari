package library

import (
	"strings"
	"time"
)

// Bookmark marks one manga page to come back to. Series identity is kept
// (provider + id) so opening it can list chapters without a new search.
type Bookmark struct {
	Title     string    `json:"title"`
	Provider  string    `json:"provider,omitempty"`
	SeriesID  string    `json:"series_id,omitempty"`
	MediaType string    `json:"media_type,omitempty"`
	AniListID int       `json:"anilist_id,omitempty"`
	Chapter   string    `json:"chapter"`
	Page      int       `json:"page"` // 1-based
	Pages     int       `json:"pages,omitempty"`
	AddedAt   time.Time `json:"added_at"`
}

func (b Bookmark) same(o Bookmark) bool {
	return strings.EqualFold(strings.TrimSpace(b.Title), strings.TrimSpace(o.Title)) &&
		strings.TrimSpace(b.Chapter) == strings.TrimSpace(o.Chapter) && b.Page == o.Page
}

// Bookmarks returns every bookmark, newest first.
func (s *Store) Bookmarks() []Bookmark {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Bookmark, 0, len(s.doc.Bookmarks))
	for i := len(s.doc.Bookmarks) - 1; i >= 0; i-- {
		out = append(out, s.doc.Bookmarks[i])
	}
	return out
}

// HasBookmark reports whether this page is bookmarked.
func (s *Store) HasBookmark(title, chapter string, page int) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	probe := Bookmark{Title: title, Chapter: chapter, Page: page}
	for _, b := range s.doc.Bookmarks {
		if b.same(probe) {
			return true
		}
	}
	return false
}

// ToggleBookmark adds b, or removes it when that page is already
// bookmarked. It reports whether the page is bookmarked afterwards.
func (s *Store) ToggleBookmark(b Bookmark) (bool, error) {
	if s == nil {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, have := range s.doc.Bookmarks {
		if have.same(b) {
			s.doc.Bookmarks = append(s.doc.Bookmarks[:i], s.doc.Bookmarks[i+1:]...)
			return false, s.saveLocked()
		}
	}
	if b.AddedAt.IsZero() {
		b.AddedAt = time.Now()
	}
	s.doc.Bookmarks = append(s.doc.Bookmarks, b)
	return true, s.saveLocked()
}

// RemoveBookmark deletes the bookmark for that page, if present.
func (s *Store) RemoveBookmark(b Bookmark) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, have := range s.doc.Bookmarks {
		if have.same(b) {
			s.doc.Bookmarks = append(s.doc.Bookmarks[:i], s.doc.Bookmarks[i+1:]...)
			return s.saveLocked()
		}
	}
	return nil
}
