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

func TestAniListSeason(t *testing.T) {
	for m, want := range map[time.Month]string{time.January: "WINTER", time.May: "SPRING", time.August: "SUMMER", time.December: "FALL"} {
		if got, _ := AniListSeason(time.Date(2026, m, 10, 0, 0, 0, 0, time.UTC)); got != want {
			t.Errorf("%s -> %s, want %s", m, got, want)
		}
	}
}

func TestDiscoverAnime(t *testing.T) {
	var bodies []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		b, _ := json.Marshal(req["variables"])
		bodies = append(bodies, string(b))
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"Page": map[string]any{"media": []map[string]any{
			{"id": 1, "title": map[string]any{"english": "Frieren", "romaji": "Sousou no Frieren"}, "format": "TV", "averageScore": 90, "seasonYear": 2026},
			{"id": 2, "title": map[string]any{"romaji": "Only Romaji"}, "format": "ONA"},
		}}}})
	}))
	defer ts.Close()
	c := NewClientWithEndpoints(ts.Client(), nil, ts.URL, "", "", "")
	lists, err := c.Discover(context.Background(), provider.ModeAnime, time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 2 || lists[0].Title != "Trending now" || !strings.Contains(lists[1].Title, "Fall 2026") {
		t.Fatalf("lists = %+v", lists)
	}
	if lists[0].Items[0].Title != "Frieren" || lists[0].Items[1].Title != "Only Romaji" || lists[0].Items[0].Score != 9 {
		t.Errorf("items = %+v", lists[0].Items)
	}
	if !strings.Contains(bodies[1], `"season":"FALL"`) {
		t.Errorf("seasonal query vars = %s", bodies[1])
	}
}

func TestDiscoverTMDBTrending(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/trending/tv/week") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{
			{"id": 5, "name": "Severance", "first_air_date": "2022-02-18", "vote_average": 8.4},
		}})
	}))
	defer ts.Close()
	c := NewClientWithEndpoints(ts.Client(), tmdb.NewKeyPool([]string{"k"}), "", "", "", ts.URL)
	lists, err := c.Discover(context.Background(), provider.ModeTV, time.Now())
	if err != nil || len(lists) != 1 || lists[0].Items[0].Title != "Severance" || lists[0].Items[0].Year != 2022 {
		t.Fatalf("lists = %+v err %v", lists, err)
	}
}
