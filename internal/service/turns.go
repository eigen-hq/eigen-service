package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// A price from a day on (S-81): "Durchsicht 69 €, ab 1. Januar 75 €" proves both, and only one of them is right on
// the day an answer leaves. Code says which, and once the day has come the old one goes out of the text by itself.

// PriceTurn is a price in a topic that changes on a day to come.
type PriceTurn struct {
	From string `json:"from" jsonschema:"the first day of the new price"`
	Old  string `json:"old,omitempty" jsonschema:"the price until then"`
	New  string `json:"new"`
}

func (s *Service) turnsOf(t Topic) []proof.Turn {
	near := store.Parse(t.ChangedAt)
	if near.IsZero() {
		near = now()
	}
	return proof.Turns(t.Tell, near.In(s.Config.Zone))
}

// turning are those still to come, for whoever just wrote them down.
func (s *Service) turning(t Topic) (out []PriceTurn) {
	for _, x := range s.turnsOf(t) {
		if from := day(x.From); from > s.today0() {
			out = append(out, PriceTurn{from, x.Old, x.New})
		}
	}
	return out
}

// priced is why an answer waits that names the price of another day: the new one without the day it begins, the old
// one once it is over, or for somebody who comes after that.
func (s *Service) priced(ctx context.Context, a Answer, ts []Topic, k *known, facts []proof.Fact) (out []gate.Reason) {
	if !slices.ContainsFunc(ts, func(t Topic) bool { return len(s.turnsOf(t)) > 0 }) {
		return nil
	}
	lang, leaves := who.From(ctx).Lang, s.leaves(a)
	text := a.Text + "\n" + a.Ours
	prices := proof.Check(text, nil)
	says := func(is func(string) bool) bool {
		return slices.ContainsFunc(prices, func(f proof.Fact) bool { return f.Kind == "money" && is(f.Text) })
	}
	for _, t := range ts {
		for _, x := range s.turnsOf(t) {
			from, last := dated(day(x.From)), dated(day(x.From.AddDate(0, 0, -1)))
			begun := day(leaves) >= day(x.From)
			var why words.T
			var code proof.Off
			hit := x.Over
			switch {
			case !begun && says(x.Early) && !slices.ContainsFunc(proof.Spans(text, leaves), func(d proof.Span) bool { return d.Has(x.From) || d.Has(x.From.AddDate(0, 0, -1)) }):
				code, hit = proof.Early, x.Early
				why = words.T{De: x.New + " gilt erst ab " + from.De + ". Das steht nicht dabei.", En: x.New + " only holds from " + from.En + " on. The answer does not say so."}
				if x.Old != "" {
					why = words.T{De: x.New + " gilt erst ab " + from.De + ". Bis dahin sind es " + x.Old + ".", En: x.New + " only holds from " + from.En + " on. Until then it is " + x.Old + "."}
				}
			case !says(x.Over) || says(x.Early) || says(func(p string) bool { return proof.Amount(p) == proof.Amount(x.New) }):
				continue
			case begun:
				code = proof.Over
				why = words.T{De: x.Old + " galt bis " + last.De + ". Seit " + from.De + " sind es " + x.New + ".", En: x.Old + " held until " + last.En + ". Since " + from.En + " it is " + x.New + "."}
			case k.after(text, leaves, x.From):
				code = proof.Over
				why = words.T{De: x.Old + " gilt nur bis " + last.De + ". Ab " + from.De + " sind es " + x.New + ".", En: x.Old + " only holds until " + last.En + ". From " + from.En + " on it is " + x.New + "."}
			default:
				continue
			}
			if k.saidPrice(hit) {
				continue // a colleague said this very price about this request
			}
			r := gate.Reason{Code: string(code), Says: why.In(lang)}
			out = append(out, r)
			for i, f := range facts {
				if f.Kind == "money" && hit(f.Text) {
					facts[i].State, facts[i].Off, facts[i].Ref, facts[i].Name, facts[i].Quote = proof.Open, code, "", "", r.Says
				}
			}
		}
	}
	return out
}

// after: the answer names a day from then on, or the customer asked about one.
func (k *known) after(text string, leaves, from time.Time) bool {
	late := func(text string, near time.Time) bool {
		return slices.ContainsFunc(proof.Spans(text, near), func(d proof.Span) bool {
			if on := k.next(d, near, false); !on.Equal(d.From) {
				d.To = on
			}
			return !d.Of && !d.Listed && !d.Till && !d.To.Before(from)
		})
	}
	return late(text, leaves) || slices.ContainsFunc(k.ms, func(m Message) bool {
		return m.Dir == "in" && m.ID == newest(k.ms).ID && late(m.Subject+"\n"+m.Text, store.Parse(m.At).In(k.s.Config.Zone))
	})
}

