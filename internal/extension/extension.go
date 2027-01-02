// Package extension is the contract between the kernel and an extension.
//
// The kernel knows extensions only through this package: it starts them,
// gives each one a private data folder and read access to the media folder,
// mounts its pages under /x/<id>/ and lists its sections on the home page. It
// knows nothing of films, series or music; those rules live in the
// extensions.
//
// Extensions are, for now, approved Go code built into the image. Installing
// one from the settings activates it on this instance; removing it stops it
// and deletes its secrets, and its other private data only when asked to.
// Media are never modified.
package extension

import (
	"context"
	"io/fs"
	"log"
	"net/http"
	"path"
	"regexp"
)

// Contract is the version of this contract. It changes when a change would
// break an existing extension: version 2 replaced, in 0.8.0, the presence
// service by the kernel's index (Services.Library, Entry, CommitEntry,
// Image). /api/extensions publishes it.
//
// The extensions of an image are built with the kernel, against this very
// package: they always share its version. A capability, which an extension
// of another origin could provide, carries its own version (see
// Manifest.Provides).
const Contract = 2

// Manifest describes an extension before it is installed.
type Manifest struct {
	ID      string // stable identifier, also the URL prefix /x/<id>/
	Name    string // shown on the home page
	Summary string // one sentence shown before installation
	// Provides lists the capabilities this extension offers to others, for
	// example VideoPlayer. Any extension providing a capability can replace
	// another one: users of the capability know only its contract.
	//
	// A capability whose protocol changes in a way its users cannot follow
	// gets a new version, written after its name: "fiche-film@2". Version 1
	// has no suffix. Names are compared whole: a provider of "fiche-film"
	// (version 1) is never chosen for a user of "fiche-film@2". A provider
	// that still speaks an older version as well lists each version.
	Provides []string
	// Needs lists the capabilities this extension uses. Installing it also
	// installs a provider from this image when none is installed; a provider
	// still needed cannot be removed.
	Needs []string
	// Secrets lists the files of its data folder that hold a key or a
	// password. The kernel never reads them: it deletes them when the
	// extension is removed, even if its other data are kept.
	Secrets []Secret
}

// Secret is a file directly in the data folder (Env.Data), and what it holds
// as said in a confirmation: "clé TMDB". A temporary copy made to replace it
// is named .<File>-*.tmp, so that one left by an interruption is deleted too.
type Secret struct {
	File string `json:"file"`
	Name string `json:"name"`
}

var secretFile = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// Valid reports whether the secret names a plain file and what it is.
func (s Secret) Valid() bool { return ValidSecretFile(s.File) && s.Name != "" }

// ValidSecretFile reports whether name is a plain file name, never a path.
func ValidSecretFile(name string) bool { return secretFile.MatchString(name) }

// VideoPlayer is the capability of the video player. Its provider serves
// lecteur.js under its prefix. A page that loads that module script gets a
// working player for every element carrying the attribute
// data-mosaune-lire, with:
//
//	data-src    the address of the file (relative to the page or absolute,
//	            same origin, supporting HTTP ranges)
//	data-titre  the title shown by the player
//	data-type   the MIME type of the file, when known
//
// While that film is the one open, the element follows it: the attribute
// data-mosaune-lecture is "en-cours" or "en-pause", its aria-label and its
// title, when it has them, say what a click does, and a click pauses or
// resumes. Finished, failed or closed, the element is again as the page made
// it.
//
// The page must also load the kernel's /noyau/mosaune.js and
// /noyau/theme.css: the player keeps playing in a strip at the bottom while
// the user moves through Mosaune, and follows the theme tokens.
const VideoPlayer = "lecteur-video"

