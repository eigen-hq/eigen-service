package service

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Decision is something a person decides, with what they need to decide it.
type Decision struct {
	Card    desk.Proposal `json:"card"`
	Request *Request      `json:"request,omitempty"`
	Asked   string        `json:"asked,omitempty" jsonschema:"what the customer wrote last"`
	Files   int           `json:"files,omitempty" jsonschema:"how many files came along"`
	Check   *Checked      `json:"check,omitempty"`
	Topic   *Topic        `json:"topic,omitempty"`
	Same    []Request     `json:"same,omitempty" jsonschema:"everyone who waits because of the same"`
}

// Day is one day in the picture.
type Day struct {
	Day   string `json:"day"`
	Alone int    `json:"alone" jsonschema:"answers it gave by itself"`
	ByUs  int    `json:"byUs"`
}

// Leaving is an answer on its way out, which can still be stopped.
type Leaving struct {
	Message int64  `json:"message"`
	Request int64  `json:"request"`
	Name    string `json:"name"`
	Gist    string `json:"gist"`
	Text    string `json:"text"`
	ByAgent bool   `json:"byAgent" db:"by_agent"`
	At      string `json:"at" jsonschema:"when it leaves"`
}

// Numbers is how it went over some days.
type Numbers struct {
	Came    int `json:"came" jsonschema:"requests that came"`
	Alone   int `json:"alone" jsonschema:"answers it gave by itself"`
	ByUs    int `json:"byUs" jsonschema:"answers a person released or wrote"`
	Changed int `json:"changed" jsonschema:"of those, how many a person changed first"`
	Minutes int `json:"minutes" jsonschema:"until the first answer, half of them faster; -1: none yet"`
	Helped  int `json:"helped" jsonschema:"customers who said it helped"`
	Not     int `json:"not" jsonschema:"customers who said it did not"`
}

// Today is what needs a person now, and what was done without them.
type Today struct {
	Decisions []Decision `json:"decisions" jsonschema:"the weightiest first"`
	More      int        `json:"more" jsonschema:"decisions beyond those"`
	Waiting   int        `json:"waiting" jsonschema:"customers who wait for an answer"`
	Longest   string     `json:"longest,omitempty" jsonschema:"since when the longest of them waits"`
	Working   []Request  `json:"working" jsonschema:"what the agent is on right now"`
	Leaving   []Leaving  `json:"leaving"`
	Day       Numbers    `json:"day" jsonschema:"since midnight"`
	Week      Numbers    `json:"week" jsonschema:"the last seven days"`
	Before    Numbers    `json:"before" jsonschema:"the seven days before those"`
	Days      []Day      `json:"days" jsonschema:"the last 14 days, the oldest first"`
	Lately    []Sent1    `json:"lately" jsonschema:"what it answered by itself in the last day, the newest first"`
	Lessons   []Lesson   `json:"lessons" jsonschema:"what it learned in the last seven days, the newest first"`
	Boxes     []Box      `json:"boxes"`
	Drafts    int        `json:"drafts" jsonschema:"topics with facts nobody confirmed yet"`
	Topics    int        `json:"topics"`
	Aside     int        `json:"aside" jsonschema:"what it set aside since yesterday as no request"`
	Thinks    bool       `json:"thinks" jsonschema:"a model answers"`
}

// Sent1 is one answer in the list of what it did.
type Sent1 struct {
	Request int64  `json:"request"`
	Name    string `json:"name"`
	Gist    string `json:"gist"`
	Topic   string `json:"topic"`
	Happy   int    `json:"happy"`
	At      string `json:"at"`
}

