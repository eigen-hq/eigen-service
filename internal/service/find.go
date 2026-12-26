package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/store"
)

// index makes a thing findable by its text, in place of what stood there.
func (s *Service) index(ctx context.Context, kind string, id int64, text ...string) error {
	return s.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM x_find WHERE kind=? AND id=?`, kind, id); err != nil {
			return err
		}
		t := strings.TrimSpace(strings.Join(text, "\n"))
		if t == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO x_find (kind,id,text) VALUES (?,?,?)`, kind, id, t)
		return err
	})
}

var word = regexp.MustCompile(`[\pL\pN][\pL\pN.@+-]*`)

// price is an amount of money however somebody writes it: "78 €", "78 Euro", "€ 78,00", "78,- EUR".
var price = regexp.MustCompile(`(?i)(?:(€|\beuro?)\s?)?(\d+(?:[.,]\d+)*)(?:,(?:-|–|—))?(?:\s?(€|euros?\b|eur\b))?`)

// samePrices writes every price in what somebody looks for the same way, so that one form of it finds the others.
func samePrices(text string) string { return oneForm(text, false) }

// findable is a text to look for words in: small, and each price in that one form beside its own.
func findable(text string) string { return oneForm(strings.ToLower(text), true) }

func oneForm(text string, beside bool) string {
	return price.ReplaceAllStringFunc(text, func(x string) string {
		m := price.FindStringSubmatch(x)
		if m[1] == "" && m[3] == "" {
			return x
		}
		n := strings.ReplaceAll(m[2], ",", ".")
		n = strings.TrimSuffix(strings.TrimSuffix(n, ".00"), ".0") + "euro"
		if beside {
			return x + " " + n
		}
		return n
	})
}

// isPrice is the number in a price as samePrices writes it.
func isPrice(w string) (string, bool) {
	n, ok := strings.CutSuffix(w, "euro")
	return n, ok && n != "" && n[0] >= '0' && n[0] <= '9'
}

// Words nobody looks for.
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`der die das den dem des ein eine einer eines einem einen und oder aber ist sind war waren hat haben habe hatte wie was wann wer wen wem warum wo ich mir mich sie ihr ihre ihnen wir uns unser unsere euch euer von vom zu zum zur mit auf aus bei für nach über unter bis dass wenn dann noch auch nur schon nicht kein keine kann können könnte möchte bitte danke hallo guten tag mein meine meinen meiner dein deine sein seine sich als bin gibt geht wird werden wurde hier frage fragen wissen gern gerne haben hätte
the and for are was were has have had how what when who why where you your our from with this that they them their there then than not can could would please thanks hello dear about into over been does did will just any all`) {
		stop[w] = true
	}
}

// hit is a request that has what someone looks for.
type hit struct {
	fits  float64 // how many of the words it has
	found string  // the line one of them stands in
}

// Words that only say who somebody is to us.
var polite = map[string]bool{"frau": true, "herr": true, "herrn": true, "familie": true, "firma": true, "mrs": true, "miss": true, "anfrage": true, "request": true}

// search finds requests by words. One that has more of them comes first, and whoever types a number means
// just that one.
func (s *Service) search(ctx context.Context, text string) (map[int64]hit, error) {
	ids, err := s.find(ctx, "request", text, 300)
	if err != nil {
		return nil, err
	}
	asked, short := slices.DeleteFunc(terms(text), func(w string) bool { return polite[w] }), tiny(text)
	if len(asked)+len(short) == 0 { // someone looks for just such a word
		short = strings.Fields(strings.ToLower(text))
		short = short[:min(len(short), 6)]
	}
	for _, w := range short { // the index knows three letters and more
		l, err := store.All[int64](ctx, s.DB, `SELECT id FROM x_find WHERE kind='request' AND instr(lower(text),?)>0 ORDER BY id DESC LIMIT 2000`, w)
		if err != nil {
			return nil, err
		}
		ids = append(ids, l...)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	number := func(w string) bool { return strings.ContainsFunc(w, unicode.IsDigit) }
	type doc struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	l, err := store.All[doc](ctx, s.DB, `SELECT id, text FROM x_find WHERE kind='request' AND id IN (`+numbers(ids)+`)`)
	if err != nil {
		return nil, err
	}
	out := map[int64]hit{}
	var best, exact float64
	exactly := map[int64]float64{}
	for _, d := range l {
		h, low := hit{}, findable(d.Text)
		for _, w := range asked {
			if number(w) {
				if _, ok := isPrice(w); holds(low, w) == 1 && ok || !ok && strings.Contains(low, w) {
					h.fits++
					exactly[d.ID]++
				}
				continue
			}
			h.fits += holds(low, w)
		}
		for _, w := range short {
			if onItsOwn(low, w) {
				h.fits++
				exactly[d.ID]++
			}
		}
		if h.fits > 0 {
			h.found = lineOf(d.Text, append(slices.Clone(asked), short...))
			out[d.ID] = h
			best, exact = max(best, h.fits), max(exact, exactly[d.ID])
		}
	}
	for id, h := range out {
		if h.fits < best/2 || exactly[id] < exact {
			delete(out, id)
		}
	}
	return out, nil
}

// lineOf is the line of a text the words stand in, cut to what fits beside a request. What the text begins
// with, name, address, subject and gist, stands there already.
func lineOf(text string, asked []string) string {
	lines := strings.Split(text, "\n")
	best, at := 0.0, ""
	for i, l := range lines {
		low, n := findable(l), 0.0
		for _, w := range asked {
			if utf8.RuneCountInString(w) > 2 {
				n += holds(low, w)
			} else if onItsOwn(low, w) {
				n++
			}
		}
		if n > best {
			if best, at = n, strings.TrimSpace(l); i < 4 {
				at = ""
			}
		}
	}
	r := []rune(at)
	if len(r) <= 110 {
		return at
	}
	from := 0
	for _, w := range asked {
		stem := []rune(w)
		if i := strings.Index(strings.ToLower(at), string(stem[:min(len(stem), 4)])); i >= 0 {
			from = max(0, len([]rune(strings.ToLower(at)[:i]))-40)
			break
		}
	}
	to := min(len(r), from+110)
	for from > 0 && !unicode.IsSpace(r[from-1]) {
		from--
	}
	for to < len(r) && !unicode.IsSpace(r[to]) {
		to++
	}
	cut := strings.TrimSpace(string(r[from:to]))
	if from > 0 {
		cut = "… " + cut
	}
	if to < len(r) {
		cut += " …"
	}
	return cut
}

// find answers the ids of what fits a text best, the best first.
func (s *Service) find(ctx context.Context, kind, text string, limit int) ([]int64, error) {
	words := terms(text)
	if len(words) == 0 { // someone looks for just such a word
		words = strings.Fields(strings.NewReplacer(`"`, "", "?", "", ".", "").Replace(strings.ToLower(text)))
		words = words[:min(8, len(words))]
	}
	for i, w := range words {
		if n, ok := isPrice(w); ok { // the index has it as it was written
			n = strings.ReplaceAll(n, ".", ",")
			words[i] = `"` + n + ` €" OR "` + n + `€" OR "€ ` + n + `" OR "` + n + ` eur" OR "` + n + `,00"`
			continue
		}
		words[i] = `"` + strings.ReplaceAll(w, `"`, "") + `"`
	}
	if len(words) == 0 {
		return nil, nil
	}
	return store.All[int64](ctx, s.DB, `SELECT id FROM x_find WHERE x_find MATCH ? AND kind=? ORDER BY bm25(x_find) LIMIT ?`, "text : ("+strings.Join(words, " OR ")+")", kind, limit)
}
