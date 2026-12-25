// Package proof looks up where the facts of an answer come from: every price, date, time, number,
// address and link in it has to stand in something we may tell customers, or in the conversation.
// It is code, not a model, so nobody can talk it into anything.
//
// It proves that a fact was said, not that a sentence is right: "not refundable" and "refundable"
// hold the same facts. A second look by a model covers that before an answer leaves by itself.
package proof

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/unicode/norm"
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
	Kind  string `json:"kind" jsonschema:"money, percent, date, time, weekday, span, number, link, mail, phone, account, code or free"`
	Start int    `json:"start" jsonschema:"where it stands in the answer, in UTF-16 units"`
	End   int    `json:"end"`
	State State  `json:"state" jsonschema:"proved: it stands in what we tell customers or in what we wrote; said: only the customer said so; open: it stands nowhere"`
	Ref   string `json:"ref,omitempty" jsonschema:"where it comes from, such as topic/3; calendar: it fits the day beside it"`
	Name  string `json:"name,omitempty"`
	Quote string `json:"quote,omitempty" jsonschema:"the passage it stands in; with the calendar the day it is"`
	Off   Off    `json:"off,omitempty" jsonschema:"stale: today or tomorrow, written on another day than it leaves on; wrong: a weekday that is not that date's; free: a public holiday nobody has said anything about; shut: we are closed then; early: it only holds from a later day on; over: it no longer holds. With the last four, quote says why"`
}

// Holds says whether this fact may leave without a person: it is proved, or it is something about
// themselves that the customer knows better than we do.
//
// An account, a phone number or a mail address only they named never does: anyone types anyone's address on
// the page, and the answer would name it to a stranger in our name. See theirs.
func (f Fact) Holds() bool {
	return f.State == Proved || f.State == Said && f.Kind == "code"
}

var (
	reOrder = rx(`(?:bestell|auftrag|rechnung|sendung|paket|kunden|vorgang|ticket|order|invoice|parcel|tracking|shipment|customer|reference)\pL*\.?\s*(?:(?:nr|nummer|no|number|id)\b\.?)?\s*[:#]?\s*(?:[a-z]{1,3}[-_ ]?)?$`)
	rePay   = rx(`konto|\bkto|\bblz|iban|\bbic\b|swift|account|sort code|routing|paypal|überweis|transfer|\btel|phone|\bcall|\bruf|anruf|hotline|whatsapp|\bsms\b`)
)

// theirs: a number a customer knows better than we do, as the one of their order. A longer one can be an account or a
// telephone, and so can a short one that is called so before it.
func theirs(before, text string) bool {
	name := lower(before[max(0, len(before)-80):] + text[:max(0, strings.IndexAny(text, "0123456789"))])
	if reOrder.MatchString(name) {
		return true
	}
	n := 0
	for _, r := range text {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n <= 8 && len(text) <= 14 && !rePay.MatchString(name)
}

// tidy writes a text the way the patterns below are written: wide letters are ours, an "ü" of two characters is one,
// and what nobody sees is gone. at says where each of its bytes stood.
func tidy(s string) (string, []int) {
	var b strings.Builder
	var at []int
	var it norm.Iter
	for it.InitString(norm.NFKC, s); !it.Done(); {
		from := it.Pos()
		for _, r := range string(it.Next()) {
			if unicode.Is(unicode.Cf, r) {
				continue
			}
			n, _ := b.WriteRune(r)
			for range n {
				at = append(at, from)
			}
		}
	}
	return b.String(), append(at, len(s))
}

// find is what claims finds, each where it stands in the text as it was written.
func find(text string) []claim {
	s, at := tidy(text)
	out := claims(s)
	for i, c := range out {
		for c.to < len(at)-1 && at[c.to] == at[c.to-1] { // within what was one character
			c.to++
		}
		out[i].span = span{at[c.from], at[c.to]}
	}
	return out
}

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
	var idx []*index
	for _, s := range sources {
		s.Text = cut(s.Text)
		idx = append(idx, &index{Source: s})
	}
	sort.SliceStable(idx, func(i, j int) bool { return !idx[i].Said && idx[j].Said })
	// Read when it is asked: what a customer wrote can be long, and mostly our own sources know it all.
	look := func(s *index) map[string]span {
		if s.at == nil {
			s.at = map[string]span{}
			for _, c := range find(s.Text) {
				for _, k := range c.also {
					if _, ok := s.at[k]; !ok {
						s.at[k] = c.span
					}
				}
			}
		}
		return s.at
	}
	out := []Fact{}
	found := find(answer)
	for _, x := range unsaid(answer, found) {
		for _, c := range find(x.full) {
			if slices.ContainsFunc(idx, func(s *index) bool { _, ok := holds(c.needs, look(s)); return ok && !s.Said }) {
				for _, i := range x.at {
					found[i].needs = c.needs
				}
			}
		}
	}
	for _, c := range found {
		if c.kind == "" {
			continue // only counts in a source
		}
		f := Fact{Text: answer[c.from:c.to], Kind: c.kind, Start: units(answer[:c.from]), State: Open}
		f.End = f.Start + units(f.Text)
		for _, s := range idx {
			if found, ok := holds(c.needs, look(s)); ok {
				f.State, f.Ref, f.Name, f.Quote = Proved, s.Ref, s.Name, passage(s.Text, found)
				if s.Said {
					if f.State = Said; f.Kind == "code" && !theirs(answer[:c.from], f.Text) {
						f.Kind = "number"
					}
				}
				break
			}
		}
		out = append(out, f)
	}
	return sums(answer, out)
}

