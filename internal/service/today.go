package service

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// Decision is something a person decides, with what they need to decide it.
type Decision struct {
	Card    desk.Proposal `json:"card"`
	Request *Request      `json:"request,omitempty"`
	Asked   string        `json:"asked,omitempty" jsonschema:"what the customer wrote last"`
	Tells   string        `json:"tells,omitempty" jsonschema:"where we write first: what a colleague wants them to hear"`
	Ours    string        `json:"ours,omitempty" jsonschema:"the same in the company's language, where it is in another one"`
	Files   []files.File  `json:"files,omitempty" jsonschema:"what came along"`
	Check   *Checked      `json:"check,omitempty"`
	Topic   *Topic        `json:"topic,omitempty"`
	Same    []Request     `json:"same,omitempty" jsonschema:"everyone who waits because of the same; on a card of the kind others whom the same mistake was told"`
	Handed  *Handed       `json:"handed,omitempty" jsonschema:"what the colleague said who gave this to someone"`
	Noted   string        `json:"noted,omitempty" jsonschema:"they called, and this colleague wrote down what they said"`
	Began   string        `json:"began,omitempty" jsonschema:"the text of their own a colleague had begun and gave to the agent to change"`
	Lies    string        `json:"lies,omitempty" jsonschema:"it belongs to a colleague and has been lying there since then, for more than a working day: anyone may take it over"`
	Off     []gate.Reason `json:"off,omitempty" jsonschema:"what the customer could hear meanwhile names a day that does not work, and why"`
	Holiday *HolidayCard  `json:"holiday,omitempty" jsonschema:"the public holidays a card asks about; sayHolidays answers it"`
	Hello   string        `json:"hello,omitempty" jsonschema:"where one answer goes to many: how it begins for the first of them, each has their own name in it"`
}

// Handed is a word from one colleague to another.
type Handed struct {
	By   string `json:"by" db:"by_name"`
	Text string `json:"text"`
}

// Day is one day in the picture.
type Day struct {
	Day   string `json:"day"`
	Alone int    `json:"alone" jsonschema:"answers it gave by itself"`
	ByUs  int    `json:"byUs"`
}

// Leaving is an answer on its way out, which can still be stopped.
type Leaving struct {
	Message int64  `json:"message" jsonschema:"for recallAnswer"`
	Card    int64  `json:"card,omitempty" jsonschema:"instead of a message: the proposal that was agreed for later; postponeProposal until now brings it back"`
	Request int64  `json:"request"`
	Name    string `json:"name"`
	Gist    string `json:"gist"`
	Text    string `json:"text"`
	ByAgent bool   `json:"byAgent" db:"by_agent"`
	At      string `json:"at" jsonschema:"when it leaves"`
}

// Owed is something we said we would do.
type Owed struct {
	Request int64  `json:"request"`
	Name    string `json:"name"`
	What    string `json:"what"`
	Who     string `json:"who,omitempty" jsonschema:"the colleague who does it"`
	Day     string `json:"day"`
	Call    bool   `json:"call,omitempty"`
	Phone   string `json:"phone,omitempty"`
}

// Numbers is how it went over some days.
type Numbers struct {
	Came    int `json:"came" jsonschema:"requests that came"`
	Alone   int `json:"alone" jsonschema:"answers it gave by itself"`
	ByUs    int `json:"byUs" jsonschema:"answers a person released, wrote or gave on the phone"`
	Phone   int `json:"phone" jsonschema:"of those, how many were given on the phone"`
	Changed int `json:"changed" jsonschema:"of byUs, how many a person changed first"`
	Minutes int `json:"minutes" jsonschema:"until the first answer, half of them faster; -1: none yet"`
	Helped  int `json:"helped" jsonschema:"customers who said it helped, of those who said anything at all"`
	Not     int `json:"not" jsonschema:"customers who said it did not"`
	Upset   int `json:"upset" jsonschema:"requests of who complained, or said our answer did not help: findRequests with upset lists them"`
	Read    int `json:"read" jsonschema:"answers it gave by itself that a person read over"`
	Wrong   int `json:"wrong" jsonschema:"of those, how many were not right"`
	Served  int `json:"served" jsonschema:"how often someone found their answer on the page where customers ask and wrote nothing; not in came"`
}

