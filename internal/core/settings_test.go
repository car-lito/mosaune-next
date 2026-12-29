package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

// The removal is confirmed, and says which extensions leave as well.
func TestRemovalIsConfirmed(t *testing.T) {
	player := fake{id: "lecteur", provides: []string{"lecteur-video"}}
	h := newServer(t, t.TempDir(), fake{id: "films", needs: []string{"lecteur-video"}}, player, fake{id: "autre"})
	post(t, h, "/extensions/films/install", nil)
	post(t, h, "/extensions/autre/install", nil)
	body := get(t, h, "/parametres/extensions").Body.String()
	window := func(id string) string {
		_, after, ok := strings.Cut(body, `<div id="retirer-`+id+`" class="mosaune-fenetre" popover`)
		if !ok {
			t.Fatal("no confirmation for", id, body)
		}
		w, _, _ := strings.Cut(after, "</form>")
		return w
	}
	if w := window("films"); !strings.Contains(w, "<strong>Essai lecteur</strong>") || !strings.Contains(w, `action="/extensions/films/remove"`) || !strings.Contains(w, "Vos fichiers médias ne sont pas touchés") {
		t.Fatal(w)
	}
	if w := window("autre"); strings.Contains(w, "Partent aussi") {
		t.Fatal(w)
	}
	if strings.Contains(body, `id="retirer-lecteur"`) {
		t.Fatal("needed extension offered for removal")
	}
	// Installed on purpose, the player stays: it is no longer announced.
	post(t, h, "/extensions/lecteur/install", nil)
	body = get(t, h, "/parametres/extensions").Body.String()
	if w := window("films"); strings.Contains(w, "Partent aussi") {
		t.Fatal(w)
	}
}

// The confirmation tells what stays, what does not, and keeps by default.
func TestConfirmationTellsWhatStays(t *testing.T) {
	secret := []extension.Secret{{File: "cle.json", Name: "clé Essai"}}
	h := newServer(t, t.TempDir(), fake{id: "tmdb", secrets: secret})
	post(t, h, "/extensions/tmdb/install", nil)
	body := get(t, h, "/parametres/extensions").Body.String()
	for _, want := range []string{`Effacé dans tous les cas : <strong>clé Essai</strong>`, `<input type="checkbox" name="donnees" value="effacer" disabled>`, "Ses données restent dans Mosaune"} {
		if !strings.Contains(body, want) {
			t.Fatal(want, body)
		}
	}
	removeShown(t, h, "tmdb", false)
	if body = get(t, h, "/parametres/extensions").Body.String(); !strings.Contains(body, "Données conservées : l’installer les retrouve") || !strings.Contains(body, `action="/extensions/tmdb/erase"`) {
		t.Fatal(body)
	}
}

// What is wrong is told on the home page, with the page that explains it.
func TestHomeTellsProblems(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, extensionsFile), []byte("{cassé"), 0o600); err != nil {
		t.Fatal(err)
	}
	if body := get(t, newServer(t, dir, fake{id: "essai"}), "/").Body.String(); !strings.Contains(body, `illisible ; il n’a pas été modifié. <a href="/parametres/extensions">`) {
		t.Fatal(body)
	}
}
