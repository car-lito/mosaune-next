// Command serveur-fiche runs, for the browser tests, the real kernel with the
// real Films and player, and a fake details source in place of TMDB: it
// serves the real fiche.js of TMDB and a fixed fragment, without any call
// outside. The data and media folders are temporary, with one synthetic film.
//
//	go run ./tests/navigateur/serveur-fiche -addr 127.0.0.1:0
//
// It prints "PRET http://<address>" once listening, and stops with its input.
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"mosaune/extensions/films"
	"mosaune/extensions/lecteur"
	"mosaune/internal/core"
	"mosaune/internal/extension"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listening address")
	extra := flag.Int("films", 0, "synthetic films added to the library, known to the source unless -sans-faits")
	plain := flag.Bool("sans-faits", false, "the source knows nothing of the added films")
	cinema := flag.Bool("cinema", false, "the source has lists of films in cinemas, and themes for its films")
	flag.Parse()
	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "extensions", "tmdb", "web", "fiche.js"))
	if err != nil {
		log.Fatal("à lancer depuis la racine du dépôt : ", err)
	}
	tmp, err := os.MkdirTemp("", "mosaune-fiche-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	data, media := filepath.Join(tmp, "data"), filepath.Join(tmp, "media")
	folder := filepath.Join(media, "Film d'essai (2026)")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "Film d'essai (2026).mp4"), []byte("essai"), 0o600); err != nil {
		log.Fatal(err)
	}
	for i := range *extra {
		name := fmt.Sprintf("Essai %04d (%d)", i, 1960+i%67)
		if err := os.MkdirAll(filepath.Join(media, name), 0o700); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(media, name, name+".mp4"), []byte("essai"), 0o600); err != nil {
			log.Fatal(err)
		}
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		log.Fatal(err)
	}

	started := time.Now()
	build := core.Current()
	volume := core.OpenInstance(data, build.Version, started)
	m := core.OpenMedia(media)
	defer m.Close()
	exts := core.OpenExtensions(data, m.FS, []extension.Extension{films.New(), lecteur.New(), source{script: script, facts: *extra > 0 && !*plain, cinema: *cinema}})
	defer exts.Close()
	for _, id := range []string{"films", "faux"} {
		if err := exts.Install(id, started); err != nil {
			log.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Handler: (&core.Server{Build: build, Volume: volume, Media: m, Extensions: exts, Started: started}).Handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(l)
	fmt.Printf("PRET http://%s\n", l.Addr())
	// Stops when the test closes the input.
	bufio.NewReader(os.Stdin).ReadString('\n')
	srv.Close()
}

// source is the fake details source: capability fiche-film@2, a fixed
// fragment, a logo the test turns on with POST /x/faux/logo, and a slow or
// failing answer, with or without images, set with POST /x/faux/mode.
type source struct {
	script []byte
	facts  bool // knows the added films (-films)
	cinema bool // has lists (-cinema)
}

func (source) Manifest() extension.Manifest {
	return extension.Manifest{ID: "faux", Name: "Source fictive", Provides: []string{extension.FilmDetails}}
}

func (s source) Start(env extension.Env) (extension.Running, error) {
	return &running{script: s.script, facts: s.facts, cinema: s.cinema, env: env}, nil
}

type running struct {
	script []byte
	facts  bool
	cinema bool
	env    extension.Env
	// generation of the lists, changed by POST /x/faux/listes.
	generation atomic.Int64
	// Pages of people: two homonyms (501, 502) in the synthetic film; with
	// horsLigne, the part asked to TMDB fails, the rest stays.
	horsLigne atomic.Bool
	logo      atomic.Bool
	// Set by POST /x/faux/mode: the fiche answers after lent milliseconds,
	// or fails (echec); its poster and backdrop (affiche): "ok", "absente"
	// (an address that does not exist) or none.
	// "lente" is an image that takes lent-image milliseconds.
	lent      atomic.Int64
	echec     atomic.Bool
	affiche   atomic.Value
	lentImage atomic.Int64
	grand     atomic.Bool // a logo of 500 × 220 in place of the title
	long      atomic.Bool // a long title and subtitle (#21)
	// longues: the cast and a row of posters hold more than the width, for
	// the tests of the rows' arrows and wheel.
	longues atomic.Bool
	bio     atomic.Value // "courte" (default), "longue" or "absente"
}

const (
	longTitre     = "Le Seigneur des anneaux : La Communauté de l’anneau"
	longSousTitre = "Réalisé par Une Réalisatrice, Un Autre Réalisateur et Encore Quelqu’un · The Lord of the Rings: The Fellowship of the Ring"
)

// A logo of 500 × 220, for the test of the title's height (#20).
const grandLogo = `<svg xmlns="http://www.w3.org/2000/svg" width="500" height="220" viewBox="0 0 500 220"><rect width="500" height="220" rx="24" fill="gray"/></svg>`

// A PNG of one pixel.
var pixel = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x35\x81\x84\x00\x00\x00\x00IEND\xaeB`\x82")

func (r *running) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/fiche.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(r.script)
	case req.Method == http.MethodGet && req.URL.Path == "/logo.png":
		w.Header().Set("Content-Type", "image/png")
		w.Write(pixel)
	case req.Method == http.MethodGet && req.URL.Path == "/affiche.png":
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(pixel)
	case req.Method == http.MethodGet && req.URL.Path == "/jaquette.png":
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(poster(req.URL.Query().Get("film")))
	case req.Method == http.MethodGet && req.URL.Path == "/lente.png":
		select {
		case <-time.After(time.Duration(r.lentImage.Load()) * time.Millisecond):
		case <-req.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(poster("lente"))
	case req.Method == http.MethodPost && req.URL.Path == "/logo":
		r.logo.Store(req.URL.Query().Get("oui") == "1")
	case req.Method == http.MethodPost && req.URL.Path == "/listes":
		r.generation.Add(1)
	case req.Method == http.MethodPost && req.URL.Path == "/mode":
		q := req.URL.Query()
		ms, _ := strconv.ParseInt(q.Get("lent"), 10, 64)
		r.lent.Store(ms)
		ms, _ = strconv.ParseInt(q.Get("lent-image"), 10, 64)
		r.lentImage.Store(ms)
		r.echec.Store(q.Get("echec") == "1")
		r.affiche.Store(q.Get("affiche"))
		r.grand.Store(q.Get("logo") == "grand")
		r.long.Store(q.Get("long") == "1")
		r.longues.Store(q.Get("rangees") == "longues")
		r.bio.Store(q.Get("bio"))
		r.horsLigne.Store(q.Get("personne") == "hors-ligne")
	case req.Method == http.MethodGet && req.URL.Path == "/personnes/fiche":
		r.person(w, req)
	case req.Method == http.MethodGet && req.URL.Path == "/logo-grand.svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, grandLogo)
	case req.Method == http.MethodGet && req.URL.Path == "/films/fiche":
		select {
		case <-time.After(time.Duration(r.lent.Load()) * time.Millisecond):
		case <-req.Context().Done():
			return
		}
		if r.echec.Load() {
			http.Error(w, "source indisponible", http.StatusBadGateway)
			return
		}
		titre := "Titre TMDB"
		if r.logo.Load() {
			titre = `<img class="mosaune-fiche-logo" src="/x/faux/logo.png" alt="Titre TMDB">`
		}
		if r.grand.Load() {
			titre = `<img class="mosaune-fiche-logo" src="/x/faux/logo-grand.svg" alt="Titre TMDB">`
		}
		sousTitre := `Réalisé par <a href="/x/films/personne/600">Une Réalisatrice</a>`
		if r.long.Load() {
			titre, sousTitre = longTitre, longSousTitre
		}
		image := "" // its address
		switch mode, _ := r.affiche.Load().(string); mode {
		case "ok":
			image = "/x/faux/affiche.png"
		case "absente":
			image = "/x/faux/absente.png"
		case "lente":
			image = "/x/faux/lente.png?n=" + strconv.FormatInt(time.Now().UnixNano(), 36) // never in memory
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if image != "" {
			fmt.Fprintf(w, `<div data-mosaune-place="fond"><img src="%s" alt=""></div>
<div data-mosaune-place="affiche"><img src="%s" alt="Affiche" width="342" height="513"></div>
`, image, image)
		}
		fmt.Fprintf(w, `<div data-mosaune-place="titre">%s</div>
<div data-mosaune-place="sous-titre">%s</div>
<ul data-mosaune-place="meta"><li data-mosaune-fait="annee">2001</li><li>1 h 52</li></ul>
<p data-fiche-chargee>Fiche fictive.</p>
<div data-mosaune-place="suite"><section class="mosaune-section"><h2>Distribution</h2><ul class="mosaune-rangee">
<li class="mosaune-personne"><a class="mosaune-personne-lien" href="/x/films/personne/501"><span class="mosaune-portrait"><span aria-hidden="true">AM</span></span><span class="mosaune-personne-nom">Alex Martin</span><span class="mosaune-personne-role">Le juge</span></a></li>
<li class="mosaune-personne"><a class="mosaune-personne-lien" href="/x/films/personne/502"><span class="mosaune-portrait"><span aria-hidden="true">AM</span></span><span class="mosaune-personne-nom">Alex Martin</span><span class="mosaune-personne-role">Le pilote</span></a></li>
%s</ul></section>%s</div>`, titre, sousTitre, r.moreCast(), r.posterRow())
	default:
		http.NotFound(w, req)
	}
}

// moreCast adds, in longues mode, eighteen people to the cast.
func (r *running) moreCast() string {
	if !r.longues.Load() {
		return ""
	}
	var b strings.Builder
	for i := 1; i <= 18; i++ {
		fmt.Fprintf(&b, `<li class="mosaune-personne"><span class="mosaune-portrait"><span aria-hidden="true">P%d</span></span><span class="mosaune-personne-nom">Personne %d</span><span class="mosaune-personne-role">Rôle %d</span></li>`, i, i, i)
	}
	return b.String()
}

// posterRow is a row of posters, as the suggestions: fifteen in longues
// mode, two otherwise.
func (r *running) posterRow() string {
	n := 2
	if r.longues.Load() {
		n = 15
	}
	var b strings.Builder
	b.WriteString(`<section class="mosaune-section"><h2>Suggestions</h2><ul class="mosaune-rangee mosaune-rangee-affiches" id="suggestions">`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<li class="mosaune-suggestion"><a class="mosaune-carte" href="/x/films/externe/%d"><span class="mosaune-jaquette" data-teinte="%d"><span aria-hidden="true">Suggestion %d</span></span><span class="mosaune-carte-titre">Suggestion %d</span></a></li>`, 900+i, i%6, i, i)
	}
	b.WriteString(`</ul></section>`)
	return b.String()
}

