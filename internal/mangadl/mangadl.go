// Package mangadl saves manga chapters for offline reading as .cbz
// archives (a zip of page images plus ComicInfo.xml, readable by any
// comic app) and lists what has been saved.
//
// Layout under the root (normally <download dir>/manga):
//
//	<Series title>/index.json         series identity + saved chapters
//	<Series title>/Ch 0012 - Title.cbz
//
// Saved pages are addressed with cbz:// URLs (see PageURL) so the
// regular reader and image client open them like any other page.
package mangadl

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kari/internal/provider"
)

// Scheme prefixes page URLs that point inside a saved archive.
const Scheme = "cbz://"

const indexFile = "index.json"

// maxEntryBytes bounds one page read back from an archive.
const maxEntryBytes = 64 << 20

// Chapter is one saved chapter.
type Chapter struct {
	Number  string    `json:"number"`
	Volume  string    `json:"volume,omitempty"`
	Title   string    `json:"title,omitempty"`
	File    string    `json:"file"`
	Pages   int       `json:"pages"`
	SavedAt time.Time `json:"saved_at"`
}

// Series is one saved title with its chapters, sorted by number.
type Series struct {
	Title     string    `json:"title"`
	Provider  string    `json:"provider,omitempty"`
	ID        string    `json:"id,omitempty"`
	MediaType string    `json:"media_type,omitempty"`
	AniListID int       `json:"anilist_id,omitempty"`
	Chapters  []Chapter `json:"chapters"`
	dir       string
}

// Dir is the series' folder on disk.
func (s Series) Dir() string { return s.dir }

// Path is the archive path of a saved chapter.
func (s Series) Path(c Chapter) string { return filepath.Join(s.dir, c.File) }

// Find returns the saved chapter with this number.
func (s Series) Find(number string) (Chapter, bool) {
	number = strings.TrimSpace(number)
	for _, c := range s.Chapters {
		if number != "" && strings.TrimSpace(c.Number) == number {
			return c, true
		}
	}
	return Chapter{}, false
}

// mu serializes index writes from concurrent saves.
var mu sync.Mutex

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// safeName turns a title into a portable folder or file name.
func safeName(s string) string {
	s = unsafeName.ReplaceAllString(strings.TrimSpace(s), " ")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, ". ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	if s == "" {
		s = "Untitled"
	}
	return s
}

// SeriesDir is the folder a series is saved in.
func SeriesDir(root, title string) string {
	return filepath.Join(root, safeName(title))
}

func chapterFileName(c provider.MangaChapter) string {
	num := strings.TrimSpace(c.Number)
	if f, err := strconv.ParseFloat(num, 64); err == nil {
		whole := int(f)
		num = fmt.Sprintf("%04d", whole)
		if frac := strings.TrimSpace(c.Number); strings.Contains(frac, ".") {
			num += frac[strings.Index(frac, "."):]
		}
	}
	name := "Ch " + safeName(num)
	if t := strings.TrimSpace(c.Title); t != "" {
		name += " - " + safeName(t)
	}
	return name + ".cbz"
}

// Fetcher returns one page's raw image bytes.
type Fetcher func(ctx context.Context, page provider.MangaPage) ([]byte, error)

// Save downloads every page of chapter and writes it as a .cbz under the
// series folder, then records it in the series index. progress, when
// set, is called after each page. A partly written archive never
// replaces a good one: pages go to a temp file renamed on success.
func Save(ctx context.Context, root string, series provider.SearchResult, chapter provider.MangaChapter,
	pages []provider.MangaPage, fetch Fetcher, progress func(done, total int)) (string, error) {
	if len(pages) == 0 {
		return "", errors.New("mangadl: chapter has no pages")
	}
	dir := SeriesDir(root, series.Title)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := chapterFileName(chapter)
	final := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, ".partial-*.cbz")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	zw := zip.NewWriter(tmp)
	width := len(strconv.Itoa(len(pages)))
	width = max(width, 3)
	for i, page := range pages {
		if err := ctx.Err(); err != nil {
			tmp.Close()
			return "", err
		}
		data, err := fetch(ctx, page)
		if err != nil {
			tmp.Close()
			return "", fmt.Errorf("page %d: %w", i+1, err)
		}
		entry := fmt.Sprintf("%0*d%s", width, i+1, imageExt(data))
		// Images are already compressed; Store keeps saving fast.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: entry, Method: zip.Store, Modified: time.Now()})
		if err == nil {
			_, err = w.Write(data)
		}
		if err != nil {
			tmp.Close()
			return "", err
		}
		if progress != nil {
			progress(i+1, len(pages))
		}
	}
	if w, err := zw.Create("ComicInfo.xml"); err == nil {
		_, _ = w.Write(comicInfo(series, chapter, len(pages)))
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, final); err != nil {
		return "", err
	}

	mu.Lock()
	defer mu.Unlock()
	s, _ := readIndex(dir)
	s.Title = series.Title
	if series.Provider != "" {
		s.Provider = series.Provider
		s.ID = series.ID
	}
	s.MediaType = series.MediaType
	if series.AniListID != 0 {
		s.AniListID = series.AniListID
	}
	rec := Chapter{
		Number: strings.TrimSpace(chapter.Number), Volume: chapter.Volume, Title: chapter.Title,
		File: name, Pages: len(pages), SavedAt: time.Now(),
	}
	replaced := false
	for i, c := range s.Chapters {
		if c.File == name || (rec.Number != "" && c.Number == rec.Number) {
			s.Chapters[i] = rec
			replaced = true
		}
	}
	if !replaced {
		s.Chapters = append(s.Chapters, rec)
	}
	sortChapters(s.Chapters)
	if err := writeIndex(dir, s); err != nil {
		return "", err
	}
	return final, nil
}

