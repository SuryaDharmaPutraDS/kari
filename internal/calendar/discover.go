package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kari/internal/config"
	"kari/internal/provider"
)

// DiscoverItem is one title from a "what's popular" list.
type DiscoverItem struct {
	Title     string
	Year      int
	Format    string
	Score     float64 // 0-10
	AniListID int
	TMDBID    int
}

// DiscoverList is a titled run of DiscoverItems for one mode.
type DiscoverList struct {
	Title string
	Items []DiscoverItem
}

// discoverPerList bounds each discover list.
const discoverPerList = 8

// Discover returns popular-right-now lists for mode: AniList trending and
// this season's most popular for anime, trending for manga, and TMDB's
// weekly trending for movies and TV. Modes without a source return nil.
func (c *Client) Discover(ctx context.Context, mode provider.ContentType, now time.Time) ([]DiscoverList, error) {
	switch mode {
	case provider.ModeAnime:
		season, year := AniListSeason(now)
		var lists []DiscoverList
		trending, err := c.anilistDiscover(ctx, "ANIME", "TRENDING_DESC", "", 0)
		if err == nil && len(trending) > 0 {
			lists = append(lists, DiscoverList{Title: "Trending now", Items: trending})
		}
		seasonal, serr := c.anilistDiscover(ctx, "ANIME", "POPULARITY_DESC", season, year)
		if serr == nil && len(seasonal) > 0 {
			lists = append(lists, DiscoverList{Title: fmt.Sprintf("Popular this season (%s %d)", titleCase(season), year), Items: seasonal})
		}
		if len(lists) == 0 {
			if err == nil {
				err = serr
			}
			return nil, err
		}
		return lists, nil
	case provider.ModeManga:
		items, err := c.anilistDiscover(ctx, "MANGA", "TRENDING_DESC", "", 0)
		if err != nil || len(items) == 0 {
			return nil, err
		}
		return []DiscoverList{{Title: "Trending manga", Items: items}}, nil
	case provider.ModeMovies:
		items, err := c.tmdbTrending(ctx, "movie")
		if err != nil || len(items) == 0 {
			return nil, err
		}
		return []DiscoverList{{Title: "Trending this week", Items: items}}, nil
	case provider.ModeTV:
		items, err := c.tmdbTrending(ctx, "tv")
		if err != nil || len(items) == 0 {
			return nil, err
		}
		return []DiscoverList{{Title: "Trending this week", Items: items}}, nil
	}
	return nil, nil
}

// AniListSeason maps a date to AniList's broadcast season: quarters
// starting in January (WINTER), April, July and October (FALL).
func AniListSeason(t time.Time) (string, int) {
	seasons := [4]string{"WINTER", "SPRING", "SUMMER", "FALL"}
	return seasons[(int(t.Month())-1)/3], t.Year()
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return s[:1] + strings.ToLower(s[1:])
}

func (c *Client) anilistDiscover(ctx context.Context, mediaType, sort, season string, year int) ([]DiscoverItem, error) {
	query := `
query ($type: MediaType, $sort: [MediaSort], $season: MediaSeason, $seasonYear: Int, $perPage: Int) {
  Page(page: 1, perPage: $perPage) {
    media(type: $type, sort: $sort, season: $season, seasonYear: $seasonYear, isAdult: false) {
      id
      title { romaji english userPreferred }
      format
      averageScore
      seasonYear
      startDate { year }
    }
  }
}`
	vars := map[string]any{"type": mediaType, "sort": []string{sort}, "perPage": discoverPerList}
	if season != "" {
		vars["season"] = season
		vars["seasonYear"] = year
	}
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.anilistEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", config.AniListAuthBase)
	req.Header.Set("Referer", config.AniListReferer)
	req.Header.Set("User-Agent", config.DesktopUserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anilist discover returned %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Page struct {
				Media []struct {
					ID    int `json:"id"`
					Title struct {
						Romaji        string `json:"romaji"`
						English       string `json:"english"`
						UserPreferred string `json:"userPreferred"`
					} `json:"title"`
					Format       string `json:"format"`
					AverageScore int    `json:"averageScore"`
					SeasonYear   int    `json:"seasonYear"`
					StartDate    struct {
						Year int `json:"year"`
					} `json:"startDate"`
				} `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode anilist discover: %w", err)
	}
	var items []DiscoverItem
	for _, m := range out.Data.Page.Media {
		title := strings.TrimSpace(m.Title.English)
		if title == "" {
			title = strings.TrimSpace(m.Title.UserPreferred)
		}
		if title == "" {
			title = strings.TrimSpace(m.Title.Romaji)
		}
		if title == "" {
			continue
		}
		year := m.SeasonYear
		if year == 0 {
			year = m.StartDate.Year
		}
		items = append(items, DiscoverItem{
			Title: title, Year: year, Format: m.Format,
			Score: float64(m.AverageScore) / 10, AniListID: m.ID,
		})
	}
	return items, nil
}

func (c *Client) tmdbTrending(ctx context.Context, kind string) ([]DiscoverItem, error) {
	if c.tmdbPool == nil {
		return nil, fmt.Errorf("no tmdb key pool")
	}
	key, err := c.tmdbPool.NextKey()
	if err != nil || key == "" {
		return nil, fmt.Errorf("no tmdb key available")
	}
	endpoint := fmt.Sprintf("%s/trending/%s/week?api_key=%s", c.tmdbBase, kind, url.QueryEscape(key))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", config.DesktopUserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb trending returned %d", resp.StatusCode)
	}
	var out struct {
		Results []struct {
			ID           int     `json:"id"`
			Title        string  `json:"title"`
			Name         string  `json:"name"`
			ReleaseDate  string  `json:"release_date"`
			FirstAirDate string  `json:"first_air_date"`
			VoteAverage  float64 `json:"vote_average"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode tmdb trending: %w", err)
	}
	var items []DiscoverItem
	for _, r := range out.Results {
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = strings.TrimSpace(r.Name)
		}
		if title == "" {
			continue
		}
		date := r.ReleaseDate
		if date == "" {
			date = r.FirstAirDate
		}
		year := 0
		if len(date) >= 4 {
			fmt.Sscanf(date[:4], "%d", &year)
		}
		items = append(items, DiscoverItem{Title: title, Year: year, Score: r.VoteAverage, TMDBID: r.ID})
		if len(items) == discoverPerList {
			break
		}
	}
	return items, nil
}
