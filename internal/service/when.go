package service

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// By when a person's answer mostly comes (S-51) is worked out from when people here wrote in the past weeks:
// on which days, between which hours, and how much of that time three of four took. Nobody sets opening
// hours for it, and where there is too little to go by, nothing is promised.

const (
	habitWeeks = 8
	habitLeast = 5                // answers, on three days at least
	habitTakes = 30 * time.Minute // nobody is told less, however fast they were
)

// habit is when people here answer, in the company's time.
type habit struct {
	days     [7]bool
	from, to [7]int        // minutes of the day
	takes    time.Duration // of that time
}

// wait is one answer of a person: when it was asked for and when it came.
type wait struct{ asked, came time.Time }

func minutes(t time.Time) int { return t.Hour()*60 + t.Minute() }

func midday(t time.Time, min int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, min, 0, 0, t.Location())
}

func habitOf(l []wait) (h habit, ok bool) {
	on := map[string]bool{}
	var all []int
	var per [7][]int
	var dates [7]map[string]bool
	for _, w := range l {
		d := w.came.Weekday()
		if dates[d] == nil {
			dates[d] = map[string]bool{}
		}
		dates[d][day(w.came)] = true
		on[day(w.came)], per[d], all = true, append(per[d], minutes(w.came)), append(all, minutes(w.came))
	}
	if len(l) < habitLeast || len(on) < 3 {
		return h, false
	}
	hours := func(m []int) (from, to int) { // but for the odd one early or late
		sort.Ints(m)
		from, to = m[len(m)/10], m[len(m)-1-len(m)/10]
		return from, max(to, from+60)
	}
	for d := range per {
		// Once in a while on a Sunday makes it no working day, and neither does one weekend with much to do.
		h.days[d] = len(per[d]) > len(l)/25 && (len(dates[d]) > 1 || d != int(time.Saturday) && d != int(time.Sunday))
		if h.from[d], h.to[d] = hours(all); len(per[d]) >= habitLeast {
			h.from[d], h.to[d] = hours(per[d])
		}
	}
	var took []time.Duration
	for _, w := range l {
		took = append(took, h.within(w.asked, w.came))
	}
	slices.Sort(took)
	h.takes = max(took[(3*len(took)+3)/4-1], habitTakes)
	return h, true
}

// open are the hours of a day somebody answers in, from t on.
func (h habit) open(t time.Time) (from, to time.Time, ok bool) {
	d := t.Weekday()
	if from, to = midday(t, h.from[d]), midday(t, h.to[d]); from.Before(t) {
		from = t
	}
	return from, to, h.days[d] && from.Before(to)
}

// within is how much of the time between two moments somebody answers in.
func (h habit) within(a, b time.Time) (sum time.Duration) {
	for t := a; t.Before(b); t = midday(t.AddDate(0, 0, 1), 0) {
		if from, to, ok := h.open(t); ok {
			if to.After(b) {
				to = b
			}
			sum += max(0, to.Sub(from))
		}
	}
	return sum
}

// by is when an answer asked for at t mostly is there; the zero time when that is weeks away. shut are days
// nobody is there.
func (h habit) by(t time.Time, shut func(day time.Time) bool) time.Time {
	left := h.takes
	for i := 0; i < 28; i, t = i+1, midday(t.AddDate(0, 0, 1), 0) {
		from, to, ok := h.open(t)
		if !ok || shut(t) {
			continue
		}
		if left <= to.Sub(from) {
			return from.Add(left)
		}
		left -= to.Sub(from)
	}
	return time.Time{}
}

