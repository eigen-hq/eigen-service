package service

import (
	"context"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Answers that leave alone are read by nobody, so now and then the agent lays one out: a few when it
// begins with a topic or the topic changed, then one every two weeks. Reading is work, so never more.

const (
	firstReads = 3                   // per topic, since it answers alone or the topic changed
	readAgain  = 14 * 24 * time.Hour // then one, this long after the last
	readsADay  = 3
)

// Sample is an answer that left alone and is worth a person's look.
type Sample struct {
	Message int64  `json:"message"`
	Request int64  `json:"request"`
	Name    string `json:"name"`
	Lang    string `json:"lang,omitempty"`
	Asked   string `json:"asked" jsonschema:"what the customer wrote"`
	Ours    string `json:"ours,omitempty" jsonschema:"the same in the company's language, where it was in another one"`
	Text    string `json:"text" jsonschema:"what the agent answered"`
	In      string `json:"in,omitempty" db:"said" jsonschema:"the answer in the company's language, where it was in another one"`
	At      string `json:"at"`
	Topic   int64  `json:"topic"`
	Title   string `json:"title" jsonschema:"the topic's name"`
	Why     string `json:"why" db:"-" jsonschema:"why this one"`
}

type judgeIn struct {
	Message int64  `json:"message" jsonschema:"the answer's number, from getRequest or getToday"`
	Right   bool   `json:"right"`
	Say     string `json:"say,omitempty" jsonschema:"when it was not right: what is right, in the person's words. The agent keeps it for the answers to come"`
	Correct bool   `json:"correct,omitempty" jsonschema:"with say: also write this customer a correction, which a person releases"`
}

func (s *Service) judgeOps() {
	op.Add(s.R, op.Op{Name: "judgeAnswer", Kind: op.Write, Does: words.T{De: "Antwort gegenlesen", En: "Read an answer over"}, Title: words.T{De: "Antwort gegengelesen", En: "Read an answer over"},
		About: "Says for a person whether an answer the agent gave by itself was right; the last ones stand in getToday under lately. When it was not, the agent asks before each answer on that topic again, learns what the person says, and writes the customer a correction if they want that. Only with the person's own verdict, never your own."},
		s.judge)
}

func (s *Service) judge(ctx context.Context, in judgeIn) (Request, error) {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=? AND dir='out'`, in.Message)
	if err != nil {
		return Request{}, fault.Missing("Diese Antwort", "This answer").With(err)
	}
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return r, err
	}
	if m.Author != "agent" {
		return r, fault.New(409, "read-before",
			"Diese Antwort hat schon ein Mensch gelesen. | Gegengelesen wird nur, was ich allein geschickt habe. | Sag mir einfach, was noch zu schreiben ist.",
			"A person has read this answer already. | Only what I sent by myself is read over. | Just tell me what else to write.").Then("tellAgent")
	}
	me := who.From(ctx)
	note(ctx, r)
	verdict := 1
	if !in.Right {
		verdict = -1
	}
	if err := s.DB.Update(ctx, "message", m.ID, store.Set{"seen": verdict, "seen_by": me.Name, "seen_at": store.Now()}); err != nil || in.Right {
		return r, err
	}
	if err := s.askAgain(ctx, m.Topic, words.T{De: "Meine Antwort in #" + itoa(r.ID) + " stimmte nicht. Seitdem zeige ich dir wieder jede.", En: "My answer in #" + itoa(r.ID) + " was not right. Since then I show you each one again."}); err != nil {
		return r, err
	}
	say := strings.TrimSpace(in.Say)
	if say == "" {
		return r, nil
	}
	if err := s.lookForOthers(ctx, m, say, 0); err != nil {
		return r, err
	}
	say = words.T{De: "Deine Antwort stimmte nicht. ", En: "Your answer was not right. "}.In(s.Lang()) + say
	if in.Correct {
		return s.tellAgent(ctx, TellIn{Request: r.ID, Text: say})
	}
	return r, s.heard(ctx, r, say, nil, "")
}

// sample picks the next answer worth reading; nil when enough was read.
func (s *Service) sample(ctx context.Context, midnight time.Time) (*Sample, error) {
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE seen<>0 AND seen_at>=?`, store.Time(midnight)); err != nil || n >= readsADay {
		return nil, err
	}
	type due struct {
		Topic int64  `json:"topic"`
		Seen  int    `json:"seen"`
		Last  string `json:"last"`
		Next  int64  `json:"next"`
	}
	// Whoever wrote back that it helped has read it over for us.
	l, err := store.All[due](ctx, s.DB, `SELECT t.id AS topic,
			(SELECT count(*) FROM message m WHERE m.topic=t.id AND m.seen<>0 AND m.at>=max(t.alone_at,t.changed_at)) AS seen,
			(SELECT coalesce(max(m.seen_at),'') FROM message m WHERE m.topic=t.id AND m.seen<>0) AS last,
			(SELECT coalesce(max(m.id),0) FROM message m JOIN request r ON r.id=m.request WHERE m.topic=t.id AND m.dir='out' AND m.author='agent' AND m.state='sent' AND m.seen=0 AND m.at>=max(?,t.alone_at,t.changed_at) AND r.happy=0) AS next
		FROM topic t WHERE t.gone=0 AND t.alone=1 ORDER BY seen, t.id`, store.Time(now().Add(-readAgain)))
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.Next == 0 || d.Seen >= firstReads && now().Sub(store.Parse(d.Last)) < readAgain {
			continue
		}
		x, err := store.One[Sample](ctx, s.DB, `SELECT m.id AS message, m.request, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.lang, m.text, m.ours AS said, m.at, m.topic, t.title,
				coalesce((SELECT q.text FROM message q WHERE q.request=m.request AND q.dir='in' AND q.id<m.id ORDER BY q.id DESC LIMIT 1),'') AS asked,
				coalesce((SELECT q.ours FROM message q WHERE q.request=m.request AND q.dir='in' AND q.id<m.id ORDER BY q.id DESC LIMIT 1),'') AS ours
			FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer JOIN topic t ON t.id=m.topic WHERE m.id=?`, d.Next)
		if err != nil {
			return nil, err
		}
		x.Asked, x.Ours = first2(x.Asked, 1500), first2(x.Ours, 1500)
		why := words.T{De: "Bei „" + x.Title + "“ hat seit zwei Wochen niemand mehr mitgelesen.", En: "Nobody has read along on “" + x.Title + "” for two weeks."}
		switch {
		case d.Seen == 0:
			why = words.T{De: "Bei „" + x.Title + "“ antworte ich allein, und noch hat niemand mitgelesen.", En: "I answer “" + x.Title + "” by myself, and nobody has read along yet."}
		case d.Seen < firstReads:
			why = words.T{De: "Bei „" + x.Title + "“ antworte ich allein. Nach drei Antworten, die passen, lasse ich dich damit in Ruhe.", En: "I answer “" + x.Title + "” by myself. After three that were right I leave you alone with it."}
		}
		x.Why = why.In(who.From(ctx).Lang)
		return &x, nil
	}
	return nil, nil
}
