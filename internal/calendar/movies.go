package calendar

import (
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

// movieTMDBPages bounds how many popularity-sorted TMDB pages (20 films
// each) feed one week of the movie calendar: enough for every release
// people talk about, without listing every festival short.
const movieTMDBPages = 3

// FetchMoviesWeek lists films premiering in the days-long window from
// start. TMDB comes first because it carries posters, synopses and a
// popularity order; Trakt's movie calendar is the fallback when no TMDB
// key is available or TMDB fails.
func (c *Client) FetchMoviesWeek(ctx context.Context, start time.Time, days int) ([]Release, error) {
	if days <= 0 {
		days = 7
	}
	releases, err := c.fetchMoviesTMDB(ctx, start, days)
	if err == nil && len(releases) > 0 {
		return releases, nil
	}
	if err != nil {
		calLog.Debug("tmdb movie calendar failed; trying trakt", "err", err)
	}
	return c.fetchMoviesTrakt(ctx, start, days)
}

// releaseDay turns a bare YYYY-MM-DD release date into local midnight of
// that day, so the film lands on the right day column wherever the
// viewer is. Films have no broadcast time.
func releaseDay(date string) (time.Time, bool) {
	d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return d.UTC(), true
}

func (c *Client) fetchMoviesTMDB(ctx context.Context, start time.Time, days int) ([]Release, error) {
	if c.tmdbPool == nil {
		return nil, fmt.Errorf("no tmdb key pool")
	}
	apiKey, err := c.tmdbPool.NextKey()
	if err != nil || apiKey == "" {
		return nil, fmt.Errorf("no tmdb key available")
	}
	from := start.Format("2006-01-02")
	to := start.AddDate(0, 0, days-1).Format("2006-01-02")

	type tmdbMovie struct {
		ID            int     `json:"id"`
		Title         string  `json:"title"`
		OriginalTitle string  `json:"original_title"`
		Overview      string  `json:"overview"`
		PosterPath    string  `json:"poster_path"`
		ReleaseDate   string  `json:"release_date"`
		VoteAverage   float64 `json:"vote_average"`
		OriginalLang  string  `json:"original_language"`
	}

	var releases []Release
	seen := make(map[int]bool)
	for page := 1; page <= movieTMDBPages; page++ {
		q := url.Values{}
		q.Set("api_key", apiKey)
		q.Set("primary_release_date.gte", from)
		q.Set("primary_release_date.lte", to)
		q.Set("sort_by", "popularity.desc")
		q.Set("include_adult", "false")
		q.Set("page", fmt.Sprint(page))
		endpoint := c.tmdbBase + "/discover/movie?" + q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", config.DesktopUserAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		var body struct {
			Page       int         `json:"page"`
			TotalPages int         `json:"total_pages"`
			Results    []tmdbMovie `json:"results"`
		}
		status := resp.StatusCode
		decodeErr := json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if status != http.StatusOK {
			if page == 1 {
				return nil, fmt.Errorf("tmdb discover/movie returned %d", status)
			}
			break
		}
		if decodeErr != nil {
			if page == 1 {
				return nil, fmt.Errorf("decode tmdb discover/movie: %w", decodeErr)
			}
			break
		}

		for _, mv := range body.Results {
			title := strings.TrimSpace(mv.Title)
			if title == "" || seen[mv.ID] {
				continue
			}
			// Posterless entries are almost always tiny local releases
			// that no provider will have; they only bury real films.
			if mv.PosterPath == "" {
				continue
			}
			day, ok := releaseDay(mv.ReleaseDate)
			if !ok {
				continue
			}
			seen[mv.ID] = true
			original := strings.TrimSpace(mv.OriginalTitle)
			if original == title {
				original = ""
			}
			releases = append(releases, Release{
				ID:          fmt.Sprintf("tmdb-movie:%d", mv.ID),
				Title:       title,
				RomajiTitle: original,
				Mode:        provider.ModeMovies,
				AiringAt:    day,
				TMDBID:      mv.ID,
				CoverURL:    config.TMDBImageBase + "w500" + mv.PosterPath,
				Country:     strings.ToUpper(mv.OriginalLang),
				Status:      "Premiere",
				Description: cleanDescription(mv.Overview),
				Rating:      mv.VoteAverage,
			})
		}
		if body.TotalPages <= page {
			break
		}
	}
	return releases, nil
}

func (c *Client) fetchMoviesTrakt(ctx context.Context, start time.Time, days int) ([]Release, error) {
	traktURL := fmt.Sprintf("%s/calendars/all/movies/%s/%d", c.traktEndpoint, start.Format("2006-01-02"), days)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, traktURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create trakt movie request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("trakt-api-version", "2")
	if c.traktClientID != "" {
		req.Header.Set("trakt-api-key", c.traktClientID)
	}
	req.Header.Set("User-Agent", config.DesktopUserAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("trakt movie calendar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("trakt movie calendar returned %d", resp.StatusCode)
	}

	var items []struct {
		Released string `json:"released"`
		Movie    struct {
			Title string `json:"title"`
			Year  int    `json:"year"`
			IDs   struct {
				Trakt int `json:"trakt"`
				TMDB  int `json:"tmdb"`
			} `json:"ids"`
		} `json:"movie"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, fmt.Errorf("decode trakt movie calendar: %w", err)
	}

	var releases []Release
	seen := make(map[int]bool)
	for _, item := range items {
		title := strings.TrimSpace(item.Movie.Title)
		if title == "" || seen[item.Movie.IDs.Trakt] {
			continue
		}
		day, ok := releaseDay(item.Released)
		if !ok {
			continue
		}
		seen[item.Movie.IDs.Trakt] = true
		releases = append(releases, Release{
			ID:       fmt.Sprintf("trakt-movie:%d", item.Movie.IDs.Trakt),
			Title:    title,
			Mode:     provider.ModeMovies,
			AiringAt: day,
			TMDBID:   item.Movie.IDs.TMDB,
			Status:   "Premiere",
		})
	}
	return releases, nil
}