// habit is when people here answered in the past weeks; ok is false where there is too little to go by. here: somebody
// answered today, whatever day it is.
func (s *Service) habit(ctx context.Context) (h habit, here, ok bool, err error) {
	type row struct {
		Asked string `json:"asked"`
		Came  string `json:"came"`
	}
	// The first they wrote since our answer before is what this one answered.
	l, err := store.All[row](ctx, s.DB, `SELECT m.at AS came, coalesce((SELECT min(i.at) FROM message i WHERE i.request=m.request AND i.dir='in' AND i.id<m.id
		AND i.id>coalesce((SELECT max(o.id) FROM message o WHERE o.request=m.request AND o.dir='out' AND o.id<m.id),0)),'') AS asked
		FROM message m WHERE m.dir='out' AND m.author='person' AND m.state='sent' AND m.at>=? ORDER BY m.at DESC LIMIT 300`, store.Time(now().AddDate(0, 0, -7*habitWeeks)))
	if err != nil {
		return h, false, false, err
	}
	zone, today := s.Config.Zone, s.today0()
	var ws []wait
	for _, x := range l {
		if x.Asked != "" {
			ws = append(ws, wait{store.Parse(x.Asked).In(zone), store.Parse(x.Came).In(zone)})
			here = here || s.dayOf(store.Parse(x.Came)) == today
		}
	}
	h, ok = habitOf(ws)
	return h, here, ok, nil
}

// mostly is when an answer mostly is there that someone waits for since then, and whether that is over; the zero time
// where nobody can say.
func (s *Service) mostly(ctx context.Context, since time.Time) (at time.Time, late bool, err error) {
	if since.IsZero() {
		return at, false, nil
	}
	h, here, ok, err := s.habit(ctx)
	if err != nil || !ok {
		return at, false, err
	}
	gone, err := s.nobody(ctx)
	if err != nil {
		return at, false, err
	}
	zone, today := s.Config.Zone, s.today0()
	at = h.by(since.In(zone), func(d time.Time) bool { return !(here && day(d) == today) && gone(d) })
	if !at.IsZero() && !at.After(now()) {
		return time.Time{}, true, nil
	}
	return at, false, nil
}

// usually says it to whoever reads.
func (s *Service) usually(ctx context.Context, since time.Time) (by string, late bool, err error) {
	at, late, err := s.mostly(ctx, since)
	if err != nil || at.IsZero() {
		return "", late, err
	}
	return byIn(tongueOf(ctx), at, now().In(s.Config.Zone)), false, nil
}

// closes: a notice that says nobody is there.
var closes = regexp.MustCompile(`(?i)\b(geschlossen|ferien|betriebsferien|betriebsurlaub|urlaub|closed|on holiday|not in the office)\b|\b(ist|sind|haben|hat|bleibt|bleiben)\b[^.]{0,60}\bzu(\s*[.,;!]|\s+und\b|\s*$)|\bnicht (da|erreichbar)\b`)

// byWhen says a time as one tells someone who waits: never to the minute.
func byWhen(at, now time.Time) words.T {
	if at.Sub(now) <= time.Hour {
		return words.T{De: "in der nächsten Stunde", En: "within the next hour"}
	}
	part := 0
	if m := minutes(at); m > 17*60+30 {
		part = 2
	} else if m > 12*60+30 {
		part = 1
	}
	de, en := []string{"mittag", "nachmittag", "abend"}[part], []string{"noon", "afternoon", "evening"}[part]
	De := []string{"Mittag", "Nachmittag", "Abend"}[part]
	switch d := at.Weekday(); {
	case day(at) == day(now):
		return words.T{De: "bis heute " + De, En: "by " + []string{"noon today", "this afternoon", "this evening"}[part]}
	case day(at) == day(now.AddDate(0, 0, 1)):
		return words.T{De: "bis morgen " + De, En: "by " + []string{"noon tomorrow", "tomorrow afternoon", "tomorrow evening"}[part]}
	case at.Before(midday(now.AddDate(0, 0, 7), 0)):
		return words.T{De: "bis " + weekdays[d].De + de, En: "by " + weekdays[d].En + " " + en}
	default:
		return words.T{De: "bis zum " + strconv.Itoa(at.Day()) + ". " + months[at.Month()-1], En: "by " + at.Format("2 January")}
	}
}

var weekdays = []words.T{{De: "Sonntag", En: "Sunday"}, {De: "Montag", En: "Monday"}, {De: "Dienstag", En: "Tuesday"}, {De: "Mittwoch", En: "Wednesday"}, {De: "Donnerstag", En: "Thursday"}, {De: "Freitag", En: "Friday"}, {De: "Samstag", En: "Saturday"}}

var months = []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}
