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
	// Images in French, in English, and without text.
	imageLanguages = "fr,en,null"
)

const (
	maxJSON        = 2 << 20 // a details answer is a few tens of KiB
	maxImage       = 4 << 20
	maxCast        = 12                    // people shown in the cast row
	maxSuggestions = 12                    // films suggested under the details
	maxImages      = 30                    // images of each kind offered in the edit window
	maxCrew        = 6                     // people kept for each job
	maxKeywords    = 60                    // keywords kept of a film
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
	return c.getIf(ctx, key, endpoint, params, out, nil)
}

// errUnwanted: the call was given up before being sent.
var errUnwanted = errors.New("Demande abandonnée.")

// getIf is get for a call that may lose its reason while it waits for its
// turn: still, if any, is asked after the wait, just before sending.
func (c *client) getIf(ctx context.Context, key Key, endpoint string, params url.Values, out any, still func() bool) error {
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
	if still != nil && !still() {
		return errUnwanted
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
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
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
	PosterPath    string `json:"poster_path"`
	// A person, found by find: MediaType "person".
	MediaType   string `json:"media_type"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
	Department  string `json:"known_for_department"`
}

// Media types of find.
const (
	mediaFilm   = "movie"
	mediaPerson = "person"
)

// Details is what the detail page shows.
type Details struct {
	// fetched: when TMDB gave these details, kept beside them in the cache;
	// the zero time when unknown.
	fetched time.Time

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
	Genres        []named `json:"genres"`
	Countries     []named `json:"production_countries"`
	Companies     []named `json:"production_companies"`
	Collection    *named  `json:"belongs_to_collection"`
	Keywords      struct {
		List []named `json:"keywords"`
	} `json:"keywords"`
	Credits struct {
		// ID is the TMDB person: it tells two people of the same name apart
		// (0 in the details saved before 0.13.0).
		Cast []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
		} `json:"cast"`
		Crew []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			Job         string `json:"job"`
			ProfilePath string `json:"profile_path"`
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
	// Images offered for the edit window, in TMDB's order (best rated
	// first), French, English and textless ones.
	Images struct {
		Posters   []Image `json:"posters"`
		Backdrops []Image `json:"backdrops"`
		Logos     []Image `json:"logos"`
	} `json:"images"`
}

// named is a genre, a studio, a collection or a keyword, with its TMDB
// identifier, or a country, with its code; both unknown in the details saved
// before 0.15.2.
type named struct {
	ID   int    `json:"id,omitempty"`
	Code string `json:"iso_3166_1,omitempty"`
	Name string `json:"name"`
}

// Image is one image TMDB offers for a film.
type Image struct {
	FilePath string `json:"file_path"`
	Language string `json:"iso_639_1"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// Suggestion is a film suggested next to another one.
type Suggestion struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
	PosterPath    string `json:"poster_path"`
}

// search lists the films TMDB finds for a title, of that year when known.
func (c *client) search(ctx context.Context, key Key, title string, year int) ([]searchResult, error) {
	params := url.Values{"query": {title}, "language": {language}, "include_adult": {"false"}}
	if year > 0 {
		params.Set("year", fmt.Sprint(year))
	}
	var found struct {
		Results []searchResult `json:"results"`
	}
	if err := c.get(ctx, key, "/3/search/movie", params, &found); err != nil {
		return nil, err
	}
	return found.Results, nil
}

// find lists what TMDB finds for the words typed: films, actors, or both in
// TMDB's order (its multi search). A person is kept only when TMDB knows them
// for acting: someone known for directing is not an actor of the filter.
func (c *client) find(ctx context.Context, key Key, text string, films, actors bool) ([]searchResult, error) {
	endpoint, media := "/3/search/multi", ""
	switch {
	case films && !actors:
		endpoint, media = "/3/search/movie", mediaFilm
	case actors && !films:
		endpoint, media = "/3/search/person", mediaPerson
	case !films:
		return nil, nil
	}
	params := url.Values{"query": {text}, "language": {language}, "include_adult": {"false"}}
	var found struct {
		Results []searchResult `json:"results"`
	}
	if err := c.get(ctx, key, endpoint, params, &found); err != nil {
		return nil, err
	}
	out := found.Results[:0]
	for _, f := range found.Results {
		if media != "" {
			f.MediaType = media
		}
		switch {
		case f.MediaType == mediaFilm:
		case f.MediaType == mediaPerson && f.Department == "Acting":
		default:
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// match finds the TMDB film of a title and year.
func (c *client) match(ctx context.Context, key Key, title string, year int) (searchResult, error) {
	results, err := c.search(ctx, key, title, year)
	if err != nil {
		return searchResult{}, err
	}
	i, ok := choose(results, year)
	if !ok {
		return searchResult{}, errNotFound
	}
	return results[i], nil
}

// details fetches what the page shows of one film.
func (c *client) details(ctx context.Context, key Key, id int) (Details, error) {
	var d Details
	params := url.Values{
		"language":               {language},
		"append_to_response":     {"credits,recommendations,similar,images,keywords"},
		"include_image_language": {imageLanguages},
	}
	if err := c.get(ctx, key, fmt.Sprintf("/3/movie/%d", id), params, &d); err != nil {
		return Details{}, err
	}
	if d.ID != id {
		return Details{}, errors.New("Réponse TMDB inattendue.")
	}
	trim(&d)
	return d, nil
}

// Person is what the page of a person shows of TMDB, besides the films of
// the library.
type Person struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Biography   string `json:"biography"`
	Birthday    string `json:"birthday"`
	Deathday    string `json:"deathday"`
	Birthplace  string `json:"place_of_birth"`
	ProfilePath string `json:"profile_path"`
	Department  string `json:"known_for_department"`
	// Credits as TMDB gives them, and as the pages saved before format 3
	// keep them; then grouped in Films, and dropped.
	Credits struct {
		Cast []PersonFilm `json:"cast"`
		Crew []PersonFilm `json:"crew"`
	} `json:"movie_credits,omitzero"`
	// Films, each once with all the roles. FilmsTotal is their number before
	// limitFilms, or unknownTotal.
	Films      []PersonCredit `json:"mosaune_films,omitempty"`
	FilmsTotal int            `json:"mosaune_films_total,omitempty"`
	// Known are the best known of Films, the first first (rankKnown). nil: a
	// page saved before 0.16.2, asked again when it is opened.
	Known []int `json:"mosaune_known"`
	// Portraits offered in the edit window of the person, TMDB's order
	// (best rated first).
	Images struct {
		Profiles []Image `json:"profiles"`
	} `json:"images"`
}

// PersonFilm is a film in the credits of a person: Character for the cast,
// Job for the crew.
type PersonFilm struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	PosterPath    string  `json:"poster_path"`
	Character     string  `json:"character,omitempty"`
	Job           string  `json:"job,omitempty"`
	Popularity    float64 `json:"popularity,omitempty"`
	Votes         int     `json:"vote_count,omitempty"`
}

// person fetches what the page of a person shows, with every film.
func (c *client) person(ctx context.Context, key Key, id int) (Person, error) {
	var p Person
	params := url.Values{"language": {language}, "append_to_response": {"movie_credits,images"}}
	if err := c.get(ctx, key, fmt.Sprintf("/3/person/%d", id), params, &p); err != nil {
		return Person{}, err
	}
	if p.ID != id {
		return Person{}, errors.New("Réponse TMDB inattendue.")
	}
	// An empty career has both lists, empty. Without them, the answer says
	// nothing of the films: it must not replace those already known.
	if p.Credits.Cast == nil || p.Credits.Crew == nil {
		return Person{}, errors.New("Réponse TMDB incomplète.")
	}
	trimPerson(&p)
	return p, nil
}

// trimPerson keeps what the page can show, so that the cache stays small.
func trimPerson(p *Person) {
	p.ProfilePath = imagePath(p.ProfilePath)
	p.Films = gatherFilms(p.Credits.Cast, p.Credits.Crew)
	p.FilmsTotal = len(p.Films)
	p.Credits.Cast, p.Credits.Crew = nil, nil
	profiles := []Image{}
	for _, im := range p.Images.Profiles {
		if im.FilePath = imagePath(im.FilePath); im.FilePath != "" && len(profiles) < maxImages {
			profiles = append(profiles, im)
		}
	}
	p.Images.Profiles = profiles
	p.Biography = cleanBiography(p.Biography)
}

// choose takes the first result of the right year. TMDB already sorts by
// relevance; a year that differs is not taken as a match.
func choose(results []searchResult, year int) (int, bool) {
	for i, r := range results {
		if r.ID <= 0 {
			continue
		}
		if year == 0 || strings.HasPrefix(r.ReleaseDate, fmt.Sprint(year)) {
			return i, true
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
	jobs := map[string]int{}
	for _, p := range d.Credits.Crew {
		if crewJobs[p.Job] != "" && jobs[p.Job] < maxCrew {
			jobs[p.Job]++
			crew = append(crew, p)
		}
	}
	d.Credits.Crew = crew
	d.Keywords.List = d.Keywords.List[:min(len(d.Keywords.List), maxKeywords)]
	d.Images.Posters = images(d.Images.Posters)
	d.Images.Backdrops = images(d.Images.Backdrops)
	d.Images.Logos = images(d.Images.Logos)
	d.PosterPath = imagePath(d.PosterPath)
	d.BackdropPath = imagePath(d.BackdropPath)
	for i := range d.Credits.Cast {
		d.Credits.Cast[i].ProfilePath = imagePath(d.Credits.Cast[i].ProfilePath)
		if d.Credits.Cast[i].ID < 0 || d.Credits.Cast[i].ID > maxTMDBID {
			d.Credits.Cast[i].ID = 0
		}
	}
	for i := range d.Credits.Crew {
		d.Credits.Crew[i].ProfilePath = imagePath(d.Credits.Crew[i].ProfilePath)
		if d.Credits.Crew[i].ID < 0 || d.Credits.Crew[i].ID > maxTMDBID {
			d.Credits.Crew[i].ID = 0
		}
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

// crewJobs are the jobs kept, with their group in the edit window.
var crewJobs = map[string]string{
	"Director":   "Réalisation",
	"Screenplay": "Scénario",
	"Writer":     "Scénario",
	"Producer":   "Production",
}

// images keeps the images whose name has the expected form (no SVG).
func images(list []Image) []Image {
	kept := []Image{}
	for _, im := range list {
		if imagePath(im.FilePath) == "" {
			continue
		}
		kept = append(kept, im)
		if len(kept) == maxImages {
			break
		}
	}
	return kept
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
	posterFile = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)
	// h632: portraits on the page of a person.
	posterSizes = map[string]bool{"w185": true, "w300": true, "w342": true, "w500": true, "w780": true, "h632": true}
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