var reInstead = rx(`(?:nicht|statt|anstatt|not|instead of|rather than)\s(?:mehr |nur |only |bis |um |until |at )?((?:[€$£]\s?)?\d+(?:[.,]\d+)?(?:\s?(?:bis|to|–|-)\s?\d+(?:[.,]\d+)?)?)\s?(?:[.,;:!?)]|$)`)

// meant is a number without its unit, which stands before it: at are its claims, full is what it says.
type meant struct {
	at   []int
	full string
}

// unsaid finds what an answer puts right without saying the unit again: "5 bis 7 Werktage und nicht 2 bis 4".
func unsaid(answer string, found []claim) (out []meant) {
	for _, m := range reInstead.FindAllStringSubmatchIndex(answer, -1) {
		x, unit := meant{full: answer[m[2]:m[3]]}, ""
		for i, c := range found {
			t := answer[c.from:c.to]
			if c.from >= m[2] && c.to <= m[3] {
				x.at = append(x.at, i)
			} else if n := strings.LastIndexAny(t, "0123456789"); c.to <= m[2] && (c.kind == "span" || c.kind == "money" || c.kind == "time" || c.kind == "percent") && len(sentence(answer, c.from, c.to)) == len(sentence(answer, m[2], m[3])) {
				unit = t[n+1:]
			}
		}
		if x.full += unit; unit != "" && len(x.at) > 0 {
			out = append(out, x)
		}
	}
	return out
}

