package proof

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// Off says what is wrong with a day.
type Off string

const (
	Stale Off = "stale" // "today", written on another day than it leaves on
	Wrong Off = "wrong" // "Tuesday, 28 December", which is a Monday
)

var (
	reToday = rx(`heute|today|aujourd['’]hui|hoy|oggi|vandaag|dzisiaj|dziś|hoje|bugün`)
	// What may stand between "today" and its day, and between a weekday and its date.
	beside = regexp.MustCompile(`^(?: (?:morgen|früh|vormittag|mittag|nachmittag|abend|morning|afternoon|evening))?(?:,? ?\(|[, ]) ?(?:also |am |den |dem |der |on |the |le |el |il )?$`)
	soon   = regexp.MustCompile(`^rel:[12]$`)
	wdKey  = regexp.MustCompile(`^wd:(\d)$`)
	dayKey = regexp.MustCompile(`^date:(?:(\d{4})-)?(\d\d-\d\d)$`)
)

// Days looks at the days of an answer by the calendar. "Heute, Freitag" and "Dienstag, 29. Dezember"
// prove one another where they fit, and one that does not fit is told, wherever it stands. "Today" and
// "tomorrow" alone mean the day it was written on: leaving on another one, they are wrong by themselves.
func Days(answer string, facts []Fact, written, leaves time.Time) []Fact {
	if written.IsZero() {
		written = leaves
	}
	written, leaves = midnight(written), midnight(leaves)
	u := utf16.Encode([]rune(answer))
	near := func(from, to int) bool {
		return from <= to && to-from <= 20 && beside.MatchString(strings.ToLower(string(utf16.Decode(u[from:to]))))
	}
	next := func(end int, kinds ...string) *Fact {
		for i := range facts {
			for _, k := range kinds {
				if facts[i].Kind == k && near(end, facts[i].Start) {
					return &facts[i]
				}
			}
		}
		return nil
	}
	prove := func(f *Fact, day time.Time) {
		if f.State == Open {
			f.State, f.Ref, f.Name, f.Quote = Proved, "calendar", "", day.Format(time.DateOnly)
		}
	}
	open := func(f *Fact, why Off) {
		f.State, f.Off, f.Ref, f.Name, f.Quote = Open, why, "", "", ""
	}

	var alone []Fact
	relative := func(f *Fact, n int) {
		on := leaves.AddDate(0, 0, n)
		day := next(f.End, "weekday", "date")
		switch {
		case day != nil && is(*day, on) && n > 0 && f.State == Open && day.State == Open:
			// "Tomorrow, Saturday": that they fit says nothing about what is to happen then.
		case day != nil && is(*day, on):
			prove(f, on)
			prove(day, on)
		case day != nil && is(*day, written.AddDate(0, 0, n)):
			open(f, Stale)
			if n == 0 {
				prove(day, written)
			}
		case day != nil && single(*day):
			open(day, Wrong)
		case !written.Equal(leaves):
			open(f, Stale)
		}
	}
	for i := range facts {
		if k := days(facts[i]); len(k) == 1 && soon.MatchString(k[0]) {
			relative(&facts[i], int(k[0][len(k[0])-1]-'0'))
		}
	}
	for _, at := range reToday.FindAllStringIndex(lower(answer), -1) {
		if !edge(answer, at[0], -1) || !edge(answer, at[1], +1) {
			continue
		}
		f := Fact{Text: answer[at[0]:at[1]], Kind: "date", Start: units(answer[:at[0]]), State: Proved}
		f.End = f.Start + units(f.Text)
		if relative(&f, 0); f.State == Open {
			alone = append(alone, f)
		}
	}
	// A weekday and its date.
	for i := range facts {
		a := &facts[i]
		if a.Kind != "weekday" && a.Kind != "date" || !single(*a) || a.Off != "" {
			continue
		}
		b := next(a.End, map[string]string{"weekday": "date", "date": "weekday"}[a.Kind])
		if b == nil || !single(*b) {
			continue
		}
		name, date := a, b
		if a.Kind == "date" {
			name, date = b, a
		}
		can := dated(*date, leaves)
		if len(can) == 0 {
			continue
		}
		on := can[0]
		for _, d := range can {
			if is(*name, d) {
				on = d
				break
			}
		}
		switch {
		case !is(*name, on):
			open(name, Wrong)
		case name.State == Proved && date.State == Said:
			// "On that Saturday" would promise just the same, only less clearly.
			date.State, date.Ref, date.Name, date.Quote = Proved, name.Ref, name.Name, name.Quote
		case date.State != Open && name.State == Open:
			prove(name, on)
		case name.State != Open && date.State == Open && !on.Before(leaves) && on.Before(leaves.AddDate(0, 0, 8)):
			prove(date, on)
		}
	}
	facts = append(facts, alone...)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Start < facts[j].Start })
	return facts
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// days is what a fact's text says as the keys of one day, both where a date can be read in two orders.
func days(f Fact) (out []string) {
	// On its own "29." would number a list.
	if c := claims("- " + f.Text); len(c) == 1 && len(c[0].needs) == 1 {
		for _, k := range c[0].needs[0] {
			if wdKey.MatchString(k) || dayKey.MatchString(k) || soon.MatchString(k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// single: it names one day, not "Monday to Friday".
func single(f Fact) bool {
	k := days(f)
	return len(k) > 0 && !soon.MatchString(k[0])
}

func is(f Fact, day time.Time) bool {
	for _, k := range days(f) {
		if wdKey.MatchString(k) && k == wd((int(day.Weekday())+6)%7+1) {
			return true
		}
		if m := dayKey.FindStringSubmatch(k); m != nil && m[2] == day.Format("01-02") && (m[1] == "" || m[1] == day.Format("2006")) {
			return true
		}
	}
	return false
}

// dated are the days a date can mean: without a year the next one, and before it the last one if that is
// not long ago.
func dated(f Fact, near time.Time) (out []time.Time) {
	for _, k := range days(f) {
		m := dayKey.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		if m[1] != "" {
			if t, err := time.Parse(time.DateOnly, m[1]+"-"+m[2]); err == nil {
				out = append(out, t)
			}
			continue
		}
		for y := near.Year() - 1; y <= near.Year()+1; y++ {
			t, err := time.Parse(time.DateOnly, fmt.Sprintf("%04d-%s", y, m[2]))
			if err == nil && t.After(near.AddDate(0, -3, 0)) && t.Before(near.AddDate(1, 0, 0)) {
				out = append(out, t)
			}
		}
	}
	return out
}

// Named are the days a text names, seen from a day near it, the earliest first: a date without a year is the
// closest, a weekday the next one.
func Named(text string, near time.Time) []time.Time {
	near = midnight(near)
	var out []time.Time
	if reToday.MatchString(lower(text)) {
		out = append(out, near)
	}
	for _, f := range Check(text, nil) {
		can := dated(f, near)
		sort.Slice(can, func(i, j int) bool { return can[i].Sub(near).Abs() < can[j].Sub(near).Abs() })
		if len(can) > 0 {
			out = append(out, can[0])
			continue
		}
		for _, k := range days(f) {
			if soon.MatchString(k) {
				out = append(out, near.AddDate(0, 0, int(k[len(k)-1]-'0')))
			}
		}
		for n := 0; n < 7 && single(f); n++ {
			if on := near.AddDate(0, 0, n); is(f, on) {
				out = append(out, on)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}