func (s *Service) todayOps() {
	op.Add(s.R, op.Op{Name: "getToday", Kind: op.Read, Title: words.T{De: "Heute ansehen", En: "See today"},
		About: "What needs a person now, the weightiest first, who waits for an answer, and what the agent did by itself. Use it for: what is there to do, is anyone waiting, what did you do."},
		func(ctx context.Context, _ app.None) (Today, error) { return s.today(ctx) })
	op.Add(s.R, op.Op{Name: "forgetCustomer", Kind: op.Final, Title: words.T{De: "Alles über jemanden gelöscht", En: "Deleted all about someone"},
		About: "Deletes a customer with everything they wrote and every answer, for good, also from the log. For someone who asks for it by law. The mail in the mailbox itself stays."},
		s.forgetCustomer,
		op.Card(func(ctx context.Context, in customerIn) (string, string) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return "", ""
			}
			return words.T{De: "Alles über " + c.Called() + " löschen", En: "Delete everything about " + c.Called()}.In(who.From(ctx).Lang), "customer/" + itoa(c.ID)
		}))
}

const shown = 40 // decisions with all around them

func (s *Service) today(ctx context.Context) (Today, error) {
	out := Today{Thinks: s.AI.Still() == nil}
	me := who.From(ctx)
	cards, err := s.cards(ctx, "")
	if err != nil {
		return out, err
	}
	// Whoever writes because of the same thing is answered with it, in one go.
	along := map[int64]bool{}
	same := map[int64][]Request{}
	for _, c := range cards {
		if c.Kind != "sudden" {
			continue
		}
		var in ManyIn
		_ = json.Unmarshal(c.Input, &in)
		if _, id := split(c.Ref); in.Topic == 0 {
			in.Topic, in.Since = id, store.Time(store.Parse(c.At).Add(-3*time.Hour))
		}
		if same[c.ID], err = s.list(ctx, `WHERE r.topic=? AND r.waits_since<>'' AND r.at>=? AND r.kinds='[]' ORDER BY r.id`, in.Topic, in.Since); err != nil {
			return out, err
		}
		for _, r := range same[c.ID] {
			along[r.ID] = true
		}
	}
	for _, c := range cards {
		if k, id := split(c.Ref); k == "request" && along[id] {
			continue
		}
		if c.For != "" && me.Sub != "" && c.For != me.Sub {
			continue
		}
		if len(out.Decisions) == shown {
			out.More++
			continue
		}
		d := Decision{Card: c, Same: same[c.ID]}
		var id int64
		if k, n := split(c.Ref); k == "request" {
			id = n
		} else if k == "topic" {
			if t, err := s.topic(ctx, n); err == nil {
				d.Topic = &t
			}
		}
		if id != 0 {
			r, err := s.request(ctx, id)
			if err != nil {
				continue
			}
			d.Request = &r
			type last struct {
				Text  string  `json:"text"`
				Files []int64 `json:"files" db:"files,json"`
			}
			if m, err := store.One[last](ctx, s.DB, `SELECT text, files FROM message WHERE request=? AND dir='in' ORDER BY id DESC LIMIT 1`, id); err == nil {
				d.Asked, d.Files = first2(m.Text, 1500), len(m.Files)
			}
			if c.Op == "sendAnswer" {
				if d.Check, err = s.checkCard(ctx, c); err != nil {
					return out, err
				}
			}
			if t, err := s.topic(ctx, r.Topic); err == nil {
				d.Topic = &t
			}
		}
		out.Decisions = append(out.Decisions, d)
	}
	// Requests that wait for a person without a card (no model answered) are decisions too.
	bare, err := s.list(ctx, `WHERE r.state='you' AND (r.owner='' OR r.owner=? OR ?='') AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='request/'||r.id AND p.state IN ('open','later')) ORDER BY r.urgent DESC, r.waits_since LIMIT 40`, me.Sub, me.Sub)
	if err != nil {
		return out, err
	}
	for _, r := range bare {
		if along[r.ID] {
			continue
		}
		asked, _ := store.One[string](ctx, s.DB, `SELECT text FROM message WHERE request=? AND dir='in' ORDER BY id DESC LIMIT 1`, r.ID)
		out.Decisions = append(out.Decisions, Decision{Request: &r, Asked: first2(asked, 1500), Card: desk.Proposal{Kind: "bare", Ref: ref(r.ID), Title: r.Gist, Input: json.RawMessage(`{}`), Rank: rank(r), State: "open", At: r.LastAt}})
	}
	sort.SliceStable(out.Decisions, func(i, j int) bool { return out.Decisions[i].Card.Rank > out.Decisions[j].Card.Rank })
	type waits struct {
		N     int    `json:"n"`
		Since string `json:"since"`
	}
	w, err := store.One[waits](ctx, s.DB, `SELECT count(*) AS n, coalesce(min(waits_since),'') AS since FROM request WHERE waits_since<>''`)
	if err != nil {
		return out, err
	}
	out.Waiting, out.Longest = w.N, w.Since
	if out.Working, err = s.list(ctx, `WHERE r.state='working' ORDER BY r.last_at LIMIT 20`); err != nil {
		return out, err
	}
	if out.Leaving, err = store.All[Leaving](ctx, s.DB, `SELECT m.id AS message, m.request, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.gist, m.text, m.author='agent' AS by_agent, m.send_at AS at
		FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer WHERE m.state='leaving' ORDER BY m.send_at`); err != nil {
		return out, err
	}
	local := now().In(s.Config.Zone)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.Config.Zone)
	if out.Day, err = s.numbers(ctx, midnight, now()); err != nil {
		return out, err
	}
	if out.Week, err = s.numbers(ctx, now().AddDate(0, 0, -7), now()); err != nil {
		return out, err
	}
	if out.Before, err = s.numbers(ctx, now().AddDate(0, 0, -14), now().AddDate(0, 0, -7)); err != nil {
		return out, err
	}
	if out.Days, err = s.days(ctx, midnight); err != nil {
		return out, err
	}
	if out.Lately, err = store.All[Sent1](ctx, s.DB, `SELECT r.id AS request, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.gist, coalesce(t.title,'') AS topic, r.happy, m.at FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer LEFT JOIN topic t ON t.id=r.topic
		WHERE m.dir='out' AND m.author='agent' AND m.state='sent' AND m.at>=? ORDER BY m.at DESC, m.id DESC LIMIT 60`, store.Time(now().AddDate(0, 0, -1))); err != nil {
		return out, err
	}
	if out.Lessons, err = store.All[Lesson](ctx, s.DB, `SELECT l.* FROM lesson l JOIN topic t ON t.id=l.topic WHERE t.gone=0 AND l.at>=? ORDER BY l.id DESC LIMIT 10`, store.Time(now().AddDate(0, 0, -7))); err != nil {
		return out, err
	}
	if out.Boxes, err = store.All[Box](ctx, s.DB, boxes+`ORDER BY b.id`); err != nil {
		return out, err
	}
	type n3 struct {
		Drafts int `json:"drafts"`
		Topics int `json:"topics"`
		Aside  int `json:"aside"`
	}
	n, err := store.One[n3](ctx, s.DB, `SELECT (SELECT count(*) FROM topic WHERE gone=0 AND released=0 AND tell<>'') AS drafts, (SELECT count(*) FROM topic WHERE gone=0) AS topics, (SELECT count(*) FROM request WHERE state='aside' AND at>=?) AS aside`, store.Time(now().AddDate(0, 0, -1)))
	out.Drafts, out.Topics, out.Aside = n.Drafts, n.Topics, n.Aside
	return out, err
}

