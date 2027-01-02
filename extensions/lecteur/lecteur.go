// Package lecteur is the Mosaune video player: one extension, shared by every
// family that plays videos (Films now, Séries later). It provides the
// capability extension.VideoPlayer; another extension providing it can
// replace this one.
//
// The browser decodes the video; everything the user sees and handles is
// drawn by lecteur.js, never the browser's own control bar. See
// docs/lecteur.md for the choice of this approach, the formats played
// directly and the planned options.
package lecteur

import (
	"embed"
	"io/fs"
	"net/http"

	"mosaune/internal/extension"
)

//go:embed web/*.js web/*.css
var embedded embed.FS

var files, _ = fs.Sub(embedded, "web")

type lecteur struct{}

// New returns the video player extension.
func New() extension.Extension { return lecteur{} }

func (lecteur) Manifest() extension.Manifest {
	return extension.Manifest{
		ID:       "lecteur",
		Name:     "Lecteur vidéo",
		Summary:  "Lecteur vidéo de Mosaune, commun aux rubriques : lecture, pause, position, volume, plein écran, bandeau pendant la navigation et file de lecture.",
		Provides: []string{extension.VideoPlayer, extension.VideoQueue},
	}
}

func (lecteur) Start(extension.Env) (extension.Running, error) {
	mux := http.NewServeMux()
	mux.Handle("GET /", extension.StaticFiles(files))
	return running{mux}, nil
}

type running struct{ mux *http.ServeMux }

func (r running) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }
func (running) Sections() []extension.Section                        { return nil }
func (running) Close() error                                         { return nil }
