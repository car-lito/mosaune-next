package extension

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// slow gives at most 512 bytes per read, after a pause: a transfer that
// progresses but takes longer than the server's write limit.
type slow struct {
	*bytes.Reader
	pause time.Duration
}

func (s slow) Read(p []byte) (int, error) {
	time.Sleep(s.pause)
	if len(p) > 512 {
		p = p[:512]
	}
	return s.Reader.Read(p)
}

// endless is a large file of zeros that costs no memory.
type endless struct{ size, off int64 }

func (e *endless) Read(p []byte) (int, error) {
	if e.off >= e.size {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > e.size-e.off {
		n = e.size - e.off
	}
	clear(p[:n])
	e.off += n
	return int(n), nil
}

func (e *endless) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		e.off = off
	case io.SeekCurrent:
		e.off += off
	case io.SeekEnd:
		e.off = e.size + off
	}
	return e.off, nil
}

// limited starts a server whose responses are limited to 300 ms, like the
// kernel's 30 s, and whose media transfers stop after 300 ms without progress.
func limited(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	old := mediaIdle
	mediaIdle = 300 * time.Millisecond
	t.Cleanup(func() { mediaIdle = old })
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func TestSlowMediaTransferIsNotCut(t *testing.T) {
	data := make([]byte, 16<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	media := true
	srv := limited(t, func(w http.ResponseWriter, r *http.Request) {
		content := slow{bytes.NewReader(data), 40 * time.Millisecond}
		if media {
			ServeMedia(w, r, time.Time{}, content)
		} else {
			http.ServeContent(w, r, "", time.Time{}, content)
		}
	})

	get := func(rng string) (int, []byte, error) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		return res.StatusCode, body, err
	}

	// About 1.3 s for the whole file, four times the limit.
	start := time.Now()
	code, body, err := get("")
	if err != nil || code != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("whole file: %d, %d bytes of %d, %v", code, len(body), len(data), err)
	}
	if took := time.Since(start); took < 600*time.Millisecond {
		t.Fatalf("the transfer took %v: it does not exceed the limit, the test proves nothing", took)
	}
	code, body, err = get("bytes=1000-9999")
	if err != nil || code != http.StatusPartialContent || !bytes.Equal(body, data[1000:10000]) {
		t.Fatalf("range: %d, %d bytes, %v", code, len(body), err)
	}

	// Counter-check: the plain response is cut by the limit.
	media = false
	if _, body, err := get(""); err == nil && len(body) == len(data) {
		t.Fatal("without ServeMedia the transfer should have been cut")
	}
}

func TestStalledClientIsDropped(t *testing.T) {
	done := make(chan error, 1)
	srv := limited(t, func(w http.ResponseWriter, r *http.Request) {
		ServeMedia(w, r, time.Time{}, &endless{size: 1 << 40})
		done <- nil
	})
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	// The client reads nothing: the server must give up on its own.
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the transfer to a client that reads nothing never stopped")
	}
}

func TestMediaTransferStopsWhenCancelled(t *testing.T) {
	for _, side := range []string{"client", "server"} {
		t.Run(side, func(t *testing.T) {
			done := make(chan struct{})
			cancelServer := make(chan struct{})
			srv := limited(t, func(w http.ResponseWriter, r *http.Request) {
				defer close(done)
				ctx, cancel := context.WithCancel(r.Context())
				defer cancel()
				// Like the kernel when the extension is removed.
				go func() {
					select {
					case <-cancelServer:
						cancel()
					case <-ctx.Done():
					}
				}()
				ServeMedia(w, r.WithContext(ctx), time.Time{}, &endless{size: 1 << 40})
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if _, err := io.ReadFull(res.Body, make([]byte, 1<<20)); err != nil {
				t.Fatal(err)
			}
			if side == "client" {
				cancel()
			} else {
				close(cancelServer)
				// The client keeps reading: only the server stops.
				go io.Copy(io.Discard, res.Body)
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the transfer went on after cancellation")
			}
		})
	}
}
