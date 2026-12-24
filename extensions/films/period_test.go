package films

import (
	"testing"
	"time"

	"mosaune/internal/extension"
)

// The day, the week and the seasons change at midnight on the server's clock.
func TestPeriodOfZone(t *testing.T) {
	zone, err := extension.ParseZone("Europe/Brussels")
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) (int, int) {
		u, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return period(zone.In(u))
	}
	for _, c := range []struct {
		before, after string
		days, weeks   int
	}{
		{"2026-12-24T22:59:59Z", "2026-12-24T23:00:00Z", 1, 0}, // winter
		{"2026-07-01T21:59:59Z", "2026-07-01T22:00:00Z", 1, 0}, // summer
		{"2026-07-01T22:00:00Z", "2026-07-02T21:59:59Z", 0, 0},
		{"2026-07-05T21:59:59Z", "2026-07-05T22:00:00Z", 1, 1}, // Sunday to Monday
		{"2026-03-28T23:00:00Z", "2026-03-29T21:59:59Z", 0, 0}, // a day of 23 hours
	} {
		d1, w1 := at(c.before)
		d2, w2 := at(c.after)
		if d2-d1 != c.days || w2-w1 != c.weeks {
			t.Errorf("%s, %s: %d day(s), %d week(s)", c.before, c.after, d2-d1, w2-w1)
		}
	}
}
