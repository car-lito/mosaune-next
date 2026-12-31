package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// The posters and backdrops of a saga, for the user to choose from. TMDB
// gives both with one call, made only when the choice is opened, then kept
// for a month (foundTTL). The pages of the collections never ask for them.

const (
	sagaPicturesDir    = "collections-images"
	sagaPicturesFormat = 1
	picturesWait       = 20 * time.Second
)

// savedPictures is the file of the pictures of a saga.
type savedPictures struct {
	Format    int       `json:"format"`
	Fetched   time.Time `json:"fetched"`
	ID        int       `json:"id"`
	Posters   []Image   `json:"posters"`
	Backdrops []Image   `json:"backdrops"`
}

func (p savedPictures) fresh(now time.Time) bool {
	return now.Sub(p.Fetched) < foundTTL && !p.Fetched.After(now.Add(clockMargin))
}

// pictureAsks are the calls in progress: those who open the choice meanwhile,
// from the other tab or another page, wait for the same answer.
type pictureAsks struct {
	mu sync.Mutex
	of map[int]*pictureAsk
}

type pictureAsk struct {
	rev  int // of the key
	done chan struct{}
	list savedPictures // once done
	err  error
}

func (r *running) readPictures(id int) (savedPictures, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, sagaPicturesDir, sagaName(id)))
	var p savedPictures
	if err != nil || len(raw) > maxJSON || json.Unmarshal(raw, &p) != nil || p.Format != sagaPicturesFormat || p.ID != id || p.Posters == nil || p.Backdrops == nil {
		return savedPictures{}, false
	}
	p.Posters, p.Backdrops = images(p.Posters), images(p.Backdrops)
	return p, true
}

// CollectionPictures implements extension.CollectionIllustrator.
func (r *running) CollectionPictures(ctx context.Context, kind, id string) (extension.CollectionPictures, error) {
	n := sagaID(id)
	if kind != extension.KindFilm || n == 0 {
		return extension.CollectionPictures{}, extension.ErrNoPictures
	}
	kept, ok := r.readPictures(n)
	if ok && kept.fresh(time.Now()) {
		return kept.offer(""), nil
	}
	list, err := r.askPictures(ctx, n)
	switch {
	case err == nil:
		return list.offer(""), nil
	case ctx.Err() != nil:
		return extension.CollectionPictures{}, ctx.Err()
	case ok && !errors.Is(err, errUnwanted):
		return kept.offer("Liste du " + r.env.Zone.In(kept.Fetched).Format("02/01/2006") + " ; mise à jour impossible : " + err.Error()), nil
	}
	return extension.CollectionPictures{}, err
}

// askPictures joins the call in progress for this saga, or makes one. It goes
// on when the page that asked is left: its answer is of use to the next one.
func (r *running) askPictures(ctx context.Context, id int) (savedPictures, error) {
	s := r.session()
	if s.key == nil {
		return savedPictures{}, errNoKey
	}
	r.asks.mu.Lock()
	a := r.asks.of[id]
	if a == nil || a.rev != s.rev {
		a = &pictureAsk{rev: s.rev, done: make(chan struct{})}
		if r.asks.of == nil {
			r.asks.of = map[int]*pictureAsk{}
		}
		r.asks.of[id] = a
		r.wg.Add(1) // from a request: Close comes after it
		go func() {
			defer r.wg.Done()
			a.list, a.err = r.fetchPictures(s, id)
			r.asks.mu.Lock()
			if r.asks.of[id] == a {
				delete(r.asks.of, id)
			}
			r.asks.mu.Unlock()
			close(a.done)
		}()
	}
	r.asks.mu.Unlock()
	select {
	case <-ctx.Done():
		return savedPictures{}, ctx.Err()
	case <-a.done:
		return a.list, a.err
	}
}

func (r *running) fetchPictures(s session, id int) (savedPictures, error) {
	// Another call may have ended just before this one began.
	if p, ok := r.readPictures(id); ok && p.fresh(time.Now()) {
		return p, nil
	}
	ctx, stop := context.WithTimeout(s.ctx, picturesWait)
	defer stop()
	p, err := r.client.sagaPictures(ctx, *s.key, id, func() bool {
		return r.env.Services.CollectionWanted(extension.KindFilm, qualify(id))
	})
	if s.ctx.Err() != nil {
		return savedPictures{}, errKeyChanged
	}
	if err != nil {
		return savedPictures{}, err
	}
	answered()
	p.Format, p.Fetched = sagaPicturesFormat, time.Now().UTC()
	raw, err := json.Marshal(p)
	if err != nil {
		return savedPictures{}, err
	}
	if !r.saveCache(s.rev, sagaPicturesDir, sagaName(id), raw) {
		return savedPictures{}, errKeyChanged
	}
	return p, nil
}

// sagaPictures asks TMDB for the pictures of a saga.
func (c *client) sagaPictures(ctx context.Context, key Key, id int, wanted func() bool) (savedPictures, error) {
	var p savedPictures
	params := url.Values{"language": {language}, "include_image_language": {imageLanguages}}
	if err := c.getIf(ctx, key, "/3/collection/"+strconv.Itoa(id)+"/images", params, &p, wanted); err != nil {
		return savedPictures{}, err
	}
	// A saga without pictures has two empty lists. One missing says nothing:
	// it must not replace the list kept.
	if p.ID != id || p.Posters == nil || p.Backdrops == nil {
		return savedPictures{}, errIncomplete
	}
	// Sorted before the limit: a French poster is never cut by the others.
	p.Posters = images(byLanguage(p.Posters, "fr", ""))
	p.Backdrops = images(byLanguage(p.Backdrops, "", "fr"))
	return p, nil
}

// byLanguage puts the images of these languages first, in this order; "" are
// those without text. The order of TMDB is kept among each.
func byLanguage(list []Image, first ...string) []Image {
	out := slices.Clone(list)
	rank := func(im Image) int {
		if i := slices.Index(first, im.Language); i >= 0 {
			return i
		}
		return len(first)
	}
	slices.SortStableFunc(out, func(a, b Image) int { return rank(a) - rank(b) })
	return out
}

func (p savedPictures) offer(note string) extension.CollectionPictures {
	list := func(images []Image, name, size string) []extension.CollectionPicture {
		out := make([]extension.CollectionPicture, len(images))
		for i, im := range images {
			file := strings.TrimPrefix(im.FilePath, "/")
			out[i] = extension.CollectionPicture{Name: file, Image: prefix + "affiche/" + size + "/" + file, Label: fmt.Sprintf("%s %d", name, i+1)}
			if im.Language != "" {
				out[i].Label += " (" + im.Language + ")"
			}
		}
		return out
	}
	return extension.CollectionPictures{Posters: list(p.Posters, "Affiche", "w185"), Backdrops: list(p.Backdrops, "Fond", "w300"), Note: note}
}

// CollectionPicture implements extension.CollectionIllustrator, in the sizes
// of sagaViewer.
func (r *running) CollectionPicture(kind, id, name string, wide bool) string {
	if kind != extension.KindFilm || sagaID(id) == 0 || !posterFile.MatchString(name) {
		return ""
	}
	if wide {
		return prefix + "affiche/w780/" + name
	}
	return prefix + "affiche/w342/" + name
}