// Today is what needs a person now, and what was done without them.
type Today struct {
	Decisions []Decision `json:"decisions" jsonschema:"the weightiest first"`
	More      int        `json:"more" jsonschema:"decisions beyond those"`
	Needs     int        `json:"needs" jsonschema:"how many of all these need a person; for the others the agent is still writing the answer, and a person can do it first"`
	Writing   int        `json:"writing" jsonschema:"how many answers the agent is still writing that need nobody"`
	Due       []Owed     `json:"due" jsonschema:"what we said we would do and still have to: overdue, today and tomorrow. All of it: findRequests with due"`
	Waiting   int        `json:"waiting" jsonschema:"customers who wait for an answer"`
	Longest   string     `json:"longest,omitempty" jsonschema:"since when the longest of them waits"`
	Working   []Request  `json:"working" jsonschema:"what the agent is on right now"`
	Leaving   []Leaving  `json:"leaving"`
	Day       Numbers    `json:"day" jsonschema:"since midnight"`
	Week      Numbers    `json:"week" jsonschema:"the last seven days"`
	Before    Numbers    `json:"before" jsonschema:"the seven days before those"`
	Days      []Day      `json:"days" jsonschema:"the last 14 days, the oldest first"`
	Lately    []Sent1    `json:"lately" jsonschema:"what it answered by itself in the last day, the newest first"`
	Sample    *Sample    `json:"sample,omitempty" jsonschema:"one answer it gave by itself that is worth a person's look now; judgeAnswer says how it was"`
	Lessons   []Lesson   `json:"lessons" jsonschema:"what it learned in the last seven days, the newest first"`
	Boxes     []Box      `json:"boxes"`
	Page      bool       `json:"page,omitempty" jsonschema:"the page where customers ask is open; with no mailbox and no page nobody is heard"`
	Drafts    int        `json:"drafts" jsonschema:"topics with facts nobody confirmed yet, read in old mail, on the website or in a document. What it learned from your own answers does not count: that waits for no one"`
	Topics    int        `json:"topics"`
	Aside     int        `json:"aside" jsonschema:"what it set aside since yesterday as no request"`
	Thinks    bool       `json:"thinks" jsonschema:"a model answers"`
	Next      string     `json:"next" jsonschema:"the next day somebody is here, 2026-01-31: what is put off best comes back then"`
}

// Sent1 is one answer in the list of what it did.
type Sent1 struct {
	Message int64  `json:"message" jsonschema:"for judgeAnswer"`
	Request int64  `json:"request"`
	Name    string `json:"name"`
	Gist    string `json:"gist"`
	Topic   string `json:"topic"`
	Happy   int    `json:"happy"`
	Wrong   bool   `json:"wrong,omitempty" jsonschema:"a person here read it and said that it was not right"`
	At      string `json:"at"`
	Text    string `json:"-" db:"text"`
}

func (s *Service) todayOps() {
	op.Add(s.R, op.Op{Name: "getToday", Kind: op.Read, Title: words.T{De: "Heute ansehen", En: "See today"},
		About: "Start here: what needs a person now, the weightiest first, with what a yes would do and send, who waits, and what the agent answered by itself (lately) with its words. Use it for: what is there to do, is anyone waiting, what did you do, did you write anything wrong. It says more than listWaiting and listProposals."},
		func(ctx context.Context, _ app.None) (Today, error) { return s.today(ctx) })
}

const shown = 40 // decisions with all around them

