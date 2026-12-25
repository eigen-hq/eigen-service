package service

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// By when a person's answer mostly comes (S-51) is worked out from when people here wrote in the past weeks:
// on which days, between which hours, and how much of that time three of four took. Nobody sets opening
// hours for it, and where there is too little to go by, nothing is promised.

const (
	habitWeeks = 8
	habitLeast = 5 // answers, on three days at least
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
	for _, w := range l {
		d := w.came.Weekday()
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
		h.days[d] = len(per[d]) > len(l)/25 // once in a while on a Sunday makes it no working day
		if h.from[d], h.to[d] = hours(all); len(per[d]) >= habitLeast {
			h.from[d], h.to[d] = hours(per[d])
		}
	}
	var took []time.Duration
	for _, w := range l {
		took = append(took, h.within(w.asked, w.came))
	}
	slices.Sort(took)
	h.takes = took[(3*len(took)+3)/4-1]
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

// usually says by when an answer mostly comes that someone waits for since then, and whether that is over.
func (s *Service) usually(ctx context.Context, since time.Time) (by string, late bool, err error) {
	if since.IsZero() {
		return "", false, nil
	}
	type row struct {
		Asked string `json:"asked"`
		Came  string `json:"came"`
	}
	// The first they wrote since our answer before is what this one answered.
	l, err := store.All[row](ctx, s.DB, `SELECT m.at AS came, coalesce((SELECT min(i.at) FROM message i WHERE i.request=m.request AND i.dir='in' AND i.id<m.id
		AND i.id>coalesce((SELECT max(o.id) FROM message o WHERE o.request=m.request AND o.dir='out' AND o.id<m.id),0)),'') AS asked
		FROM message m WHERE m.dir='out' AND m.author='person' AND m.state='sent' AND m.at>=? ORDER BY m.at DESC LIMIT 300`, store.Time(now().AddDate(0, 0, -7*habitWeeks)))
	if err != nil {
		return "", false, err
	}
	zone, today := s.Config.Zone, s.today0()
	var ws []wait
	here := false // somebody answered today, whatever day it is
	for _, x := range l {
		if x.Asked != "" {
			ws = append(ws, wait{store.Parse(x.Asked).In(zone), store.Parse(x.Came).In(zone)})
			here = here || s.dayOf(store.Parse(x.Came)) == today
		}
	}
	h, ok := habitOf(ws)
	if !ok {
		return "", false, nil
	}
	ns, err := s.notices(ctx)
	if err != nil {
		return "", false, err
	}
	at := h.by(since.In(zone), func(d time.Time) bool {
		return !(here && day(d) == today) && (festive(d) || slices.ContainsFunc(ns, func(n Notice) bool {
			return closes.MatchString(n.Text) && n.Starts <= day(d) && (n.Ends == "" || day(d) <= n.Ends)
		}))
	})
	switch t := now().In(zone); {
	case at.IsZero():
		return "", false, nil
	case !at.After(t):
		return "", true, nil
	default:
		return byWhen(at, t).In(who.From(ctx).Lang), false, nil
	}
}

// closes: a notice that says nobody is there.
var closes = regexp.MustCompile(`(?i)\b(geschlossen|ferien|betriebsferien|betriebsurlaub|urlaub|closed|on holiday|not in the office)\b|\b(ist|sind|haben|hat|bleibt|bleiben)\b[^.]{0,60}\bzu(\s*[.,;!]|\s+und\b|\s*$)|\bnicht (da|erreichbar)\b`)

// festive are holidays most offices keep somewhere. One too many only makes what we say come true earlier.
func festive(d time.Time) bool {
	switch d.Format("01-02") {
	case "01-01", "05-01", "10-03", "12-25", "12-26":
		return true
	}
	// Easter, by Gauss, and what counts from it.
	y := d.Year()
	c := y / 100
	k := (19*(y%19) + c - c/4 - (8*c+13)/25 + 15) % 30
	k -= k / 28 * (1 - 29/(k+1)*((21-y%19)/11))
	j := (y + y/4 + k + 2 - c + c/4) % 7
	easter := time.Date(y, 3, 28+k-j, 0, 0, 0, 0, d.Location())
	for _, n := range []int{-2, 1, 39, 50} {
		if day(easter.AddDate(0, 0, n)) == day(d) {
			return true
		}
	}
	return false
}

// free names the holidays of the next days to a model: a Friday looks like any other in a date.
func (s *Service) free() string {
	var l []string
	for i, t := 0, now().In(s.Config.Zone); i < 9; i++ {
		if d := t.AddDate(0, 0, i); festive(d) {
			l = append(l, d.Format("Monday, 2 January"))
		}
	}
	if len(l) == 0 {
		return ""
	}
	return ". Public holidays in many places: " + strings.Join(l, "; ")
}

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
