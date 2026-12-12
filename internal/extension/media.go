package extension

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// MediaIdle is how long a media transfer may stay without progress before
// the server gives up on the client.
const MediaIdle = 30 * time.Second

// mediaIdle is MediaIdle, shortened by the tests.
var mediaIdle = MediaIdle

// ServeMedia sends a media file with HTTP ranges, like http.ServeContent.
//
// The kernel limits every response to a fixed time, which protects ordinary
// pages from stalled clients. A film sent to a slow client can take longer
// than that while still progressing, so here the limit only applies between
// two writes: the transfer goes on as long as it moves, and stops once the
// client has taken nothing for MediaIdle. It also stops when the request is
// cancelled (client gone, extension removed, kernel stopping), so that
// removal does not wait for the end of a film.
func ServeMedia(w http.ResponseWriter, r *http.Request, modtime time.Time, content io.ReadSeeker) {
	http.ServeContent(&mediaWriter{w: w, r: r, rc: http.NewResponseController(w)}, r, "", modtime, content)
}

type mediaWriter struct {
	w  http.ResponseWriter
	r  *http.Request
	rc *http.ResponseController
}

var errCancelled = errors.New("transfert interrompu")

func (m *mediaWriter) Header() http.Header { return m.w.Header() }

func (m *mediaWriter) WriteHeader(code int) {
	m.extend()
	m.w.WriteHeader(code)
}

func (m *mediaWriter) Write(p []byte) (int, error) {
	if m.r.Context().Err() != nil {
		return 0, errCancelled
	}
	m.extend()
	return m.w.Write(p)
}

// extend moves the write deadline after this write. A writer that cannot
// change its deadline (a test recorder) keeps its own rules.
func (m *mediaWriter) extend() { _ = m.rc.SetWriteDeadline(time.Now().Add(mediaIdle)) }

// Unwrap lets http.ResponseController reach the connection.
func (m *mediaWriter) Unwrap() http.ResponseWriter { return m.w }
