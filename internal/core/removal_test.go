package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"mosaune/internal/extension"
)

// shownConfirmation reads, in the page, the confirmation of the form at
// /extensions/<id>/<action>.
func shownConfirmation(t *testing.T, h http.Handler, id, action string) string {
	t.Helper()
	body := get(t, h, extensionsPath).Body.String()
	_, after, ok := strings.Cut(body, `action="/extensions/`+id+`/`+action+`"`)
	if !ok {
		t.Fatal("no form", id, action, body)
	}
	form, _, _ := strings.Cut(after, "</form>")
	_, after, ok = strings.Cut(form, `name="confirmation" value="`)
	if !ok {
		t.Fatal("no confirmation", form)
	}
	token, _, _ := strings.Cut(after, `"`)
	return token
}

func postForm(h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// removeShown removes an extension as its page does.
func removeShown(t *testing.T, h http.Handler, id string, erase bool) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"confirmation": {shownConfirmation(t, h, id, "remove")}}
	if erase {
		form.Set("donnees", "effacer")
	}
	return postForm(h, "/extensions/"+id+"/remove", form)
}

func readList(t *testing.T, dir string) installedList {
	t.Helper()
	var list installedList
	raw, err := os.ReadFile(filepath.Join(dir, extensionsFile))
	if err != nil || json.Unmarshal(raw, &list) != nil {
		t.Fatal(err, string(raw))
	}
	return list
}

