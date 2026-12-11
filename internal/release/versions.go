package release

import (
	"fmt"
	"strconv"
	"strings"
)

type semver [3]int

func parse(v string) (semver, bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var s semver
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return semver{}, false
		}
		s[i] = n
	}
	return s, true
}

func (a semver) less(b semver) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// Previous returns the highest published version below current among git
// tags (vX.Y.Z; other tags are ignored), or "" when current is the first
// version. A current version that is not above every other tag is refused.
func Previous(current string, tags []string) (string, error) {
	cur, ok := parse(current)
	if !ok {
		return "", fmt.Errorf("version invalide %q (attendu X.Y.Z)", current)
	}
	best, found := semver{}, false
	for _, tag := range tags {
		v, ok := parse(strings.TrimPrefix(strings.TrimSpace(tag), "v"))
		if !ok || !strings.HasPrefix(strings.TrimSpace(tag), "v") || v == cur {
			continue
		}
		if !v.less(cur) {
			return "", fmt.Errorf("la version %s n'est pas la plus récente (étiquette %s)", current, strings.TrimSpace(tag))
		}
		if !found || best.less(v) {
			best, found = v, true
		}
	}
	if !found {
		return "", nil
	}
	return fmt.Sprintf("%d.%d.%d", best[0], best[1], best[2]), nil
}
