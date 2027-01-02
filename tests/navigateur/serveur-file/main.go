// Command serveur-file runs, for the browser test of the queue, the real
// kernel with the real Films and player, and a fake extension that gives
// queues as a family would (extension.WriteQueue). Nothing leaves the
// computer. The media and data folders are those of the test.
//
//	go run ./tests/navigateur/serveur-file -media <folder> -data <folder>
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
	"strconv"
	"strings"
	"time"

	"mosaune/extensions/films"
	"mosaune/extensions/lecteur"
	"mosaune/internal/core"
	"mosaune/internal/extension"
)

func main() {
	media := flag.String("media", "", "media folder")
	data := flag.String("data", "", "data folder")
	flag.Parse()
	started := time.Now()
	build := core.Current()
	volume := core.OpenInstance(*data, build.Version, started)
	m := core.OpenMedia(*media)
	defer m.Close()
	exts := core.OpenExtensions(*data, m.FS, []extension.Extension{films.New(), lecteur.New(), family{}})
	defer exts.Close()
	for _, id := range []string{"films", "famille"} {
		if err := exts.Install(id, started); err != nil {
			log.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Handler: (&core.Server{Build: build, Volume: volume, Media: m, Extensions: exts, Started: started}).Handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(l)
	fmt.Printf("PRET http://%s\n", l.Addr())
	bufio.NewReader(os.Stdin).ReadString('\n')
	srv.Close()
}

// family answers GET /x/famille/file?titre=…&film=<id>:<title>&film=…, after
// lent milliseconds.
type family struct{}

func (family) Manifest() extension.Manifest {
	return extension.Manifest{ID: "famille", Name: "Famille fictive", Needs: []string{extension.VideoQueue}}
}
func (f family) Start(extension.Env) (extension.Running, error) { return f, nil }
func (family) Sections() []extension.Section                    { return nil }
func (family) Close() error                                     { return nil }

func (family) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if id, ok := strings.CutPrefix(req.URL.Path, "/affiche/"); ok {
		n, _ := strconv.ParseUint(id[:min(4, len(id))], 16, 32)
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="300"><rect width="200" height="300" fill="hsl(%d 35%% 40%%)"/></svg>`, n%360)
		return
	}
	if req.URL.Path != "/file" {
		http.NotFound(w, req)
		return
	}
	q := req.URL.Query()
	ms, _ := strconv.Atoi(q.Get("lent"))
	select {
	case <-time.After(time.Duration(ms) * time.Millisecond):
	case <-req.Context().Done():
		return
	}
	queue := extension.Queue{Title: q.Get("titre")}
	for _, f := range q["film"] {
		id, title, _ := strings.Cut(f, ":")
		queue.Items = append(queue.Items, extension.QueueItem{Source: "/x/films/fichier/" + id, Type: "video/mp4", Title: title, Image: "/x/famille/affiche/" + id})
	}
	if err := extension.WriteQueue(w, queue); err != nil {
		log.Print(err)
	}
}