// sums lets an answer add up what it names: two inspections at 69 € are 138 €, and with 14.90 € for the
// brake pads it is 152.90 €. Every part of it stands in the answer and has an origin of its own, and with a
// customer's own amount in it the sum is no more certain than that. A difference counts where the sentence
// says that it is one: prices end alike, and any round number lies between two of them.
func sums(answer string, facts []Fact) []Fact {
	type part struct {
		f   Fact
		v   float64
		cur string
	}
	var parts []part
	price := func(text string) (part, bool) {
		for _, c := range claims(text) {
			if c.kind == "money" && len(c.needs) == 1 {
				if x := strings.Split(c.needs[0][0], ":"); len(x) == 3 && x[1] != "words" {
					v, err := strconv.ParseFloat(x[2], 64)
					return part{v: v, cur: x[1]}, err == nil
				}
			}
		}
		return part{}, false
	}
	open := false
	add := func(f Fact) {
		if p, ok := price(f.Text); ok {
			p.f = f
			parts = append(parts, p)
		}
	}
	for _, f := range facts {
		if open = open || f.Kind == "money" && f.State == Open; f.Kind == "money" && f.State != Open {
			add(f)
		}
	}
	if !open || len(parts) == 0 {
		return facts
	}
	var derived []Fact
	// "zwei Schläuche", "2 Schläuche"
	times := map[int]string{}
	for _, m := range reTimesOf.FindAllString(answer, -1) {
		if n, ok := value(lower(m)); ok && n >= 2 && n <= 12 && n == float64(int(n)) {
			times[int(n)] = m
		}
	}
	for i, f := range facts {
		if f.Kind != "money" || f.State != Open {
			continue
		}
		want, ok := price(f.Text)
		if !ok {
			continue
		}
		is := func(v float64) bool { return v > want.v-0.005 && v < want.v+0.005 }
		prove := func(how string, by ...Fact) {
			if facts[i].State == Proved {
				return
			}
			facts[i].State, facts[i].Ref, facts[i].Name, facts[i].Quote = Proved, by[0].Ref, by[0].Name, how
			for _, b := range by {
				if b.State == Said {
					facts[i].State, facts[i].Ref, facts[i].Name = Said, b.Ref, b.Name
				}
			}
		}
		for a, x := range parts {
			if x.cur != want.cur {
				continue
			}
			for n, said := range times {
				if is(float64(n) * x.v) {
					prove(said+" × "+x.f.Text, x.f)
				}
			}
			for b, y := range parts[a+1:] {
				if y.cur != want.cur || y.f.Text == x.f.Text {
					continue
				}
				if is(x.v + y.v) {
					prove(x.f.Text+" + "+y.f.Text, x.f, y.f)
				}
				for _, z := range parts[a+b+2:] {
					if z.cur == want.cur && z.f.Text != x.f.Text && z.f.Text != y.f.Text && is(x.v+y.v+z.v) {
						prove(x.f.Text+" + "+y.f.Text+" + "+z.f.Text, x.f, y.f, z.f)
					}
				}
			}
		}
		if facts[i].State != Open {
			derived = append(derived, facts[i])
		}
	}
	for _, f := range derived {
		add(f)
	}
	for i, f := range facts {
		want, ok := price(f.Text)
		if f.Kind != "money" || f.State != Open || !ok || !reLess.MatchString(lower(clause(answer, f))) {
			continue
		}
		for _, x := range parts {
			for _, y := range parts {
				if d := x.v - y.v - want.v; facts[i].State == Open && x.cur == want.cur && y.cur == want.cur && d > -0.005 && d < 0.005 {
					by := x.f
					if y.f.State == Said {
						by = y.f
					}
					facts[i].State, facts[i].Ref, facts[i].Name, facts[i].Quote = by.State, by.Ref, by.Name, x.f.Text+" − "+y.f.Text
				}
			}
		}
	}
	return facts
}

