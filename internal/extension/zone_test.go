package extension

import (
	"strings"
	"testing"
	"time"
)

func TestZoneCountry(t *testing.T) {
	for name, want := range map[string]string{
		"Europe/Brussels": "BE", "Europe/Paris": "FR", "Europe/Zurich": "CH", "Europe/Berlin": "DE", "Europe/Moscow": "RU",
		"America/Montreal": "CA", "America/Toronto": "CA", "America/New_York": "US", "Europe/London": "GB", ":Europe/Brussels": "BE",
		"Europe/Luxembourg": "LU", "Asia/Tokyo": "JP", "Japan": "JP", "Africa/Dakar": "SN",
		"UTC": "", "Etc/GMT-1": "", "CET": "", "EST": "", "": "",
	} {
		z, err := ParseZone(name)
		if err != nil || z.Country() != want {
			t.Errorf("%q: %q %v, want %q", name, z.Country(), err, want)
		}
	}
}

func TestZoneUnknown(t *testing.T) {
	for _, name := range []string{"Europe/Bruxelles", "CET-1CEST", "../etc/passwd", "/etc/localtime", "Local", "Belgique"} {
		z, err := ParseZone(name)
		if err == nil || z.Name() != "" || z.Country() != "" || z.Now().Location() != time.UTC {
			t.Errorf("%q accepted: %v", name, z)
		}
	}
}

// Every zone of the table exists and names one country.
func TestZoneTable(t *testing.T) {
	seen := map[string]string{}
	for country, names := range zonesByCountry {
		for _, n := range strings.Fields(names) {
			if seen[n] != "" {
				t.Errorf("%s: %s and %s", n, seen[n], country)
			}
			seen[n] = country
			if _, err := time.LoadLocation(n); err != nil {
				t.Error(err)
			}
		}
	}
	if len(seen) < 500 {
		t.Fatal(len(seen))
	}
}

// Summer and winter time: the day changes at the local midnight.
func TestZoneDay(t *testing.T) {
	z, _ := ParseZone("Europe/Brussels")
	for utc, want := range map[string]string{
		"2026-07-01T21:59:59Z": "2026-07-01 23:59:59 CEST", "2026-07-01T22:00:00Z": "2026-07-02 00:00:00 CEST",
		"2026-12-24T22:59:59Z": "2026-12-24 23:59:59 CET", "2026-12-24T23:00:00Z": "2026-12-25 00:00:00 CET",
		"2026-03-29T00:59:59Z": "2026-03-29 01:59:59 CET", "2026-03-29T01:00:00Z": "2026-03-29 03:00:00 CEST",
		"2026-10-25T01:00:00Z": "2026-10-25 02:00:00 CET",
	} {
		at, _ := time.Parse(time.RFC3339, utc)
		if got := z.Format(at); got != want {
			t.Errorf("%s: %s, want %s", utc, got, want)
		}
	}
	if got := (Zone{}).Format(time.Unix(0, 0)); got != "1970-01-01 00:00:00 UTC" {
		t.Error(got)
	}
}
