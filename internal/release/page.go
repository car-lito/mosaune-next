// Package release holds the checks that decide whether a version may be
// published (#2). They run in CI only; nothing here is part of the image.
package release

import (
	"fmt"
	"regexp"
)

// PageState is what the kernel page says about the running version and its
// data volume. The page marks each value with an id (version, created-with,
// previous-version, first-start); these ids are the contract read here.
type PageState struct {
	Version     string
	CreatedWith string
	// Previous is the version of the previous start, or "" when the page
	// says this is the first start. FirstStart tells the two apart from a
	// page that says neither.
	Previous   string
	FirstStart bool
}

var (
	pageVersion  = regexp.MustCompile(`<strong id="version">([^<]*)</strong>`)
	pageCreated  = regexp.MustCompile(`<span id="created-with">([^<]*)</span>`)
	pagePrevious = regexp.MustCompile(`<span id="previous-version">([^<]*)</span>`)
	pageFirst    = regexp.MustCompile(`<span id="first-start">`)
)

// ReadPage extracts each value from its own marker. A marker found twice is
// refused rather than guessed.
func ReadPage(html string) (PageState, error) {
	one := func(re *regexp.Regexp, name string, required bool) (string, error) {
		found := re.FindAllStringSubmatch(html, -1)
		switch {
		case len(found) == 1:
			return found[0][1], nil
		case len(found) == 0 && !required:
			return "", nil
		default:
			return "", fmt.Errorf("page : %d valeur(s) %q", len(found), name)
		}
	}
	var s PageState
	var err error
	if s.Version, err = one(pageVersion, "version", true); err != nil {
		return s, err
	}
	if s.CreatedWith, err = one(pageCreated, "created-with", true); err != nil {
		return s, err
	}
	if s.Previous, err = one(pagePrevious, "previous-version", false); err != nil {
		return s, err
	}
	s.FirstStart = len(pageFirst.FindAllStringIndex(html, -1)) == 1
	if s.FirstStart == (s.Previous != "") || len(pageFirst.FindAllStringIndex(html, -1)) > 1 {
		return s, fmt.Errorf("page : démarrage précédent ambigu")
	}
	return s, nil
}

// Expect checks the three values separately: a right value elsewhere on the
// page cannot hide a wrong one.
func (s PageState) Expect(version, createdWith, previous string) error {
	if s.Version != version {
		return fmt.Errorf("version affichée %q, attendue %q", s.Version, version)
	}
	if s.CreatedWith != createdWith {
		return fmt.Errorf("instance créée avec %q, attendu %q", s.CreatedWith, createdWith)
	}
	if previous == "" {
		if !s.FirstStart {
			return fmt.Errorf("premier démarrage attendu, démarrage précédent %q affiché", s.Previous)
		}
		return nil
	}
	if s.Previous != previous {
		if s.FirstStart {
			return fmt.Errorf("démarrage précédent %q attendu, premier démarrage affiché", previous)
		}
		return fmt.Errorf("démarrage précédent %q affiché, attendu %q", s.Previous, previous)
	}
	return nil
}
