package films

import (
	"hash/fnv"
	"math/rand/v2"
	"sort"
	"time"
)

// What varies on Découvrir depends only on the date and on the name of the
// row: coming back from a film finds the same page, and a row added or
// removed changes nothing in the others.

// period numbers the day and the week (from Monday) of now on this server.
func period(now time.Time) (day, week int) {
	y, m, d := now.Date()
	day = int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
	return day, (day + 3) / 7 // day 0 was a Thursday
}

func hash(parts ...string) uint64 {
	f := fnv.New64a()
	for _, p := range parts {
		f.Write([]byte(p))
		f.Write([]byte{0})
	}
	return f.Sum64()
}

// shuffled draws an order for a row during a period.
func shuffled(row string, period, n int, swap func(i, j int)) {
	rand.New(rand.NewPCG(uint64(period), hash(row))).Shuffle(n, swap)
}

func (h *home) shuffle(row string, period int, list []entry) {
	shuffled(row, period, len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
}

// turn puts names in an order of their own, starting further at each period:
// the first one changes each time, and all of them come before one returns.
func turn(row string, period int, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := hash(row, names[i]), hash(row, names[j])
		if a != b {
			return a < b
		}
		return names[i] < names[j]
	})
	at := period % len(names)
	return append(append([]string{}, names[at:]...), names[:at]...)
}
