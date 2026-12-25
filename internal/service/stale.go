package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// An answer may lie there over night. "Heute bis 18 Uhr" is wrong by then, and nobody reads it with the
// calendar in hand: the program does, and in the morning the agent writes such an answer anew.

// calendar looks at the days in an answer: written on one day, leaving on another.
func (s *Service) calendar(a Answer, facts []proof.Fact) []proof.Fact {
	leaves := s.leaves(a)
	written := leaves
	if t, err := time.Parse(time.DateOnly, a.Written); err == nil {
		written = t
	} else if a.Leaves != "" {
		written = now().In(s.Config.Zone)
	}
	out := proof.Days(a.Text, facts, written, leaves)
	if a.Draft == "" || a.Leaves != "" {
		return out
	}
	// What a person put in since, they mean from today on.
	kept, was := out[:0], strings.ToLower(a.Draft)
	for _, f := range out {
		if f.Off != proof.Stale || strings.Contains(was, strings.ToLower(f.Text)) {
			kept = append(kept, f)
		}
	}
	return kept
}

// leaves is when an answer goes out: now, or when somebody wants it to.
func (s *Service) leaves(a Answer) time.Time {
	if t := store.Parse(a.Leaves); a.Leaves != "" && t.After(now()) {
		return t.In(s.Config.Zone)
	}
	return now().In(s.Config.Zone)
}

// daysOff is why an answer waits whose days do not fit.
func daysOff(facts []proof.Fact, lang string) (out []gate.Reason) {
	said := map[proof.Off]bool{}
	for _, f := range facts {
		if f.Off != proof.Stale && f.Off != proof.Wrong || said[f.Off] {
			continue
		}
		said[f.Off] = true
		says := words.T{De: "„" + f.Text + "“ passt nicht zu dem Tag daneben.", En: "“" + f.Text + "” does not fit the day beside it."}
		if f.Off == proof.Stale {
			says = words.T{De: "Darin steht „" + f.Text + "“. Das stimmt nicht mehr, wenn es an einem anderen Tag rausgeht.", En: "It says “" + f.Text + "”. That is no longer right when it leaves on another day."}
		}
		out = append(out, gate.Reason{Code: string(f.Off), Says: says.In(lang)})
	}
	return out
}

// freshen has answers written anew that lay there over night and speak of "today".
func (s *Service) freshen(ctx context.Context) error {
	if !s.AI.Ready() {
		return nil
	}
	today := day(now().In(s.Config.Zone))
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal p WHERE op='sendAnswer' AND (state='open' OR state='later' AND until<=?)
		AND coalesce(json_extract(input,'$.written'),?)<? AND NOT EXISTS (SELECT 1 FROM kit_job j WHERE j.kind='work' AND 'request/'||j.key=p.ref AND j.state<>'done')`, store.Now(), today, today)
	if err != nil {
		return err
	}
	for _, p := range l {
		var a Answer
		if json.Unmarshal(p.Input, &a) != nil || a.Draft != "" && a.Text != a.Draft {
			continue // what a colleague put into it nobody writes over; the card says what is off
		}
		for _, f := range s.calendar(a, proof.Check(a.Text, nil)) {
			if f.Off == proof.Stale {
				if err := s.look(ctx, a.Request); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}
