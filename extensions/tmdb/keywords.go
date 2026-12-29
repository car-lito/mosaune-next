package tmdb

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"mosaune/internal/extension"
)

// The check of the keywords, on the settings page: TMDB's documentation does
// not name them among what comes with the details of a film. It asks one
// film, exactly as the pages do, with the key saved: the key is neither
// asked again nor shown, and nothing is written.

// christmasFilm is "Home Alone" (1990), whose keywords name Christmas.
const christmasFilm = 771

var (
	errNoKeywords  = errors.New("TMDB a envoyé la fiche sans aucun mot-clé : les films de Noël ne peuvent pas être reconnus.")
	errNoChristmas = errors.New("TMDB envoie des mots-clés, mais aucun de ceux de la fiche demandée ne désigne Noël.")
)

func (c *client) keywords(ctx context.Context, key Key) error {
	d, err := c.details(ctx, key, christmasFilm)
	switch {
	case err != nil:
		return err
	case len(d.Keywords.List) == 0:
		return errNoKeywords
	case !contains(themesOf(nil, d.Keywords.List), extension.ThemeChristmas):
		return errNoChristmas
	}
	return nil
}

func (r *running) checkKeywords(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "revision")
	revision, err := strconv.Atoi(values["revision"])
	if !ok || err != nil {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	s := r.session()
	if s.rev != revision-r.formBase {
		r.render(w, req, http.StatusConflict, "", errChanged.Error())
		return
	}
	if s.key == nil {
		r.render(w, req, http.StatusConflict, "", "Aucune clé n’est enregistrée.")
		return
	}
	c, done := s.bind(req.Context())
	defer done()
	err = r.client.keywords(c, *s.key)
	switch {
	case req.Context().Err() != nil:
		return
	case s.ctx.Err() != nil:
		r.render(w, req, http.StatusConflict, "", errChanged.Error())
	case err != nil:
		// The errors of the client never hold the key nor an address.
		r.render(w, req, http.StatusBadGateway, "", "Vérification des mots-clés : "+err.Error())
	default:
		w.Header().Set("Location", "./?etat=mots-cles")
		w.WriteHeader(http.StatusSeeOther)
	}
}
