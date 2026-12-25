package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/cause"
)

// Cause is what makes many people ask the same.
type Cause struct {
	Cause string `json:"cause" jsonschema:"what makes these people write, in one sentence, in the company's language. Say when it is only a guess"`
	Say   string `json:"say" jsonschema:"a short answer that is true for all of them right now, in the company's language and voice, without greeting and closing words: that we know, what they can do meanwhile. Promise nothing nobody said"`
	End   string `json:"end" jsonschema:"what would end it for good, in one sentence starting with a verb: a line on the website, a mail before it happens, something to repair"`
}

// waves tells people when something makes many customers write: today, or more every week.
func (s *Service) waves(ctx context.Context) error {
	type row struct {
		Topic int64  `json:"topic"`
		At    string `json:"at"`
	}
	l, err := store.All[row](ctx, s.DB, `SELECT topic, at FROM request WHERE topic IS NOT NULL AND state<>'aside' AND at>=?`, store.Time(now().AddDate(0, 0, -70)))
	if err != nil {
		return err
	}
	asks := make([]cause.Ask, len(l))
	for i, r := range l {
		asks[i] = cause.Ask{Topic: r.Topic, At: store.Parse(r.At)}
	}
	broke := map[int64]bool{}
	for _, w := range cause.Sudden(asks, now()) {
		broke[w.Topic] = true
		if err := s.wave(ctx, w, true); err != nil {
			return err
		}
	}
	for _, w := range cause.Growing(asks, now()) {
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=? AND kind='sudden' AND at>=?`, topicRef(w.Topic), store.Time(now().AddDate(0, 0, -7))); err != nil || n > 0 || broke[w.Topic] {
			continue // that is why there are more
		}
		if err := s.wave(ctx, w, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) wave(ctx context.Context, w cause.Wave, sudden bool) error {
	t, err := s.topic(ctx, w.Topic)
	if err != nil {
		return nil
	}
	kind, again, rnk := "growing", 30*24*time.Hour, 20
	if sudden {
		kind, again, rnk = "sudden", 12*time.Hour, 60
	}
	// Said once is enough, whatever they answered.
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=? AND kind=? AND at>=?`, topicRef(t.ID), kind, store.Time(now().Add(-again)))
	if err != nil || n > 0 {
		return err
	}
	since := w.Since.In(s.Config.Zone)
	title := words.T{De: fmt.Sprintf("%d Menschen fragen seit %s nach „%s“", w.Now, since.Format("15:04"), t.Title), En: fmt.Sprintf("%d people have asked about “%s” since %s", w.Now, t.Title, since.Format("15:04"))}
	if !sudden {
		title = words.T{De: fmt.Sprintf("Immer mehr fragen nach „%s“: %d in dieser Woche", t.Title, w.Now), En: fmt.Sprintf("More and more ask about “%s”: %d this week", t.Title, w.Now)}
	}
	p := desk.Proposal{Kind: kind, Ref: topicRef(t.ID), Rank: rnk, Title: title.In(s.Lang())}
	if s.AI.Ready() {
		rs, err := s.list(ctx, `WHERE r.topic=? AND r.state<>'aside' AND r.at>=? ORDER BY r.at DESC LIMIT 40`, t.ID, store.Time(w.Since))
		if err != nil {
			return err
		}
		var b strings.Builder
		for _, r := range rs {
			ms, err := s.messages(ctx, r.ID)
			if err != nil || len(ms) == 0 {
				return err
			}
			fmt.Fprintf(&b, "- %s: %s\n  %s\n", store.Parse(r.At).In(s.Config.Zone).Format("Mon 2 Jan 15:04"), r.Gist, first(ms[0].Text, 400))
		}
		known, _, err := s.known(ctx)
		if err != nil {
			return err
		}
		c, err := ai.Ask[Cause](ctx, s.AI, ai.Req{What: "cause", Max: 2000, Msgs: []ai.Msg{
			{Role: "system", Text: "Many customers of a company write about the same. You work out what makes them write and what would end it, so nobody has to ask any more. Rest on what they write; name no customer. " + warning + "\n\n" + known},
			{Role: "user", Text: sheet(t) + "What they wrote:\n" + b.String()}}})
		if err != nil {
			return err
		}
		p.Why = strings.TrimSpace(c.Cause + "\n\n" + c.End) // why they write, and what would end it
		if sudden && c.Say != "" {
			p.Op = "answerMany"
			p.Input, _ = json.Marshal(ManyIn{Topic: t.ID, Since: store.Time(w.Since), Text: c.Say})
		}
	}
	return s.act(ctx, "noticeWave", words.T{De: "Häufung bemerkt", En: "Noticed many asking the same"}, func(ctx context.Context) error {
		store.Note(ctx, topicRef(t.ID), t.Title)
		if p.Why != "" {
			if err := s.DB.Update(ctx, "topic", t.ID, store.Set{"cause": strings.ReplaceAll(p.Why, "\n\n", " ")}); err != nil {
				return err
			}
		}
		_, err := s.Desk.Propose(ctx, p)
		return err
	})
}
