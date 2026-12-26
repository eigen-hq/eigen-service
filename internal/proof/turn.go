package proof

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Turn is a price that changes on a day: "Durchsicht 69 €, ab 1. Januar 75 €".
type Turn struct {
	From     time.Time // the first day the new one holds
	Old, New string    // as they stand there; Old is empty where nobody can tell for sure which one it replaces
	// The sentences it stands in, and whether the same amount stands elsewhere for something else.
	in             []span
	old, new       string
	oldToo, newToo bool
}

type amount struct {
	span
	key string
}

// amounts are the prices of a text, in its order.
func amounts(text string) (out []amount) {
	for _, c := range find(text) {
		if c.kind == "money" && len(c.needs) > 0 {
			a := amount{span: c.span} // without a key it is two in one: "75 bis 90 €"
			if len(c.needs) == 1 {
				a.key = c.needs[0][0]
			}
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b amount) int { return a.from - b.from })
	return out
}

var (
	reWas   = regexp.MustCompile(`(?:^|[^\pL])(?:statt|anstatt|bisher|bislang|vorher|zuvor|vorher noch|jetzt noch|derzeit|instead of|bis dahin|until then|before that|previously|so far|currently)(?: noch)?(?: nur)?\s$`)
	reThen  = regexp.MustCompile(`(?:^|[^\pL])(?:danach|dann|darauf|anschließend|after that|afterwards|then|thereafter)(?:[^\pL]|$)`)
	reYear  = regexp.MustCompile(`\d{4}|\.\d\d$`)
	reWord  = regexp.MustCompile(`\pL{4,}`)
	reMonth = regexp.MustCompile(`^(?:` + days1 + `|januar|februar|märz|april|juni|juli|august|september|oktober|november|dezember|january|february|march|june|july|october|december)$`)
)

// plain are words that say nothing of what a price is for.
var plain = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`kostet kosten koste preis preise beträgt betragen euro cent wird werden sind liegt liegen dann danach dahin jetzt noch neue neuer neuen neues statt anstatt bisher bislang vorher
		zuvor derzeit seit unser unsere unserer eine einer einen dafür davon alle immer gilt gelten nehmen berechnen zahlt zahlen ihnen euch
		cost costs price prices from until then after that this will with same instead currently previously before charge charges they onwards on applies`) {
		out[w] = true
	}
	return out
}()

// about are the words of a sentence that say what it is about.
func about(sentence string) (out []string) {
	for _, w := range reWord.FindAllString(lower(sentence), -1) {
		if !plain[w] && !reMonth.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

// sentences are those of a text, each where it stands.
func sentences(text string) (out []span) {
	for i := 0; i < len(text); {
		if strings.IndexByte(" \n\t", text[i]) >= 0 {
			i++
			continue
		}
		_, w := utf8.DecodeRuneInString(text[i:])
		s := sentence(text[i:], 0, w)
		out = append(out, span{i, i + len(s)})
		i += max(len(s), w)
	}
	return out
}

// read keeps what texts were found to say: the same few topics are asked for with every answer that is shown.
var read struct {
	sync.Mutex
	turns map[string][]Turn
}

// Turns are the prices in a text that change on a day. near is when it was written: a day without its year is one
// after that, or shortly before.
func Turns(text string, near time.Time) []Turn {
	key := near.Format("2006-01-02 -0700 ") + near.Location().String() + "\n" + text
	read.Lock()
	defer read.Unlock()
	if l, ok := read.turns[key]; ok {
		return slices.Clone(l)
	}
	if len(read.turns) > 500 || read.turns == nil {
		read.turns = map[string][]Turn{}
	}
	read.turns[key] = turns(text, near)
	return slices.Clone(read.turns[key])
}

func turns(text string, near time.Time) []Turn {
	text = cut(text)
	low, near := lower(text), midnight(near)
	money, all := amounts(text), sentences(text)
	if len(money) == 0 {
		return nil
	}
	in := func(from, to int) (out []amount) {
		for _, m := range money {
			if m.from >= from && m.to <= to {
				out = append(out, m)
			}
		}
		return out
	}
	was := func(m amount) bool { return reWas.MatchString(low[:m.from]) }
	var out []Turn
	last := span{}
	for _, d := range Spans(text, near) {
		at := slices.IndexFunc(all, func(s span) bool { return s.from <= d.at.from && d.at.to <= s.to })
		if at < 0 || !d.From.Equal(d.To) || d.Of || d.Back || !d.Since && !d.Till {
			continue
		}
		s := all[at]
		from, before, after := d.From, span{max(s.from, last.to), d.at.from}, span{d.at.to, s.to}
		if d.Till { // "bis 31. Dezember 69 €, danach 75 €"
			then := reThen.FindStringIndex(low[d.at.to:s.to])
			if then == nil {
				continue
			}
			from, before, after = from.AddDate(0, 0, 1), span{before.from, d.at.to + then[0]}, span{d.at.to + then[1], s.to}
		}
		for _, x := range Spans(text, near) { // the next day, the next price
			if x.Since && x.at.from > after.from && x.at.from < after.to {
				after.to = x.at.from
			}
		}
		if last = d.at; from.Before(near.AddDate(0, 0, -60)) && !reYear.MatchString(d.Text) {
			from = from.AddDate(1, 0, 0)
		}
		var olds, news []amount
		for _, m := range in(after.from, after.to) {
			if was(m) {
				olds = append(olds, m)
			} else {
				news = append(news, m)
			}
		}
		told := len(olds) > 0
		if b := in(before.from, before.to); len(news) == 0 && len(b) > 0 && !was(b[len(b)-1]) { // "75 € ab 1. Januar, bisher 69 €"
			news, b = b[len(b)-1:], b[:len(b)-1]
			olds = append(olds, b...)
		} else if !told {
			olds = b
		}
		where := []span{s}
		if len(olds) == 0 {
			if o, ok := earlier(text, all, at, in); ok {
				olds, where = in(o.from, o.to), append(where, o)
			}
		}
		if slices.ContainsFunc(append(slices.Clip(olds), news...), func(a amount) bool { return a.key == "" }) {
			continue
		}
		if len(olds) != len(news) && len(news) > 1 {
			news = news[:1] // "69 €, ab 1. Januar 75 €, beim E-Bike 89 €": only the first one is new for sure
		}
		if len(olds) != len(news) {
			olds, where = nil, where[:1]
		}
		for i, n := range news {
			t := Turn{From: from, New: text[n.from:n.to], new: n.key, in: where}
			if olds != nil {
				if olds[i].key == n.key {
					continue
				}
				t.Old, t.old = text[olds[i].from:olds[i].to], olds[i].key
			}
			for _, m := range money {
				t.newToo = t.newToo || m.key == t.new && m.from != n.from
				t.oldToo = t.oldToo || olds != nil && m.key == t.old && m.from != olds[i].from
			}
			out = append(out, t)
		}
	}
	return out
}

// earlier is the sentence that names the price so far, of the same thing: "Eine Durchsicht kostet 69 €. Ab 1. Januar
// kostet sie 75 €."
func earlier(text string, all []span, at int, in func(from, to int) []amount) (span, bool) {
	of := func(s span) []string { return about(text[s.from:s.to]) }
	want := of(all[at])
	for i := at - 1; i >= 0; i-- {
		if len(in(all[i].from, all[i].to)) == 0 {
			if len(want) == 0 {
				break
			}
			continue
		}
		if has := of(all[i]); len(want) == 0 || !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(has, w) }) {
			return all[i], true
		} else if len(want) == 0 {
			break
		}
	}
	return span{}, false
}

