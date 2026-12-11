// Package extension is the contract between the kernel and an extension.
//
// The kernel knows extensions only through this package: it starts them,
// gives each one a private data folder and read access to the media folder,
// mounts its pages under /x/<id>/ and lists its sections on the home page. It
// knows nothing of films, series or music; those rules live in the
// extensions.
//
// Extensions are, for now, approved Go code built into the image. Installing
// one from the home page activates it on this instance; removing it stops it
// and deletes its private data. Media are never modified.
package extension

import (
	"io/fs"
	"log"
	"net/http"
	"regexp"
)

// Contract is the version of this contract. It changes when a change would
// break an existing extension.
const Contract = 1

// Manifest describes an extension before it is installed.
type Manifest struct {
	ID      string // stable identifier, also the URL prefix /x/<id>/
	Name    string // shown on the home page
	Summary string // one sentence shown before installation
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidID reports whether id can be used as an extension identifier.
func ValidID(id string) bool { return validID.MatchString(id) }

// Extension is a package the kernel can install.
type Extension interface {
	Manifest() Manifest
	// Start runs the extension on this instance. It is called on
	// installation and at every kernel start while installed.
	Start(env Env) (Running, error)
}

// Env is what the kernel gives a running extension.
type Env struct {
	// Data is a folder only this extension writes to. It is deleted when the
	// extension is removed.
	Data string
	// Media is the media folder, read-only. Nil when no media folder is
	// mounted.
	Media fs.FS
	Log   *log.Logger
}

// Section is an entry the extension adds to the home page.
type Section struct {
	Title string
	Path  string // relative to /x/<id>/, "" for its root
}

// Running is a started extension. The kernel serves its pages under
// /x/<id>/ with that prefix removed, and stops sending it requests as soon
// as it is removed.
//
// On removal or shutdown the kernel cancels the context of the requests
// still in progress and waits for them to return; only then does it call
// Close, delete Data or let the extension be installed again. A request
// should therefore stop early when its context is cancelled. Close must stop
// any work the extension started itself and must return only once nothing
// of this instance can still write to Data.
type Running interface {
	http.Handler
	Sections() []Section
	Close() error
}
