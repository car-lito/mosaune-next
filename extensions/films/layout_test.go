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