// person answers like TMDB for the page of a person: at once the film of the
// library with the role, the edit window's tabs and a place for the rest;
// with en-ligne=1, the rest (biography, portraits, filmography), or a
// failure in horsLigne mode. The biography is set by POST /x/faux/mode
// (bio=courte, longue or absente).
func (r *running) person(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	ref := q.Get("reference")
	role := map[string]string{"501": "Le juge", "502": "Le pilote"}[ref]
	if role == "" {
		http.NotFound(w, req)
		return
	}
	if q.Get("en-ligne") == "1" {
		if r.horsLigne.Load() {
			http.Error(w, "source indisponible", http.StatusBadGateway)
			return
		}
		bio := fmt.Sprintf(`<p class="mosaune-discret">Naissance : 1er mars 1970, Lyon.</p><p>Biographie fictive de %s.</p>`, ref)
		switch mode, _ := r.bio.Load().(string); mode {
		case "absente":
			bio = ""
		case "longue":
			var b strings.Builder
			fmt.Fprintf(&b, `<p class="mosaune-discret">Naissance : 1er mars 1970, Lyon.</p><p>Biographie fictive de %s.`, ref)
			for i := 1; i <= 60; i++ {
				fmt.Fprintf(&b, " Phrase %d d’une longue biographie fictive, pour remplir la place à côté du portrait.", i)
			}
			b.WriteString(`</p><p>Dernier paragraphe de la biographie.</p>`)
			bio = b.String()
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<div data-tmdb-personne-place="biographie">%s</div><div data-tmdb-personne-place="portraits"><p id="portraits-fictifs">Portraits fictifs.</p></div><section class="mosaune-section"><h2 id="tmdb-filmographie">Filmographie sur TMDB</h2>%s</section>`, bio, r.filmography())
		return
	}
	href := "/x/films/"
	if list := r.env.Services.Library(extension.KindFilm); len(list) > 0 {
		href = list[0].Href
	}
	portrait := ""
	if mode, _ := r.affiche.Load().(string); mode == "ok" {
		portrait = `<div data-mosaune-place="affiche"><img src="/x/faux/affiche.png" alt="Portrait" width="342" height="513"></div>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `%s<div data-mosaune-place="titre">Alex Martin</div>
<div data-mosaune-place="sous-titre">Interprétation · Production</div>
<ul data-mosaune-place="meta"><li>1 film dans la bibliothèque</li></ul>
<div id="personne-biographie" class="mosaune-biographie mosaune-repliable" data-tmdb-personne-cible="biographie"></div>
<div data-mosaune-place="onglets"><section class="mosaune-onglet" id="onglet-personne" data-nom-onglet="Général"><h3 class="mosaune-onglet-titre">Général</h3><p><label for="personne-nom">Nom affiché</label><input type="text" id="personne-nom" name="nom" value="Alex Martin"></p></section><section class="mosaune-onglet" id="onglet-portrait" data-nom-onglet="Portrait"><h3 class="mosaune-onglet-titre">Portrait</h3><div data-tmdb-personne-cible="portraits"><p>Les portraits proposés par TMDB s’afficheront une fois sa fiche chargée.</p></div></section></div>
<div data-mosaune-place="suite"><section class="mosaune-section"><h2>Dans la bibliothèque</h2>
<ul id="personne-films" class="mosaune-grille"><li><a class="mosaune-carte" href="%s"><span class="mosaune-jaquette" data-teinte="1"><span aria-hidden="true">Film d'essai</span></span><span class="mosaune-carte-sous"><span class="mosaune-carte-titre">Film d'essai</span><span class="mosaune-carte-annee">2026</span></span><span class="mosaune-invisible">Personnage : </span><span class="mosaune-carte-personnage">%s</span><span class="mosaune-invisible">Fonctions : </span><ul class="mosaune-carte-fonctions"><li>Production</li></ul></a></li></ul></section>
<div data-tmdb-personne-suite data-adresse="/x/faux/personnes/fiche?reference=%s&amp;en-ligne=1"><span class="mosaune-attente" data-mosaune-attente role="status"><span class="mosaune-invisible">Chargement des informations TMDB…</span></span></div></div>`, portrait, href, role, ref)
}

// filmography is a row of posters loaded with the part of TMDB: long in
// longues mode, short otherwise.
func (r *running) filmography() string {
	n := 3
	if r.longues.Load() {
		n = 14
	}
	var b strings.Builder
	b.WriteString(`<ul class="mosaune-rangee mosaune-rangee-affiches" id="filmographie">`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<li class="mosaune-suggestion"><a class="mosaune-carte" href="/x/films/externe/%d"><span class="mosaune-jaquette" data-teinte="%d"><span aria-hidden="true">Film %d</span></span><span class="mosaune-carte-titre">Film %d</span></a></li>`, 800+i, i%6, i, i)
	}
	b.WriteString(`</ul>`)
	return b.String()
}

// Facts, Suggest and Image are those of a source knowing the added films
// (extension.Informer, extension.Illustrator).
func (r *running) Facts(_ context.Context, kind string) map[string]extension.Facts {
	if !r.facts {
		return nil
	}
	genres := []string{"Action", "Comédie", "Drame", "Science-Fiction", "Western"}
	out := map[string]extension.Facts{}
	for i, e := range r.env.Services.Library(kind) {
		f := extension.Facts{Released: fmt.Sprintf("%d-03-01", e.Year), Minutes: 80 + i%60, Rating: float64(50+i%45) / 10, Votes: 200, Genres: []string{genres[i%5]}}
		f.Actors = []extension.Named{{ID: strconv.Itoa(500 + i%40), Name: fmt.Sprintf("Acteur %d", i%40)}}
		f.Directors = []extension.Named{{ID: strconv.Itoa(700 + i%30), Name: fmt.Sprintf("Cinéaste %d", i%30)}}
		if r.cinema {
			// A theme of every season for each film.
			f.ID = "faux:l" + strconv.Itoa(i)
			f.Themes = []string{extension.ThemeChristmas, extension.ThemeHorror, extension.ThemeRomance, extension.ThemeComedy, extension.ThemeAdventure, extension.ThemeFamily}
		}
		out[e.Ref] = f
	}
	return out
}

// Lists are those of a source around today: every fifth film is one of the
// library.
func (r *running) Lists(_ context.Context, kind string) []extension.List {
	if !r.cinema {
		return nil
	}
	g, now := r.generation.Load(), time.Now()
	lib := r.env.Services.Library(kind)
	var out []extension.List
	for n, l := range []struct {
		id    string
		first int
	}{{extension.ListInCinemas, 0}, {extension.ListUpcoming, 40}, {extension.ListPopular, -100}} {
		list := extension.List{ID: l.id, Region: "FR", Generation: fmt.Sprint(g), Fetched: now}
		for i := range 30 {
			ref := 2000 + n*100 + i + int(g)*1000
			it := extension.Result{ID: fmt.Sprintf("faux:%d", ref), Title: fmt.Sprintf("Sortie fictive %d", ref), Kind: kind, Year: now.Year(),
				Released: now.AddDate(0, 0, l.first-i).Format(time.DateOnly), Href: fmt.Sprintf("/x/films/externe/%d", ref)}
			if i%3 == 0 {
				it.Image = "/x/faux/affiche.png"
			}
			if i%5 == 4 && len(lib) > i {
				it.ID, it.Href, it.InLibrary = fmt.Sprintf("faux:l%d", i), lib[i].Href, true
			}
			list.Items = append(list.Items, it)
		}
		out = append(out, list)
	}
	return out
}

func (r *running) Suggest(_ context.Context, kind string, limit int) []extension.Result {
	var out []extension.Result
	for i := 0; r.facts && i < limit; i++ {
		out = append(out, extension.Result{ID: fmt.Sprintf("faux:%d", 900+i), Title: fmt.Sprintf("Absent %d", i), Year: 2000 + i, Kind: kind, Href: fmt.Sprintf("/x/films/externe/%d", 900+i)})
	}
	return out
}

func (r *running) Image(_ context.Context, e extension.Entry) string {
	if !r.facts || e.Year%2 == 1 {
		return ""
	}
	return "/x/faux/jaquette.png?film=" + url.QueryEscape(e.Ref)
}

// poster is a distinct image for each film: a border and a colour of its own.
func poster(film string) []byte {
	h := fnv.New32a()
	h.Write([]byte(film))
	n := h.Sum32()
	colour := color.RGBA{uint8(60 + n%150), uint8(60 + (n>>8)%150), uint8(60 + (n>>16)%150), 255}
	img := image.NewRGBA(image.Rect(0, 0, 200, 300))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, img.Bounds().Inset(12), image.NewUniform(colour), image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func (*running) Sections() []extension.Section { return nil }
func (*running) Close() error                  { return nil }