// FilmDetails is the capability of an online source of film details (TMDB).
// Films works without it. Its provider serves fiche.js under its prefix. A
// page that loads that module script gets, in every element carrying the
// attribute data-mosaune-fiche-film, the details of the film named by one
// of:
//
//	data-element    the Ref of a film of the kernel's index (KindFilm): the
//	                source matches it by its title and year, or keeps the
//	                match the user chose
//	data-reference  the source's own identifier of a film, for a film that
//	                is not in the library
//
// and, optionally:
//
//	data-externe    same origin: the address of the page showing a film not
//	                in the library, to which the source's identifier is
//	                added. The suggested films of the library lead to their
//	                page in the index, the others there.
//
// A page made ready before being shown (Shell.Waits) marks the element
// data-mosaune-preparer: fiche.js removes it once the details, their poster,
// backdrop and logo are in place, or after its own deadline.
//
// The element shows a message when the source has no key, finds nothing or
// cannot be reached: the local detail page stays usable as it is. The page
// may also offer slots whose content the details replace:
//
//	data-mosaune-fiche-affiche     the jacket: the poster
//	data-mosaune-fiche-fond        empty block behind the page: a backdrop image
//	data-mosaune-fiche-titre       the title read from the folder (or a logo)
//	data-mosaune-fiche-sous-titre  empty line under the title: direction, original title
//	data-mosaune-fiche-meta        list of short facts: year, length, genres, rating
//	data-mosaune-fiche-onglets     place, in the tabs of the edit window, for
//	                               the source's tabs (.mosaune-onglet)
//	data-mosaune-fiche-suite       empty block under the page, full width:
//	                               rows of cast and suggested films
//
// What the user chose in the page goes before the details: a slot carrying
// data-mosaune-personnalise keeps its content (the title chosen; a logo
// chosen in the source is still shown, with the title chosen as its text,
// and the source's title, when different, is recalled under it as coming
// from the source). In data-mosaune-fiche-meta, each fact is named by
// data-mosaune-fait ("annee"); a fact of the page carrying
// data-mosaune-personnalise replaces the source's fact of the same name
// (hidden: the user chose to leave it unknown).
//
// The forms of those tabs send the browser back to the film's page with
// ?etat=enregistre, or ?probleme=conflit (shown before another change) or
// ?probleme=echec; the page shows a fixed message for each.
//
// Version 2 (0.8.0): data-element names an entry of the kernel's index;
// version 1 received the title and year read from the folder and a presence
// service that no longer exists.
const FilmDetails = "fiche-film@2"

// StaticFiles serves the page files of the kernel or of an extension. The
// type of scripts and style sheets is fixed here rather than taken from the
// system, whose table may differ (on Windows it comes from the registry):
// a browser runs a module script only with a JavaScript type.
func StaticFiles(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path.Ext(r.URL.Path) {
		case ".js", ".mjs":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case ".css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case ".svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			// Drawn at once on the next page; an hour, not more, after an update.
			w.Header().Set("Cache-Control", "private, max-age=3600")
		}
		server.ServeHTTP(w, r)
	})
}

// ValidCapability reports whether name can be used as a capability: a name,
// followed by "@<version>" from version 2 on (see Manifest.Provides).
func ValidCapability(name string) bool { return validCapability.MatchString(name) }

// ValidKind reports whether name can be used as a kind of item (KindFilm…).
func ValidKind(name string) bool { return validID.MatchString(name) }