// clause is the sentence around a fact.
func clause(answer string, f Fact) string {
	u := utf16.Encode([]rune(answer))
	before, after := string(utf16.Decode(u[:f.Start])), string(utf16.Decode(u[f.End:]))
	if i := strings.LastIndexAny(before, ".!?\n"); i >= 0 {
		before = before[i+1:]
	}
	if i := strings.IndexAny(after, ".!?\n"); i >= 0 {
		after = after[:i]
	}
	return before + f.Text + after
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

func rx(s string) *regexp.Regexp {
	r := regexp.MustCompile(`(?i)` + s)
	r.Longest() // "Euro", not "Eur"
	return r
}

var (
	reMail   = rx(`[a-z0-9._%+-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	reLink   = rx(`h(?:tt|xx)ps?://[^\s<>"')\]]+|(?:www\.)?(?:[a-z0-9äöü](?:[a-z0-9äöü-]*[a-z0-9äöü])?\.)+(?:de|com|org|net|eu|at|ch|io|app|shop|info|co|fr|nl|it|es|pl|uk|dev|ai|berlin|example|localhost)(?:/[^\s<>"')\]]*)?|www\.[^\s<>"')\]]+\.[^\s<>"')\]]+|(?:[a-z0-9-]+\.)+[a-z]{2,}/[^\s<>"')\]]*`)
	reHost   = rx(`(?:[\pL\d](?:[\pL\d-]*[\pL\d])?\.)+\pL{2,}`)
	reIP     = rx(`\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?(?:/[^\s<>"')\]]*)?`)
	reIBAN   = rx(`[a-z]{2}\s?\d{2}`) // how it begins
	reLong   = rx(`[a-z0-9]{12,}`)
	reISO    = rx(`(\d{4})-(\d{2})-(\d{2})`)
	reDot    = rx(`(\d{1,2})\.\s?(\d{1,2})\.(?:\s?(\d{4}|\d{2}))?`)
	reSlash  = rx(`(\d{1,2})/(\d{1,2})/(\d{4}|\d{2})`)
	reDayMon = rx(`(\d{1,2})(?:\.|st|nd|rd|th|er|º|°)?(?: of| de| di)?\s+(` + months + `)\.?(?:(?:,| de| del)?\s+(\d{4}))?`)
	reMonDay = rx(`(` + months + `)\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?`)
	reTimes  = rx(`(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)?` + dash + `(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)`)
	reClocks = rx(`(\d{1,2}):(\d{2})` + dash + `(\d{1,2}):(\d{2})`)
	reTime   = rx(`(\d{1,2})(?:[:.](\d{2}))?\s*(uhr|a\.?m\.?|p\.?m\.?)`)
	// "10 h", "10h30", "2 heures": an hour of the day, or how long. Which one, the source knows.
	reHours  = rx(`(\d{1,2})(?:\s?h\s?(\d{2})|[:.](\d{2}))?\s*(?:` + oclock + `)?` + dash + `(\d{1,2})(?:\s?h\s?(\d{2})|[:.](\d{2}))?\s*(?:` + oclock + `)`)
	reHour   = rx(`(\d{1,2})(?:[:.](\d{2}))?\s*(?:` + oclock + `)`)
	reHourH  = rx(`(\d{1,2})\s?h\s?(\d{2})`)
	reAt     = rx(`(?:^|[^\pL])(?:um|gegen|at|around) $`)
	reClock  = rx(`(\d{1,2}):(\d{2})`)
	rePhone  = rx(`(?:\+|00|\(?0)[1-9][\d\s/().-]{4,}\d`)
	reMoneyB = rx(`(` + curr + `)\s?(` + num + `)(?:,-|,–|\.-)?`)
	reMoneyR = rx(`(` + num + `)(?:,-|,–)?\s?(?:` + curr + `)?` + dash + `(` + num + `)(?:,-|,–)?\s?(` + curr + `)`)
	reMoneyA = rx(`(` + num + `)(?:,-|,–|\.-)?\s?` + whose + `(` + curr + `)`)
	// A price in words. One that is no number we read stands nowhere, so it waits.
	reHalf1   = rx(`halbe[nr]? preis|half (?:the )?price|half off|moitié prix|mitad de precio|metà prezzo|halve prijs|pół ceny|metade do preço|yarı fiyat\pL*`)
	reMoneyW  = rx(`(\pL+)\s` + whose + `(` + curr + `)`)
	rePctW    = rx(`(\pL+)\s(?:prozent|percent|pour ?cent|por ?cien?to|per ?cento|procent|por cento)`)
	rePercent = rx(`(` + num + `)\s?(?:%|prozent|percent|pour cent|por ciento|per cento|procent|por cento)`)
	reSpanR   = rx(`(` + num + `|` + words1 + `|` + words2 + `|` + one + `)` + dash + `(` + num + `|` + words1 + `|` + words2 + `)[\s-]?(` + units1 + `)`)
	reSpan    = rx(`(` + num + `|` + words1 + `|` + words2 + `|` + one + `)[\s-]?(` + units1 + `)`)
	reTwice   = rx(`(` + num + `|` + words1 + `)[\s-]?(?:mal|x)`)
	reDays    = rx(`(` + days1 + `)\.?` + dash + `(` + days1 + `)\.?`)
	reDay     = rx(days1)
	reDaySets = rx(`werktags|wochentags|(?:am )?wochenende|täglich|jeden tag|weekdays?|week-?ends?|daily|every day|tous les jours|en semaine|todos los días|entre semana|fin de semana|tutti i giorni|(?:nei )?giorni feriali|fine settimana|dagelijks|doordeweeks|codziennie|todos os dias|(?:em )?dias úteis|fim de semana|her gün|hafta sonu|hafta içi`)
	reFree    = rx(`(?:kostet|zahlen|zahlst|zahlt|kosten|berechnen) (?:(?:sie|dich|dir|euch|ihnen|uns|du|ihr|wir) ){0,2}(?:nichts|keinen (?:cent|euro))|(?:not|never|won't|n't) (?:be )?charged?|costs? (?:you )?nothing|kostenlose?[nrsm]?|kostenfreie?[nrsm]?|gratis|umsonst|auf unsere kosten|aufs haus|schenken wir|geschenkt|on the house|(?:versandkosten|porto|gebühren)freie?[nrsm]?|ohne (?:aufpreis|zusatzkosten|mehrkosten)|free of charge|for free|free (?:shipping|delivery|returns?|of cost)|at no (?:extra |additional )?(?:cost|charge)|no extra (?:cost|charge)|gratuit\pL*|offerte?s?|sans frais|sin (?:coste?s?|cargo)|senza (?:costi|spese)|kostelo\pL*|bezpłatn\pL*|darmow\pL*|za darmo|grátis|sem custos?|ücretsiz\pL*|bedava`)
	reSoon    = rx(`übermorgen|morgen|day after tomorrow|tomorrow|après-demain|demain|pasado mañana|mañana|dopodomani|domani|overmorgen|pojutrze|jutro|depois de amanhã|amanhã|yarın`)
	reMorning = rx(`(?:guten|heute|gestern|am|jeden|diesen|\pL+tag) $`)
	reCode    = rx(`#?\b[a-z]{1,6}[-_ ]?\d[\d-]{2,}[a-z0-9]*\b|\b\d{5,}\b|#\d+`)
	reNum     = rx(num)
	reTimesOf = regexp.MustCompile(`(?i)\b(?:\d{1,2}|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|two|three|four|five|six|seven|eight|nine|ten)\b`)
	reListNo  = regexp.MustCompile(`(?m)^\s*\d{1,2}[.)]\s`)
	reNumWord = rx(words1)
	reLess    = rx(`mehr|weniger|unterschied|differenz|sparst|sparen|teurer|günstiger|billiger|fehlen|draufzahl\pL*|more|less|difference|save|cheaper|short of`)
	reCounts  = rx(`(?:zähl\pL*|rechne\pL*)[^.!?\n]*(?:nicht|ohne)|nicht mit(?:ge)?(?:zähl|rechne)\pL*|(?:not|n't) count|ne compt\pL* pas|no cuentan?|non contano`)
	reStop    = regexp.MustCompile(`\pL\.$`)
	reHalf    = rx(`[ap]\.m\.$`)
)

// noAmount are the words before a currency or "percent" that count nothing. Any other may be a number, in a language
// whose numbers stand nowhere here.
var noAmount = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`in per pro der die das des dem den und oder auf aus mit nur kein keine keinen jeder jeden jede ohne nach von zu zum zur im vom als für ist sind viel wieviel viele wenige einige paar mehr weniger volle vollen ganze ganzen
		the of and or by to for no some few much many more less any each every full
		en et ou le la les du un une par el los las y o con gli il lo e di da della een het met van i w na z do os as em com ve ile bir`) {
		noAmount[w] = true
	}
}

