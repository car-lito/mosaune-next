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
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"mosaune/extensions/films"
	"mosaune/extensions/lecteur"
	"mosaune/internal/core"
	"mosaune/internal/extension"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listening address")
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
	if err := os.MkdirAll(data, 0o700); err != nil {
		log.Fatal(err)
	}

	started := time.Now()
	build := core.Current()
	volume := core.OpenInstance(data, build.Version, started)
	m := core.OpenMedia(media)
	defer m.Close()
	exts := core.OpenExtensions(data, m.FS, []extension.Extension{films.New(), lecteur.New(), source{script: script}})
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
type source struct{ script []byte }

func (source) Manifest() extension.Manifest {
	return extension.Manifest{ID: "faux", Name: "Source fictive", Provides: []string{extension.FilmDetails}}
}

func (s source) Start(extension.Env) (extension.Running, error) {
	return &running{script: s.script}, nil
}

type running struct {
	script []byte
	logo   atomic.Bool
	// Set by POST /x/faux/mode: the fiche answers after lent milliseconds,
	// or fails (echec); its poster and backdrop (affiche): "ok", "absente"
	// (an address that does not exist) or none.
	lent    atomic.Int64
	echec   atomic.Bool
	affiche atomic.Value
	grand   atomic.Bool // a logo of 500 × 220 in place of the title
	long    atomic.Bool // a long title and subtitle (#21)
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
	case req.Method == http.MethodPost && req.URL.Path == "/logo":
		r.logo.Store(req.URL.Query().Get("oui") == "1")
	case req.Method == http.MethodPost && req.URL.Path == "/mode":
		q := req.URL.Query()
		ms, _ := strconv.ParseInt(q.Get("lent"), 10, 64)
		r.lent.Store(ms)
		r.echec.Store(q.Get("echec") == "1")
		r.affiche.Store(q.Get("affiche"))
		r.grand.Store(q.Get("logo") == "grand")
		r.long.Store(q.Get("long") == "1")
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
		sousTitre := "Réalisé par Une Réalisatrice"
		if r.long.Load() {
			titre, sousTitre = longTitre, longSousTitre
		}
		image := ""
		switch mode, _ := r.affiche.Load().(string); mode {
		case "ok":
			image = "/x/faux/affiche.png"
		case "absente":
			image = "/x/faux/absente.png"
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
<p data-fiche-chargee>Fiche fictive.</p>`, titre, sousTitre)
	default:
		http.NotFound(w, req)
	}
}

func (*running) Sections() []extension.Section { return nil }
func (*running) Close() error                  { return nil }