func exists(t *testing.T, parts ...string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(parts...))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func write(t *testing.T, content string, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

var testSecret = []extension.Secret{{File: "cle.json", Name: "clé Essai"}}

// A confirmation is worth only for what it showed: another installation,
// another list of extensions leaving, or another start makes it invalid.
func TestStaleConfirmationChangesNothing(t *testing.T) {
	player := fake{id: "lecteur", provides: []string{extension.VideoPlayer}}
	films := fake{id: "films", needs: []string{extension.VideoPlayer}}
	other := fake{id: "autre", needs: []string{extension.VideoPlayer}}
	for name, c := range map[string]struct {
		before, between func(*testing.T, http.Handler)
	}{
		"installed again in the same second": {nil, func(t *testing.T, h http.Handler) {
			removeShown(t, h, "films", false)
			post(t, h, "/extensions/films/install", nil)
		}},
		"the player now leaves as well": {
			func(t *testing.T, h http.Handler) { post(t, h, "/extensions/autre/install", nil) },
			func(t *testing.T, h http.Handler) { removeShown(t, h, "autre", false) },
		},
		"the player now stays": {nil, func(t *testing.T, h http.Handler) { post(t, h, "/extensions/lecteur/install", nil) }},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			h := newServer(t, dir, player, films, other)
			post(t, h, "/extensions/films/install", nil)
			if c.before != nil {
				c.before(t, h)
			}
			form := url.Values{"confirmation": {shownConfirmation(t, h, "films", "remove")}, "donnees": {"effacer"}}
			c.between(t, h)
			raw, _ := os.ReadFile(filepath.Join(dir, extensionsFile))
			w := postForm(h, "/extensions/films/remove", form)
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "confirmez de nouveau") || !strings.Contains(w.Body.String(), "mosaune-parametres-menu") {
				t.Fatal(w.Code, w.Body.String())
			}
			if now, _ := os.ReadFile(filepath.Join(dir, extensionsFile)); string(now) != string(raw) || !exists(t, dir, "extensions", "films", "état") || !exists(t, dir, "extensions", "lecteur", "état") || get(t, h, "/x/films/").Code != 200 {
				t.Fatal("changed by a stale confirmation", string(now))
			}
			// Confirmed again from the answer's list, it works.
			if w = removeShown(t, h, "films", false); w.Code != http.StatusSeeOther {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}

	dir := t.TempDir()
	h := newServer(t, dir, player, films)
	post(t, h, "/extensions/films/install", nil)
	old := url.Values{"confirmation": {shownConfirmation(t, h, "films", "remove")}}
	h = newServer(t, dir, player, films)
	for _, form := range []url.Values{old, nil, {"donnees": {"effacer"}}, {"confirmation": {""}}} {
		if w := postForm(h, "/extensions/films/remove", form); w.Code != http.StatusConflict {
			t.Fatal(form, w.Code)
		}
	}
	good := shownConfirmation(t, h, "films", "remove")
	for _, form := range []url.Values{
		{"confirmation": {good}, "donnees": {"garder"}},
		{"confirmation": {good}, "donnees": {""}},
		{"confirmation": {good}, "donnees": {"effacer", "effacer"}},
		{"confirmation": {good}, "autre": {"x"}},
	} {
		if w := postForm(h, "/extensions/films/remove", form); w.Code != http.StatusBadRequest {
			t.Fatal(form, w.Code)
		}
	}
	if len(readList(t, dir).Installed) != 2 {
		t.Fatal("removed")
	}
	// The same confirmation sent twice removes once and says so.
	form := url.Values{"confirmation": {good}}
	if a, b := postForm(h, "/extensions/films/remove", form), postForm(h, "/extensions/films/remove", form); a.Code != http.StatusSeeOther || b.Code != http.StatusConflict {
		t.Fatal(a.Code, b.Code)
	}
}

// An extension this image does not have announces what leaves with it, and
// its secrets are known from the list.
func TestRemoveExtensionMissingFromTheImage(t *testing.T) {
	dir := t.TempDir()
	player := fake{id: "lecteur", provides: []string{extension.VideoPlayer}}
	films := fake{id: "films", needs: []string{extension.VideoPlayer}, secrets: testSecret}
	post(t, newServer(t, dir, player, films), "/extensions/films/install", nil)
	write(t, "secret", dir, "extensions", "films", "cle.json")

	h := newServer(t, dir, player)
	body := get(t, h, extensionsPath).Body.String()
	_, body, _ = strings.Cut(body, `id="retirer-films"`)
	body, _, _ = strings.Cut(body, "</form>")
	if !strings.Contains(body, "<strong>Essai lecteur</strong>") || !strings.Contains(body, "<strong>clé Essai</strong>") {
		t.Fatal(body)
	}
	if w := removeShown(t, h, "films", false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	if exists(t, dir, "extensions", "films", "cle.json") || !exists(t, dir, "extensions", "films", "état") || !exists(t, dir, "extensions", "lecteur", "état") {
		t.Fatal("secret left or data deleted")
	}
	// Its data can be deleted, on demand only.
	if !strings.Contains(get(t, h, extensionsPath).Body.String(), "Cette version de Mosaune n’a pas cette extension") {
		t.Fatal("orphan not shown")
	}
	if w := postForm(h, "/extensions/films/erase", url.Values{"confirmation": {shownConfirmation(t, h, "films", "erase")}}); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "films") {
		t.Fatal(w.Code)
	}
}

// Data are kept, found again, and deleted only when asked; the secret never
// stays, a copy left by an interrupted write included. The secret of another
// extension is not touched.
func TestDataKeptAndSecretsDeleted(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, fake{id: "tmdb", secrets: testSecret}, fake{id: "films"}, fake{id: "lecteur", secrets: testSecret})
	for _, id := range []string{"tmdb", "films", "lecteur"} {
		post(t, h, "/extensions/"+id+"/install", nil)
		write(t, "choix", dir, "extensions", id, "choix.json")
		write(t, "secret", dir, "extensions", id, "cle.json")
	}
	write(t, "secret", dir, "extensions", "tmdb", ".cle.json-123.tmp")
	removeShown(t, h, "films", false)
	if !exists(t, dir, "extensions", "tmdb", "cle.json") || !exists(t, dir, "extensions", "films", "cle.json") {
		t.Fatal("removing Films changed a file that is not its secret")
	}
	removeShown(t, h, "tmdb", false)
	if exists(t, dir, "extensions", "tmdb", "cle.json") || exists(t, dir, "extensions", "tmdb", ".cle.json-123.tmp") || !exists(t, dir, "extensions", "tmdb", "choix.json") {
		t.Fatal("secret left or data deleted")
	}
	if p := readList(t, dir).Pending; p != nil {
		t.Fatal("pending left", p)
	}
	erase := url.Values{"confirmation": {shownConfirmation(t, h, "tmdb", "erase")}}
	post(t, h, "/extensions/tmdb/install", nil)
	if !exists(t, dir, "extensions", "tmdb", "choix.json") {
		t.Fatal("data not found again")
	}
	// A confirmation of the kept data does not reach an installation, nor
	// the data kept after it.
	if w := postForm(h, "/extensions/tmdb/erase", erase); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	removeShown(t, h, "tmdb", false)
	if w := postForm(h, "/extensions/tmdb/erase", erase); w.Code != http.StatusConflict || !exists(t, dir, "extensions", "tmdb", "choix.json") {
		t.Fatal(w.Code)
	}
	post(t, h, "/extensions/tmdb/install", nil)
	if w := removeShown(t, h, "tmdb", true); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "tmdb") {
		t.Fatal("not erased", w.Code)
	}
	if !exists(t, dir, "extensions", "lecteur", "cle.json") {
		t.Fatal("another extension touched")
	}
}