var free = map[string][]string{
	"ship":   {"versand", "liefer", "porto", "zustell", "shipping", "delivery", "postage", "livraison", "envoi", "expédition", "envío", "entrega", "spedizion", "consegna", "verzend", "bezorg", "levering", "wysył", "dostaw", "envio", "frete", "kargo", "teslimat", "gönderi"},
	"back":   {"rückgabe", "rücksend", "retour", "umtausch", "return", "exchange", "renvoi", "devoluci", "devoluç", "reso", "restituzion", "zwrot", "iade"},
	"cancel": {"storn", "absag", "cancel", "annul", "anul", "opzeg", "iptal"},
}

// ibans is how long an account is in each country, in letters and digits.
var ibans = map[string]int{}

func init() {
	for _, x := range strings.Fields(`ad24 ae23 al28 at20 az28 ba20 be16 bg22 bh22 br29 by28 ch21 cr22 cy28 cz24 de22 dk18 do28 ee20 eg29 es24 fi18 fo18 fr27 gb22 ge22 gi23 gl18 gr27 gt28 hr21
		hu28 ie22 il23 iq23 is26 it27 jo30 kw30 kz20 lb28 lc32 li21 lt20 lu20 lv21 mc27 md24 me22 mk19 mr27 mt31 mu30 nl18 no15 pk24 pl28 ps29 pt25 qa29 ro24 rs22 sa24 sc31 se24 si19 sk24 sm27 st25
		sv28 tl23 tn24 tr26 ua29 va22 vg24 xk20`) {
		ibans[x[:2]] = atoi(x[2:])
	}
}