// saidPrice: a colleague named this price since the customer last wrote.
func (k *known) saidPrice(is func(string) bool) bool {
	last := newest(k.ms).ID
	return slices.ContainsFunc(k.ms, func(m Message) bool {
		return m.Dir == "note" && m.Author == "person" && m.ID > last && slices.ContainsFunc(proof.Check(m.Text, nil), func(f proof.Fact) bool { return f.Kind == "money" && is(f.Text) })
	})
}

type turned struct {
	Tell string `json:"tell" jsonschema:"the whole text, written anew"`
}

// turnPrices takes a price that is over out of its topic on the day the new one begins. A model writes the sentence,
// code sees to it that nothing else changes (proof.Turned), and one press takes it back.
func (s *Service) turnPrices(ctx context.Context) error {
	if !s.AI.Ready() {
		return nil // answers with the old price wait for a person until then
	}
	ts, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 AND tell<>''`)
	if err != nil {
		return err
	}
	for _, t := range ts {
		due := slices.DeleteFunc(s.turnsOf(t), func(x proof.Turn) bool { return x.Old == "" || day(x.From) > s.today0() })
		if len(due) == 0 {
			continue
		}
		on := day(due[len(due)-1].From)
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM x_turn WHERE topic=? AND day=?`, t.ID, on); err != nil || n > 0 {
			if err != nil {
				return err
			}
			continue
		}
		if err := s.turnPrice(s.auto(ctx), t, due); err != nil {
			return err
		}
		if _, _, err := s.DB.Exec(ctx, `INSERT INTO x_turn (topic,day,at) VALUES (?,?,?)`, t.ID, on, store.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) turnPrice(ctx context.Context, t Topic, due []proof.Turn) error {
	var changes []string
	what := words.T{}
	for _, x := range due {
		on := dated(day(x.From))
		changes = append(changes, x.Old+" is over, "+x.New+" holds since "+x.From.Format("2 January 2006"))
		what.De = strings.TrimSpace(what.De + " Seit " + on.De + " " + x.New + " statt " + x.Old + ".")
		what.En = strings.TrimSpace(what.En + " " + x.New + " instead of " + x.Old + " since " + on.En + ".")
	}
	msgs := []ai.Msg{
		{Role: "system", Text: "A text for customers names a price that is over now. Write the text anew as if there had only ever been the new price: the old price goes, and so does the day the new one began on. All else in that sentence stays, and every other sentence stays word for word. Add nothing."},
		{Role: "user", Text: strings.Join(changes, "\n") + "\n\nThe text:\n" + t.Tell},
	}
	for range 2 {
		x, err := ai.Ask[turned](ctx, s.AI, ai.Req{What: "turn", Model: s.AI.Fast, Max: 4000, Msgs: msgs})
		if err != nil {
			return err
		}
		tell := strings.TrimSpace(x.Tell)
		if !proof.Turned(t.Tell, tell, due) {
			msgs = append(msgs, ai.Msg{Role: "assistant", Text: tell}, ai.Msg{Role: "user", Text: "More changed than that, or the old price or its day is still there. Once more, and only that."})
			continue
		}
		return s.act(ctx, "changeTopic", words.T{De: "Alten Preis aus dem Text genommen", En: "Took the old price out of the text"}, func(ctx context.Context) error {
			store.Note(ctx, topicRef(t.ID), t.Title)
			if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM topic WHERE id=? AND tell=?`, t.ID, t.Tell); err != nil || n == 0 {
				return err // somebody was faster
			}
			if err := s.DB.Update(ctx, "topic", t.ID, store.Set{"tell": tell}); err != nil {
				return err
			}
			if err := s.index(ctx, "topic", t.ID, t.Title, t.Covers, tell); err != nil {
				return err
			}
			_, _, err := s.DB.Exec(ctx, `INSERT INTO lesson (topic,what,at,act) VALUES (?,?,?,(SELECT act FROM kit_now))`, t.ID, words.T{De: what.De + " Den alten Preis habe ich aus dem Text genommen.", En: what.En + " I took the old price out of the text."}.Both(), store.Now())
			return err
		})
	}
	return nil // answers with the old price wait for a person
}