var (
	validID         = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	validCapability = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}(@([2-9]|[1-9][0-9]{1,2}))?$`)
)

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
	// Data is a folder only this extension writes to. It stays when the
	// extension is removed, without its secrets, unless the user asks for
	// its deletion.
	Data string
	// Media is the media folder, read-only. Nil when no media folder is
	// mounted.
	Media fs.FS
	Log   *log.Logger
	// Services finds the providers of capabilities at the time of a
	// request. Never nil.
	Services Services
	// Catalog receives the items this extension adds to the kernel's
	// index. Never nil; it may be called from Start.
	Catalog Catalog
	// Zone is the time zone of this server: an extension takes from it the
	// present day and the times it shows, never from the system.
	Zone Zone
}

// Services is the kernel's directory of capabilities.
type Services interface {
	// Provider returns the URL prefix ("/x/<id>/") of the running extension
	// that provides the capability, or false when there is none.
	Provider(capability string) (prefix string, ok bool)
	// Navigation returns the sections of the running extensions, in the
	// order of the side bar. Pages pass it to the shell (see Shell).
	Navigation() []NavEntry
	// Library lists the items of the kernel's index of one kind, sorted by
	// title. The slice is shared: read it, never change it.
	Library(kind string) []Entry
	// Entry finds an item of the index by its Ref.
	Entry(ref string) (Entry, bool)
	// CommitEntry runs commit only if the item ref is still at version, and
	// keeps the index from changing until commit returns: a write decided
	// from an entry stays tied to it. commit must be short and must not call
	// Services (nor wait for the network). ErrEntryChanged otherwise.
	CommitEntry(ref, version string, commit func() error) error
	// Image returns the image of an item of the index given by an
	// Illustrator, or "". It must not be called from Start.
	Image(ctx context.Context, ref string) string
	// Backdrop is Image for the wide picture of a BackdropIllustrator.
	Backdrop(ctx context.Context, ref string) string
	// Portraits gives the portraits of people named in Facts, by Named.ID,
	// from the running Portraitists. It must not be called from Start.
	Portraits(ctx context.Context, people []string) map[string]string
	// Facts gathers what the running Informers know of the items of one kind,
	// by Ref; empty without one. It must not be called from Start.
	Facts(ctx context.Context, kind string) map[string]Facts
	// Suggest lists what the Informers associate with the library and that it
	// does not have, every result checked like those of a search. It must not
	// be called from Start.
	Suggest(ctx context.Context, kind string, limit int) []Result
	// Lists gathers what the running Listers hold, every item checked like
	// the results of a search, one list of each ID. It must not be called
	// from Start.
	Lists(ctx context.Context, kind string) []List
	// Collections gathers what the running Collectors hold of the collections
	// asked, by ID, every field checked. It must not be called from Start.
	Collections(ctx context.Context, kind string, ids []string) map[string]Collection
	// Collection is Collections for one, with its Overview and Backdrop.
	Collection(ctx context.Context, kind, id string) (Collection, bool)
	// CollectionWanted asks the running CollectionOwners whether a collection
	// is of use: a source checks it before each call it makes for one. False
	// without an owner. It must not be called from Start.
	CollectionWanted(kind, id string) bool
	// CollectionTitle is the title the user gave to a collection, "" without
	// one (CollectionNamer). It must not be called from Start.
	CollectionTitle(kind, id string) string
	// CollectionPictures asks the source of a collection for the pictures it
	// offers (CollectionIllustrator), every one checked. It may wait for the
	// network. ErrNoPictures without such a source.
	CollectionPictures(ctx context.Context, kind, id string) (CollectionPictures, error)
	// CollectionPicture is the path of one of them, "" when its source is not
	// running. It answers at once.
	CollectionPicture(kind, id, name string, wide bool) string
	// Sources lists the running Searchers, for the search filters.
	Sources() []Source
}

// Section is an entry the extension adds to the side bar and the home page.
type Section struct {
	Title string
	Path  string // relative to /x/<id>/, "" for its root
	// Icon names an icon of the theme: films, series, musique, reglages.
	// An unknown or empty name shows the theme's generic icon; a theme can
	// replace every icon (see docs/themes.md).
	Icon string `json:",omitempty"`
	// Kind is SectionMain (default) for a section of the library, or
	// SectionSettings for a settings page, listed with the kernel's in
	// Paramètres (SettingsPath). The extension keeps its page, its forms and
	// its data; the shell draws the list beside it.
	Kind string `json:",omitempty"`
	// Scope says whom a settings page is for: ScopeServer (default) or
	// ScopeBrowser. Any other value counts as ScopeServer, the narrower one
	// once there are accounts.
	Scope string `json:",omitempty"`
	// Lists is the kind of item of the index this section shows (KindFilm…):
	// a search started from its pages is limited to it, and the search
	// filters name that kind after the section.
	Lists string `json:",omitempty"`
	// Also are other kinds of the index whose pages this section shows
	// (Films: the actors), each with the title the search filters give it. A
	// search started from the section looks for them too.
	Also []Listed `json:",omitempty"`
}

// Listed is a kind of item of the index with its title in the search
// filters ("acteur", "Acteurs").
type Listed struct{ Kind, Title string }

// Kinds of sections.
const (
	SectionMain     = ""
	SectionSettings = "reglages"
)

// Scopes of a settings page.
const (
	ScopeServer  = ""           // for everyone who uses this server
	ScopeBrowser = "navigateur" // kept by this browser only
)

// NavEntry is a section as listed in the side bar, with its full address.
type NavEntry struct {
	Title string
	Href  string // "/x/<id>/<path>"
	Icon  string
	Kind  string
	Scope string
	Lists string
	Also  []Listed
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
