// Package library persists the user's own lists that sit beside watch
// history: a watchlist of titles saved for later and recent search queries
// per content mode. Both live in one small JSON document (library.json)
// that is rewritten atomically on every change.
package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"kari/internal/logging"
	"kari/internal/util"
)

// MaxRecent caps the recent queries kept per mode; older ones fall off.
const MaxRecent = 8

// documentVersion tags the on-disk shape for future migrations.
const documentVersion = 1

var libraryLog = logging.With("component", "library")

// Item is one watchlist title. Like history entries it is provider-agnostic:
// opening it searches whichever providers are registered at that time, so a
// saved title survives providers being renamed or removed.
type Item struct {
	Title     string    `json:"title"`
	Mode      string    `json:"mode"`
	MediaType string    `json:"media_type,omitempty"`
	Year      string    `json:"year,omitempty"`
	TMDBID    int       `json:"tmdb_id,omitempty"`
	AniListID int       `json:"anilist_id,omitempty"`
	AddedAt   time.Time `json:"added_at"`
}

// key identifies a title within a mode, ignoring case and surrounding space.
func key(mode, title string) string {
	return strings.ToLower(strings.TrimSpace(mode)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
}

type document struct {
	Version   int                 `json:"version"`
	Watchlist []Item              `json:"watchlist"`
	Recent    map[string][]string `json:"recent_searches"`
	Bookmarks []Bookmark          `json:"bookmarks,omitempty"`
}

// Store is the in-memory library backed by its JSON file. All methods are
// safe on a nil *Store (they do nothing), so callers need no guards when
// the file could not be opened.
type Store struct {
	mu   sync.Mutex
	path string
	doc  document
}

// Open loads the library at path, starting empty when the file does not
// exist yet.
func Open(path string) (*Store, error) {
	s := &Store{path: path, doc: document{Version: documentVersion, Recent: map[string][]string{}}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read library: %w", err)
	}
	if err := json.Unmarshal(data, &s.doc); err != nil {
		return nil, fmt.Errorf("parse library: %w", err)
	}
	if s.doc.Recent == nil {
		s.doc.Recent = map[string][]string{}
	}
	return s, nil
}

// Watchlist returns the saved titles for mode, newest first. An empty mode
// returns every saved title.
func (s *Store) Watchlist(mode string) []Item {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Item
	for i := len(s.doc.Watchlist) - 1; i >= 0; i-- {
		item := s.doc.Watchlist[i]
		if mode == "" || strings.EqualFold(item.Mode, mode) {
			out = append(out, item)
		}
	}
	return out
}

// Saved reports whether title is on the watchlist for mode.
func (s *Store) Saved(mode, title string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indexLocked(mode, title) >= 0
}

// Toggle adds item to the watchlist, or removes it when it is already
// there. It reports whether the title is saved afterwards.
func (s *Store) Toggle(item Item) (bool, error) {
	if s == nil {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexLocked(item.Mode, item.Title); i >= 0 {
		s.doc.Watchlist = append(s.doc.Watchlist[:i], s.doc.Watchlist[i+1:]...)
		return false, s.saveLocked()
	}
	if item.AddedAt.IsZero() {
		item.AddedAt = time.Now()
	}
	s.doc.Watchlist = append(s.doc.Watchlist, item)
	return true, s.saveLocked()
}

// Remove drops title from the watchlist for mode, if present.
func (s *Store) Remove(mode, title string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexLocked(mode, title)
	if i < 0 {
		return nil
	}
	s.doc.Watchlist = append(s.doc.Watchlist[:i], s.doc.Watchlist[i+1:]...)
	return s.saveLocked()
}

// Recent returns the recent queries for mode, newest first.
func (s *Store) Recent(mode string) []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.doc.Recent[strings.ToLower(mode)]...)
}

// AddRecent moves query to the front of mode's recent searches, dropping a
// case-insensitive duplicate and anything past MaxRecent.
func (s *Store) AddRecent(mode, query string) error {
	query = strings.TrimSpace(query)
	if s == nil || query == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	mode = strings.ToLower(mode)
	list := []string{query}
	for _, q := range s.doc.Recent[mode] {
		if !strings.EqualFold(q, query) {
			list = append(list, q)
		}
	}
	if len(list) > MaxRecent {
		list = list[:MaxRecent]
	}
	s.doc.Recent[mode] = list
	return s.saveLocked()
}

// RemoveRecent forgets one recent query for mode.
func (s *Store) RemoveRecent(mode, query string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	mode = strings.ToLower(mode)
	list := s.doc.Recent[mode][:0:0]
	for _, q := range s.doc.Recent[mode] {
		if !strings.EqualFold(q, query) {
			list = append(list, q)
		}
	}
	s.doc.Recent[mode] = list
	return s.saveLocked()
}

func (s *Store) indexLocked(mode, title string) int {
	want := key(mode, title)
	for i, item := range s.doc.Watchlist {
		if key(item.Mode, item.Title) == want {
			return i
		}
	}
	return -1
}

// saveLocked writes the document synchronously: it is a few kilobytes at
// most, and a lost write would silently drop a title the user just saved.
func (s *Store) saveLocked() error {
	s.doc.Version = documentVersion
	data, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode library: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create library dir: %w", err)
	}
	if err := util.AtomicWriteFile(s.path, data, 0o644); err != nil {
		libraryLog.Error("library write failed", "path", s.path, "err", err)
		return fmt.Errorf("write library: %w", err)
	}
	return nil
}