// Erasing concerns the extension named, never those leaving with it.
func TestEraseKeepsTheOthers(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, fake{id: "films", needs: []string{extension.VideoPlayer}}, fake{id: "lecteur", provides: []string{extension.VideoPlayer}})
	post(t, h, "/extensions/films/install", nil)
	removeShown(t, h, "films", true)
	if exists(t, dir, "extensions", "films") || !exists(t, dir, "extensions", "lecteur", "état") {
		t.Fatal("wrong data deleted")
	}
}

// The machine stops just after the removal was recorded: the next start
// finishes it, whether or not the image still has the extension.
func TestInterruptedRemovalIsFinished(t *testing.T) {
	for _, exts := range [][]extension.Extension{nil, {fake{id: "tmdb", secrets: testSecret}, fake{id: "films"}}} {
		dir := t.TempDir()
		write(t, `{"format":1,"installed":[{"id":"gardee","installed":"2026-12-11T12:00:00Z"}],"pending":[{"id":"tmdb","secrets":["cle.json"]},{"id":"films","erase":true},{"id":"gardee","erase":true},{"id":"../dehors","erase":true}]}`, dir, extensionsFile)
		for _, id := range []string{"tmdb", "films", "gardee"} {
			write(t, "x", dir, "extensions", id, "choix.json")
			write(t, "x", dir, "extensions", id, "cle.json")
		}
		write(t, "x", dir, "dehors", "a")
		OpenExtensions(dir, nil, exts).Close()
		if exists(t, dir, "extensions", "tmdb", "cle.json") || !exists(t, dir, "extensions", "tmdb", "choix.json") || exists(t, dir, "extensions", "films") {
			t.Fatal("not finished")
		}
		if !exists(t, dir, "extensions", "gardee", "choix.json") || !exists(t, dir, "dehors", "a") {
			t.Fatal("an installed extension or another folder was deleted")
		}
		if p := readList(t, dir).Pending; p != nil {
			t.Fatal(p)
		}
	}
}

// The disk refuses: said, kept for later, and nothing half deleted nor any
// old secret comes back with a new installation.
func TestDiskErrors(t *testing.T) {
	dir := t.TempDir()
	exts := []extension.Extension{fake{id: "essai", secrets: testSecret}}
	h := newServer(t, dir, exts...)
	post(t, h, "/extensions/essai/install", nil)
	write(t, "x", dir, "extensions", "essai", "choix.json")
	removeAll = func(*os.Root, string) error {
		return &os.PathError{Op: "unlinkat", Path: "/secret/chemin", Err: errors.New("erreur d’entrée-sortie")}
	}
	defer func() { removeAll = (*os.Root).RemoveAll }()
	w := removeShown(t, h, "essai", true)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "n’est pas terminé (erreur d’entrée-sortie)") || strings.Contains(w.Body.String(), "/secret/chemin") {
		t.Fatal(w.Code, w.Body.String())
	}
	if get(t, h, "/x/essai/").Code != 404 || !strings.Contains(get(t, h, "/").Body.String(), "n’est pas terminé") {
		t.Fatal("not told")
	}
	if w = post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict || len(readList(t, dir).Installed) != 0 {
		t.Fatal("installed on data to delete", w.Code)
	}
	h = newServer(t, dir, exts...)
	if p := readList(t, dir).Pending; len(p) != 1 || !p[0].Erase || readList(t, dir).Format != 2 {
		t.Fatal("forgotten", p)
	}
	removeAll = (*os.Root).RemoveAll
	if w = post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "essai", "choix.json") || readList(t, dir).Pending != nil || readList(t, dir).Format != 1 {
		t.Fatal("not finished before the installation", w.Code)
	}
	if strings.Contains(get(t, h, "/").Body.String(), "n’est pas terminé") {
		t.Fatal("still told")
	}

	// A secret that cannot be deleted: a folder in its place.
	write(t, "x", dir, "extensions", "essai", "cle.json", "dedans")
	if w = removeShown(t, h, "essai", false); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "se trouve encore dans le volume") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	if w = postForm(h, "/extensions/essai/erase", url.Values{"confirmation": {shownConfirmation(t, h, "essai", "erase")}}); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "essai") {
		t.Fatal(w.Code, w.Body.String())
	}

	// The list cannot be written: nothing is removed.
	post(t, h, "/extensions/essai/install", nil)
	list := filepath.Join(dir, extensionsFile)
	if err := os.Remove(list); err != nil {
		t.Fatal(err)
	}
	write(t, "x", list, "occupe")
	if w = removeShown(t, h, "essai", true); w.Code != http.StatusConflict || get(t, h, "/x/essai/").Code != 200 || !exists(t, dir, "extensions", "essai", "état") {
		t.Fatal("removed without being recorded", w.Code)
	}
}