func (s *Service) days(ctx context.Context, midnight time.Time) ([]Day, error) {
	type row struct {
		At     string `json:"at"`
		Author string `json:"author"`
	}
	l, err := store.All[row](ctx, s.DB, `SELECT at, author FROM message WHERE dir='out' AND state<>'failed' AND at>=?`, store.Time(midnight.AddDate(0, 0, -13)))
	out := make([]Day, 14)
	at := map[string]*Day{}
	for i := range out {
		out[i].Day = day(midnight.AddDate(0, 0, i-13))
		at[out[i].Day] = &out[i]
	}
	for _, x := range l {
		if d := at[day(store.Parse(x.At).In(s.Config.Zone))]; d != nil {
			if x.Author == "agent" {
				d.Alone++
			} else {
				d.ByUs++
			}
		}
	}
	return out, err
}

func split(ref string) (kind string, id int64) {
	for i := range ref {
		if ref[i] == '/' {
			for _, c := range ref[i+1:] {
				if c < '0' || c > '9' {
					return "", 0
				}
				id = id*10 + int64(c-'0')
			}
			return ref[:i], id
		}
	}
	return "", 0
}

func (s *Service) numbers(ctx context.Context, from, to time.Time) (Numbers, error) {
	a, b := store.Time(from), store.Time(to)
	n, err := store.One[Numbers](ctx, s.DB, `SELECT
		(SELECT count(*) FROM request WHERE state<>'aside' AND at>=? AND at<?) AS came,
		(SELECT count(*) FROM message WHERE dir='out' AND author='agent' AND state<>'failed' AND at>=? AND at<?) AS alone,
		(SELECT count(*) FROM message WHERE dir='out' AND author='person' AND state<>'failed' AND at>=? AND at<?) AS byUs,
		(SELECT count(*) FROM message WHERE dir='out' AND author='person' AND draft<>'' AND draft<>text AND at>=? AND at<?) AS changed,
		-1 AS minutes,
		(SELECT count(*) FROM request WHERE happy=1 AND last_at>=? AND last_at<?) AS helped,
		(SELECT count(*) FROM request WHERE happy=-1 AND last_at>=? AND last_at<?) AS "not"`, a, b, a, b, a, b, a, b, a, b, a, b)
	if err != nil {
		return n, err
	}
	type span struct {
		At       string `json:"at"`
		Answered string `json:"answered"`
	}
	l, err := store.All[span](ctx, s.DB, `SELECT at, answered_at AS answered FROM request WHERE answered_at>=? AND answered_at<?`, a, b)
	if err != nil || len(l) == 0 {
		return n, err
	}
	var m []int
	for _, x := range l {
		m = append(m, max(0, int(store.Parse(x.Answered).Sub(store.Parse(x.At))/time.Minute)))
	}
	sort.Ints(m)
	n.Minutes = m[len(m)/2]
	return n, nil
}

