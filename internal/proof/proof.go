// Package proof looks up where the facts of an answer come from: every price, date, time, number,
// address and link in it has to stand in something we may tell customers, or in the conversation.
// It is code, not a model, so nobody can talk it into anything.
//
// It proves that a fact was said, not that a sentence is right: "not refundable" and "refundable"
// hold the same facts. A second look by a model covers that before an answer leaves by itself.
package proof

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Source is something a fact may come from.
type Source struct {
	Ref  string // topic/3, message/12, house
	Name string // as people know it
	Text string
	// Said: the customer's own words. They prove what only they know, such as their order number,
	// never what we charge or promise.
	Said bool
}

// State says whether a fact has an origin.
type State string

const (
	Proved State = "proved"
	Said   State = "said" // only the customer said so
	Open   State = "open" // nobody said so
)

// Fact is one thing an answer claims.
type Fact struct {
	Text  string `json:"text"`
	Kind  string `json:"kind" jsonschema:"money, percent, date, time, weekday, span, number, link, mail, phone, code or free"`
	Start int    `json:"start" jsonschema:"where it stands in the answer, in UTF-16 units"`
	End   int    `json:"end"`
	State State  `json:"state" jsonschema:"proved: it stands in what we tell customers or in what we wrote; said: only the customer said so; open: it stands nowhere"`
	Ref   string `json:"ref,omitempty" jsonschema:"where it comes from, such as topic/3"`
	Name  string `json:"name,omitempty"`
	Quote string `json:"quote,omitempty" jsonschema:"the passage it stands in"`
}

// Holds says whether this fact may leave without a person: it is proved, or it is something about
// themselves that the customer knows better than we do.
//
// An account, a phone number or a mail address only they named never does: anyone types anyone's address on
// the page, and the answer would name it to a stranger in our name.
func (f Fact) Holds() bool {
	return f.State == Proved || f.State == Said && f.Kind == "code" && !account.MatchString(code(f.Text))
}

// account: an IBAN, or a number long enough to be one.
var account = regexp.MustCompile(`^([a-z]{2}\d{2}[a-z0-9]{10,}|\d{15,})$`)

// longest is how much of a text counts. Nobody writes more, and looking up a megabyte takes seconds and
// hundreds of megabytes.
const longest = 64 << 10