// An unreadable list says nothing of what is installed: no data is offered
// as left over, none can be deleted.
func TestUnreadableListOffersNoErasure(t *testing.T) {
	dir := t.TempDir()
	write(t, "{cassé", dir, extensionsFile)
	write(t, "x", dir, "extensions", "essai", "choix.json")
	e := OpenExtensions(dir, nil, []extension.Extension{fake{id: "essai"}})
	if e.StatesWithKept()[0].Kept {
		t.Fatal("offered")
	}
	if err := e.EraseKept("essai", e.confirmation("effacer", map[string]bool{"essai": true})); err == nil || !exists(t, dir, "extensions", "essai", "choix.json") {
		t.Fatal(err)
	}
}

// Nothing is deleted through a link, whichever folder it replaces and
// whatever asks for the deletion: a removal, the start or an installation.
func TestDeletionsStayInTheDataFolder(t *testing.T) {
	ext := fake{id: "essai", secrets: testSecret}
	for _, parent := range []bool{false, true} {
		for name, pending := range map[string]string{"removal": "", "secret": `{"id":"essai","secrets":["cle.json"]}`, "erase": `{"id":"essai","erase":true}`} {
			t.Run(fmt.Sprint(name, parent), func(t *testing.T) {
				dir, outside := t.TempDir(), t.TempDir()
				target, path := outside, filepath.Join(dir, "extensions")
				if parent {
					target = filepath.Join(outside, "essai")
				} else {
					path = filepath.Join(path, "essai")
				}
				write(t, "x", target, "cle.json")
				write(t, "x", target, ".cle.json-1.tmp")
				write(t, "film", target, "film.mp4")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := link(outside, path); err != nil {
					t.Fatal(err)
				}
				intact := func(when string) {
					t.Helper()
					if !exists(t, target, "cle.json") || !exists(t, target, ".cle.json-1.tmp") || !exists(t, target, "film.mp4") || !exists(t, path) {
						t.Fatal("deleted outside:", when)
					}
				}
				if pending == "" {
					h := newServer(t, dir, ext)
					post(t, h, "/extensions/essai/install", nil)
					for _, erase := range []bool{false, true} {
						if w := removeShown(t, h, "essai", erase); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "mène à un autre emplacement") {
							t.Fatal(w.Code)
						}
						intact("removal")
					}
					if get(t, h, "/x/essai/").Code != 200 || len(readList(t, dir).Installed) != 1 {
						t.Fatal("removed")
					}
					return
				}
				write(t, `{"format":2,"installed":[],"pending":[`+pending+`]}`, dir, extensionsFile)
				h := newServer(t, dir, ext)
				intact("start")
				if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict {
					t.Fatal(w.Code)
				}
				intact("installation")
				if w := postForm(h, "/extensions/essai/erase", url.Values{"confirmation": {shownConfirmation(t, h, "essai", "erase")}}); w.Code != http.StatusConflict {
					t.Fatal(w.Code)
				}
				intact("kept data")
				if l := readList(t, dir); len(l.Pending) != 1 || l.Format != 2 {
					t.Fatal("request forgotten", l)
				}
				// An ordinary folder again: the request is finished.
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				write(t, "x", dir, "extensions", "essai", "cle.json")
				newServer(t, dir, ext)
				if exists(t, dir, "extensions", "essai", "cle.json") || readList(t, dir).Format != 1 {
					t.Fatal("not finished")
				}
				if !exists(t, target, "film.mp4") || !exists(t, target, "cle.json") {
					t.Fatal("deleted outside")
				}
			})
		}
	}
}

