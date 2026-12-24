// Package cause notices when many people ask the same: something broke today, or something keeps
// making them ask. It counts; what the cause is and what would end it, a model works out afterwards.
package cause

import (
	"sort"
	"time"
)

// Ask is one request.
type Ask struct {
	Topic int64
	At    time.Time
}

// Wave is a topic more people ask about than usual.
type Wave struct {
	Topic int64
	Now   int     // how many asked in the window
	Usual float64 // how many do in such a stretch
	Since time.Time
}

// Sudden finds what more people ask about right now than ever happens by chance: at least five
// within three hours, and four times what is usual at any three hours of the last four weeks.
func Sudden(asks []Ask, now time.Time) []Wave {
	return find(asks, now, 3*time.Hour, 28*24*time.Hour, 5, 4)
}

// Growing finds what keeps growing: at least five within a week, twice what the eight weeks before
// had. It needs three weeks to compare with.
func Growing(asks []Ask, now time.Time) []Wave {
	first := now
	for _, a := range asks {
		if a.At.Before(first) {
			first = a.At
		}
	}
	if now.Sub(first) < 21*24*time.Hour {
		return nil
	}
	return find(asks, now, 7*24*time.Hour, 56*24*time.Hour, 5, 2)
}

func find(asks []Ask, now time.Time, window, before time.Duration, least int, times float64) []Wave {
	type count struct {
		now, past int
		since     time.Time
	}
	by := map[int64]*count{}
	start := now.Add(-window)
	oldest := now
	for _, a := range asks {
		if a.Topic == 0 || a.At.After(now) || a.At.Before(start.Add(-before)) {
			continue
		}
		if a.At.Before(oldest) {
			oldest = a.At
		}
		c := by[a.Topic]
		if c == nil {
			c = &count{since: now}
			by[a.Topic] = c
		}
		if a.At.After(start) {
			c.now++
			if a.At.Before(c.since) {
				c.since = a.At
			}
		} else {
			c.past++
		}
	}
	// A young shop has no eight weeks: compare with as much as there is, at least one window.
	stretch := min(before, max(window, start.Sub(oldest)))
	var out []Wave
	for t, c := range by {
		usual := float64(c.past) * float64(window) / float64(stretch)
		if c.now >= least && float64(c.now) >= times*usual {
			out = append(out, Wave{Topic: t, Now: c.now, Usual: usual, Since: c.since})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Now != out[j].Now {
			return out[i].Now > out[j].Now
		}
		return out[i].Topic < out[j].Topic
	})
	return out
}
