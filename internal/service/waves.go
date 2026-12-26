package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/cause"
)

// Cause is what makes many people ask the same.
type Cause struct {
	Cause string `json:"cause" jsonschema:"what makes these people write, in one sentence, in the company's language. Say when it is only a guess"`
	Say   string `json:"say" jsonschema:"a short answer that is true for all of them right now, in the company's language and voice, without greeting and closing words: that we know, what they can do meanwhile. Promise nothing nobody said"`
	// One topic holds more than one question, and whoever asks another one is not answered with this.
	Others []int64 `json:"others" jsonschema:"the numbers of those this answer would not settle it for: they write because of something else, or ask something else besides; empty when it does for all"`
	End    string  `json:"end" jsonschema:"what would end it for good, as a task for a colleague in one short sentence: a line on the website, a mail before it happens, something to repair. In English it starts with the verb, in German it has the verb at its end and addresses nobody (Auf der Website schreiben, wann wir offen haben)"`
	Words  string  `json:"words,omitempty" jsonschema:"only where words on the website would end it: those words, ready to paste, for everyone who reads them there: one to three plain sentences in the company's language and voice that answer the question before anyone has to ask it. Say only what stands under What we tell customers. Left out when something else would end it, or when too little stands there"`
}

// waves tells people when something makes many customers write: today, or more every week.
func (s *Service) waves(ctx context.Context) error {
	type row struct {
		Topic int64  `json:"topic"`
		At    string `json:"at"`
	}
	l, err := store.All[row](ctx, s.DB, `SELECT topic, at FROM request WHERE topic IS NOT NULL AND state<>'aside' AND channel<>'us' AND at>=?`, store.Time(now().AddDate(0, 0, -70)))
	if err != nil {
		return err
	}
	asks := make([]cause.Ask, len(l))
	for i, r := range l {
		asks[i] = cause.Ask{Topic: r.Topic, At: store.Parse(r.At)}
	}
	var bad []error // one that does not work out keeps no other back
	broke := map[int64]bool{}
	for _, w := range cause.Sudden(asks, now()) {
		broke[w.Topic] = true
		bad = append(bad, s.wave(ctx, w, true))
	}
	for _, w := range cause.Growing(asks, now()) {
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=? AND kind='sudden' AND at>=?`, topicRef(w.Topic), store.Time(now().AddDate(0, 0, -7))); err != nil || n > 0 || broke[w.Topic] {
			continue // that is why there are more
		}
		bad = append(bad, s.wave(ctx, w, false))
	}
	return errors.Join(append(bad, s.didItHelp(ctx), s.oftenAsked(ctx))...)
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
	still := !sudden && t.EndedAt != "" && now().Sub(store.Parse(t.EndedAt)) >= settles // what they did did not help
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=? AND kind=? AND at>=?`, topicRef(t.ID), kind, store.Time(now().Add(-again)))
	if err != nil || !still && (n > 0 || !sudden && t.EndedAt != "") {
		return err
	}
	since := w.Since.In(s.Config.Zone)
	title := words.T{De: fmt.Sprintf("%d Menschen fragen seit %s nach „%s“", w.Now, since.Format("15:04"), t.Title), En: fmt.Sprintf("%d people have asked about “%s” since %s", w.Now, t.Title, since.Format("15:04"))}
	if !sudden {
		title = words.T{De: fmt.Sprintf("Immer mehr fragen nach „%s“: %d in dieser Woche", t.Title, w.Now), En: fmt.Sprintf("More and more ask about “%s”: %d this week", t.Title, w.Now)}
	}
	if still {
		title = words.T{De: fmt.Sprintf("Nach „%s“ fragen immer noch viele: %d in dieser Woche, vorher %d", t.Title, w.Now, t.EndedN), En: fmt.Sprintf("Many still ask about “%s”: %d this week, %d before", t.Title, w.Now, t.EndedN)}
	}
	if still && w.Now > t.EndedN {
		title = words.T{De: fmt.Sprintf("Nach „%s“ fragen jetzt noch mehr: %d in dieser Woche, vorher %d", t.Title, w.Now, t.EndedN), En: fmt.Sprintf("Even more ask about “%s” now: %d this week, %d before", t.Title, w.Now, t.EndedN)}
	}
	var in []int64 // who writes because of it
	var why string
	p := desk.Proposal{Kind: kind, Ref: topicRef(t.ID), Rank: rnk, Title: title.Both()}
	if !sudden {
		p.Op, p.Title = "endCause", ended(t, "").Both()
		p.Input, _ = json.Marshal(EndIn{Topic: t.ID})
	}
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
			fmt.Fprintf(&b, "- %d, %s: %s\n  %s\n", r.ID, store.Parse(r.At).In(s.Config.Zone).Format("Mon 2 Jan 15:04"), r.Gist, first(ms[0].Text, 400))
		}
		known, _, err := s.known(ctx)
		if err != nil {
			return err
		}
		h, err := s.house(ctx)
		if err != nil {
			return err
		}
		tried := ""
		if still {
			tried = fmt.Sprintf("Two weeks ago the company did this about it, and it did not help: %s\nWork out why not, say so, and name something better.\n\n", t.Ended)
		}
		c, err := ai.Ask[Cause](ctx, s.AI, ai.Req{What: "cause", Max: 2000, Msgs: []ai.Msg{
			{Role: "system", Text: "Many customers of a company write about the same. You work out what makes them write and what would end it, so nobody has to ask any more. Rest on what they write; name no customer. " + warning + "\n\n" + known + s.voice(h)},
			{Role: "user", Text: tells(t) + tried + "What they wrote:\n" + b.String()}}})
		if f := (*fault.Fault)(nil); errors.As(err, &f) && f.Wait > 0 {
			return err // nobody thinks right now: in a while
		} else if err != nil { // that more ask is worth knowing without the why, too
			slog.Warn("no cause", "topic", t.ID, "error", err)
		}
		why = strings.TrimSpace(c.Cause + "\n\n" + c.End) // why they write, and what would end it
		var waits int
		for _, r := range rs {
			if !slices.Contains(c.Others, r.ID) {
				in = append(in, r.ID)
				if r.WaitsSince != "" && len(r.Kinds) == 0 {
					waits++
				}
			}
		}
		if sudden && c.Say != "" && waits >= crowd {
			p.Op, p.Title = "answerMany", toAll(waits, c.Say).Both()
			p.Input, _ = json.Marshal(ManyIn{Topic: t.ID, Since: op.When(store.Time(w.Since)), Wave: true, Text: c.Say})
		}
		if !sudden {
			p.Input, _ = json.Marshal(EndIn{Topic: t.ID, What: c.End, Words: ready(c.Words, t)})
			p.Title = ended(t, c.End).Both()
		}
	}
	if p.Why = why; p.Op != "" { // its title is what a yes does, so what happened comes first below it
		p.Why = strings.TrimSpace(title.Both() + "\n\n" + why)
	}
	return s.act(ctx, "noticeWave", words.T{De: "Häufung bemerkt", En: "Noticed many asking the same"}, func(ctx context.Context) error {
		store.Note(ctx, topicRef(t.ID), t.Title)
		set := store.Set{}
		if why != "" {
			set["cause"] = strings.ReplaceAll(why, "\n\n", " ")
		}
		if still {
			set["ended"], set["ended_at"], set["ended_n"] = "", "", 0
		}
		if len(set) > 0 {
			if err := s.DB.Update(ctx, "topic", t.ID, set); err != nil {
				return err
			}
		}
		if p.Op == "answerMany" {
			if _, _, err := s.DB.Exec(ctx, `UPDATE request SET wave=id IN (`+numbers(in)+`) WHERE topic=?`, t.ID); err != nil {
				return err
			}
		}
		_, err := s.Desk.Propose(ctx, p)
		return err
	})
}

// crowd is from how many who wait one answer to all of them is offered.
const crowd = 2

// breaking says what makes many write right now, so whoever writes next because of it is counted in.
func (s *Service) breaking(ctx context.Context) (map[int64]string, error) {
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE kind='sudden' AND op='answerMany' AND state IN ('open','later') ORDER BY id`)
	out := map[int64]string{}
	for _, p := range l {
		if _, id := split(p.Ref); id != 0 {
			_, why, _ := strings.Cut(p.Why, "\n\n")
			out[id], _, _ = strings.Cut(why, "\n\n")
		}
	}
	return out, err
}