// Another place mounted on the way to the folder, or inside it.
func TestMountedBelow(t *testing.T) {
	table := func(point string) string {
		return "1 0 8:1 / / rw - ext4 a rw\n2 1 8:2 / /data rw - ext4 b rw\n3 2 8:3 / " + point + " rw - ext4 c rw\n"
	}
	for point, want := range map[string]bool{
		"/media": false, "/data/extensions/autre": false, "/data/extensions/films2": false, "/data/autre": false,
		"/data/extensions": true, "/data/extensions/films": true, "/data/extensions/films/a\\040b": true,
		"/data/extensions/films/a\u00a0b": true, "/data/extensions/Films/a": true,
	} {
		// The root of the mount may hold any space; ASCII ones are escaped.
		for _, root := range []string{"/", "/a\\040b", "/a\u00a0b", "/a\u2003b\u0085c"} {
			table := strings.Replace(table(point), "8:3 / ", "8:3 "+root+" ", 1)
			if got := mountedBelow(table, "/data/extensions", "/data/extensions/films"); got != want || !mountsReadable(table) {
				t.Errorf("%q %q %v", root, point, got)
			}
		}
	}
	for _, bad := range []string{"", "\n", "1 0 8:1 / /", table("/media") + "3 2 8:3", table("/media") + "\n" + table("/media")} {
		if mountsReadable(bad) {
			t.Errorf("%q", bad)
		}
	}
	if ro, ok := readOnlyFromMountinfo("1 0 8:1 / / rw - ext4 a rw\n2 1 8:2 /a\u00a0b /media ro - ext4 b rw\n", "/media"); !ro || !ok {
		t.Error("read-only mount missed")
	}
}

// What cannot be checked, or a mount found, stops every deletion: a removal
// changes nothing and what is pending stays so, until the check succeeds.
func TestDeletionNeedsTheMountTable(t *testing.T) {
	ext := fake{id: "essai", secrets: testSecret}
	real := mountTable
	t.Cleanup(func() { mountTable = real })
	for name, c := range map[string]struct {
		table func(dir string) (string, error)
		says  string
	}{
		"unreadable": {func(string) (string, error) { return "", os.ErrPermission }, "pas pu vérifier"},
		"empty":      {func(string) (string, error) { return "", nil }, "pas pu vérifier"},
		"cut":        {func(string) (string, error) { return "1 0 8:1 / / rw - ext4 a rw\n2 1 8:2", nil }, "pas pu vérifier"},
		"mounted": {func(dir string) (string, error) {
			return "1 0 8:1 /a\u00a0b " + strings.ReplaceAll(filepath.ToSlash(dir), " ", "\\040") + "/extensions/essai/films rw - ext4 a rw\n", nil
		}, "mène à un autre emplacement"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if name == "mounted" && !strings.HasPrefix(dir, "/") {
				t.Skip("a mount point starts with /")
			}
			broken := func() (string, error) { return c.table(dir) }
			mountTable = real
			h := newServer(t, dir, ext)
			post(t, h, "/extensions/essai/install", nil)
			write(t, "x", dir, "extensions", "essai", "cle.json")
			mountTable = broken
			for _, erase := range []bool{false, true} {
				if w := removeShown(t, h, "essai", erase); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), c.says) {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			if !exists(t, dir, "extensions", "essai", "cle.json") || len(readList(t, dir).Installed) != 1 {
				t.Fatal("changed")
			}

			write(t, `{"format":2,"installed":[],"pending":[{"id":"essai","secrets":["cle.json"]}]}`, dir, extensionsFile)
			h = newServer(t, dir, ext)
			if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict {
				t.Fatal(w.Code)
			}
			if l := readList(t, dir); !exists(t, dir, "extensions", "essai", "cle.json") || len(l.Pending) != 1 || l.Format != 2 {
				t.Fatal("request forgotten", l)
			}
			mountTable = real
			newServer(t, dir, ext)
			if exists(t, dir, "extensions", "essai", "cle.json") || readList(t, dir).Format != 1 {
				t.Fatal("not finished")
			}
		})
	}
}