// iban reads an account at the start of a text, however it is grouped, and says where it ends; "" when there is none,
// or its check digits are wrong.
func iban(s string) (string, int) {
	var b []byte
	for i := range len(s) {
		c := s[i] | 0x20 // small
		switch {
		case c >= 'a' && c <= 'z' || s[i] >= '0' && s[i] <= '9':
			b = append(b, c)
		case !strings.ContainsRune(" \t\n.-/_", rune(s[i])):
			return "", 0
		}
		if len(b) < 15 || len(b) != ibans[string(b[:2])] {
			continue
		}
		rest := 0
		for _, c := range append(b[4:len(b):len(b)], b[:4]...) {
			if c >= 'a' {
				rest = (rest*100 + int(c-'a') + 10) % 97
			} else {
				rest = (rest*10 + int(c-'0')) % 97
			}
		}
		if rest != 1 {
			return "", 0
		}
		return string(b), i + 1
	}
	return "", 0
}

// known keeps what the last texts were found to say, in two halves that take turns: the page asks for the same answers
// and the same topics with every look at it. The texts themselves are not kept.
var known struct {
	sync.Mutex
	now, before map[[sha256.Size]byte][]claim
	size        int
}

// enough is how many bytes of text one half of known stands for.
const enough = 512 << 10

// claims finds what a text says that can be right or wrong. Whoever gets it changes no more than the span.
func claims(text string) []claim {
	key := sha256.Sum256([]byte(text))
	known.Lock()
	l, ok := known.now[key]
	if !ok {
		l, ok = known.before[key]
	}
	known.Unlock()
	if ok {
		return slices.Clone(l)
	}
	l = claimed(text)
	known.Lock()
	defer known.Unlock()
	if known.now == nil || known.size > enough {
		known.now, known.before, known.size = map[[sha256.Size]byte][]claim{}, known.now, 0
	}
	known.now[key] = l
	known.size += len(text) + 64
	return slices.Clone(l)
}

