package core

import (
	"context"
	"strings"

	"mosaune/internal/extension"
)

// Collections: what the sources say of them, checked like the results of a
// search, and what their owner wants of them (extension.CollectionOwner).

// Bounds of a collection given by a source.
const (
	maxCollectionItems    = 200
	maxCollectionTitle    = 200
	maxCollectionOverview = 5000
	maxCollectionPictures = 60 // of each kind
	maxPictureName        = 100
)

func isCollector(r extension.Running) bool { _, ok := r.(extension.Collector); return ok }
func isCollectionOwner(r extension.Running) bool {
	_, ok := r.(extension.CollectionOwner)
	return ok
}

func isCollectionNamer(r extension.Running) bool { _, ok := r.(extension.CollectionNamer); return ok }
func isCollectionIllustrator(r extension.Running) bool {
	_, ok := r.(extension.CollectionIllustrator)
	return ok
}

// Collections implements extension.Services. Each source is asked only for
// the collections it names, so that no other one can answer for them.
func (e *Extensions) Collections(ctx context.Context, kind string, ids []string) map[string]extension.Collection {
	out := map[string]extension.Collection{}
	for _, source := range e.wanted(isCollector) {
		var own []string
		for _, id := range ids {
			if qualified(source, id) != "" {
				own = append(own, id)
			}
		}
		if own == nil {
			continue
		}
		h, ok := e.holdOne(ctx, source, isCollector)
		if !ok {
			continue
		}
		found := h.run.(extension.Collector).Collections(h.ctx, kind, own)
		gone := h.ctx.Err() != nil
		h.release()
		if gone {
			continue
		}
		for _, id := range own {
			if c, ok := found[id]; ok {
				if c, ok = e.checkCollection(source, kind, c); ok {
					c.Overview, c.Backdrop = "", ""
					out[id] = c
				}
			}
		}
	}
	return out
}

// Collection implements extension.Services.
func (e *Extensions) Collection(ctx context.Context, kind, id string) (extension.Collection, bool) {
	for _, source := range e.wanted(isCollector) {
		if qualified(source, id) == "" {
			continue
		}
		h, ok := e.holdOne(ctx, source, isCollector)
		if !ok {
			continue
		}
		c, ok := h.run.(extension.Collector).Collection(h.ctx, kind, id)
		gone := h.ctx.Err() != nil
		h.release()
		if gone || !ok {
			return extension.Collection{}, false
		}
		return e.checkCollection(source, kind, c)
	}
	return extension.Collection{}, false
}

// CollectionWanted implements extension.Services. The owner is asked without
// the lock.
func (e *Extensions) CollectionWanted(kind, id string) bool {
	for _, owner := range e.wanted(isCollectionOwner) {
		h, ok := e.holdOne(context.Background(), owner, isCollectionOwner)
		if !ok {
			continue
		}
		wanted := h.run.(extension.CollectionOwner).CollectionWanted(kind, id)
		h.release()
		if wanted {
			return true
		}
	}
	return false
}

// CollectionTitle implements extension.Services.
func (e *Extensions) CollectionTitle(kind, id string) string {
	for _, owner := range e.wanted(isCollectionNamer) {
		h, ok := e.holdOne(context.Background(), owner, isCollectionNamer)
		if !ok {
			continue
		}
		title := cleanLabel(h.run.(extension.CollectionNamer).CollectionTitle(kind, id), maxCollectionTitle, "")
		h.release()
		if title != "" {
			return title
		}
	}
	return ""
}

// CollectionPictures implements extension.Services.
func (e *Extensions) CollectionPictures(ctx context.Context, kind, id string) (extension.CollectionPictures, error) {
	for _, source := range e.wanted(isCollectionIllustrator) {
		if qualified(source, id) == "" {
			continue
		}
		h, ok := e.holdOne(ctx, source, isCollectionIllustrator)
		if !ok {
			continue
		}
		found, err := h.run.(extension.CollectionIllustrator).CollectionPictures(h.ctx, kind, id)
		gone := h.ctx.Err() != nil
		h.release()
		switch {
		case ctx.Err() != nil:
			return extension.CollectionPictures{}, ctx.Err()
		case gone:
			return extension.CollectionPictures{}, extension.ErrNoPictures
		case err != nil:
			return extension.CollectionPictures{}, err
		}
		return extension.CollectionPictures{Posters: checkPictures(found.Posters), Backdrops: checkPictures(found.Backdrops), Note: cleanLabel(found.Note, maxCollectionTitle, "")}, nil
	}
	return extension.CollectionPictures{}, extension.ErrNoPictures
}

func checkPictures(list []extension.CollectionPicture) []extension.CollectionPicture {
	var out []extension.CollectionPicture
	seen := map[string]bool{}
	for _, p := range list {
		img, ok := localPath(p.Image)
		if !ok || p.Name == "" || len(p.Name) > maxPictureName || !cleanText(p.Name) || seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		out = append(out, extension.CollectionPicture{Name: p.Name, Image: img, Label: cleanLabel(p.Label, maxCollectionTitle, "")})
		if len(out) == maxCollectionPictures {
			break
		}
	}
	return out
}

// CollectionPicture implements extension.Services.
func (e *Extensions) CollectionPicture(kind, id, name string, wide bool) string {
	for _, source := range e.wanted(isCollectionIllustrator) {
		if qualified(source, id) == "" {
			continue
		}
		h, ok := e.holdOne(context.Background(), source, isCollectionIllustrator)
		if !ok {
			continue
		}
		img, _ := localPath(h.run.(extension.CollectionIllustrator).CollectionPicture(kind, id, name, wide))
		h.release()
		return img
	}
	return ""
}

// checkCollection keeps what can be shown of c, false without a title. An
// item left out makes it incomplete: a total would be wrong. The slices of
// the source are not changed in place.
func (e *Extensions) checkCollection(source, kind string, c extension.Collection) (extension.Collection, bool) {
	out := extension.Collection{Title: cleanLabel(c.Title, maxCollectionTitle, ""), Overview: cleanOverview(c.Overview), Complete: c.Complete, Source: e.available[source].Manifest().Name}
	if out.Title == "" {
		return out, false
	}
	out.Image, _ = localPath(c.Image)
	out.Backdrop, _ = localPath(c.Backdrop)
	for _, it := range c.Items {
		r, ok := checkResult(it.Result)
		if !ok || r.Kind != kind || len(out.Items) == maxCollectionItems {
			out.Complete = false
			continue
		}
		r.ID = qualified(source, r.ID)
		if _, in := e.catalog.at(r.Local); !in {
			r.Local = ""
		}
		r.InLibrary = r.Local != ""
		out.Items = append(out.Items, extension.CollectionItem{Result: r, Unsure: it.Unsure && r.Local == ""})
	}
	return out, true
}

// cleanOverview is cleanLabel keeping the paragraphs.
func cleanOverview(s string) string {
	var out []string
	for _, p := range strings.Split(s, "\n") {
		if p = cleanLabel(p, maxCollectionOverview, ""); p != "" {
			out = append(out, p)
		}
	}
	s = strings.Join(out, "\n")
	if r := []rune(s); len(r) > maxCollectionOverview {
		s = string(r[:maxCollectionOverview-1]) + "…"
	}
	return s
}