// A request that does not name plain files deletes nothing, not even the
// names that are valid, until the owner asks to erase the data.
func TestInvalidPendingDeletesNothing(t *testing.T) {
	for _, bad := range []string{"sous-dossier/choix.json", "../essai/cle.json", "sous-dossier\\\\choix.json", "..", ""} {
		for _, erase := range []string{"", `"erase":true,`} {
			dir := t.TempDir()
			raw := `{"format":2,"installed":[],"pending":[{"id":"essai",` + erase + `"secrets":["cle.json","` + bad + `"]}]}`
			write(t, raw, dir, extensionsFile)
			write(t, "x", dir, "extensions", "essai", "cle.json")
			write(t, "x", dir, "extensions", "essai", "sous-dossier", "choix.json")
			h := newServer(t, dir, fake{id: "essai", secrets: testSecret})
			if !strings.Contains(get(t, h, "/parametres/extensions").Body.String(), "est invalide : rien n’a été effacé") {
				t.Error("not said", bad)
			}
			if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict {
				t.Error(w.Code, bad)
			}
			if !exists(t, dir, "extensions", "essai", "cle.json") || !exists(t, dir, "extensions", "essai", "sous-dossier", "choix.json") || len(readList(t, dir).Pending) != 1 {
				t.Fatal("deleted", bad)
			}
			if w := postForm(h, "/extensions/essai/erase", url.Values{"confirmation": {shownConfirmation(t, h, "essai", "erase")}}); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "essai") {
				t.Fatal(w.Code, bad)
			}
			if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusSeeOther {
				t.Error(w.Code, bad)
			}
		}
	}
}

// The file system says whether CLE.JSON is cle.json.
func TestSecretsOfAnotherCase(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, fake{id: "essai", secrets: testSecret})
	post(t, h, "/extensions/essai/install", nil)
	own := filepath.Join(dir, "extensions", "essai")
	write(t, "x", own, "CLE.JSON")
	write(t, "x", own, ".Cle.Json-aB1.TMP")
	write(t, "x", own, "choix.json")
	same := exists(t, own, "cle.json")
	if w := removeShown(t, h, "essai", false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	if exists(t, own, "cle.json") || exists(t, own, ".cle.json-aB1.tmp") || !exists(t, own, "choix.json") {
		t.Fatal("secret left, or data lost")
	}
	if exists(t, own, "CLE.JSON") == same || exists(t, own, ".Cle.Json-aB1.TMP") == same {
		t.Fatal("another file deleted, or the same one left")
	}
}

// A secret that was alone leaves no folder, whoever finishes the removal.
func TestResumedRemovalLeavesNoEmptyFolder(t *testing.T) {
	ext := fake{id: "essai", secrets: testSecret}
	for _, alone := range []bool{true, false} {
		dir := t.TempDir()
		write(t, `{"format":2,"installed":[],"pending":[{"id":"essai","secrets":["cle.json"]}]}`, dir, extensionsFile)
		write(t, "x", dir, "extensions", "essai", "cle.json")
		if !alone {
			write(t, "x", dir, "extensions", "essai", "choix.json")
		}
		e := OpenExtensions(dir, nil, []extension.Extension{ext})
		if exists(t, dir, "extensions", "essai") == alone || e.StatesWithKept()[0].Kept == alone || exists(t, dir, "extensions", "essai", "cle.json") {
			t.Error(alone)
		}
		e.Close()
	}
}

