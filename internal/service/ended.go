package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/cause"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// settles is how long something new gets until one can see whether fewer people ask.
const settles = 14 * 24 * time.Hour

// EndIn says what was done about the cause.
type EndIn struct {
	Topic int64  `json:"topic" also:"title"`
	What  string `json:"what,omitempty" jsonschema:"what was done, where it is something else than what was recommended, in one sentence and only what they said"`
	Words string `json:"words,omitempty" jsonschema:"the words on the website, only where they gave them"`
}

func (s *Service) endedOps() {
	op.Add(s.R, op.Op{Name: "endCause", Kind: op.Write, Does: words.T{De: "Sagen, dass die Ursache behoben ist", En: "Say that the cause is taken care of"}, Title: words.T{De: "Ursache behoben", En: "Took care of the cause"},
		About: "Keeps that what made so many people ask about a topic is taken care of: it stands on the website now, it is repaired, they hear of it beforehand. After two weeks the agent looks whether fewer ask, and says so. It writes to nobody and changes no answer."},
		func(ctx context.Context, in EndIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			n, err := s.askedBefore(ctx, t.ID, now())
			if err != nil {
				return t, err
			}
			store.Note(ctx, topicRef(t.ID), t.Title)
			what := strings.TrimSpace(cmp.Or(strings.TrimSpace(in.What), t.Cause) + "\n\n" + strings.TrimSpace(in.Words))
			if err := s.DB.Update(ctx, "topic", t.ID, store.Set{"ended": what, "ended_at": store.Now(), "ended_n": n}); err != nil {
				return t, err
			}
			if err := s.Desk.Drop(ctx, topicRef(t.ID), "growing"); err != nil {
				return t, err
			}
			return s.topic(ctx, t.ID)
		})
}

// askedBefore is how many customers wrote about a topic in the week before a time.
func (s *Service) askedBefore(ctx context.Context, topic int64, t time.Time) (int, error) {
	return store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE topic=? AND state<>'aside' AND channel<>'us' AND at>=? AND at<=?`, topic, store.Time(t.AddDate(0, 0, -7)), store.Time(t))
}

// didItHelp looks after two weeks whether what people did about a cause ended the questions. If not,
// it thinks again and says so: whoever recommends something stays until it works.
func (s *Service) didItHelp(ctx context.Context) error {
	l, err := store.All[Topic](ctx, s.DB, `SELECT * FROM topic WHERE gone=0 AND ended_at<>'' AND ended_at<=?`, store.Time(now().Add(-settles)))
	if err != nil {
		return err
	}
	var bad []error
	for _, t := range l {
		bad = append(bad, s.didThisHelp(ctx, t))
	}
	return errors.Join(bad...)
}

func (s *Service) didThisHelp(ctx context.Context, t Topic) error {
	n, err := s.askedBefore(ctx, t.ID, now())
	if err != nil {
		return err
	}
	helped := 3*n <= 2*t.EndedN // a third fewer
	if !helped && n >= 5 {
		return s.wave(ctx, cause.Wave{Topic: t.ID, Now: n, Since: now().AddDate(0, 0, -7)}, false)
	}
	what := words.T{De: fmt.Sprintf("Das hat geholfen: Nach „%s“ %s, vorher waren es %d.", t.Title, count(n, "hat in dieser Woche niemand mehr gefragt", "hat in dieser Woche nur noch einer gefragt", "haben in dieser Woche nur noch %d gefragt"), t.EndedN),
		En: fmt.Sprintf("That helped: %s about “%s” this week, it was %d before.", count(n, "nobody asked", "only one person asked", "only %d people asked"), t.Title, t.EndedN)}
	set := store.Set{"ended": "", "ended_at": "", "ended_n": 0}
	switch {
	case t.EndedN == 0 && n == 0:
		what = words.T{De: fmt.Sprintf("Nach „%s“ hat in dieser Woche niemand gefragt.", t.Title), En: fmt.Sprintf("Nobody asked about “%s” this week.", t.Title)}
	case !helped:
		what = words.T{De: fmt.Sprintf("Ob es geholfen hat, sieht man noch nicht: Nach „%s“ %s, vorher waren es %d.", t.Title, count(n, "", "hat in dieser Woche einer gefragt", "haben in dieser Woche %d gefragt"), t.EndedN),
			En: fmt.Sprintf("One cannot see yet whether it helped: %s about “%s” this week, it was %d before.", count(n, "", "one person asked", "%d people asked"), t.Title, t.EndedN)}
	default:
		set["cause"] = ""
	}
	return s.act(ctx, "seeWhatHelped", words.T{De: "Nachgesehen, ob es geholfen hat", En: "Looked whether it helped"}, func(ctx context.Context) error {
		store.Note(ctx, topicRef(t.ID), t.Title)
		if err := s.DB.Update(ctx, "topic", t.ID, set); err != nil {
			return err
		}
		_, err := s.DB.Insert(ctx, "lesson", store.Set{"topic": t.ID, "at": store.Now(), "what": what.Both()})
		return err
	})
}

func count(n int, none, one, many string) string {
	switch n {
	case 0:
		return none
	case 1:
		return one
	}
	return fmt.Sprintf(many, n)
}

// ready are words for the website that say nothing customers may not hear: one fact from nowhere, and
// nobody is handed them.
func ready(words string, t Topic) string {
	words = strings.TrimSpace(words)
	if !t.Released || slices.ContainsFunc(proof.Check(words, []proof.Source{{Ref: topicRef(t.ID), Name: t.Title, Text: t.Tell}}), func(f proof.Fact) bool { return f.State != proof.Proved }) {
		return ""
	}
	return words
}