// Amount is what a price comes to, however it is written; "" for anything else.
func Amount(text string) string {
	if l := amounts(text); len(l) == 1 {
		return l[0].key
	}
	return ""
}

// Early: this price is the new one, and stands nowhere else for something that costs as much already.
func (t Turn) Early(price string) bool { return !t.newToo && Amount(price) == t.new }

// Over: this price is the old one.
func (t Turn) Over(price string) bool { return t.old != "" && !t.oldToo && Amount(price) == t.old }

// Turned says whether a text was written anew as it had to be after these turns: the old prices and the day the new
// ones began on are gone, nothing came in, and every other sentence is word for word as it was.
func Turned(was, now string, turns []Turn) bool {
	var touched []span
	gone := map[string]bool{}
	for _, t := range turns {
		if t.old == "" {
			return false
		}
		touched = append(touched, t.in...)
		gone[t.old] = true
		gone[t.From.Format("2006-01-02")] = true
	}
	at, old, left := 0, "", ""
	for _, s := range sentences(was) {
		if slices.Contains(touched, s) {
			old += was[s.from:s.to] + "\n"
			continue
		}
		i := strings.Index(now[at:], was[s.from:s.to])
		if i < 0 {
			return false
		}
		left += now[at:at+i] + "\n"
		at += i + s.to - s.from
	}
	left += now[at:]
	if len(left) > len(old)+2*len(sentences(was)) {
		return false
	}
	// The same prices, days and numbers but what is over.
	facts := func(text string) map[string]bool {
		out := map[string]bool{}
		for _, c := range find(text) {
			if c.kind != "" && c.kind != "date" && len(c.needs) > 0 {
				out[c.needs[0][0]] = true
			}
		}
		return out
	}
	has, had := facts(left), facts(old)
	for k := range had {
		if gone[k] == has[k] {
			return false
		}
	}
	for k := range has {
		if !had[k] {
			return false
		}
	}
	// No day in it that was not there, and not the one that has come.
	for _, d := range Spans(left, turns[0].From) {
		if d.Since || d.Till || !strings.Contains(old, d.Text) {
			return false
		}
	}
	// No new word, and none lost that says what it is about.
	words := func(text string) map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.FieldsFunc(lower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
			out[w] = true
		}
		return out
	}
	a, b := words(left), words(old)
	for w := range a {
		if !b[w] && !plain[w] && !slices.Contains([]string{"es", "ist", "und", "it", "is", "are", "and"}, w) {
			return false
		}
	}
	for _, w := range about(old) {
		if !a[w] {
			return false
		}
	}
	return true
}

