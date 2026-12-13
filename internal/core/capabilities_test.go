package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// provider is an extension declaring capabilities.
type provider struct {
	id              string
	provides, needs []string
}

func (p provider) Manifest() extension.Manifest {
	return extension.Manifest{ID: p.id, Name: "Fournisseur " + p.id, Provides: p.provides, Needs: p.needs}
}
func (p provider) Start(extension.Env) (extension.Running, error) { return probeRun{id: p.id}, nil }

func TestValidCapability(t *testing.T) {
	for _, c := range []string{"fiche-film", "fiche-film@2", "lecteur-video@12"} {
		if !extension.ValidCapability(c) {
			t.Error(c)
		}
	}
	for _, c := range []string{"fiche-film@1", "fiche-film@0", "fiche-film@", "fiche-film@02", "fiche-film@2@3", "Fiche", "fiche-film@1000"} {
		if extension.ValidCapability(c) {
			t.Error(c)
		}
	}
	if extension.ValidKind("film@2") || !extension.ValidKind(extension.KindFilm) {
		t.Fatal("kinds carry no version")
	}
}

// A provider of the version 1 of fiche-film, from before 0.8.0, is never
// chosen for its version 2, nor installed for an extension that needs it.
func TestOldProviderNotChosen(t *testing.T) {
	old := provider{id: "ancien", provides: []string{"fiche-film"}}
	exts := open(t, old)
	if p, ok := exts.Provider(extension.FilmDetails); ok {
		t.Fatal("old provider chosen:", p)
	}
	user := provider{id: "utilisateur", needs: []string{extension.FilmDetails}}
	exts2 := OpenExtensions(t.TempDir(), nil, []extension.Extension{old, user})
	t.Cleanup(exts2.Close)
	if err := exts2.Install("utilisateur", time.Now()); err == nil {
		t.Fatal("installed with an old provider")
	}
	for _, st := range exts2.States() {
		if st.Installed {
			t.Fatal("installed:", st.ID)
		}
	}
	// The current provider is chosen, and installed for its user.
	current := provider{id: "actuel", provides: []string{extension.FilmDetails}}
	exts3 := OpenExtensions(t.TempDir(), nil, []extension.Extension{old, current, user})
	t.Cleanup(exts3.Close)
	if err := exts3.Install("utilisateur", time.Now()); err != nil {
		t.Fatal(err)
	}
	if p, ok := exts3.Provider(extension.FilmDetails); !ok || p != "/x/actuel/" {
		t.Fatal(p, ok)
	}
}

// /api/extensions publishes the version of the contract and the versioned
// capabilities.
func TestAPIContract(t *testing.T) {
	exts := open(t, provider{id: "actuel", provides: []string{extension.FilmDetails}})
	s := &Server{Extensions: exts}
	rec := httptest.NewRecorder()
	s.extensionsJSON(rec, httptest.NewRequest(http.MethodGet, "/api/extensions", nil))
	var out struct {
		Contract   int
		Extensions []ExtensionState
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err, rec.Body.String())
	}
	if out.Contract != 2 || len(out.Extensions) != 1 || out.Extensions[0].Provides[0] != "fiche-film@2" {
		t.Fatal(rec.Body.String())
	}
}
