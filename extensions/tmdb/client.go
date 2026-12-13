package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Hosts called by this extension, and nothing else.
const (
	apiBase   = "https://api.themoviedb.org"
	imageBase = "https://image.tmdb.org"
	language  = "fr-FR"
)

const (
	maxJSON        = 2 << 20 // a details answer is a few tens of KiB
	maxImage       = 4 << 20
	maxCast        = 12                    // people shown in the cast row
	maxSuggestions = 12                    // films suggested under the details
	minGap         = 50 * time.Millisecond // TMDB allows about 50 requests per second
)

// Key is a TMDB credential: an API key (v3, 32 hexadecimal characters) or a
// read access token (v4). Only surrounding spaces are removed from what the
// user pastes; the rest is kept as is.
type Key struct {
	Kind  string `json:"kind"` // "v3" or "v4"
	Value string `json:"value"`
}

var (
	v3Key   = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
	v4Token = regexp.MustCompile(`^[A-Za-z0-9._-]{40,}$`)
)

// ParseKey recognises a pasted credential.
func ParseKey(s string) (Key, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return Key{}, errEmptyKey
	case v3Key.MatchString(s):
		return Key{Kind: "v3", Value: s}, nil
	case len(s) <= 2048 && v4Token.MatchString(s):
		return Key{Kind: "v4", Value: s}, nil
	}
	return Key{}, errKeyFormat
}

var (
	errEmptyKey  = errors.New("Saisissez une clé : un champ vide ne retire pas la clé enregistrée.")
	errKeyFormat = errors.New("Ce texte n’a pas la forme d’une clé TMDB : une clé API (32 caractères) ou un jeton d’accès en lecture.")
	errRefused   = errors.New("TMDB refuse cette clé. Vérifiez-la dans les réglages de votre compte TMDB.")
	errBusy      = errors.New("TMDB demande une pause. Réessayez dans un moment.")
	errNotFound  = errors.New("introuvable sur TMDB")
)

// client calls TMDB. The addresses can only be changed by the tests.
type client struct {
	http   *http.Client
	api    string
	images string

	mu   sync.Mutex
	last time.Time
}

func newClient() *client {
	return &client{
		http: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirection refusée") },
		},
		api:    apiBase,
		images: imageBase,
	}
}

// wait spaces the calls out.
func (c *client) wait(ctx context.Context) error {
	c.mu.Lock()
	next := c.last.Add(minGap)
	now := time.Now()
	if next.Before(now) {
		next = now
	}
	c.last = next
	c.mu.Unlock()
	t := time.NewTimer(time.Until(next))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// get calls an API endpoint and decodes its JSON answer into out.
func (c *client) get(ctx context.Context, key Key, endpoint string, params url.Values, out any) error {
	if err := c.wait(ctx); err != nil {
		return err
	}
	if params == nil {
		params = url.Values{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+endpoint, nil)
	if err != nil {
		return err
	}
	if key.Kind == "v3" {
		params.Set("api_key", key.Value)
	} else {
		req.Header.Set("Authorization", "Bearer "+key.Value)
	}
	req.URL.RawQuery = params.Encode()
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// The error text holds the address, and with a v3 key the key itself.
		return errors.New("TMDB ne répond pas.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return errRefused
	case http.StatusNotFound:
		return errNotFound
	case http.StatusTooManyRequests:
		return errBusy
	default:
		return fmt.Errorf("TMDB a répondu %d.", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxJSON+1))
	if err != nil {
		return errors.New("Réponse TMDB interrompue.")
	}
	if len(body) > maxJSON {
		return errors.New("Réponse TMDB trop grande.")
	}
	if json.Unmarshal(body, out) != nil {
		return errors.New("Réponse TMDB illisible.")
	}
	return nil
}

// check verifies that TMDB accepts the key.
func (c *client) check(ctx context.Context, key Key) error {
	var out struct {
		Success bool `json:"success"`
	}
	if err := c.get(ctx, key, "/3/authentication", nil, &out); err != nil {
		return err
	}
	if !out.Success {
		return errRefused
	}
	return nil
}

type searchResult struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date"`
}

// Details is what the detail page shows.
type Details struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	Runtime       int     `json:"runtime"`
	Overview      string  `json:"overview"`
	PosterPath    string  `json:"poster_path"`
	BackdropPath  string  `json:"backdrop_path"`
	VoteAverage   float64 `json:"vote_average"`
	VoteCount     int     `json:"vote_count"`
	Genres        []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Credits struct {
		Cast []struct {
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
		} `json:"cast"`
		Crew []struct {
			Name string `json:"name"`
			Job  string `json:"job"`
		} `json:"crew"`
	} `json:"credits"`
	// Films suggested by TMDB: its recommendations, or the similar films
	// when it has none. trim keeps them in Recommendations only.
	Recommendations struct {
		Results []Suggestion `json:"results"`
	} `json:"recommendations"`
	Similar *struct {
		Results []Suggestion `json:"results"`
	} `json:"similar,omitempty"`
}

