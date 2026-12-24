package service

import (
	"context"
	"regexp"
	"strings"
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

// Words nobody looks for.
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`der die das den dem des ein eine einer eines einem einen und oder aber ist sind war waren hat haben habe hatte wie was wann wer wen wem warum wo ich mir mich sie ihr ihre ihnen wir uns unser unsere euch euer von vom zu zum zur mit auf aus bei für nach über unter bis dass wenn dann noch auch nur schon nicht kein keine kann können könnte möchte bitte danke hallo guten tag mein meine meinen meiner dein deine sein seine sich als bin gibt geht wird werden wurde hier
the and for are was were has have had how what when who why where you your our from with this that they them their there then than not can could would please thanks hello dear about into over been does did will just any all`) {
		stop[w] = true
	}
}

// find answers the ids of what fits a text best, the best first.
func (s *Service) find(ctx context.Context, kind, text string, limit int) ([]int64, error) {
	var terms []string
	seen := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(text), -1) {
		w = strings.Trim(w, ".-+")
		if utf8.RuneCountInString(w) < 3 || stop[w] || seen[w] {
			continue
		}
		seen[w] = true
		terms = append(terms, `"`+strings.ReplaceAll(w, `"`, "")+`"`)
		if len(terms) == 24 {
			break
		}
	}
	if len(terms) == 0 {
		return nil, nil
	}
	return store.All[int64](ctx, s.DB, `SELECT id FROM x_find WHERE x_find MATCH ? AND kind=? ORDER BY bm25(x_find) LIMIT ?`, "text : ("+strings.Join(terms, " OR ")+")", kind, limit)
}
