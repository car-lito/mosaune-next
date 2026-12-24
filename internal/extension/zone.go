package extension

import (
	"errors"
	"strings"
	"time"
	_ "time/tzdata" // the image holds no time zone files
)

// Zone is the time zone of this server, given by the kernel (Env.Zone): the
// days, the weeks and the dates shown follow it, summer time included. What
// is saved stays in UTC. The zero Zone is UTC.
type Zone struct {
	name string
	loc  *time.Location
}

// ErrZone: the name is not one of the IANA time zones.
var ErrZone = errors.New("fuseau horaire inconnu")

// ParseZone finds a time zone by its IANA name ("Europe/Paris"), as TZ gives
// it. An empty name is the time of the system: UTC in the image. With an
// unknown name, the Zone returned is UTC.
func ParseZone(name string) (Zone, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), ":")
	if name == "" {
		return Zone{loc: time.Local}, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return Zone{}, ErrZone
	}
	return Zone{name: name, loc: loc}, nil
}

// Name is the IANA name of the zone, "" when none was chosen.
func (z Zone) Name() string { return z.name }

// In gives t in this zone.
func (z Zone) In(t time.Time) time.Time {
	if z.loc == nil {
		return t.UTC()
	}
	return t.In(z.loc)
}

// Now is the present time in this zone.
func (z Zone) Now() time.Time { return z.In(time.Now()) }

// Format writes a time for the pages.
func (z Zone) Format(t time.Time) string { return z.In(t).Format("2006-01-02 15:04:05 MST") }

// Country is the country of the zone (ISO 3166-1), from its name and never
// from its offset; "" when the zone belongs to none (UTC, CET…).
func (z Zone) Country() string {
	if z.name == "" {
		return ""
	}
	for country, names := range zonesByCountry {
		for _, n := range strings.Fields(names) {
			if n == z.name {
				return country
			}
		}
	}
	return ""
}