func (s *Service) today(ctx context.Context) (Today, error) {
	out := Today{Thinks: s.AI.Still() == nil, Next: s.nextDay(ctx)}
	me := who.From(ctx)
	cards, err := s.cards(ctx, "")
	if err != nil {
		return out, err
	}
	// Whoever writes because of the same thing is answered with it, in one go.
	along := map[int64]bool{}
	same := map[int64][]Request{}
	for _, c := range cards {
		if c.Kind == "others" { // whom the same mistake was told, as far as they have not written since
			var in ManyIn
			_ = json.Unmarshal(c.Input, &in)
			if same[c.ID], err = s.list(ctx, `WHERE r.id IN (`+numbers(in.Requests)+`) AND r.waits_since='' ORDER BY r.id`); err != nil {
				return out, err
			}
			if len(same[c.ID]) == 0 {
				along[-c.ID] = true
			}
		}
		if c.Kind != "sudden" {
			continue
		}
		var in ManyIn
		_ = json.Unmarshal(c.Input, &in)
		if _, id := split(c.Ref); in.Topic == 0 {
			in.Topic, in.Since = id, op.When(store.Time(store.Parse(c.At).Add(-3*time.Hour)))
		}
		if len(in.Requests) > 0 { // recalled: it is still for those
			l, _ := json.Marshal(in.Requests)
			if same[c.ID], err = s.list(ctx, `WHERE r.id IN (SELECT value FROM json_each(?)) AND r.waits_since<>'' ORDER BY r.id`, string(l)); err != nil {
				return out, err
			}
		} else if same[c.ID], err = s.list(ctx, `WHERE r.topic=? AND r.waits_since<>'' AND r.at>=? AND r.kinds='[]' AND r.wave>=? ORDER BY r.id`, in.Topic, in.Since, in.Wave); err != nil {
			return out, err
		}
		if len(same[c.ID]) < crowd { // one alone is answered like anyone
			delete(same, c.ID)
		}
		for _, r := range same[c.ID] {
			along[r.ID] = true
		}
	}
	for _, c := range cards {
		k, id := split(c.Ref)
		if k == "request" && along[id] || along[-c.ID] {
			continue
		}
		d := Decision{Card: c, Same: same[c.ID]}
		if c.Kind == "holidays" {
			d.Holiday = s.holidayCard(c)
		}
		if c.For != "" && me.Sub != "" && c.For != me.Sub {
			if d.Lies = c.At; k == "request" {
				got, _ := store.One[string](ctx, s.DB, `SELECT owner_at FROM request WHERE id=?`, id)
				d.Lies = max(d.Lies, got)
			}
			if !s.lies(d.Lies) {
				continue
			}
		}
		if c.Talk != 0 && c.By == me.Sub && now().Sub(store.Parse(c.At)) < time.Hour {
			d.Card.Rank = 1000 // they have just asked for it, and look for it here
		}
		out.Decisions = append(out.Decisions, d)
	}
	out.Needs = len(out.Decisions)
	// Requests a person can do something about without a card are decisions, too.
	bare, err := s.bare(ctx)
	if err != nil {
		return out, err
	}
	pressed := 0 // the agent is still at these, and they need somebody all the same
	for _, r := range bare {
		if along[r.ID] {
			continue
		}
		d := Decision{Request: &r, Card: desk.Proposal{Kind: "bare", Ref: ref(r.ID), Title: r.Gist, Input: json.RawMessage(`{}`), Rank: rank(r), State: "open", At: r.LastAt}}
		if r.Owner != "" && me.Sub != "" && r.Owner != me.Sub {
			if d.Lies = max(r.LastAt, r.OwnerAt); !s.lies(d.Lies) {
				continue
			}
		}
		switch {
		case r.State == Working && !s.presses(r):
			d.Card.Rank = 10 // the agent is at it: everything else comes first
		case r.State == Working:
			pressed++
			fallthrough
		default:
			out.Needs++
		}
		out.Decisions = append(out.Decisions, d)
	}
	sort.SliceStable(out.Decisions, func(i, j int) bool { return out.Decisions[i].Card.Rank > out.Decisions[j].Card.Rank })
	if len(out.Decisions) > shown {
		out.More, out.Decisions = len(out.Decisions)-shown, out.Decisions[:shown]
	}
	l := out.Decisions
	out.Decisions = nil
	for _, d := range l {
		c := d.Card
		if len(d.Same) > 0 {
			d.Hello = s.greets(ctx, d.Same[0])
			if c.Kind == "others" {
				if t, err := s.topic(ctx, d.Same[0].Topic); err == nil {
					d.Topic = &t
				}
				if d.Check, err = s.othersCheck(ctx, c, d.Same[0]); err != nil {
					return out, err
				}
			}
		}
		var id int64
		switch k, n := split(c.Ref); k {
		case "request":
			id = n
		case "todo":
			if id, err = store.One[int64](ctx, s.DB, `SELECT request FROM message WHERE id=?`, n); err != nil {
				continue
			}
		case "topic":
			if t, err := s.topic(ctx, n); err == nil {
				d.Topic = &t
				if c.Kind == "along" { // what would go along from now on
					var in AlongIn
					if json.Unmarshal(c.Input, &in) == nil {
						if x, err := s.Files.Get(ctx, in.File); err == nil {
							d.Files = append(d.Files, x)
						}
					}
				}
			}
		}
		if id != 0 {
			r, err := s.request(ctx, id)
			if err != nil {
				continue
			}
			d.Request = &r
			s.lastSaid(ctx, id, &d)
			d.Handed = s.handedOn(ctx, id)
			if c.Op == "sendAnswer" {
				if d.Check, err = s.checkCard(ctx, c); err != nil {
					return out, err
				}
			}
			if d.Off, err = s.offDays(ctx, c, r.ID); err != nil {
				return out, err
			}
			if t, err := s.topic(ctx, r.Topic); err == nil {
				d.Topic = &t
			}
		}
		out.Decisions = append(out.Decisions, d)
	}
	if out.Due, err = s.owed(ctx); err != nil {
		return out, err
	}
	type waits struct {
		N     int    `json:"n"`
		Since string `json:"since"`
	}
	w, err := store.One[waits](ctx, s.DB, `SELECT count(*) AS n, coalesce(min(waits_since),'') AS since FROM request WHERE waits_since<>''`)
	if err != nil {
		return out, err
	}
	out.Waiting, out.Longest = w.N, w.Since
	if out.Working, err = s.list(ctx, `WHERE r.state='working' ORDER BY r.urgent DESC, r.last_at LIMIT 20`); err != nil {
		return out, err
	}
	if out.Writing, err = store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE state='working'`); err != nil {
		return out, err
	}
	out.Writing -= pressed
	if out.Leaving, err = store.All[Leaving](ctx, s.DB, `SELECT m.id AS message, 0 AS card, m.request, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.gist, m.text, m.author='agent' AS by_agent, m.send_at AS at
		FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer WHERE m.state='leaving' AND m.send_at<>'' AND (m.dir='out' OR m.dir='between' AND m.author='person')
		UNION ALL SELECT 0, p.id, r.id, CASE WHEN c.name<>'' THEN c.name ELSE c.email END, r.gist, json_extract(p.input,'$.text'), 0, p.until
		FROM proposal p JOIN request r ON p.ref='request/'||r.id JOIN customer c ON c.id=r.customer WHERE p.state='timed' AND p.op='sendAnswer' ORDER BY 8`); err != nil {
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
	if out.Lately, err = store.All[Sent1](ctx, s.DB, `SELECT m.id AS message, r.id AS request, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.gist, coalesce(t.title,'') AS topic, r.happy, m.seen=-1 AS wrong, m.at, m.text FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer LEFT JOIN topic t ON t.id=r.topic
		WHERE m.dir='out' AND m.author='agent' AND m.state='sent' AND m.at>=? ORDER BY m.at DESC, m.id DESC LIMIT 60`, store.Time(now().AddDate(0, 0, -1))); err != nil {
		return out, err
	}
	if out.Sample, err = s.sample(ctx, midnight); err != nil {
		return out, err
	}
	if out.Lessons, err = store.All[Lesson](ctx, s.DB, `SELECT l.* FROM lesson l JOIN topic t ON t.id=l.topic WHERE t.gone=0 AND l.at>=? ORDER BY l.id DESC LIMIT 10`, store.Time(now().AddDate(0, 0, -7))); err != nil {
		return out, err
	}
	h, err := s.house(ctx)
	if err != nil {
		return out, err
	}
	out.Page = h.Page
	if out.Boxes, err = store.All[Box](ctx, s.DB, boxes+`ORDER BY b.id`); err != nil {
		return out, err
	}
	type n3 struct {
		Drafts int `json:"drafts"`
		Topics int `json:"topics"`
		Aside  int `json:"aside"`
	}
	n, err := store.One[n3](ctx, s.DB, `SELECT (SELECT count(*) FROM topic t WHERE gone=0 AND released=0 AND tell<>'' AND NOT EXISTS (SELECT 1 FROM lesson WHERE topic=t.id AND request<>0)) AS drafts, (SELECT count(*) FROM topic WHERE gone=0) AS topics, (SELECT count(*) FROM request WHERE state='aside' AND at>=?) AS aside`, store.Time(now().AddDate(0, 0, -1)))
	out.Drafts, out.Topics, out.Aside = n.Drafts, n.Topics, n.Aside
	return out, err
}

// lastSaid puts what the customer wrote last beside a decision.
func (s *Service) lastSaid(ctx context.Context, request int64, d *Decision) {
	d.Began, _ = store.One[string](ctx, s.DB, `SELECT draft FROM message WHERE request=?1 AND dir='note' AND draft<>'' AND id>coalesce((SELECT max(id) FROM message WHERE request=?1 AND dir='out'),0) ORDER BY id DESC LIMIT 1`, request)
	m, err := store.One[Message](ctx, s.DB, `SELECT m.*, coalesce(p.name,'') AS noted_by FROM message m LEFT JOIN kit_person p ON p.sub=m.by_sub WHERE m.request=? AND m.dir='in' ORDER BY m.id DESC LIMIT 1`, request)
	if err != nil {
		d.Tells, _ = store.One[string](ctx, s.DB, `SELECT text FROM message WHERE request=? AND dir='note' AND author='person' ORDER BY id LIMIT 1`, request)
		return
	}
	d.Noted = m.NotedBy
	d.Asked, d.Ours = first2(m.Text, 1500), first2(m.Ours, 1500)
	for _, id := range m.FileIDs {
		if f, err := s.Files.Get(ctx, id); err == nil {
			d.Files = append(d.Files, f)
		}
	}
}

// owed is what we said we would do until tomorrow, the oldest first.
func (s *Service) owed(ctx context.Context) ([]Owed, error) {
	l, err := s.list(ctx, `WHERE r.due_at<>'' AND r.due_at<=? AND r.state IN ('working','you','waiting') ORDER BY r.due_at, r.urgent DESC, r.id LIMIT 20`, day(now().In(s.Config.Zone).AddDate(0, 0, 1)))
	out := make([]Owed, len(l))
	for i, r := range l {
		out[i] = Owed{r.ID, r.Name, orElse(r.DueWhy, r.Gist), r.OwnerName, r.DueAt, r.Call, r.Phone}
	}
	return out, err
}

// handedOn is what a colleague said who gave this to another, as long as nobody has answered since.
func (s *Service) handedOn(ctx context.Context, request int64) *Handed {
	h, err := store.One[Handed](ctx, s.DB, `SELECT by_name, text FROM message WHERE request=? AND dir=? AND id>coalesce((SELECT max(id) FROM message WHERE request=? AND dir='out'),0) ORDER BY id DESC LIMIT 1`, request, handed, request)
	if err != nil {
		return nil
	}
	return &h
}

func (s *Service) days(ctx context.Context, midnight time.Time) ([]Day, error) {
	type row struct {
		At     string `json:"at"`
		Author string `json:"author"`
	}
	l, err := store.All[row](ctx, s.DB, `SELECT at, author FROM (SELECT at, author FROM message WHERE dir='out' AND state<>'failed' UNION ALL `+onPhone+`) WHERE at>=?`, store.Time(midnight.AddDate(0, 0, -13)))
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

// upset: they complained, about somebody here too, or said that our answer did not help. It counts whole days, as the
// list behind it does.
const upset = `(r.happy<0 OR EXISTS (SELECT 1 FROM json_each(r.kinds) k WHERE k.value IN ('complaint','staff','unhappy')))`

// onPhone are the answers given on the phone: in a call of ours, or on the spot in one of theirs.
const onPhone = `SELECT at, author FROM message WHERE dir='called' AND via='reached' UNION ALL SELECT at, 'person' AS author FROM request WHERE channel='phone' AND answered_at=at`

func (s *Service) numbers(ctx context.Context, from, to time.Time) (Numbers, error) {
	a, b := store.Time(from), store.Time(to)
	n, err := store.One[Numbers](ctx, s.DB, `SELECT
		(SELECT count(*) FROM request WHERE state<>'aside' AND channel<>'us' AND at>=? AND at<?) AS came,
		(SELECT count(*) FROM message WHERE dir='out' AND author='agent' AND state<>'failed' AND at>=? AND at<?) AS alone,
		(SELECT count(*) FROM message WHERE dir='out' AND author='person' AND state<>'failed' AND at>=? AND at<?) AS byUs,
		(SELECT count(*) FROM (`+onPhone+`) WHERE at>=? AND at<?) AS phone,
		(SELECT count(*) FROM message WHERE dir='out' AND author='person' AND draft<>'' AND draft<>text AND at>=? AND at<?) AS changed,
		-1 AS minutes,
		(SELECT count(*) FROM request WHERE happy=1 AND last_at>=? AND last_at<?) AS helped,
		(SELECT count(*) FROM request WHERE happy=-1 AND last_at>=? AND last_at<?) AS "not",
		(SELECT count(*) FROM request r WHERE r.joined=0 AND r.state<>'aside' AND r.at>=? AND r.at<? AND `+upset+`) AS upset,
		(SELECT count(*) FROM message WHERE seen<>0 AND seen_at>=? AND seen_at<?) AS read,
		(SELECT count(*) FROM message WHERE seen<>0 AND seen=-1 AND seen_at>=? AND seen_at<?) AS wrong,
		(SELECT coalesce(sum(n),0) FROM x_served WHERE day>=? AND day<=?) AS served`, a, b, a, b, a, b, a, b, a, b, a, b, a, b, store.Time(s.begins(op.Day(s.dayOf(from)))), b, a, b, a, b, s.dayOf(from), s.dayOf(to.Add(-time.Second)))
	if err != nil {
		return n, err
	}
	n.ByUs += n.Phone
	type span struct {
		At       string `json:"at"`
		Answered string `json:"answered"`
	}
	l, err := store.All[span](ctx, s.DB, `SELECT at, answered_at AS answered FROM request WHERE answered_at>=? AND answered_at<? AND channel<>'us'`, a, b)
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
