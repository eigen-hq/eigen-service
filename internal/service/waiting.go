package service

import (
	"cmp"
	"context"
	"strconv"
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
	case "forgetPerson":
		out.Yes, out.No = words.T{De: "Für immer löschen", En: "Delete for good"}, words.T{De: "Nicht löschen", En: "Do not delete"}
	case "holidays":
		if c := s.holidayCard(p); c != nil && c.Shut == "" {
			out.Yes = words.T{De: "Wie immer offen", En: "Open as always"}
		} else {
			out.Yes = words.T{De: "An den Feiertagen zu", En: "Closed on the holidays"}
		}
		out.No = words.T{De: "Nicht danach fragen", En: "Do not ask"}
	case "others":
		out.Yes, out.No = words.T{De: "Ja, stell es richtig", En: "Yes, put it right"}, words.T{De: "Nein, so lassen", En: "No, leave it"}
	case "news":
		out.Yes, out.No = words.T{De: "Ja, sag es ihnen", En: "Yes, tell them"}, words.T{De: "Nein, nur für uns", En: "No, only for us"}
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

// waiting is what needs a person and is no card: a customer no answer is prepared for, a mailbox that cannot
// be read, and topics nobody has confirmed.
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
	// Until someone confirms it, nothing about these leaves without them.
	type drafts struct {
		N     int    `json:"n"`
		ID    int64  `json:"id"`
		Title string `json:"title"`
		At    string `json:"at"`
	}
	d, err := store.One[drafts](ctx, s.DB, `SELECT count(*) AS n, coalesce(min(id),0) AS id, coalesce(min(title),'') AS title, coalesce(min(changed_at),'') AS at FROM topic WHERE gone=0 AND released=0 AND tell<>''`)
	if err != nil {
		return nil, err
	}
	why := words.T{De: "Bis dahin liest jemand jede Antwort dazu, bevor sie rausgeht.", En: "Until then someone reads every answer on it before it leaves."}.In(me.Lang)
	switch {
	case d.N == 1:
		out = append(out, app.Waiting{Ref: topicRef(d.ID), At: d.At, Title: words.T{De: "Stimmt, was in „" + d.Title + "“ steht?", En: "Is what “" + d.Title + "” says right?"}.In(me.Lang), Why: why})
	case d.N > 1:
		out = append(out, app.Waiting{Ref: "topics/new", At: d.At, Title: words.T{De: "Stimmt, was in " + strconv.Itoa(d.N) + " Themen steht?", En: "Is what " + strconv.Itoa(d.N) + " topics say right?"}.In(me.Lang), Why: why})
	}
	return out, nil
}

// bare are requests that wait for this person without a card, because no model answered.
func (s *Service) bare(ctx context.Context, sub string) ([]Request, error) {
	return s.list(ctx, `WHERE r.state='you' AND (r.owner='' OR r.owner=? OR ?='') AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='request/'||r.id AND p.state IN ('open','later','timed','failed')) ORDER BY r.urgent DESC, r.waits_since LIMIT 40`, sub, sub)
}