func imageExt(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/jpeg":
		return ".jpg"
	}
	if len(data) > 12 && string(data[4:8]) == "ftyp" {
		return ".avif"
	}
	return ".jpg"
}

func comicInfo(series provider.SearchResult, chapter provider.MangaChapter, pages int) []byte {
	type info struct {
		XMLName   xml.Name `xml:"ComicInfo"`
		Series    string   `xml:"Series"`
		Number    string   `xml:"Number,omitempty"`
		Volume    string   `xml:"Volume,omitempty"`
		Title     string   `xml:"Title,omitempty"`
		PageCount int      `xml:"PageCount"`
		Manga     string   `xml:"Manga"`
	}
	out, _ := xml.MarshalIndent(info{
		Series: series.Title, Number: chapter.Number, Volume: chapter.Volume,
		Title: chapter.Title, PageCount: pages, Manga: "YesAndRightToLeft",
	}, "", "  ")
	return append([]byte(xml.Header), out...)
}

func chapterLess(a, b string) bool {
	af, aerr := strconv.ParseFloat(strings.TrimSpace(a), 64)
	bf, berr := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if aerr == nil && berr == nil {
		return af < bf
	}
	if (aerr == nil) != (berr == nil) {
		return aerr == nil
	}
	return a < b
}

func sortChapters(cs []Chapter) {
	sort.SliceStable(cs, func(i, j int) bool { return chapterLess(cs[i].Number, cs[j].Number) })
}

func readIndex(dir string) (Series, error) {
	s := Series{dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, indexFile))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Series{dir: dir}, err
	}
	s.dir = dir
	return s, nil
}

func writeIndex(dir string, s Series) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, indexFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, indexFile))
}

// Library lists every saved series, most recently saved first. Chapters
// whose archive was deleted by hand are left out.
func Library(root string) ([]Series, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Series
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := readIndex(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		kept := s.Chapters[:0]
		for _, c := range s.Chapters {
			if _, err := os.Stat(s.Path(c)); err == nil {
				kept = append(kept, c)
			}
		}
		s.Chapters = kept
		if len(s.Chapters) > 0 {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return latest(out[i]).After(latest(out[j])) })
	return out, nil
}

func latest(s Series) time.Time {
	var t time.Time
	for _, c := range s.Chapters {
		if c.SavedAt.After(t) {
			t = c.SavedAt
		}
	}
	return t
}

// Lookup returns the saved series with this title, if any.
func Lookup(root, title string) (Series, bool) {
	s, err := readIndex(SeriesDir(root, title))
	if err != nil {
		return Series{}, false
	}
	kept := s.Chapters[:0]
	for _, c := range s.Chapters {
		if _, err := os.Stat(s.Path(c)); err == nil {
			kept = append(kept, c)
		}
	}
	s.Chapters = kept
	return s, len(s.Chapters) > 0
}

// PageURL addresses one image entry inside an archive.
func PageURL(archive, entry string) string { return Scheme + archive + "#" + entry }

// Pages lists a saved chapter's page images in reading order as cbz://
// page URLs.
func Pages(archive string) ([]provider.MangaPage, error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
			names = append(names, f.Name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("mangadl: %s has no pages", filepath.Base(archive))
	}
	pages := make([]provider.MangaPage, len(names))
	for i, n := range names {
		pages[i] = provider.MangaPage{URL: PageURL(archive, n)}
	}
	return pages, nil
}

// ReadPage returns the bytes behind a cbz:// page URL.
func ReadPage(rawURL string) ([]byte, error) {
	rest, ok := strings.CutPrefix(rawURL, Scheme)
	if !ok {
		return nil, fmt.Errorf("mangadl: not a saved page: %s", rawURL)
	}
	i := strings.LastIndex(rest, "#")
	if i < 0 {
		return nil, fmt.Errorf("mangadl: page url without entry: %s", rawURL)
	}
	archive, entry := rest[:i], rest[i+1:]
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != entry {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, maxEntryBytes))
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	return nil, fmt.Errorf("mangadl: %s not in %s", entry, filepath.Base(archive))
}

// IsSavedPage reports whether a page URL points into a saved archive.
func IsSavedPage(rawURL string) bool { return strings.HasPrefix(rawURL, Scheme) }
