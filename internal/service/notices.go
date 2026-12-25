package service

import (
	"context"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Notice is what holds for a while: closed until Monday, parcels take longer, a recall. It goes into
// every answer it matters to, stands on the page where customers ask, and ends by itself.
type Notice struct {
	ID     int64  `json:"id"`
	Text   string `json:"text" jsonschema:"as customers read it, in one or two sentences"`
	Starts string `json:"starts" jsonschema:"the first day it holds (2026-01-31)"`
	Ends   string `json:"ends,omitempty" jsonschema:"the last day it holds; empty: until someone ends it"`
	ByName string `json:"byName,omitempty" db:"by_name"`
	At     string `json:"at"`
}

type Notices struct {
	Notices []Notice `json:"notices"`
}

func (n Notice) span() string {
	if n.Ends == "" {
		return " (since " + n.Starts + ")"
	}
	return " (from " + n.Starts + " to " + n.Ends + ")"
}

func (s *Service) today0() string { return s.dayOf(now()) }

func (s *Service) dayOf(t time.Time) string { return day(t.In(s.Config.Zone)) }

// notices are those that have not ended, the next to begin first.
func (s *Service) notices(ctx context.Context) ([]Notice, error) {
	return store.All[Notice](ctx, s.DB, `SELECT * FROM notice WHERE ends='' OR ends>=? ORDER BY starts, id`, s.today0())
}

func (s *Service) noticeOps() {
	op.Add(s.R, op.Op{Name: "listNotices", Kind: op.Read, Title: words.T{De: "Hinweise ansehen", En: "See notices"},
		About: "What holds for a while and is told to customers it matters to: closed days, delays, recalls. Those that have ended are left out."},
		func(ctx context.Context, _ app.None) (Notices, error) {
			l, err := s.notices(ctx)
			return Notices{l}, err
		})
	// Reach: from its first day on every customer can read it on the page.
	op.Add(s.R, op.Op{Name: "changeNotice", Kind: op.Reach, Counter: "endNotice", Title: words.T{De: "Hinweis für Kunden", En: "A notice for customers"},
		About: "Tells customers what holds for a while: closed for holidays, a delay, something broken. Customers hear of it from now on wherever it matters to them, with the days it holds, and the page where they ask shows it from a week before. It goes before what topics say, and ends by itself after its last day. Use it whenever someone names something with an end. Is there one on it already (listNotices)? Then change that one by its number."},
		s.changeNotice,
		op.Card(func(ctx context.Context, in noticeIn) (string, string) {
			return words.T{De: "Kunden sagen: " + first(in.Text, 160), En: "Tell customers: " + first(in.Text, 160)}.In(who.From(ctx).Lang), ""
		}))
	op.Add(s.R, op.Op{Name: "endNotice", Kind: op.Write, Title: words.T{De: "Hinweis beendet", En: "Ended a notice"},
		About: "Ends a notice for customers before its last day."},
		func(ctx context.Context, in struct {
			Notice int64 `json:"notice"`
		}) (Notices, error) {
			n, err := s.notice(ctx, in.Notice)
			if err != nil {
				return Notices{}, err
			}
			store.Note(ctx, "", first(n.Text, 80))
			if err := s.DB.Delete(ctx, "notice", n.ID); err != nil {
				return Notices{}, err
			}
			l, err := s.notices(ctx)
			return Notices{l}, err
		})
}

type noticeIn struct {
	Notice int64  `json:"notice,omitempty" jsonschema:"the notice's number, to change it"`
	Text   string `json:"text" jsonschema:"as customers read it, in one or two sentences, with the days written out"`
	Starts string `json:"starts,omitempty" jsonschema:"the first day it holds (2026-01-31); today when left out"`
	Ends   string `json:"ends,omitempty" jsonschema:"the last day it holds; left out: until someone ends it"`
}

func (s *Service) notice(ctx context.Context, id int64) (Notice, error) {
	n, err := store.One[Notice](ctx, s.DB, `SELECT * FROM notice WHERE id=?`, id)
	if err != nil {
		return n, fault.Missing("Diesen Hinweis", "This notice").With(err)
	}
	return n, nil
}

func (s *Service) changeNotice(ctx context.Context, in noticeIn) (Notice, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return Notice{}, fault.Bad("Was sollen Kunden wissen? | | Ein Satz genügt, zum Beispiel: Vom 24. Dezember bis 2. Januar ist zu.", "What should customers know? | | One sentence is enough, such as: We are closed from 24 December to 2 January.")
	}
	from, to := orElse(in.Starts, s.today0()), in.Ends
	a, b := store.Parse(from), store.Parse(to)
	if a.IsZero() || to != "" && b.IsZero() {
		return Notice{}, fault.Bad("Welchen Tag meinst du? | | Nenn ihn mit Tag und Monat.", "Which day do you mean? | | Name it with day and month.")
	}
	if to != "" && (b.Before(a) || day(b) < s.today0()) {
		return Notice{}, fault.Bad("Das wäre schon vorbei. | Der letzte Tag liegt vor dem ersten oder vor heute. | Nenn einen späteren.", "That would be over already. | The last day is before the first, or before today. | Name a later one.")
	}
	set := store.Set{"text": text, "starts": day(a), "ends": "", "by_name": who.From(ctx).Name}
	if to != "" {
		set["ends"] = day(b)
	}
	id := in.Notice
	store.Note(ctx, "", first(text, 80))
	if id != 0 {
		if _, err := s.notice(ctx, id); err != nil {
			return Notice{}, err
		}
		if err := s.DB.Update(ctx, "notice", id, set); err != nil {
			return Notice{}, err
		}
	} else {
		set["at"] = store.Now()
		var err error
		if id, err = s.DB.Insert(ctx, "notice", set); err != nil {
			return Notice{}, err
		}
	}
	return s.notice(ctx, id)
}

// shownNotices are what customers read on the page: what holds now, or begins within a week.
func (s *Service) shownNotices(ctx context.Context) ([]Notice, error) {
	l, err := s.notices(ctx)
	soon := day(now().In(s.Config.Zone).Add(7 * 24 * time.Hour))
	out := []Notice{}
	for _, n := range l {
		if n.Starts <= soon {
			out = append(out, n)
		}
	}
	return out, err
}
