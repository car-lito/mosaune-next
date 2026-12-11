package films

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Film is one indexed video file. The fields come only from the file and
// folder names; providers (TMDB) will enrich them in a later milestone.
type Film struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Year     int       `json:"year,omitempty"`
	Path     string    `json:"path"` // relative to the media folder, with /
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Limits keep a scan bounded on a small NAS.
type Limits struct {
	MaxEntries int // files and folders visited
	MaxDepth   int
	MaxFilms   int
}

var defaultLimits = Limits{MaxEntries: 200_000, MaxDepth: 12, MaxFilms: 50_000}

// ErrLimit reports a scan stopped by a limit; the films found so far are kept.
var ErrLimit = errors.New("limite d’exploration atteinte")

var videoExtensions = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".webm": true,
	".mov": true, ".avi": true, ".ts": true, ".m2ts": true, ".mpg": true, ".mpeg": true,
}

// Folders created by NAS systems, never media.
var skippedFolders = map[string]bool{"@eadir": true, "#recycle": true, "#snapshot": true, "lost+found": true, "$recycle.bin": true, "system volume information": true}

// Scan walks media read-only and returns the films found. Hidden entries,
// NAS system folders and symbolic links are skipped. It stops with ctx's
// error as soon as ctx is cancelled.
func Scan(ctx context.Context, media fs.FS, limits Limits) ([]Film, error) {
	var films []Film
	visited := 0
	err := fs.WalkDir(media, ".", func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if p == "." {
				return err
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == "." {
			return nil
		}
		visited++
		if visited > limits.MaxEntries {
			return ErrLimit
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if skippedFolders[strings.ToLower(name)] || strings.Count(p, "/")+1 > limits.MaxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !videoExtensions[strings.ToLower(path.Ext(name))] || isSample(name) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if len(films) >= limits.MaxFilms {
			return ErrLimit
		}
		title, year := identify(p)
		films = append(films, Film{ID: idFor(p), Title: title, Year: year, Path: p, Size: info.Size(), Modified: info.ModTime().UTC()})
		return nil
	})
	Sort(films)
	return films, err
}

func idFor(p string) string {
	sum := sha256.Sum256([]byte(p))
	return hex.EncodeToString(sum[:8])
}

var sampleWord = regexp.MustCompile(`(?i)(^|[ ._\-\[(])(sample|trailer|bande[ ._-]annonce)([ ._\-\])]|$)`)

func isSample(name string) bool {
	return sampleWord.MatchString(strings.TrimSuffix(name, path.Ext(name)))
}

// A year after a separator: "Titre (2024)", "Titre.2024.1080p", "Titre [2024]".
// The character after the year is checked separately, so that it can also
// start the next match ("Titre.2049.2017.1080p").
var yearMark = regexp.MustCompile(`[ ._\-(\[]((?:18|19|20)\d{2})`)

func endsYear(s string, at int) bool {
	return at == len(s) || strings.ContainsRune(" ._-)]", rune(s[at]))
}

// identify takes the title and year from the file name, or from its folder
// when only the folder carries a year ("Titre (2024)/film.mkv").
func identify(p string) (string, int) {
	base := strings.TrimSuffix(path.Base(p), path.Ext(p))
	title, year := splitTitle(base)
	if year == 0 {
		if dir := path.Base(path.Dir(p)); dir != "." && dir != "/" {
			if dirTitle, dirYear := splitTitle(dir); dirYear != 0 {
				return dirTitle, dirYear
			}
		}
	}
	return title, year
}

func splitTitle(s string) (string, int) {
	title, year := s, 0
	// The last year wins: "Blade Runner 2049 (2017)" is from 2017.
	var m []int
	for _, found := range yearMark.FindAllStringSubmatchIndex(s, -1) {
		if endsYear(s, found[1]) {
			m = found
		}
	}
	if m != nil {
		if prefix := strings.TrimRight(s[:m[0]], " ._-(["); strings.TrimSpace(prefix) != "" {
			title = prefix
			year, _ = strconv.Atoi(s[m[2]:m[3]])
		}
	}
	if !strings.Contains(title, " ") {
		title = strings.NewReplacer(".", " ", "_", " ").Replace(title)
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		title = s
	}
	return title, year
}
