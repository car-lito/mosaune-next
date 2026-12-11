package main

import (
	"mosaune/extensions/films"
	"mosaune/internal/extension"
)

// builtIn lists the approved extensions built into this image. Being listed
// here makes an extension installable, not installed: the owner installs it
// from the kernel page. This is the only place where the kernel program
// names an extension.
func builtIn() []extension.Extension {
	return []extension.Extension{films.New()}
}