// Swap is a price a text no longer has, and the one that stands there in its place.
type Swap struct {
	Old, New string // as they stood there and stand there now
	old      string
	about    []string // what they are for, by the words beside them
}

// Swapped are the prices that changed between two versions of a text, each with the one in its place. A price that
// still stands somewhere in the text has not gone, and where nobody can tell which one took whose place, none has.
func Swapped(was, now string) (out []Swap) {
	a, b := amounts(was), amounts(now)
	lacks := func(l []amount, x amount) bool {
		return !slices.ContainsFunc(l, func(y amount) bool { return y.key == x.key })
	}
	var gone, came []amount
	if len(a) == len(b) {
		for i := range a {
			if a[i].key != b[i].key && lacks(b, a[i]) {
				gone, came = append(gone, a[i]), append(came, b[i])
			}
		}
	} else {
		for _, x := range a {
			if lacks(b, x) && lacks(gone, x) {
				gone = append(gone, x)
			}
		}
		for _, x := range b {
			if lacks(a, x) && lacks(came, x) {
				came = append(came, x)
			}
		}
		if len(gone) != 1 || len(came) != 1 {
			return nil
		}
	}
	unsure := map[string]bool{"": true}
	for i, x := range gone {
		n := came[i]
		if at := slices.IndexFunc(out, func(s Swap) bool { return s.old == x.key }); at >= 0 {
			unsure[x.key] = unsure[x.key] || Amount(out[at].New) != n.key
			out[at].about = append(out[at].about, meansBy(was, x.span)...)
			continue
		}
		unsure[x.key] = unsure[x.key] || n.key == ""
		out = append(out, Swap{Old: was[x.from:x.to], New: now[n.from:n.to], old: x.key, about: append(meansBy(was, x.span), meansBy(now, n.span)...)})
	}
	return slices.DeleteFunc(out, func(s Swap) bool { return unsure[s.old] })
}

// meansBy are the words that say what the sentence around a place is about.
func meansBy(text string, at span) []string {
	for _, one := range sentences(text) {
		if one.from <= at.from && at.to <= one.to {
			return about(text[one.from:one.to])
		}
	}
	return nil
}

// Put is a text with a new price in the place of an old one, wherever a sentence speaks of the same thing as about: 78 €
// may be the price of something else in the next one. says and would are the sentences that change, before and after;
// stays: the old one still stands in another.
func Put(text, old, now, thing string) (out, says, would string, stays bool) {
	s := Swap{Old: old, New: now, old: Amount(old), about: about(thing)}
	if s.old == "" || Figure(now) == "" {
		return text, "", "", false
	}
	in := slices.DeleteFunc(sentences(text), func(one span) bool { return !s.Has(text[one.from:one.to]) })
	out = text
	for _, one := range slices.Backward(in) {
		was := text[one.from:one.to]
		if _, same := s.Still(was); !same && len(in) > 1 {
			stays = true
			continue
		}
		is := All([]Swap{s}, was)
		out = out[:one.from] + is + out[one.to:]
		says, would = strings.TrimSpace(was+" "+says), strings.TrimSpace(is+" "+would)
	}
	return out, says, would, stays
}

// Figure is the number in what somebody wrote for a price: 84 of "84 €"; "" where there is none, or more than one.
func Figure(text string) string {
	if l := reFigure.FindAllString(text, 2); len(l) == 1 {
		return l[0]
	}
	return ""
}

// Has says whether a text names this price, however it is written.
func (s Swap) Has(text string) bool {
	return slices.ContainsFunc(amounts(text), func(a amount) bool { return a.key == s.old })
}

// Still are the sentences of another text that have the old price. same: each of them speaks of the same thing, as far as
// its words say; 78 € may be the price of something else there.
func (s Swap) Still(text string) (says []string, same bool) {
	l := amounts(text)
	same = true
	for _, one := range sentences(text) {
		if slices.ContainsFunc(l, func(a amount) bool { return a.key == s.old && one.from <= a.from && a.to <= one.to }) {
			x := text[one.from:one.to]
			says = append(says, x)
			same = same && slices.ContainsFunc(about(x), func(w string) bool { return slices.Contains(s.about, w) })
		}
	}
	return says, same && len(says) > 0
}

// All puts each new price in the place of its old one, all at once: 78 € becomes 84 €, and the 84 € there was, 90 €.
func All(swaps []Swap, text string) string {
	for _, a := range slices.Backward(amounts(text)) {
		i := slices.IndexFunc(swaps, func(s Swap) bool { return s.old == a.key })
		at := reFigure.FindStringIndex(text[a.from:a.to])
		if i >= 0 && at != nil {
			text = text[:a.from+at[0]] + reFigure.FindString(swaps[i].New) + text[a.from+at[1]:]
		}
	}
	return text
}

var reFigure = regexp.MustCompile(`\d[\d.,]*\d|\d`)
