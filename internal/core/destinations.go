package core

import (
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// The addresses and texts an extension gives for the search (results,
// images) are checked here, by the kernel, as a browser reads them, before
// any page or JSON answer shows them. They come back normalized.

// unsafeChars are refused in any address: never needed by the extensions
// of this image, and read differently by browsers or in markup.
const unsafeChars = "\"'<>` \\"

const (
	maxAddress     = 2048
	maxResultTitle = 300
)

// cleanText refuses invalid UTF-8 and control characters, which a browser
// drops or reads otherwise than the check did.
func cleanText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\ufeff' {
			return false
		}
	}
	return true
}

// localPath returns, normalized, a path of this server: no scheme, no host
// (not even "//host" or "/\host"), no "." nor ".." segment, no user part.
func localPath(p string) (string, bool) {
	if p == "" || len(p) > maxAddress || !cleanText(p) || strings.ContainsAny(p, unsafeChars) {
		return "", false
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return "", false
	}
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return "", false
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") || !cleanText(u.Path) {
		return "", false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return "", false
		}
	}
	out := u.EscapedPath()
	if u.RawQuery != "" {
		if _, err := url.ParseQuery(u.RawQuery); err != nil {
			return "", false
		}
		out += "?" + u.RawQuery
	}
	if strings.HasPrefix(out, "//") || len(out) > maxAddress {
		return "", false
	}
	return out, true
}

// externalURL returns, normalized, an https address of another site with a
// valid host name, without user part.
func externalURL(s string) (string, bool) {
	if len(s) > maxAddress || !cleanText(s) || strings.ContainsAny(s, unsafeChars) {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || !validHost(u.Hostname()) {
		return "", false
	}
	if p := u.Port(); p != "" {
		// Digits only, from 1 to 65535, as a browser reads it.
		n, err := strconv.Atoi(p)
		if err != nil || len(p) > 5 || n < 1 || n > 65535 || strings.TrimLeft(p, "0123456789") != "" {
			return "", false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return "", false
	}
	out := u.String()
	if len(out) > maxAddress {
		return "", false
	}
	return out, true
}

// validHost accepts a DNS name of letters, digits and hyphens, with a dot.
func validHost(h string) bool {
	if len(h) == 0 || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// Labels a source gives about itself: its name and the text of its errors.
const (
	maxSourceName    = 60
	maxSourceProblem = 300
)

// cleanLabel makes a text of a source safe to show: invalid UTF-8 and
// control characters become spaces, spaces are collapsed, and the text is
// cut to max characters (with "…"). An empty result gives fallback.
func cleanLabel(s string, max int, fallback string) string {
	s = strings.ToValidUTF8(s, " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\ufeff' {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max-1]) + "…"
	}
	if s == "" {
		return fallback
	}
	return s
}

// checkResult returns the result as shown, or false when it is left out:
// no title, a title too long or with control characters, or an address
// refused. An image refused is only left out of the result.
func checkResult(r extension.Result) (extension.Result, bool) {
	r.Title = strings.TrimSpace(r.Title)
	if r.Title == "" || !cleanText(r.Title) || utf8.RuneCountInString(r.Title) > maxResultTitle {
		return r, false
	}
	var ok bool
	if r.External {
		r.Href, ok = externalURL(r.Href)
	} else {
		r.Href, ok = localPath(r.Href)
	}
	if !ok {
		return r, false
	}
	if r.Image != "" {
		if img, ok := localPath(r.Image); ok {
			r.Image = img
		} else {
			r.Image = ""
		}
	}
	if r.Year < 0 || r.Year > 9999 {
		r.Year = 0
	}
	if _, err := time.Parse(time.DateOnly, r.Released); err != nil {
		r.Released = ""
	}
	if r.Kind != "" && !extension.ValidKind(r.Kind) {
		r.Kind = ""
	}
	if r.External {
		r.InLibrary = false
	}
	r.Local, _ = localPath(r.Local)
	return r, true
}
