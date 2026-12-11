package core

import (
	"fmt"
	"io/fs"
	"os"
)

// MediaState describes the media folder for the home page. Extensions only
// receive it as an fs.FS, which has no write operation; the mount itself
// should also be read-only, and the page says whether it is.
type MediaState struct {
	FS       fs.FS  // nil when no usable media folder
	Problem  string // why FS is nil, or a warning
	ReadOnly string // "oui", "non" or "inconnu"
}

// OpenMedia checks the media folder without writing to it.
func OpenMedia(dir string) MediaState {
	if dir == "" {
		return MediaState{Problem: "Aucun dossier médias configuré.", ReadOnly: "inconnu"}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return MediaState{Problem: fmt.Sprintf("Dossier médias indisponible (%s).", describe(err)), ReadOnly: "inconnu"}
	}
	if !info.IsDir() {
		return MediaState{Problem: "Le chemin des médias n’est pas un dossier.", ReadOnly: "inconnu"}
	}
	if _, err := os.ReadDir(dir); err != nil {
		return MediaState{Problem: fmt.Sprintf("Dossier médias illisible (%s).", describe(err)), ReadOnly: "inconnu"}
	}
	st := MediaState{FS: os.DirFS(dir), ReadOnly: mountReadOnly(dir)}
	if st.ReadOnly == "non" {
		st.Problem = "Le dossier médias est monté en écriture. Mosaune n’y écrit pas, mais il devrait être monté en lecture seule."
	}
	return st
}
