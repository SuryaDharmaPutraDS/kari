package mangadl

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kari/internal/provider"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 6))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSaveListAndReadBack(t *testing.T) {
	root := t.TempDir()
	data := pngBytes(t)
	series := provider.SearchResult{Title: "One: Piece?", Provider: "weebcentral", ID: "op"}
	pages := make([]provider.MangaPage, 12)
	var seen int
	fetch := func(_ context.Context, _ provider.MangaPage) ([]byte, error) { return data, nil }
	path, err := Save(context.Background(), root, series, provider.MangaChapter{Number: "12.5", Title: "Arc/End"}, pages, fetch,
		func(done, total int) { seen = done })
	if err != nil {
		t.Fatal(err)
	}
	if seen != 12 {
		t.Errorf("progress reached %d, want 12", seen)
	}
	if base := filepath.Base(path); base != "Ch 0012.5 - Arc End.cbz" {
		t.Errorf("file name %q", base)
	}
	if strings.ContainsAny(filepath.Base(filepath.Dir(path)), ":?") {
		t.Errorf("unsafe folder name %q", filepath.Dir(path))
	}
	if _, err := Save(context.Background(), root, series, provider.MangaChapter{Number: "3"}, pages[:2], fetch, nil); err != nil {
		t.Fatal(err)
	}

	lib, err := Library(root)
	if err != nil || len(lib) != 1 {
		t.Fatalf("library = %v, %v", lib, err)
	}
	s := lib[0]
	if s.Title != "One: Piece?" || s.Provider != "weebcentral" || len(s.Chapters) != 2 || s.Chapters[0].Number != "3" {
		t.Fatalf("unexpected series %+v", s)
	}
	got, ok := Lookup(root, "One: Piece?")
	if !ok {
		t.Fatal("lookup failed")
	}
	ch, ok := got.Find("12.5")
	if !ok || ch.Pages != 12 {
		t.Fatalf("find = %+v %v", ch, ok)
	}
	saved, err := Pages(got.Path(ch))
	if err != nil || len(saved) != 12 {
		t.Fatalf("pages = %d, %v", len(saved), err)
	}
	if !IsSavedPage(saved[0].URL) || !strings.HasSuffix(saved[0].URL, "#001.png") {
		t.Errorf("page url %q", saved[0].URL)
	}
	back, err := ReadPage(saved[11].URL)
	if err != nil || !bytes.Equal(back, data) {
		t.Fatalf("read back mismatch: %v", err)
	}

	// A hand-deleted archive drops out of the library.
	os.Remove(got.Path(ch))
	got, _ = Lookup(root, "One: Piece?")
	if len(got.Chapters) != 1 {
		t.Errorf("deleted chapter still listed: %+v", got.Chapters)
	}
}

func TestSaveFailureLeavesNoArchive(t *testing.T) {
	root := t.TempDir()
	fetch := func(_ context.Context, _ provider.MangaPage) ([]byte, error) { return nil, context.DeadlineExceeded }
	if _, err := Save(context.Background(), root, provider.SearchResult{Title: "X"}, provider.MangaChapter{Number: "1"}, make([]provider.MangaPage, 3), fetch, nil); err == nil {
		t.Fatal("expected error")
	}
	entries, _ := os.ReadDir(SeriesDir(root, "X"))
	if len(entries) != 0 {
		t.Errorf("failed save left files: %v", entries)
	}
}
