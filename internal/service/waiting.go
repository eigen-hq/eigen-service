package service

import (
	"cmp"
	"context"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What waits for people here also stands in the one place that shows it for all apps. Read a letter
// before it goes, say a word of one's own: that opens here. The rest is decided there, on the spot.

const pressing = 60 // from this rank on people hear of it at once: danger, many asking the same, someone who cannot wait

func (s *Service) short(ctx context.Context, p desk.Proposal) app.Short {
	out := app.Short{Urgent: p.Rank >= pressing}
	switch p.Kind {
	case "growing":
		out.Yes = words.T{De: "Ist gemacht", En: "It is done"}
	case "renew":
		out.Yes, out.No = words.T{De: "Ja, ändern", En: "Yes, change it"}, words.T{De: "Nein, so lassen", En: "No, leave it"}
	case "askOutside":
		out.Yes, out.No = words.T{De: "Ja, frag nach", En: "Yes, ask them"}, words.T{De: "Nein", En: "No"}
	case "along":
		out.Yes, out.No = words.T{De: "Ja, schick es mit", En: "Yes, send it along"}, words.T{De: "Lieber von Hand", En: "Rather by hand"}
	case "todo":
		out.Yes = words.T{De: "Ist erledigt", En: "It is done"}
	case "soon":
		out.Yes, out.No = words.T{De: "Ja, sag Bescheid", En: "Yes, tell them"}, words.T{De: "Nein", En: "No"}
	}
	if kind, id := split(p.Ref); kind == "request" {
		if r, err := s.request(ctx, id); err == nil {
			out.Due = r.DueAt
		}
	}
	return out
}

// waiting is what needs a person and is no card: a customer no answer is prepared for, and a mailbox
// that cannot be read.
func (s *Service) waiting(ctx context.Context) ([]app.Waiting, error) {
	me := who.From(ctx)
	bare, err := s.bare(ctx, me.Sub)
	if err != nil {
		return nil, err
	}
	var out []app.Waiting
	// A mail server that starts anew is back in a minute, and nobody has to hear of it.
	bs, err := store.All[Box](ctx, s.DB, boxes+`WHERE coalesce(x.fault,'') NOT IN ('','null') AND max(b.at,coalesce(x.read_at,''))<? ORDER BY b.id`, store.Time(now().Add(-15*time.Minute)))
	if err != nil {
		return nil, err
	}
	for _, b := range bs {
		out = append(out, app.Waiting{Ref: "box/" + itoa(b.ID), Urgent: true, At: cmp.Or(b.ReadAt, b.At),
			Title: words.T{De: "Neu verbinden: " + b.Address, En: "Connect again: " + b.Address}.In(me.Lang),
			Why:   words.T{De: "Was Kunden dorthin schreiben, kommt gerade nicht an. Es bleibt im Postfach liegen und geht nicht verloren.", En: "What customers write there does not arrive right now. It stays in the mailbox, and nothing is lost."}.In(me.Lang)})
	}
	for _, r := range bare {
		out = append(out, app.Waiting{Ref: ref(r.ID), Urgent: rank(r) >= pressing, Due: r.DueAt, At: cmp.Or(r.WaitsSince, r.LastAt),
			Title: titled(r).In(me.Lang),
			Why:   words.T{De: "Dazu ist noch keine Antwort geschrieben.", En: "No answer is written yet."}.In(me.Lang)})
	}
	return out, nil
}

// bare are requests that wait for this person without a card, because no model answered.
func (s *Service) bare(ctx context.Context, sub string) ([]Request, error) {
	return s.list(ctx, `WHERE r.state='you' AND (r.owner='' OR r.owner=? OR ?='') AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='request/'||r.id AND p.state IN ('open','later','timed','failed')) ORDER BY r.urgent DESC, r.waits_since LIMIT 40`, sub, sub)
}
