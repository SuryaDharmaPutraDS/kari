package calendar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kari/internal/provider"
	"kari/internal/tmdb"
)

func TestClient_FetchMoviesWeek_TMDB(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/discover/movie") {
			http.NotFound(w, r)
			return
		}
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{
			"page":        1,
			"total_pages": 1,
			"results": []map[string]any{
				{"id": 10, "title": "Big Premiere", "original_title": "Gros Film", "poster_path": "/p.jpg", "release_date": "2026-11-06", "vote_average": 7.5, "original_language": "fr"},
				{"id": 11, "title": "No Poster Short", "release_date": "2026-11-06"},
				{"id": 10, "title": "Big Premiere", "poster_path": "/p.jpg", "release_date": "2026-11-06"},
			},
		})
	}))
	defer ts.Close()

	pool := tmdb.NewKeyPool([]string{"k"})
	client := NewClientWithEndpoints(ts.Client(), pool, "", "http://127.0.0.1:99999", "", ts.URL)
	start := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	releases, err := client.FetchMoviesWeek(context.Background(), start, 7)
	if err != nil {
		t.Fatalf("FetchMoviesWeek: %v", err)
	}
	if len(releases) != 1 {
		t.Fatalf("got %d releases, want 1 (posterless and duplicate dropped)", len(releases))
	}
	r := releases[0]
	if r.Mode != provider.ModeMovies || !r.IsMovie() || r.TMDBID != 10 || r.RomajiTitle != "Gros Film" {
		t.Errorf("unexpected release %+v", r)
	}
	if got := r.AiringAt.In(time.Local).Format("2006-01-02"); got != "2026-11-06" {
		t.Errorf("release day = %s, want 2026-11-06", got)
	}
	if !strings.Contains(gotQuery, "primary_release_date.gte=2026-11-02") || !strings.Contains(gotQuery, "primary_release_date.lte=2026-11-08") {
		t.Errorf("query missing week window: %s", gotQuery)
	}
}

func TestClient_FetchMoviesWeek_TraktFallback(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/calendars/all/movies/") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"released": "2026-11-07", "movie": map[string]any{"title": "Trakt Film", "year": 2026, "ids": map[string]any{"trakt": 5, "tmdb": 55}}},
		})
	}))
	defer ts.Close()

	// No TMDB pool: the movie calendar must still come from Trakt.
	client := NewClientWithEndpoints(ts.Client(), nil, "", ts.URL, "id", "")
	releases, err := client.FetchMoviesWeek(context.Background(), time.Now(), 7)
	if err != nil {
		t.Fatalf("FetchMoviesWeek: %v", err)
	}
	if len(releases) != 1 || releases[0].Title != "Trakt Film" || releases[0].TMDBID != 55 {
		t.Fatalf("unexpected releases %+v", releases)
	}
}

func TestCrossReference_MovieWatched(t *testing.T) {
	rel := Release{ID: "tmdb-movie:1", Title: "Some Film", Mode: provider.ModeMovies, TMDBID: 1, AiringAt: time.Now()}
	items := CrossReference([]Release{rel}, nil, time.Now())
	if len(items) != 1 || items[0].InHistory || items[0].UnwatchedCount != 0 {
		t.Fatalf("unwatched film item = %+v", items)
	}
	item := buildReleaseItem(rel, nil, time.Now())
	if item.Status != StatusNotStarted {
		t.Errorf("status = %s", item.Status)
	}
}
