package proof

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Span is a day a text names, or all from one to another ("vom 31. Dezember bis 3. Januar").
type Span struct {
	From, To   time.Time
	Text       string // as it stands there
	Start, End int    // where, in UTF-16 units, as in a Fact
	Around     string // the sentence it stands in
	Weekday    bool   // by its weekday alone
	Listed     bool   // and that among others: "Montag bis Freitag 9 bis 18, Samstag 10 bis 15 Uhr"
	Of         bool   // what is from that day: "deine Bestellung vom 24. Dezember"
	Back       bool   // the day we are there again: "ab 4. Januar sind wir wieder da"
	Since      bool   // it begins on that day: "ab 1. Januar"
	Till       bool   // it ends on that day: "bis Freitag"
	Before     string // what stands in its sentence before it, from the day before it on
	After      string // and after it, up to the next day
	Joined     bool   // the next one goes with it: "am 24. und 25."
	at         span   // where, in bytes
}

// Has says whether a day lies in it.
func (s Span) Has(day time.Time) bool {
	day = midnight(day)
	return !day.Before(s.From) && !day.After(s.To)
}

type spot struct {
	day      time.Time
	from, to int
	name     bool // a weekday
	bare     int  // "31.", whose month stands elsewhere or nowhere
	drop     bool
}

const joins = `(?:zum |zu |den |dem |am |on |the |einschließlich |including )?`

var (
	// "vom 31. bis 3.", "am 24., 25. und 31. Dezember", "from the 31st to the 3rd".
	reBare = rx(`(\d{1,2})(?:\.|st|nd|rd|th)`)
	// What stands before such a day, and what joins two.
	reLed    = regexp.MustCompile(`(?:^|[^\pL])(?:am|vom|ab|ab dem|seit|seit dem|bis|bis zum|den|dem|der|from the|until the|till the|by the|on the|since the)\s$`)
	reJoined = regexp.MustCompile(`^\s*(?:,|,?\s*(?:und|oder|bis|and|or|to|until|till|through|-|–|—))\s*` + joins + `(?:(?:` + days1 + `),?\s` + joins + `)?$`)
	reRange  = regexp.MustCompile(`^\s*,?\s*(?:bis|to|until|till|through|-|–|—)\s*` + joins + `(?:(?:` + days1 + `),?\s` + joins + `)?$`)
	// "on 24, 25 and 26 December": numbers in front of a date that go with it.
	rePlain  = regexp.MustCompile(`(?:^|[^\pL\d.:,€$£])(\d{1,2})\s*(?:,|,?\s(?:und|oder|bis|and|or|to|until|till|through|-|–|—)|-|–|—)\s*$`)
	reThing  = regexp.MustCompile(`^\s?(?:floor|place|time|street|avenue|\d)`)
	reOf     = regexp.MustCompile(`(?:^|[^\pL])(?:vom|von|of|dated)\s$`)
	reSince  = regexp.MustCompile(`(?:^|[^\pL])(?:ab|seit|von|vom|from|since|starting|as of)\s` + joins + `(?:(?:` + days1 + `),?\s` + joins + `)?$`)
	reTill   = regexp.MustCompile(`(?:^|[^\pL])(?:bis|until|till|through|by)\s` + joins + `(?:(?:` + days1 + `),?\s` + joins + `)?$`)
	reWieder = regexp.MustCompile(`(?:^|[^\pL])(?:wieder|again|back)(?:[^\pL]|$)`)
	reNoMore = regexp.MustCompile(`(?:^|[^\pL])(?:zu|geschlossen|closed|shut)(?:[^\pL]|$)`)
	reWeekly = regexp.MustCompile(`(?:tags|wochs|abends)$`)
	reEach   = regexp.MustCompile(`(?:^|[^\pL])(?:jede[nrs]?|every|each|immer)\s$`)
)

// feasts are days that go by a name.
var feasts = []struct {
	re *regexp.Regexp
	on string
}{
	{rx(`heilig(?:er |en )?abend|heiligabend|christmas eve`), "12-24"},
	{rx(`(?:1\.|erste[rn]?) weihnachts(?:feier)?tag|christmas day`), "12-25"},
	{rx(`(?:2\.|zweite[rn]?) weihnachts(?:feier)?tag|boxing day`), "12-26"},
	{rx(`silvester|new year[’']?s eve`), "12-31"},
	{rx(`neujahr(?:stag)?|new year[’']?s day`), "01-01"},
}

