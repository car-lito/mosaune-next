// Package core is the Mosaune kernel. At milestone 1 it serves one plain page
// and reports which publication is running; extensions come later.
package core

// Build identifies the running publication. The release build sets these
// values with -ldflags "-X mosaune/internal/core.version=…"; a local build
// reports "dev".
var (
	version = "dev"
	commit  = ""
	built   = ""
)

// BuildInfo is what the page and /api/version show.
type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Built   string `json:"built,omitempty"`
}

// Current returns the identity of the running build.
func Current() BuildInfo {
	return BuildInfo{Version: version, Commit: commit, Built: built}
}
