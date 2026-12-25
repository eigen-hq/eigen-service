package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

// What people say to an assistant arrives as it was heard: Hartwig for Hartmann, Kun for Kuhn, "the 27th" for a day in a
// sentence. Short words are found where they stand on their own, and a name that is only close is offered, never taken
// (S-93).

// Close is somebody whose name is nearly the one looked for.
type Close struct {
	Customer int64  `json:"customer"`
	Name     string `json:"name"`
	Request  int64  `json:"request,omitempty" jsonschema:"their newest"`
	Gist     string `json:"gist,omitempty"`
}

// apart says how far apart two names are, by their nearest words: 0 is the same, -1 not close at all.
func apart(said, name string) int {
	best := -1
	for _, a := range strings.Fields(said) {
		if a = table.Fold(a); utf8.RuneCountInString(a) < 3 || polite[a] || stop[a] {
			continue
		}
		for _, b := range strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '-' }) {
			b = table.Fold(b)
			if n := far(a, b); n >= 0 && (best < 0 || n < best) {
				best = n
			}
		}
	}
	return best
}

// far is the number of letters two words differ in, -1 where nobody would take one for the other.
func far(a, b string) int {
	x, y := []rune(a), []rune(b)
	if len(x) == 0 || len(y) < 2 || x[0] != y[0] {
		return -1
	}
	same := 0
	for same < min(len(x), len(y)) && x[same] == y[same] {
		same++
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		last := row[0]
		row[0] = i + 1
		for j := range y {
			swap := last
			if x[i] != y[j] {
				swap++
			}
			last = row[j+1]
			row[j+1] = min(swap, row[j]+1, row[j+1]+1)
		}
	}
	n, long := row[len(y)], max(len(x), len(y))
	if n <= max(1, long/4) || same >= 4 && 2*same >= long && n <= 4 {
		return n
	}
	return -1
}

// near are the few whose names come closest to what was said.
func (s *Service) near(ctx context.Context, said string) ([]Close, error) {
	if len(strings.Fields(said)) > 3 || strings.ContainsAny(said, "@0123456789") {
		return nil, nil // a sentence is no name
	}
	all, err := store.All[Close](ctx, s.DB, `SELECT c.id AS customer, c.name, coalesce(r.id,0) AS request, coalesce(r.gist,'') AS gist FROM customer c
		LEFT JOIN request r ON r.id=(SELECT max(id) FROM request WHERE customer=c.id AND joined=0) WHERE c.name<>'' ORDER BY c.id DESC LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	how := map[int64]int{}
	all = slices.DeleteFunc(all, func(c Close) bool {
		how[c.Customer] = apart(said, c.Name)
		return how[c.Customer] < 0
	})
	slices.SortStableFunc(all, func(a, b Close) int { return cmp.Compare(how[a.Customer], how[b.Customer]) })
	return all[:min(len(all), 4)], nil
}

// nearly says it in the sentence that nobody is called so.
func nearly(l []called, said string) words.T {
	var out []called
	for _, c := range l {
		if apart(said, c.Name) >= 0 {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return words.T{}
	}
	return words.T{De: "Fast so heißen: " + list(out) + ". Frag, ob jemand davon gemeint ist.", En: "Nearly so are called: " + list(out) + ". Ask whether one of them is meant."}
}

// plural takes the ending off a German or English word that only says how many: Rückgaben, Rückgabe.
func plural(w string) string {
	for _, e := range []string{"en", "er", "es", "n", "e", "s"} {
		if x, ok := strings.CutSuffix(w, e); ok && utf8.RuneCountInString(x) >= 4 {
			return x
		}
	}
	return w
}

// tiny are the short words worth looking for on their own: numbers (27., 61, 3,50), and what is written in capitals (E3, DK).
func tiny(text string) (out []string) {
	for _, w := range strings.Fields(text) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		digit := strings.ContainsFunc(w, unicode.IsDigit)
		if n := utf8.RuneCountInString(w); n == 0 || !digit && (n != 2 || w != strings.ToUpper(w)) || n > 2 && !strings.ContainsAny(w, ",:") {
			continue // from three letters on the index finds it
		}
		if w = strings.ToLower(w); !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out[:min(len(out), 6)]
}

// onItsOwn says whether a short word stands in a text as one of its own, and not inside another: 27 in "am 27.", not in 1027.
func onItsOwn(text, w string) bool {
	in := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(text[from:], w)
		if i < 0 {
			return false
		}
		i += from
		a, _ := utf8.DecodeLastRuneInString(text[:i])
		b, _ := utf8.DecodeRuneInString(text[i+len(w):])
		if (i == 0 || !in(a)) && (i+len(w) == len(text) || !in(b)) {
			return true
		}
		from = i + len(w)
	}
}