// Named are the days a text names, seen from a day near it, the earliest first: a date without a year is the
// closest, a weekday the next one.
func Named(text string, near time.Time) []time.Time {
	var out []time.Time
	for _, s := range Spans(text, near) {
		if out = append(out, s.From); !s.To.Equal(s.From) {
			out = append(out, s.To)
		}
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}

// Asked marks the dates of an answer that the customer named in other words: who asks about "am 27. und 28." or about
// tomorrow has said "28. Dezember". at is when they wrote, leaves when the answer goes out.
func Asked(facts []Fact, leaves time.Time, src Source, at time.Time) []Fact {
	var l []Span
	for i, f := range facts {
		if f.Kind != "date" || f.State != Open || f.Off != "" {
			continue
		}
		if l == nil {
			l = append(Spans(src.Text, at), Span{}) // looked up once, and only where it is needed
		}
		can := dated(f, leaves)
		for _, x := range l {
			if !x.Weekday && slices.ContainsFunc(can, func(d time.Time) bool { return d.Equal(x.From) || d.Equal(x.To) }) {
				facts[i].State, facts[i].Ref, facts[i].Name, facts[i].Quote = Said, src.Ref, src.Name, passage(src.Text, x.at)
				break
			}
		}
	}
	return facts
}

// Spans are the days a text names, in its order; two with a "bis" between them are one span.
func Spans(text string, near time.Time) []Span {
	text = cut(text)
	near = midnight(near)
	low := lower(text)
	l := spots(text, low, near)
	var out []Span
	for i := 0; i < len(l); i++ {
		a := l[i]
		s := Span{From: a.day, To: a.day, Start: units(text[:a.from]), Around: sentence(text, a.from, a.to)}
		if i+1 < len(l) && reRange.MatchString(low[a.to:l[i+1].from]) && l[i+1].day.After(a.day) {
			i++
			s.To = l[i].day
		} else {
			s.Of = reOf.MatchString(low[:a.from])
		}
		b := l[i]
		s.Text, s.at = text[a.from:b.to], span{a.from, b.to}
		s.End = s.Start + units(s.Text)
		tail := low[b.to:]
		if i+1 < len(l) {
			tail = low[b.to:l[i+1].from]
		}
		if n := strings.IndexAny(tail, "\n.!?;"); n >= 0 {
			tail = tail[:n]
		}
		head := low[max(0, a.from-14):a.from]
		head = head[strings.LastIndexAny(head, ".,;")+1:]
		s.Back = s.From.Equal(s.To) && (reWieder.MatchString(tail) && !reNoMore.MatchString(tail) || reWieder.MatchString(head))
		s.Since, s.Till = reSince.MatchString(low[:a.from]), s.From.Equal(s.To) && reTill.MatchString(low[:a.from])
		s.Weekday = a.name
		s.Listed = a.name && reListed.MatchString(lower(s.Around))
		from, to := around(text, a.from, b.to)
		if len(out) > 0 {
			from = max(from, out[len(out)-1].at.to)
		}
		if i+1 < len(l) && l[i+1].from < to {
			to, s.Joined = l[i+1].from, reJoined.MatchString(low[b.to:l[i+1].from])
		}
		s.Before, s.After = text[from:a.from], text[b.to:to]
		out = append(out, s)
	}
	return out
}

var reListed = regexp.MustCompile(`(?:^|[^\pL])(?:` + days1 + `)\.?` + dash + `(?:` + days1 + `)(?:[^\pL]|$)|werktags|wochentags|weekdays`)

func spots(text, low string, near time.Time) []spot {
	var l []spot
	taken := func(from, to int) bool {
		return slices.ContainsFunc(l, func(x spot) bool { return from < x.to && x.from < to })
	}
	put := func(at []int, day time.Time) {
		if edge(text, at[0], -1) && edge(text, at[1], +1) && !taken(at[0], at[1]) {
			l = append(l, spot{day: day, from: at[0], to: at[1]})
		}
	}
	for _, f := range feasts {
		for _, at := range f.re.FindAllStringIndex(low, -1) {
			if can := dated(Fact{Text: f.on[3:] + "." + f.on[:2] + "."}, near); len(can) > 0 {
				put(at, closest(can, near))
			}
		}
	}
	for _, at := range reToday.FindAllStringIndex(low, -1) {
		put(at, near)
	}
	for _, c := range find(text) {
		f := Fact{Text: text[c.from:c.to]}
		if c.kind != "date" && c.kind != "weekday" || taken(c.from, c.to) {
			continue
		}
		if can := dated(f, near); len(can) > 0 {
			l = append(l, spot{day: closest(can, near), from: c.from, to: c.to})
			continue
		}
		for _, k := range days(f) {
			if soon.MatchString(k) {
				l = append(l, spot{day: near.AddDate(0, 0, int(k[len(k)-1]-'0')), from: c.from, to: c.to})
			}
		}
		if t := lower(f.Text); reWeekly.MatchString(t) || reEach.MatchString(low[:c.from]) {
			continue // every week, no day of its own
		}
		from := near
		if n := weeks(low[max(0, c.from-40):c.from], low[c.to:]); n > 0 {
			from = near.AddDate(0, 0, 7*n-(int(near.Weekday())+6)%7) // its Monday
		}
		for n := 0; n < 7 && single(f); n++ {
			if on := from.AddDate(0, 0, n); is(f, on) {
				l = append(l, spot{day: on, from: c.from, to: c.to, name: true})
				break
			}
		}
	}
	for _, at := range reBare.FindAllStringSubmatchIndex(low, -1) {
		n := atoi(low[at[2]:at[3]])
		if n < 1 || n > 31 || !edge(text, at[0], -1) || at[0] > 0 && low[at[0]-1] == '.' || taken(at[0], at[1]) || reThing.MatchString(low[at[1]:]) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(strings.TrimLeft(text[at[1]:], " "))
		if unicode.IsUpper(next) && at[1] < len(text) && text[at[1]] == ' ' && text[at[1]-1] == '.' {
			continue // "im 3. Stock", or a new sentence
		}
		l = append(l, spot{from: at[0], to: at[1], bare: n})
	}
	for i := 0; i < len(l); i++ {
		if at := rePlain.FindStringSubmatchIndex(low[:l[i].from]); at != nil && !l[i].name && !taken(at[2], at[3]) {
			if n := atoi(low[at[2]:at[3]]); n >= 1 && n <= 31 {
				l = append(l, spot{from: at[2], to: at[3], bare: n})
			}
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].from < l[j].from })
	// A weekday beside its date says the same.
	for i := range l {
		if i+1 == len(l) || l[i].name == l[i+1].name || l[i].bare+l[i+1].bare > 0 && !l[i].name || !beside.MatchString(low[l[i].to:l[i+1].from]) {
			continue
		}
		if l[i].name {
			l[i].drop = true
		} else {
			l[i+1].drop = true
		}
	}
	l = slices.DeleteFunc(l, func(x spot) bool { return x.drop })
	// Two side by side: "am 24. und 25.", "vom 31. bis Sonntag, 3. Januar".
	joined := func(i int) bool { return i >= 0 && i+1 < len(l) && reJoined.MatchString(low[l[i].to:l[i+1].from]) }
	known := func(i int) bool { return !l[i].day.IsZero() }
	for i := len(l) - 2; i >= 0; i-- {
		if n := l[i].bare; n > 0 && joined(i) && known(i+1) {
			l[i].day = nth(l[i+1].day, n, -1)
		}
	}
	for i := range l {
		n := l[i].bare
		switch {
		case n == 0 || known(i):
		case joined(i-1) && known(i-1):
			l[i].day = nth(l[i-1].day, n, +1)
		case joined(i) || reLed.MatchString(low[:l[i].from]):
			l[i].day = nth(near, n, +1)
		}
	}
	return slices.DeleteFunc(l, func(x spot) bool { return x.day.IsZero() })
}