// Suggestion is a film suggested next to another one.
type Suggestion struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
	PosterPath    string `json:"poster_path"`
}

// find looks a film up by title and year and returns its details.
func (c *client) find(ctx context.Context, key Key, title string, year int) (Details, error) {
	params := url.Values{"query": {title}, "language": {language}, "include_adult": {"false"}}
	if year > 0 {
		params.Set("year", fmt.Sprint(year))
	}
	var found struct {
		Results []searchResult `json:"results"`
	}
	if err := c.get(ctx, key, "/3/search/movie", params, &found); err != nil {
		return Details{}, err
	}
	id, ok := choose(found.Results, year)
	if !ok {
		return Details{}, errNotFound
	}
	var d Details
	err := c.get(ctx, key, fmt.Sprintf("/3/movie/%d", id), url.Values{"language": {language}, "append_to_response": {"credits,recommendations,similar"}}, &d)
	if err != nil {
		return Details{}, err
	}
	trim(&d)
	return d, nil
}

// choose takes the first result of the right year. TMDB already sorts by
// relevance; a year that differs is not taken as a match.
func choose(results []searchResult, year int) (int, bool) {
	for _, r := range results {
		if r.ID <= 0 {
			continue
		}
		if year == 0 || strings.HasPrefix(r.ReleaseDate, fmt.Sprint(year)) {
			return r.ID, true
		}
	}
	return 0, false
}

// trim keeps what the page shows, so that the cache stays small.
func trim(d *Details) {
	if len(d.Credits.Cast) > maxCast {
		d.Credits.Cast = d.Credits.Cast[:maxCast]
	}
	crew := d.Credits.Crew[:0]
	for _, p := range d.Credits.Crew {
		if p.Job == "Director" {
			crew = append(crew, p)
		}
	}
	d.Credits.Crew = crew
	d.PosterPath = imagePath(d.PosterPath)
	d.BackdropPath = imagePath(d.BackdropPath)
	for i := range d.Credits.Cast {
		d.Credits.Cast[i].ProfilePath = imagePath(d.Credits.Cast[i].ProfilePath)
	}
	suggested := d.Recommendations.Results
	if len(suggested) == 0 && d.Similar != nil {
		suggested = d.Similar.Results
	}
	d.Similar = nil
	kept := []Suggestion{}
	for _, s := range suggested {
		if s.ID <= 0 || s.ID == d.ID || strings.TrimSpace(s.Title) == "" {
			continue
		}
		s.PosterPath = imagePath(s.PosterPath)
		kept = append(kept, s)
		if len(kept) == maxSuggestions {
			break
		}
	}
	d.Recommendations.Results = kept
}

// imagePath keeps an image name only if it has the expected form.
func imagePath(p string) string {
	if !posterFile.MatchString(strings.TrimPrefix(p, "/")) {
		return ""
	}
	return p
}

// Images served through Mosaune: posters, backdrops and portraits share the
// same names and sizes on TMDB's image server.
var (
	posterFile  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)
	posterSizes = map[string]bool{"w185": true, "w342": true, "w500": true, "w780": true}
)

// poster downloads a poster image. Images need no key.
func (c *client) poster(ctx context.Context, size, file string) ([]byte, string, error) {
	if !posterSizes[size] || !posterFile.MatchString(file) {
		return nil, "", errNotFound
	}
	if err := c.wait(ctx); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.images+"/t/p/"+size+"/"+file, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, "", errors.New("TMDB ne répond pas.")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, "", errNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("TMDB a répondu %d.", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
	if err != nil || len(body) > maxImage {
		return nil, "", errors.New("Image TMDB trop grande ou interrompue.")
	}
	// The type comes from the content, not from the answer's headers.
	switch {
	case len(body) > 3 && body[0] == 0xFF && body[1] == 0xD8 && body[2] == 0xFF:
		return body, "image/jpeg", nil
	case len(body) > 8 && string(body[:8]) == "\x89PNG\r\n\x1a\n":
		return body, "image/png", nil
	}
	return nil, "", errors.New("Image TMDB illisible.")
}
