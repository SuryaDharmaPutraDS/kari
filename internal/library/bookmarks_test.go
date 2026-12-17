package library

import (
	"path/filepath"
	"testing"
)

func TestBookmarksToggleAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b := Bookmark{Title: "Nisekoi", Chapter: "12", Page: 7, Provider: "weebcentral", SeriesID: "x"}
	if on, err := s.ToggleBookmark(b); err != nil || !on {
		t.Fatalf("toggle on = %v %v", on, err)
	}
	_, _ = s.ToggleBookmark(Bookmark{Title: "Nisekoi", Chapter: "13", Page: 1})
	if !s.HasBookmark("nisekoi", "12", 7) {
		t.Fatal("bookmark not found case-insensitively")
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Bookmarks()
	if len(got) != 2 || got[0].Chapter != "13" || got[1].SeriesID != "x" {
		t.Fatalf("persisted bookmarks = %+v", got)
	}
	if on, _ := again.ToggleBookmark(b); on {
		t.Fatal("second toggle should remove")
	}
	if err := again.RemoveBookmark(Bookmark{Title: "Nisekoi", Chapter: "13", Page: 1}); err != nil || len(again.Bookmarks()) != 0 {
		t.Fatalf("remove failed: %v %+v", err, again.Bookmarks())
	}
}