var (
	reWeekAfter  = regexp.MustCompile(`^(?: (?:morgen|früh|vormittag|mittag|nachmittag|abend|morning|afternoon|evening))?,? \(?(?:in |of |in der |der )?(?:the )?(über)?(?:nächste[rn]?|kommende[rn]?|next|following) (?:woche|week)(?:[^\pL]|$)`)
	reWeekBefore = regexp.MustCompile(`(?:^|[^\pL])(über)?(?:nächste|kommende|next) (?:woche|week),? (?:am |den |on )?$`)
)

// weeks is how many weeks ahead a weekday is meant: "Freitag nächste Woche".
func weeks(before, after string) int {
	m := reWeekAfter.FindStringSubmatch(after)
	if m == nil {
		m = reWeekBefore.FindStringSubmatch(before)
	}
	switch {
	case m == nil:
		return 0
	case m[1] != "":
		return 2
	}
	return 1
}

// nth is the n-th closest to a day, on it or before (dir -1), on it or after (+1).
func nth(near time.Time, n, dir int) time.Time {
	for i := range 3 {
		d := time.Date(near.Year(), near.Month()+time.Month(dir*i), n, 0, 0, 0, 0, time.UTC)
		if d.Day() == n && (dir > 0 && !d.Before(near) || dir < 0 && !d.After(near)) {
			return d
		}
	}
	return time.Time{}
}

func closest(can []time.Time, near time.Time) time.Time {
	return slices.MinFunc(can, func(a, b time.Time) int { return int(a.Sub(near).Abs() - b.Sub(near).Abs()) })
}

// sentence is the one around a place in a text.
func sentence(text string, from, to int) string {
	from, to = around(text, from, to)
	return strings.TrimSpace(text[from:to])
}

// around is where it begins and ends. The full stop of a date ends none.
func around(text string, from, to int) (int, int) {
	ends := func(i int) bool {
		if text[i] == '\n' {
			return true
		}
		return strings.IndexByte(".!?", text[i]) >= 0 && !digit(text, i-1) && (i+1 == len(text) || text[i+1] == ' ' || text[i+1] == '\n')
	}
	for from > 0 && !ends(from-1) {
		from--
	}
	for to < len(text) && !ends(to) {
		to++
	}
	return from, min(len(text), to+1)
}
