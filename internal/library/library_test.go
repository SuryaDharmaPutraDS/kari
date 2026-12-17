package library

import (
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library.json")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s, path
}

func TestToggleAddsThenRemoves(t *testing.T) {
	s, _ := openTemp(t)
	saved, err := s.Toggle(Item{Title: "Frieren", Mode: "anime"})
	if err != nil || !saved {
		t.Fatalf("first toggle should save: saved=%v err=%v", saved, err)
	}
	if !s.Saved("ANIME", " frieren ") {
		t.Fatal("Saved should match case- and space-insensitively")
	}
	saved, _ = s.Toggle(Item{Title: "frieren", Mode: "anime"})
	if saved || s.Saved("anime", "Frieren") {
		t.Fatal("second toggle should remove the title")
	}
}

func TestWatchlistNewestFirstAndPerMode(t *testing.T) {
	s, _ := openTemp(t)
	_, _ = s.Toggle(Item{Title: "A", Mode: "anime"})
	_, _ = s.Toggle(Item{Title: "B", Mode: "movies"})
	_, _ = s.Toggle(Item{Title: "C", Mode: "anime"})

	got := s.Watchlist("anime")
	if len(got) != 2 || got[0].Title != "C" || got[1].Title != "A" {
		t.Fatalf("anime watchlist = %+v, want C then A", got)
	}
	if all := s.Watchlist(""); len(all) != 3 {
		t.Fatalf("empty mode should list everything, got %d", len(all))
	}
}

func TestRecentDedupesAndCaps(t *testing.T) {
	s, _ := openTemp(t)
	for _, q := range []string{"one", "two", "One", "  ", "three"} {
		_ = s.AddRecent("anime", q)
	}
	got := s.Recent("anime")
	want := []string{"three", "One", "two"}
	if len(got) != len(want) {
		t.Fatalf("recent = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("recent = %v, want %v", got, want)
		}
	}
	for i := range MaxRecent + 3 {
		_ = s.AddRecent("anime", string(rune('a'+i)))
	}
	if n := len(s.Recent("anime")); n != MaxRecent {
		t.Fatalf("recent should cap at %d, got %d", MaxRecent, n)
	}
	_ = s.RemoveRecent("anime", "A")
	for _, q := range s.Recent("anime") {
		if q == "a" {
			t.Fatal("RemoveRecent should drop the query case-insensitively")
		}
	}
}

func TestPersistsAcrossOpen(t *testing.T) {
	s, path := openTemp(t)
	_, _ = s.Toggle(Item{Title: "Dandadan", Mode: "anime", AniListID: 171018})
	_ = s.AddRecent("manga", "chainsaw man")

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if !reopened.Saved("anime", "Dandadan") {
		t.Error("watchlist did not persist")
	}
	if r := reopened.Recent("manga"); len(r) != 1 || r[0] != "chainsaw man" {
		t.Errorf("recent did not persist: %v", r)
	}
}

func TestNilStoreIsInert(t *testing.T) {
	var s *Store
	if saved, err := s.Toggle(Item{Title: "x", Mode: "anime"}); saved || err != nil {
		t.Error("nil store must do nothing")
	}
	if s.Saved("anime", "x") || s.Watchlist("") != nil || s.Recent("anime") != nil {
		t.Error("nil store must report empty")
	}
}
