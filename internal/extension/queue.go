package extension

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// VideoQueue is the capability of playing several videos in a row. It goes
// with VideoPlayer, from the same lecteur.js: on a page that loads it, an
// element carrying
//
//	data-mosaune-file   the address of a queue, written by WriteQueue
//
// plays it from its first video. The address is asked once, at the click;
// the queue then lives in the player until it is closed or the page is
// loaded again. An address that answers 404 is said to be a list no longer
// there. The element follows the queue as one of a video does
// (VideoPlayer); without aria-label nor title, its text says it.
//
// A page shows such an element only when a provider runs.
const VideoQueue = "file-lecture"

// MaxQueue is the most videos in a queue.
const MaxQueue = 1000

// Queue is a list of videos to play, in order.
type Queue struct {
	Title string      `json:"titre"`
	Items []QueueItem `json:"elements"`
}

// QueueItem is a video of a queue. Source and Image are paths of this
// server; the extension lists only what it knows to be there, without
// opening the files.
type QueueItem struct {
	Source string `json:"src"`
	Type   string `json:"type,omitempty"` // MIME type, when known
	Title  string `json:"titre"`
	Image  string `json:"image,omitempty"`
}

// ErrQueue: a queue too long, or with an address that is not a path of this
// server.
var ErrQueue = errors.New("file de lecture refusée")

// WriteQueue answers with a queue, an empty one too: the player says it. A
// queue it refuses is answered with an error, returned for the log.
func WriteQueue(w http.ResponseWriter, q Queue) error {
	local := func(p string) bool {
		return strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.Contains(p, `\`)
	}
	bad := len(q.Items) > MaxQueue
	for _, i := range q.Items {
		bad = bad || !local(i.Source) || (i.Image != "" && !local(i.Image))
	}
	if bad {
		http.Error(w, "Cette file de lecture ne peut pas être donnée.", http.StatusInternalServerError)
		return ErrQueue
	}
	if q.Items == nil {
		q.Items = []QueueItem{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(q)
}
