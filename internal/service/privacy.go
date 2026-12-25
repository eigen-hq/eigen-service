package service

import (
	"context"
	"fmt"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Nothing is kept longer than needed. What there is about somebody, and how it goes when they ask: person.go.

func (s *Service) privacyOps() {
	op.Add(s.R, op.Op{Name: "countOld", Kind: op.Read, Rare: true, Does: words.T{De: "Alte Anfragen zählen", En: "Count old requests"}, Title: words.T{De: "Alte Anfragen gezählt", En: "Counted old requests"},
		About: "How many settled requests forgetAfter would delete right away. Look here before setting it."},
		func(ctx context.Context, in keepIn) (Old, error) {
			if in.Months <= 0 {
				return Old{}, nil
			}
			n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE `+old, s.before(in.Months), noRequest())
			return Old{Requests: n}, err
		})
	op.Add(s.R, op.Op{Name: "forgetAfter", Kind: op.Final, Admin: true, Rare: true, Does: words.T{De: "Festlegen, wann Altes gelöscht wird", En: "Set when old requests are deleted"}, Title: words.T{De: "Festgelegt, wann Altes gelöscht wird", En: "Set when old requests are deleted"},
		About: "Sets after how many months settled requests are deleted for good, with their files and, once nothing else is left, the customer; what was no request at all goes after 30 days. What was learned from them stays in the topics. Zero months: nothing is deleted by itself. From the start it is 36, as long as someone may claim something from it in Germany."},
		func(ctx context.Context, in keepIn) (House, error) {
			if in.Months != 0 && (in.Months < 3 || in.Months > 120) {
				return House{}, fault.Bad("Nach wie vielen Monaten? | | Zwischen 3 und 120, oder 0, damit nichts von selbst gelöscht wird.", "After how many months? | | Between 3 and 120, or 0 so nothing is deleted by itself.")
			}
			if err := s.DB.Update(ctx, "house", 1, store.Set{"keep": in.Months}); err != nil {
				return House{}, err
			}
			return s.house(ctx)
		},
		op.Card(func(ctx context.Context, in keepIn) (string, string) {
			if in.Months == 0 {
				return words.T{De: "Nichts mehr von selbst löschen", En: "Delete nothing by itself any more"}.In(who.From(ctx).Lang), ""
			}
			n, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE `+old, s.before(in.Months), noRequest())
			return words.T{De: fmt.Sprintf("Erledigtes nach %d Monaten für immer löschen, jetzt gleich %d Anfragen", in.Months, n), En: fmt.Sprintf("Delete what is settled for good after %d months, %d requests right away", in.Months, n)}.In(who.From(ctx).Lang), ""
		}))
}

// Old is what is settled for so long that it would go.
type Old struct {
	Requests int `json:"requests"`
}

type keepIn struct {
	Months int `json:"months" jsonschema:"0: nothing is deleted by itself"`
}

// old is a settled request nothing has happened in since a time, or something that was no request at
// all, such as advertising, since another.
const old = `joined=0 AND (state='done' AND last_at<?1 AND done_at<?1 OR state='aside' AND last_at<?2 AND done_at<?2)`

// noRequest: whoever set something aside by mistake notices within a month.
func noRequest() string { return store.Time(now().AddDate(0, 0, -30)) }

func (s *Service) before(months int) string { return store.Time(now().AddDate(0, -months, 0)) }

// forgetOld deletes what is settled for longer than the company keeps it, and who has no request here: no list and
// no search leads to them any more. One whose requests only just went to another address stays a week, so that can
// still be undone.
func (s *Service) forgetOld(ctx context.Context) error {
	nobody, err := store.All[int64](ctx, s.DB, `SELECT id FROM customer c WHERE NOT EXISTS (SELECT 1 FROM request r WHERE r.customer=c.id)
		AND NOT EXISTS (SELECT 1 FROM kit_change k JOIN kit_act a ON a.id=k.act WHERE a.at>? AND k.tbl='request' AND json_extract(k.before,'$.customer')=c.id)`, store.Time(now().AddDate(0, 0, -7)))
	if err == nil && len(nobody) > 0 {
		err = s.act(ctx, "forgetAfter", words.T{De: "Altes gelöscht", En: "Deleted what is old"}, func(ctx context.Context) error { return s.forget(ctx, nil, nobody...) })
	}
	if err != nil {
		return err
	}
	h, err := s.house(ctx)
	if err != nil || h.Keep == 0 {
		return err
	}
	for {
		ids, err := store.All[int64](ctx, s.DB, `SELECT id FROM request WHERE `+old+` ORDER BY id LIMIT 200`, s.before(h.Keep), noRequest())
		if err != nil || len(ids) == 0 {
			return err
		}
		rs, err := s.list(ctx, `WHERE r.id IN (`+numbers(ids)+`)`)
		if err != nil {
			return err
		}
		err = s.act(ctx, "forgetAfter", words.T{De: "Altes gelöscht", En: "Deleted what is old"}, func(ctx context.Context) error {
			store.Note(ctx, "", words.T{De: fmt.Sprintf("%d Anfragen, erledigt seit über %d Monaten oder gar keine", len(rs), h.Keep), En: fmt.Sprintf("%d requests, settled for more than %d months or none at all", len(rs), h.Keep)}.In(s.Lang()))
			return s.forget(ctx, rs)
		})
		if err != nil {
			return err
		}
	}
}
