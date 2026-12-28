package films

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

// Another layout keeps the number of films already sent; a number the first
// page covers, or that is none, is left out of the clean address.
func TestLayoutKeepsFilms(t *testing.T) {
	run, _ := start(t, extension.Env{Media: sampleMedia(), Services: player{}})
	for asked, kept := range map[string]bool{"240": true, "120": false, "": false, "-5": false, "x": false, "1&jusqua=240": false} {
		req := httptest.NewRequest(http.MethodGet, "/bibliotheque?garder=1&tri=titre&taille=liste&jusqua="+asked, nil)
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		to := w.Header().Get("Location")
		if w.Code != http.StatusSeeOther || !strings.Contains(to, "taille=liste") || strings.HasSuffix(to, "&jusqua=240") != kept || strings.Contains(to, "jusqua") != kept {
			t.Errorf("%q: %d %s", asked, w.Code, to)
		}
	}
}

// The page says its own display, even when its address leaves it to the
// cookie: a return asks for that one, whatever was chosen since.
func TestPageSaysItsDisplay(t *testing.T) {
	run, _ := start(t, extension.Env{Media: sampleMedia(), Services: player{}})
	for _, c := range []struct{ path, cookie, want string }{
		{"/bibliotheque", "", "ordre=croissant&amp;taille=normale&amp;tri=titre"},
		{"/bibliotheque", "titre.decroissant.liste", "ordre=decroissant&amp;taille=liste&amp;tri=titre"},
		{"/bibliotheque?tri=titre&ordre=croissant&taille=petite&jusqua=240", "titre.decroissant.liste", "ordre=croissant&amp;taille=petite&amp;tri=titre&amp;jusqua=240"},
	} {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		if c.cookie != "" {
			req.AddCookie(&http.Cookie{Name: displayCookie, Value: c.cookie})
		}
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		if !strings.Contains(w.Body.String(), `data-mosaune-adresse="bibliotheque?`+c.want+`"`) {
			t.Errorf("%s with %q: %s is missing", c.path, c.cookie, c.want)
		}
	}
}