// Format 2 lasts as long as the work. Its last write may fail: the next start
// finishes, and an installation made meanwhile is not erased.
func TestListFormatWhilePending(t *testing.T) {
	for _, again := range []bool{false, true} {
		dir := t.TempDir()
		ext := fake{id: "essai", secrets: testSecret}
		list := filepath.Join(dir, extensionsFile)
		h := newServer(t, dir, ext)
		post(t, h, "/extensions/essai/install", nil)
		if readList(t, dir).Format != 1 {
			t.Fatal("format")
		}
		var during []byte
		removeAll = func(all *os.Root, id string) error {
			during, _ = os.ReadFile(list)
			_ = os.Remove(list)
			write(t, "x", list, "occupe") // the last write will fail
			return all.RemoveAll(id)
		}
		w := removeShown(t, h, "essai", true)
		removeAll = (*os.Root).RemoveAll
		if w.Code != http.StatusSeeOther || !strings.Contains(string(during), `"format": 2`) || exists(t, dir, "extensions", "essai") {
			t.Fatal(w.Code, string(during))
		}
		// What the disk still holds: the list before that write.
		if err := os.RemoveAll(list); err != nil {
			t.Fatal(err)
		}
		write(t, string(during), list)
		if again {
			post(t, h, "/extensions/essai/install", nil)
		}
		h = newServer(t, dir, ext)
		if l := readList(t, dir); l.Format != 1 || l.Pending != nil || (len(l.Installed) == 1) != again {
			t.Fatal(l)
		}
		if exists(t, dir, "extensions", "essai", "état") != again || (get(t, h, "/x/essai/").Code == 200) != again {
			t.Fatal("installation erased or not finished")
		}
	}
}

// Requests sent together: one removal, the others refused, and never an
// installation left without its data.
func TestSimultaneousRemovals(t *testing.T) {
	for range 20 {
		dir := t.TempDir()
		e := OpenExtensions(dir, nil, []extension.Extension{fake{id: "essai", secrets: testSecret}})
		if err := e.Install("essai", time.Now()); err != nil {
			t.Fatal(err)
		}
		token := e.States()[0].Confirmation
		var wg sync.WaitGroup
		var mu sync.Mutex
		done := 0
		for range 8 {
			wg.Add(2)
			go func() {
				defer wg.Done()
				if e.RemoveConfirmed("essai", token, true) == nil {
					mu.Lock()
					done++
					mu.Unlock()
				}
			}()
			go func() { defer wg.Done(); _ = e.Install("essai", time.Now()); e.StatesWithKept() }()
		}
		wg.Wait()
		if done != 1 {
			t.Fatal("removals:", done)
		}
		if e.States()[0].Installed != exists(t, dir, "extensions", "essai", "état") || len(readList(t, dir).Pending) != 0 {
			t.Fatal("installation and data differ")
		}
		e.Close()
	}
}

// link makes a link to a folder; Windows asks for a privilege, except for a
// junction.
func link(target, path string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", "mklink", "/J", path, target).Run()
	}
	return os.Symlink(target, path)
}

// Media stay as they are even when they can be written, and even when a link
// in the data leads to them.
func TestMediaUntouched(t *testing.T) {
	dir, media := t.TempDir(), t.TempDir()
	write(t, "film", media, "Essai (2020)", "essai.mp4")
	h := newServer(t, dir, fake{id: "films"}, fake{id: "liee"})
	post(t, h, "/extensions/films/install", nil)
	if err := link(media, filepath.Join(dir, "extensions", "films", "lien")); err != nil {
		t.Fatal(err)
	}
	if w := removeShown(t, h, "films", true); w.Code != http.StatusSeeOther || exists(t, dir, "extensions", "films") {
		t.Fatal(w.Code)
	}
	// A data folder that is itself a link: refused before any change.
	if err := link(media, filepath.Join(dir, "extensions", "liee")); err != nil {
		t.Fatal(err)
	}
	post(t, h, "/extensions/liee/install", nil)
	if w := removeShown(t, h, "liee", true); w.Code != http.StatusConflict || get(t, h, "/x/liee/").Code != 200 {
		t.Fatal(w.Code)
	}
	if raw, err := os.ReadFile(filepath.Join(media, "Essai (2020)", "essai.mp4")); err != nil || string(raw) != "film" {
		t.Fatal("media changed", err)
	}
}

// The secrets of a manifest are plain files of its folder.
func TestSecretsAreValidated(t *testing.T) {
	for _, s := range []extension.Secret{{File: "../cle", Name: "x"}, {File: "a/b", Name: "x"}, {File: ".", Name: "x"}, {File: "", Name: "x"}, {File: "cle.json"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted", s)
				}
			}()
			OpenExtensions(t.TempDir(), fstest.MapFS{}, []extension.Extension{fake{id: "essai", secrets: []extension.Secret{s}}})
		}()
	}
}