type customerIn struct {
	Customer int64 `json:"customer"`
}

func (s *Service) forgetCustomer(ctx context.Context, in customerIn) (Requests, error) {
	c, err := s.customer(ctx, in.Customer)
	if err != nil {
		return Requests{}, err
	}
	rs, err := s.list(ctx, `WHERE r.customer=?`, c.ID)
	if err != nil {
		return Requests{}, err
	}
	rows := map[string][]int64{"customer": {c.ID}}
	refs := []string{"customer/" + itoa(c.ID)}
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		for _, r := range rs {
			rows["request"], refs = append(rows["request"], r.ID), append(refs, ref(r.ID))
			ms, err := s.messages(ctx, r.ID)
			if err != nil {
				return err
			}
			for _, m := range ms {
				rows["message"] = append(rows["message"], m.ID)
				for _, f := range m.FileIDs {
					if err := s.Files.Forget(ctx, f); err != nil {
						return err
					}
				}
				for _, k := range []string{"send", "learn"} {
					if _, err := s.Jobs.Drop(ctx, k, itoa(m.ID)); err != nil {
						return err
					}
				}
			}
			ps, err := store.All[int64](ctx, s.DB, `SELECT id FROM proposal WHERE ref=?`, ref(r.ID))
			if err != nil {
				return err
			}
			rows["proposal"] = append(rows["proposal"], ps...)
			if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
				return err
			}
			if err := s.index(ctx, "request", r.ID); err != nil {
				return err
			}
		}
		return s.DB.Forget(ctx, rows, refs...)
	})
	return Requests{}, err
}