// claimed reads a text: longer things first, each character once.
func claimed(text string) []claim {
	left, low := []byte(text), lower(text)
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
			for i := here.from; i < here.to; i++ {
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
	take(reHost, true, func(m []string) *claim {
		if s, known := publicsuffix.PublicSuffix(m[0]); !known && !strings.Contains(s, ".") {
			return nil // no such ending: a word, or two sentences without a space
		}
		c := &claim{kind: "link"}
		c.need("link:" + link(m[0]))
		return c
	})
	take(reIP, true, func(m []string) *claim { c := &claim{kind: "link"}; c.need("link:" + link(m[0])); return c })
	take(reIBAN, false, func(m []string) *claim {
		k, n := iban(text[here.from:])
		if k == "" || left[here.from] == ' ' || !edge(text, here.from, -1) || !edge(text, here.from+n, +1) {
			return nil
		}
		here.to = here.from + n
		c := &claim{kind: "account"}
		c.need("account:" + k)
		return c
	})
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
	either := func(h ...[2]string) *claim {
		if i := here.from; i > 1 && digit(text, i-2) && (text[i-1] == ',' || text[i-1] == '.') {
			return nil // the end of "2,5 heures"
		}
		c := &claim{kind: "time"}
		for _, x := range h {
			at := hour([3]string{x[0], x[1], ""})
			if at == "" {
				return nil
			}
			c.need(at, fmt.Sprintf("span:%gh", float64(atoi(x[0]))+float64(atoi(x[1]))/60))
			c.bare(at)
		}
		return c
	}
	take(reHours, true, func(m []string) *claim { return either([2]string{m[1], m[2] + m[3]}, [2]string{m[4], m[5] + m[6]}) })
	take(reHour, true, func(m []string) *claim { return either([2]string{m[1], m[2]}) })
	take(reHourH, true, func(m []string) *claim { return either([2]string{m[1], m[2]}) })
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
	take(reMoneyR, true, func(m []string) *claim {
		if a, _ := value(m[1]); a > 0 {
			if b, _ := value(m[2]); a > b {
				return nil // "82,90 € - 79,90 €" is no range: they are two prices, one less the other
			}
		}
		return money(m[3], m[1], m[2])
	})
	take(reMoneyA, true, func(m []string) *claim { return money(m[2], m[1]) })
	take(reMoneyB, true, func(m []string) *claim { return money(m[1], m[2]) })
	take(reMoneyW, true, func(m []string) *claim {
		if len(m[2]) < 3 && m[2] != "€" { // "ct", "$" after a word are no price
			return nil
		}
		if _, ok := value(m[1]); ok {
			return money(m[2], m[1])
		}
		if noAmount[m[1]] {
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
		} else if noAmount[m[1]] {
			return nil
		} else {
			c.need("pct:words:" + m[1])
		}
		return c
	})
	take(reHalf1, true, func(m []string) *claim { c := &claim{kind: "percent"}; c.need("pct:50"); return c })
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
			// "in one week" says something, "a week" and "pick a day" are mostly just talk.
			c.kind = ""
			if per, small := time1(m[2]); small && (per < 24 || lasts.MatchString(low[max(0, here.from-16):here.from])) {
				c.kind = "span"
			}
		}
		c.need(k)
		return c
	})
	// "Twice in stock" are two pieces. An answer that says "twice" says mostly something else.
	take(reTwice, true, func(m []string) *claim {
		k := measure(m[1], "stück")
		if k == "" {
			return nil
		}
		c := &claim{}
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
		case weekend.MatchString(m[0]):
			if reCounts.MatchString(passage(low, here)) {
				return nil // "weekends do not count" only says what a working day is
			}
			from = 6
		case workdays.MatchString(m[0]):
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
		if d == 7 && reCounts.MatchString(passage(low, here)) {
			return nil
		}
		c := &claim{kind: "weekday"}
		c.need(wd(d))
		return c
	})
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
		if m[0] == "morgen" && reMorning.MatchString(low[max(0, here.from-12):here.from]) {
			return nil // the time of day
		}
		c := &claim{kind: "date"}
		if after2.MatchString(m[0]) {
			c.need("rel:2")
		} else {
			c.need("rel:1")
		}
		return c
	})
	take(reLong, true, func(m []string) *claim {
		if n := len(strings.Trim(m[0], "0123456789")); n == 0 || !strings.ContainsAny(m[0], "0123456789") {
			return nil
		}
		c := &claim{kind: "code"}
		c.need("code:" + m[0])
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
		if h := hour([3]string{m[0], "", ""}); h != "" && reAt.MatchString(low[max(0, here.from-8):here.from]) {
			c.also = append(c.also, h) // "um 11": in an answer it is a number, but it proves the hour
		}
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
	case strings.HasPrefix(s, "z"), s == "pln":
		return "pln"
	case s == "lira", s == "tl":
		return "try"
	}
	return "eur"
}

func link(s string) string {
	s = strings.TrimRight(s, ".,;:!?")
	if _, rest, ok := strings.Cut(s, "://"); ok {
		s = rest
	}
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

// sameForm: "Mo-Fr" and "Montag bis Freitag" are days, "so bis Freitag" is a word and a day.
func sameForm(a, b string) bool { return (len(a) <= 3) == (len(b) <= 3) }

func wd(d int) string { return "wd:" + strconv.Itoa(d) }