func cut(s string) string {
	if len(s) <= longest {
		return s
	}
	n := longest
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// Check finds the facts of an answer and where each comes from.
func Check(answer string, sources []Source) []Fact {
	type index struct {
		Source
		at map[string]span
	}
	var idx []index
	for _, s := range sources {
		s.Text = cut(s.Text)
		at := map[string]span{}
		for _, c := range claims(s.Text) {
			for _, k := range c.also {
				if _, ok := at[k]; !ok {
					at[k] = c.span
				}
			}
		}
		idx = append(idx, index{s, at})
	}
	sort.SliceStable(idx, func(i, j int) bool { return !idx[i].Said && idx[j].Said })
	out := []Fact{}
	for _, c := range claims(answer) {
		if c.kind == "" {
			continue // only counts in a source
		}
		f := Fact{Text: answer[c.from:c.to], Kind: c.kind, Start: units(answer[:c.from]), State: Open}
		f.End = f.Start + units(f.Text)
		for _, s := range idx {
			if found, ok := holds(c.needs, s.at); ok {
				f.State, f.Ref, f.Name, f.Quote = Proved, s.Ref, s.Name, passage(s.Text, found)
				if s.Said {
					f.State = Said
				}
				break
			}
		}
		out = append(out, f)
	}
	return out
}

// holds: every need is met by one of its forms.
func holds(needs [][]string, at map[string]span) (span, bool) {
	var first span
	for i, forms := range needs {
		met := false
		for _, k := range forms {
			if s, ok := at[k]; ok {
				if i == 0 {
					first = s
				}
				met = true
				break
			}
		}
		if !met {
			return span{}, false
		}
	}
	return first, len(needs) > 0
}

type span struct{ from, to int }

type claim struct {
	span
	kind  string
	needs [][]string // as part of an answer: all of these, each in one of its forms
	also  []string   // as part of a source: what it proves
}

// bare lets a time prove its hour alone: "10 bis 15 Uhr" is "from 10 to 15" in English.
func (c *claim) bare(hours ...string) *claim {
	for _, h := range hours {
		if h, ok := strings.CutSuffix(strings.TrimPrefix(h, "time:"), ":00"); ok {
			c.also = append(c.also, "num:"+strconv.Itoa(atoi(h)))
		}
	}
	return c
}

func (c *claim) need(forms ...string) {
	c.needs = append(c.needs, forms)
	c.also = append(c.also, forms...)
}

func units(s string) int {
	n := 0
	for _, r := range s {
		if n++; r > 0xffff {
			n++
		}
	}
	return n
}

// passage is the sentence or line a fact stands in.
func passage(text string, s span) string {
	from, to, before, after := s.from, s.to, "", ""
	for from > 0 && text[from-1] != '\n' {
		if s.from-from >= 90 { // too far back: begin at a word, never inside one
			for from < s.from && (text[from-1] != ' ' || strings.HasPrefix(text[from:], "€")) {
				from++
			}
			before = "… "
			break
		}
		if from >= 2 && text[from-1] == ' ' && strings.ContainsRune(".!?", rune(text[from-2])) && !digit(text, from-3) {
			break
		}
		from--
	}
	for to < len(text) && text[to] != '\n' {
		if to-s.to >= 110 {
			for to > s.to && text[to] != ' ' {
				to--
			}
			after = " …"
			break
		}
		if strings.ContainsRune(".!?", rune(text[to])) && (to+1 == len(text) || text[to+1] == ' ' || text[to+1] == '\n') && !digit(text, to-1) {
			to++
			break
		}
		to++
	}
	for from < s.from && !utf8.RuneStart(text[from]) {
		from++
	}
	for to < len(text) && !utf8.RuneStart(text[to]) {
		to--
	}
	return before + strings.TrimSpace(text[from:to]) + after
}

func digit(s string, i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }

const (
	num    = `\d+(?:[.,'’]\d+)*`
	words1 = `zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve`
	one    = `ein|eine|einen|einem|einer|a|an|one`
	months = `januar|jänner|februar|märz|april|mai|juni|juli|august|september|oktober|november|dezember|january|february|march|may|june|july|october|december|jan|feb|mär|mar|apr|jun|jul|aug|sept|sep|okt|oct|nov|dez|dec`
	dash   = `\s*(?:-|–|—|bis(?: zu)?|to|until|till|und|and)\s*`
	units1 = `werktage?n?|arbeitstage?n?|(?:working|business) days?|tage?n?|days?|wochen?|weeks?|monate?n?|months?|jahre?n?|years?|stunden?|std\.?|hours?|hrs?|minuten?|min\.?|minutes?|mins?|kilometern?|km|kilogramm|kilo|kg|gramm|g|cm|mm|metern?|m|litern?|liters?|ml|l|gb|mb|tb|stück|pieces?|personen|people|kwh|kw|watt|w`
	days1  = `montags?|dienstags?|mittwochs?|donnerstags?|freitags?|samstags?|sonnabends?|sonntags?|mondays?|tuesdays?|wednesdays?|thursdays?|fridays?|saturdays?|sundays?|mo|di|mi|do|fr|sa|so|mon|tue|wed|thu|fri|sat|sun`
	curr   = `€|eur|euros?|cents?|ct|\$|usd|dollars?|£|gbp|pfund|chf|franken`
)

func rx(s string) *regexp.Regexp {
	r := regexp.MustCompile(`(?i)` + s)
	r.Longest() // "Euro", not "Eur"
	return r
}

var (
	reMail   = rx(`[a-z0-9._%+-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	reLink   = rx(`https?://[^\s<>"')\]]+|(?:www\.)?(?:[a-z0-9äöü](?:[a-z0-9äöü-]*[a-z0-9äöü])?\.)+(?:de|com|org|net|eu|at|ch|io|app|shop|info|co|fr|nl|it|es|pl|uk|dev|ai|berlin|example|localhost)(?:/[^\s<>"')\]]*)?|www\.[^\s<>"')\]]+\.[^\s<>"')\]]+|(?:[a-z0-9-]+\.)+[a-z]{2,}/[^\s<>"')\]]*`)
	reISO    = rx(`(\d{4})-(\d{2})-(\d{2})`)
	reDot    = rx(`(\d{1,2})\.\s?(\d{1,2})\.(?:\s?(\d{4}|\d{2}))?`)
	reSlash  = rx(`(\d{1,2})/(\d{1,2})/(\d{4}|\d{2})`)
	reDayMon = rx(`(\d{1,2})(?:\.|st|nd|rd|th)?(?: of)?\s+(` + months + `)\.?(?:,?\s+(\d{4}))?`)
	reMonDay = rx(`(` + months + `)\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?`)
	reTimes  = rx(`(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)?` + dash + `(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)`)
	reClocks = rx(`(\d{1,2}):(\d{2})` + dash + `(\d{1,2}):(\d{2})`)
	reTime   = rx(`(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)`)
	reClock  = rx(`(\d{1,2}):(\d{2})`)
	rePhone  = rx(`(?:\+|00|\(?0)[1-9][\d\s/().-]{4,}\d`)
	reMoneyB = rx(`(` + curr + `)\s?(` + num + `)(?:,-|,–|\.-)?`)
	reMoneyR = rx(`(` + num + `)(?:,-|,–)?\s?(?:` + curr + `)?` + dash + `(` + num + `)(?:,-|,–)?\s?(` + curr + `)`)
	reMoneyA = rx(`(` + num + `)(?:,-|,–|\.-)?\s?(` + curr + `)`)
	// A price in words. One that is no number we read stands nowhere, so it waits.
	reMoneyW  = rx(`(\pL+)\s(` + curr + `)`)
	rePctW    = rx(`(\pL+)\s(?:prozent|percent)`)
	rePercent = rx(`(` + num + `)\s?(?:%|prozent|percent)`)
	reSpanR   = rx(`(` + num + `|` + words1 + `|` + one + `)` + dash + `(` + num + `|` + words1 + `)[\s-]?(` + units1 + `)`)
	reSpan    = rx(`(` + num + `|` + words1 + `|` + one + `)[\s-]?(` + units1 + `)`)
	reDays    = rx(`(` + days1 + `)\.?` + dash + `(` + days1 + `)\.?`)
	reDay     = rx(days1)
	reDaySets = rx(`werktags|wochentags|(?:am )?wochenende|täglich|jeden tag|weekdays?|weekends?|daily|every day`)
	reFree    = rx(`kostenlose?[nrsm]?|kostenfreie?[nrsm]?|gratis|umsonst|auf unsere kosten|aufs haus|schenken wir|geschenkt|on the house|(?:versandkosten|porto|gebühren)freie?[nrsm]?|ohne (?:aufpreis|zusatzkosten|mehrkosten)|free of charge|for free|free (?:shipping|delivery|returns?|of cost)|at no (?:extra |additional )?(?:cost|charge)|no extra (?:cost|charge)`)
	reSoon    = rx(`übermorgen|morgen|day after tomorrow|tomorrow`)
	reCode    = rx(`#?\b[a-z]{1,6}[-_ ]?\d[\d-]{2,}[a-z0-9]*\b|\b\d{5,}\b|#\d+`)
	reNum     = rx(num)
	reListNo  = regexp.MustCompile(`(?m)^\s*\d{1,2}[.)]\s`)
	reNumWord = rx(words1)
	reStop    = regexp.MustCompile(`\pL\.$`)
	reHalf    = rx(`[ap]\.m\.$`)
)

// amount: a word that counts more than twelve.
var amount = regexp.MustCompile(`(zehn|zwanzig|ßig|zig|hundert|tausend|teen|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|thousand)$`)

var free = map[string][]string{
	"ship":   {"versand", "liefer", "porto", "zustell", "shipping", "delivery", "postage"},
	"back":   {"rückgabe", "rücksend", "retour", "umtausch", "return", "exchange"},
	"cancel": {"storn", "absag", "cancel"},
}

// claims finds what a text says that can be right or wrong. Longer things first, each character once.
func claims(text string) []claim {
	left := []byte(text)
	var out []claim
	var here span // the match f looks at
	take := func(re *regexp.Regexp, whole bool, f func(m []string) *claim) {
		for _, at := range re.FindAllStringSubmatchIndex(string(left), -1) {
			if whole && !(edge(text, at[0], -1) && edge(text, at[1], +1)) {
				continue
			}
			m := make([]string, len(at)/2)
			for i := range m {
				if at[2*i] >= 0 {
					m[i] = strings.ToLower(string(left[at[2*i]:at[2*i+1]]))
				}
			}
			here = span{at[0], at[1]}
			c := f(m)
			if c == nil {
				continue
			}
			c.span = here
			if t := text[c.from:c.to]; reStop.MatchString(t) && !reHalf.MatchString(t) {
				c.to-- // the sentence's
			}
			for c.to > c.from && strings.ContainsRune(" \n\t", rune(text[c.to-1])) {
				c.to--
			}
			out = append(out, *c)
			for i := at[0]; i < at[1]; i++ {
				left[i] = ' '
			}
		}
	}
	for _, at := range reListNo.FindAllStringIndex(text, -1) {
		for i := at[0]; i < at[1]; i++ {
			if left[i] != '\n' {
				left[i] = ' '
			}
		}
	}

	take(reMail, true, func(m []string) *claim { c := &claim{kind: "mail"}; c.need("mail:" + m[0]); return c })
	take(reLink, false, func(m []string) *claim { c := &claim{kind: "link"}; c.need("link:" + link(m[0])); return c })
	take(reISO, true, func(m []string) *claim { return date(m[1], m[2], m[3]) })
	take(reDot, false, func(m []string) *claim { return date(m[3], m[2], m[1]) })
	take(reSlash, true, func(m []string) *claim {
		a, b := date(m[3], m[2], m[1]), date(m[3], m[1], m[2]) // Europe's order and America's
		if a == nil || b == nil {
			if a == nil {
				return b
			}
			return a
		}
		a.needs[0], a.also = append(a.needs[0], b.needs[0]...), append(a.also, b.also...)
		return a
	})
	take(reDayMon, true, func(m []string) *claim { return date(m[3], month(m[2]), m[1]) })
	take(reMonDay, true, func(m []string) *claim { return date(m[3], month(m[1]), m[2]) })
	clock := func(from, to [3]string) *claim {
		if from[2] == "" {
			from[2] = to[2]
			if h, _ := strconv.Atoi(from[0]); strings.HasPrefix(to[2], "p") && h > atoi(to[0]) && atoi(to[0]) != 12 {
				from[2] = "am" // 9 to 5 pm
			}
		}
		a, b := hour(from), hour(to)
		if a == "" || b == "" {
			return nil
		}
		c := &claim{kind: "time"}
		c.need(a)
		c.need(b)
		return c.bare(a, b)
	}
	take(reTimes, true, func(m []string) *claim { return clock([3]string{m[1], m[2], m[3]}, [3]string{m[4], m[5], m[6]}) })
	take(reClocks, true, func(m []string) *claim { return clock([3]string{m[1], m[2], ""}, [3]string{m[3], m[4], ""}) })
	at := func(h [3]string) *claim {
		k := hour(h)
		if k == "" {
			return nil
		}
		c := &claim{kind: "time"}
		c.need(k)
		return c.bare(k)
	}
	take(reTime, true, func(m []string) *claim { return at([3]string{m[1], m[2], m[3]}) })
	take(reClock, true, func(m []string) *claim { return at([3]string{m[1], m[2], ""}) })
	take(rePhone, true, func(m []string) *claim {
		d := phone(m[0])
		if len(d) < 6 {
			return nil
		}
		c := &claim{kind: "phone"}
		c.need("tel:" + d)
		return c
	})
	money := func(cur string, amounts ...string) *claim {
		c := &claim{kind: "money"}
		for _, a := range amounts {
			v, ok := value(a)
			if !ok {
				return nil
			}
			code := currency(cur)
			if code == "ct" {
				code, v = "eur", v/100
			}
			c.need(fmt.Sprintf("money:%s:%.2f", code, v))
			if v == 0 {
				c.also = append(c.also, "free", "free:ship", "free:back", "free:cancel")
			}
		}
		return c
	}
	take(reMoneyR, true, func(m []string) *claim { return money(m[3], m[1], m[2]) })
	take(reMoneyA, true, func(m []string) *claim { return money(m[2], m[1]) })
	take(reMoneyB, true, func(m []string) *claim { return money(m[1], m[2]) })
	take(reMoneyW, true, func(m []string) *claim {
		if len(m[2]) < 3 && m[2] != "€" { // "ct", "$" after a word are no price
			return nil
		}
		if _, ok := value(m[1]); ok {
			return money(m[2], m[1])
		}
		if !amount.MatchString(m[1]) {
			return nil
		}
		c := &claim{kind: "money"}
		c.need("money:words:" + m[1])
		return c
	})
	take(rePctW, true, func(m []string) *claim {
		c := &claim{kind: "percent"}
		if v, ok := value(m[1]); ok {
			c.need(fmt.Sprintf("pct:%g", v))
		} else if amount.MatchString(m[1]) {
			c.need("pct:words:" + m[1])
		} else {
			return nil
		}
		return c
	})
	take(rePercent, true, func(m []string) *claim {
		v, ok := value(m[1])
		if !ok {
			return nil
		}
		c := &claim{kind: "percent"}
		c.need(fmt.Sprintf("pct:%g", v))
		return c
	})
	take(reSpanR, true, func(m []string) *claim {
		a, b := measure(m[1], m[3]), measure(m[2], m[3])
		if a == "" || b == "" {
			return nil
		}
		c := &claim{kind: "span"}
		c.need(a)
		c.need(b)
		return c.bare(a, b)
	})
	take(reSpan, true, func(m []string) *claim {
		k := measure(m[1], m[2])
		if k == "" {
			return nil
		}
		c := &claim{kind: "span"}
		if isOne(m[1]) {
			c.kind = "" // "in one week" proves something, "a week" in an answer is mostly just talk
			if _, small := time1(m[2]); small {
				c.kind = "span"
			}
		}
		c.need(k)
		return c
	})
	take(reDays, true, func(m []string) *claim {
		a, b := weekday(m[1]), weekday(m[2])
		if a == 0 || b == 0 || !sameForm(m[1], m[2]) {
			return nil
		}
		c := &claim{kind: "weekday"}
		c.need(wd(a))
		c.need(wd(b))
		for d := a; d != b; d = d%7 + 1 {
			c.also = append(c.also, wd(d))
		}
		return c
	})
	take(reDaySets, true, func(m []string) *claim {
		c := &claim{kind: "weekday"}
		from, to := 1, 7
		switch {
		case strings.Contains(m[0], "wochenende") || strings.HasPrefix(m[0], "weekend"):
			from = 6
		case !strings.Contains(m[0], "täglich") && !strings.Contains(m[0], "tag") && m[0] != "daily" && m[0] != "every day",
			m[0] == "werktags", m[0] == "wochentags":
			to = 5
		}
		for d := from; d <= to; d++ {
			c.need(wd(d))
		}
		return c
	})
	take(reDay, true, func(m []string) *claim {
		d := weekday(m[0])
		if d == 0 || len(m[0]) <= 3 { // "so", "do" and "mo" alone are words, not days
			return nil
		}
		c := &claim{kind: "weekday"}
		c.need(wd(d))
		return c
	})
	low := lower(text)
	take(reFree, true, func(m []string) *claim {
		// Free delivery is not a free return: what is free stands in the same sentence, or ("it is
		// free") was named last before it.
		c, around, keys := &claim{kind: "free"}, lower(passage(text, here)), []string{}
		before, last, named := low[max(0, here.from-260):here.from], -1, ""
		for key, names := range free {
			for _, n := range names {
				if strings.Contains(around, n) {
					keys = append(keys, "free:"+key)
					break
				}
				if i := strings.LastIndex(before, n); i > last {
					last, named = i, "free:"+key
				}
			}
		}
		if len(keys) == 0 && named != "" {
			keys = []string{named}
		}
		if len(keys) == 0 {
			keys = []string{"free"}
		}
		c.need(keys...)
		return c
	})
	take(reSoon, true, func(m []string) *claim {
		i := strings.Index(low, m[0])
		if m[0] == "morgen" && strings.Count(low, "morgen") == 1 && i >= 6 && strings.HasPrefix(low[max(0, i-6):], "guten ") {
			return nil
		}
		c := &claim{kind: "date"}
		if strings.HasPrefix(m[0], "ü") || strings.HasPrefix(m[0], "day") {
			c.need("rel:2")
		} else {
			c.need("rel:1")
		}
		return c
	})
	take(reCode, false, func(m []string) *claim {
		c := &claim{kind: "code"}
		key := code(m[0])
		c.need("code:" + key)
		if key == strings.Trim(m[0], "#") {
			c.also = append(c.also, "num:"+key)
		}
		return c
	})
	take(reNum, true, func(m []string) *claim {
		v, ok := value(m[0])
		if !ok {
			return nil
		}
		c := &claim{kind: "number"}
		c.need(fmt.Sprintf("num:%g", v))
		c.also = append(c.also, "code:"+code(m[0]))
		return c
	})
	take(reNumWord, true, func(m []string) *claim {
		c := &claim{} // a word is only talk in an answer ("there are two ways"), but proves the digit
		c.need(fmt.Sprintf("num:%d", numbers[m[0]]))
		return c
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].from < out[j].from })
	return out
}

// lower keeps every place where it is: "ẞ" and "K" (Kelvin) have a small letter of another length.
func lower(s string) string {
	return strings.Map(func(r rune) rune {
		if l := unicode.ToLower(r); utf8.RuneLen(l) == utf8.RuneLen(r) {
			return l
		}
		return r
	}, s)
}

// edge: no letter or digit goes on where a match ends.
func edge(s string, i, dir int) bool {
	var r, in rune
	if dir < 0 {
		r, _ = utf8.DecodeLastRuneInString(s[:i])
		in, _ = utf8.DecodeRuneInString(s[i:])
	} else {
		r, _ = utf8.DecodeRuneInString(s[i:])
		in, _ = utf8.DecodeLastRuneInString(s[:i])
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return r == utf8.RuneError || !word(r) || !word(in)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// value reads a number as Germans and as English speakers write it: 1.234,50 and 1,234.50.
func value(s string) (float64, bool) {
	s = strings.NewReplacer("'", "", "’", "").Replace(s)
	if n, ok := numbers[s]; ok {
		return float64(n), true
	}
	if isOne(s) {
		return 1, true
	}
	dot, comma := strings.LastIndexByte(s, '.'), strings.LastIndexByte(s, ',')
	last := max(dot, comma)
	if last >= 0 {
		whole, rest := s[:last], s[last+1:]
		both := dot >= 0 && comma >= 0
		many := strings.Count(s, string(s[last])) > 1
		whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
		if len(rest) == 3 && (!both || many) && whole != "0" || many {
			s = whole + rest // thousands
		} else {
			s = whole + "." + rest
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

var numbers = map[string]int{"zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7, "acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12,
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12}

func isOne(s string) bool {
	switch s {
	case "ein", "eine", "einen", "einem", "einer", "a", "an", "one":
		return true
	}
	return false
}

func currency(s string) string {
	switch {
	case strings.HasPrefix(s, "cent"), s == "ct":
		return "ct"
	case s == "$", s == "usd", strings.HasPrefix(s, "dollar"):
		return "usd"
	case s == "£", s == "gbp", s == "pfund":
		return "gbp"
	case s == "chf", s == "franken":
		return "chf"
	}
	return "eur"
}

func link(s string) string {
	s = strings.TrimRight(s, ".,;:!?")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	return strings.TrimSuffix(strings.TrimPrefix(s, "www."), "/")
}

func phone(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	// The country may stand before it or not: compare what is left.
	for _, p := range []string{"+49", "0049", "+43", "0043", "+41", "0041"} {
		d = strings.TrimPrefix(d, p)
	}
	return strings.TrimLeft(strings.TrimPrefix(d, "+"), "0")
}

func code(s string) string {
	return strings.ToLower(strings.NewReplacer("#", "", "-", "", "_", "", " ", "", ".", "", ",", "").Replace(s))
}

func month(s string) string {
	for i, p := range []string{"jan|jän", "feb", "mar|mär", "apr", "mai|may", "jun", "jul", "aug", "sep", "okt|oct", "nov", "dez|dec"} {
		for _, x := range strings.Split(p, "|") {
			if strings.HasPrefix(s, x) {
				return strconv.Itoa(i + 1)
			}
		}
	}
	return "0"
}

func date(y, m, d string) *claim {
	mm, dd := atoi(m), atoi(d)
	if mm < 1 || mm > 12 || dd < 1 || dd > 31 {
		return nil
	}
	day := fmt.Sprintf("%02d-%02d", mm, dd)
	c := &claim{kind: "date"}
	if y == "" {
		c.need("date:" + day)
		c.also = append(c.also, "date:~"+day)
		return c
	}
	if len(y) == 2 {
		y = "20" + y
	}
	c.need("date:"+y+"-"+day, "date:~"+day)
	// It says the year: it proves the day without one, and its weekday, but no other year.
	c.also = []string{"date:" + y + "-" + day, "date:" + day}
	if t, err := time.Parse("2006-01-02", y+"-"+day); err == nil {
		c.also = append(c.also, wd((int(t.Weekday())+6)%7+1))
	}
	return c
}

func hour(h [3]string) string {
	n, min := atoi(h[0]), atoi(h[1])
	half := strings.ReplaceAll(h[2], ".", "")
	switch {
	case half == "pm" && n < 12:
		n += 12
	case half == "am" && n == 12:
		n = 0
	}
	if n > 24 || min > 59 {
		return ""
	}
	return fmt.Sprintf("time:%02d:%02d", n, min)
}

// time1 answers how many of the small unit a word is, and whether it measures time.
func time1(u string) (per float64, isTime bool) {
	u = strings.TrimSuffix(u, ".")
	switch {
	case strings.HasPrefix(u, "min"):
		return 1.0 / 60, true
	case strings.HasPrefix(u, "st") && !strings.HasPrefix(u, "stück"), strings.HasPrefix(u, "h"):
		return 1, true
	case strings.HasPrefix(u, "tag"), strings.HasPrefix(u, "day"):
		return 24, true
	case strings.HasPrefix(u, "woche"), strings.HasPrefix(u, "week"):
		return 7 * 24, true
	}
	return 0, false
}

// measure is a quantity in a form that is the same however it was written: 14 days are two weeks.
func measure(n, u string) string {
	v, ok := value(n)
	if !ok {
		return ""
	}
	if per, ok := time1(u); ok {
		return fmt.Sprintf("span:%gh", v*per)
	}
	switch {
	case strings.HasPrefix(u, "werktag"), strings.HasPrefix(u, "arbeitstag"), strings.HasPrefix(u, "working"), strings.HasPrefix(u, "business"):
		return fmt.Sprintf("span:%gwd", v)
	case strings.HasPrefix(u, "monat"), strings.HasPrefix(u, "month"):
		return fmt.Sprintf("span:%gmo", v)
	case strings.HasPrefix(u, "jahr"), strings.HasPrefix(u, "year"):
		return fmt.Sprintf("span:%gmo", v*12)
	case strings.HasPrefix(u, "kilom"), u == "km":
		u = "km"
	case strings.HasPrefix(u, "kilo"), u == "kg":
		u = "kg"
	case strings.HasPrefix(u, "gramm"), u == "g":
		u = "g"
	case strings.HasPrefix(u, "meter"), u == "m":
		u = "m"
	case strings.HasPrefix(u, "liter"), u == "l":
		u = "l"
	case strings.HasPrefix(u, "st"), strings.HasPrefix(u, "piece"):
		u = "x"
	case strings.HasPrefix(u, "pe"):
		u = "people"
	case strings.HasPrefix(u, "w"):
		u = "w"
	}
	return fmt.Sprintf("size:%g%s", v, u)
}

func weekday(s string) int {
	for i, p := range []string{"mo", "di|tu", "mi|we", "do|th", "fr", "sa|sonnab", "so|su"} {
		for _, x := range strings.Split(p, "|") {
			if strings.HasPrefix(s, x) && !(i == 6 && strings.HasPrefix(s, "sonnab")) {
				return i + 1
			}
		}
	}
	return 0
}

// sameForm: "Mo-Fr" and "Montag bis Freitag" are days, "so bis Freitag" is a word and a day.
func sameForm(a, b string) bool { return (len(a) <= 3) == (len(b) <= 3) }

func wd(d int) string { return "wd:" + strconv.Itoa(d) }
