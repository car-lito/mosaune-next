package core

import (
	"context"
	"maps"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// album knows the portraits given.
type album struct {
	shelf
	known map[string]string
}
type albumRun struct {
	shelfRun
	known map[string]string
}

func (s album) Start(extension.Env) (extension.Running, error) {
	return albumRun{shelfRun(s.shelf), s.known}, nil
}
func (r albumRun) Portraits(context.Context, []string) map[string]string { return r.known }

// Portraits come from this server, for the people asked only, from the first
// source that has one; those of a source removed are gone.
func TestPortraits(t *testing.T) {
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{
		album{shelf{id: "un"}, map[string]string{"1": "/x/un/1.jpg", "2": "https://ailleurs.test/2.jpg", "9": "/x/un/9.jpg"}},
		album{shelf{id: "deux"}, map[string]string{"1": "/x/deux/1.jpg", "2": "/x/deux/2.jpg", "3": "//ailleurs.test/3.jpg"}},
	})
	defer e.Close()
	asked := []string{"1", "2", "3", "4"}
	if got := e.Portraits(context.Background(), asked); len(got) != 0 {
		t.Fatal(got)
	}
	for _, id := range []string{"un", "deux"} {
		if err := e.Install(id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.Portraits(context.Background(), asked); !maps.Equal(got, map[string]string{"1": "/x/un/1.jpg", "2": "/x/deux/2.jpg"}) {
		t.Fatal(got)
	}
	ended, end := context.WithCancel(context.Background())
	end()
	if got := e.Portraits(ended, asked); len(got) != 0 {
		t.Fatal(got)
	}
}
