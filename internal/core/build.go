// Package core is the Mosaune kernel. At milestone 1 it serves one plain page
// and reports which publication is running; extensions come later.
package core

import (
	"strings"

	"mosaune/internal/extension"
)

// Build identifies the running publication. The release build sets these
// values with -ldflags "-X mosaune/internal/core.version=…"; a local build
// reports "dev".
var (
	version = "dev"
	commit  = ""
	built   = ""
)

// The pages carry the build: a browser moving from page to page in place
// notices an update, and loads the new scripts and theme.
func init() { extension.Build = strings.TrimSpace(version + " " + commit) }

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
