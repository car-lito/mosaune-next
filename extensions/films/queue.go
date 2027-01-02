package films

import (
	"context"
	"fmt"
	"hash/fnv"
	"net/http"

	"mosaune/internal/extension"
)

// The queue of a collection (extension.VideoQueue): its films of the
// library, in the order of its page. It is made when asked, from the
// collection as it is then, and by the same code as the page. The files are
// not opened: that would wake the disk for the whole collection.

func (c collection) playable() []entry {
	out := make([]entry, 0, len(c.Members))
	for _, m := range c.Members {
		if m.where == inLibrary {
			out = append(out, m.film)
		}
	}
	return out
}

// queueAddress is that of the queue of c, from a page whose way to the
// section is up, and the script that plays it: "" without a film or a player
// for it. The version follows the films and their order: once they changed,
// the page offers the new list, not to pause the one started before. The
// answer does not depend on it.
func (r *running) queueAddress(c collection, up string) (address, script string) {
	films := c.playable()
	if len(films) == 0 || r.env.Services == nil {
		return "", ""
	}
	player, ok := r.env.Services.Provider(extension.VideoQueue)
	if !ok {
		return "", ""
	}
	h := fnv.New64a()
	for _, f := range films {
		h.Write([]byte(f.ID))
	}
	where := "collections/"
	if c.Kind == kindAuto {
		where += "auto/"
	}
	return fmt.Sprintf("%s%s%s/file?version=%016x", up, where, c.Ref, h.Sum64()), player + "lecteur.js"
}

func (r *running) writeQueue(w http.ResponseWriter, ctx context.Context, c collection) {
	films := c.playable()
	q := extension.Queue{Title: c.Title, Items: make([]extension.QueueItem, len(films))}
	for i, k := range r.cards(ctx, films) {
		q.Items[i] = extension.QueueItem{Source: "/x/" + extID + "/fichier/" + films[i].ID, Type: mimeType(films[i].Path), Title: k.Title, Image: k.Image}
		if k.Year > 0 {
			q.Items[i].Title += fmt.Sprintf(" (%d)", k.Year)
		}
	}
	if err := extension.WriteQueue(w, q); err != nil {
		r.env.Log.Printf("file de lecture d’une collection : %v", err)
	}
}

// manualQueue gives the queue of a collection of the user (GET
// collections/{id}/file).
func (r *running) manualQueue(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	c, _ := r.manual.get(id)
	if c == nil {
		http.NotFound(w, req)
		return
	}
	r.writeQueue(w, req.Context(), makeManual(id, c, byID(r.entries(req.Context()))))
}

// autoQueue gives that of an automatic one (GET collections/auto/{ref}/file),
// as long as its page shows it. Whether its absent films are hidden changes
// nothing.
func (r *running) autoQueue(w http.ResponseWriter, req *http.Request) {
	ctx, ref := req.Context(), req.PathValue("ref")
	choices, readable := r.auto.choices()
	if !collectionRef.MatchString(ref) || !readable || !choices.wants(ref) || r.env.Services == nil {
		http.NotFound(w, req)
		return
	}
	// Not Services.Collection: it reads the texts from the disk, and has the
	// source obtain first what it does not know.
	known, ok := r.env.Services.Collections(ctx, extension.KindFilm, []string{ref})[ref]
	c, found := r.buildAuto(r.entries(ctx), ref, known, ok)
	if !found {
		http.NotFound(w, req)
		return
	}
	r.writeQueue(w, ctx, c)
}
