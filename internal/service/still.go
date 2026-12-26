package service

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// A price often stands in more than one topic: what an hour costs, and that a small repair is one hour at least.
// Whoever changes it in one place means the thing, not the place (S-108). So the other places are shown while they
// still write, with the new price in, and one press changes them all.

// Still is another topic that tells the price that goes.
type Still struct {
	Topic int64  `json:"topic"`
	Title string `json:"title"`
	Old   string `json:"old"`
	New   string `json:"new"`
	Says  string `json:"says" jsonschema:"what it says there today"`
	Would string `json:"would" jsonschema:"the same with the new price"`
	Same  bool   `json:"same" jsonschema:"by its words it is the price of the same thing; where false, ask whether it is"`
	all   string // its whole text with the new price
}

type oldPricesIn struct {
	Topic int64  `json:"topic" also:"title" jsonschema:"the topic that changes, by number"`
	Tell  string `json:"tell,omitempty" jsonschema:"its whole new text for customers"`
	Old   string `json:"old,omitempty" jsonschema:"in place of tell: the price that is over, such as 78 €"`
	New   string `json:"new,omitempty" jsonschema:"with old: the price that holds now, such as 84 €"`
	Says  string `json:"says,omitempty" jsonschema:"with old: the sentence it stands in, where the topic has the same price for something else, too"`
}

type OldPrices struct {
	Still []Still `json:"still"`
	Here  *Here   `json:"here,omitempty" jsonschema:"with old: the topic itself"`
}

// Here is the topic that changes, with the new price in: what changeTopic takes.
type Here struct {
	Title    string `json:"title"`
	Says     string `json:"says" jsonschema:"what it says today"`
	Would    string `json:"would" jsonschema:"the same with the new price"`
	Tell     string `json:"tell" jsonschema:"its whole text with the new price"`
	Released bool   `json:"released" jsonschema:"somebody has confirmed the topic"`
	Stays    bool   `json:"stays,omitempty" jsonschema:"the old price also stands here for something else, and stays there"`
}

func (s *Service) oldPrices(ctx context.Context, in oldPricesIn) (OldPrices, error) {
	t, err := s.topic(ctx, in.Topic)
	if err != nil {
		return OldPrices{}, err
	}
	out := OldPrices{Still: []Still{}}
	if in.Tell == "" {
		if proof.Amount(in.Old) == "" || proof.Figure(in.New) == "" {
			return out, fault.Bad("Was kostet es jetzt? | Dazu fehlt mir der alte oder der neue Preis. | Eine Zahl genügt, etwa 84.",
				"What does it cost now? | I lack the old price or the new one for that. | A number is enough, such as 84.")
		}
		x := Here{Title: t.Title, Released: t.Released}
		x.Tell, x.Says, x.Would, x.Stays = proof.Put(t.Tell, in.Old, in.New, in.Says)
		if x.Says == "" {
			return out, fault.New(http.StatusConflict, "price-gone", in.Old+" steht nicht mehr in „"+t.Title+"“. | Jemand hat den Text inzwischen geändert. | Öffne das Thema und sieh nach, was jetzt gilt.",
				in.Old+" no longer stands in “"+t.Title+"”. | Someone has changed the text meanwhile. | Open the topic and see what holds now.")
		}
		in.Tell, out.Here = x.Tell, &x
	}
	l, err := s.stillTold(ctx, t.ID, proof.Swapped(t.Tell, in.Tell))
	out.Still = append(out.Still, l...)
	return out, err
}

// priceReady brings a new price into the answers that lie ready with the old one, so that nobody waits for a model where
// one figure takes the place of another. What a colleague typed stays theirs. Where the old price still holds for
// something else in it, or something was reckoned from it, the figure alone would not do: that is written anew (reckon).
func (s *Service) priceReady(ctx context.Context, t Topic, swaps []proof.Swap) error {
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal p WHERE op='sendAnswer' AND state IN ('open','later') AND ref LIKE 'request/%'
		AND NOT EXISTS (SELECT 1 FROM kit_job j WHERE j.kind='work' AND 'request/'||j.key=p.ref AND j.state IN ('waiting','running'))`)
	if err != nil {
		return err
	}
	for _, p := range l {
		var a Answer
		if json.Unmarshal(p.Input, &a) != nil || a.Draft == "" || a.Text != a.Draft {
			continue
		}
		over := slices.DeleteFunc(slices.Clone(swaps), func(w proof.Swap) bool { return !w.Has(a.Text) })
		if len(over) == 0 {
			continue
		}
		_, id := split(p.Ref)
		if r, err := s.request(ctx, id); err != nil || r.Topic != t.ID && !slices.Contains(a.Topics, t.ID) {
			continue
		}
		stands := func(a Answer, but func(proof.Fact) bool) bool {
			c, err := s.check(ctx, a)
			return err != nil || slices.ContainsFunc(c.Facts, func(f proof.Fact) bool { return f.Kind == "money" && but(f) })
		}
		if stands(a, func(f proof.Fact) bool {
			return f.State != proof.Open && slices.ContainsFunc(over, func(w proof.Swap) bool { return w.Has(f.Text) })
		}) {
			continue
		}
		in := func(l []string) (out []string) {
			for _, x := range l {
				out = append(out, proof.All(over, x))
			}
			return out
		}
		a.Text, a.Ours, a.Doubts, a.Vows = proof.All(over, a.Text), proof.All(over, a.Ours), in(a.Doubts), in(a.Vows)
		if a.Draft = a.Text; stands(a, func(f proof.Fact) bool { return f.State == proof.Open }) {
			continue
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return err
		}
		if err := s.DB.Update(ctx, "proposal", p.ID, store.Set{"input": json.RawMessage(raw)}); err != nil {
			return err
		}
	}
	return nil
}

// stillTold are the topics besides this one that tell a price that is over.
func (s *Service) stillTold(ctx context.Context, topic int64, swaps []proof.Swap) (out []Still, err error) {
	if len(swaps) == 0 {
		return nil, nil
	}
	ts, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 AND tell<>'' AND id<>? ORDER BY id`, topic)
	for _, t := range ts {
		var says, old, fresh []string
		x := Still{Topic: t.ID, Title: t.Title, all: t.Tell}
		for _, w := range swaps {
			l, same := w.Still(t.Tell)
			if len(l) == 0 {
				continue
			}
			for _, one := range l {
				if !slices.Contains(says, one) {
					says = append(says, one)
				}
			}
			old, fresh = append(old, w.Old), append(fresh, w.New)
			x.Same = same && (x.Same || len(old) == 1)
		}
		if len(says) == 0 {
			continue
		}
		x.Says, x.Old, x.New = strings.Join(says, " "), strings.Join(old, ", "), strings.Join(fresh, ", ")
		x.Would, x.all = proof.All(swaps, x.Says), proof.All(swaps, t.Tell)
		out = append(out, x)
	}
	return out, err
}

// priceAlong brings the new price into the other topics somebody named, and says where the old one still stands.
func (s *Service) priceAlong(ctx context.Context, t Topic, was string, in TopicChange) ([]Still, error) {
	swaps := proof.Swapped(was, t.Tell)
	for _, id := range in.Also {
		o, err := s.topic(ctx, id)
		if err != nil {
			return nil, err
		}
		tell := proof.All(swaps, o.Tell)
		if id == t.ID || tell == o.Tell {
			continue
		}
		// They read this one sentence, not the rest: what nobody had confirmed there stays unconfirmed.
		sure := o.Released && (in.Released == nil || *in.Released)
		if _, err := s.changeTopic(ctx, TopicChange{Topic: id, Tell: &tell, Released: &sure}); err != nil {
			return nil, err
		}
	}
	l, err := s.stillTold(ctx, t.ID, swaps)
	return slices.DeleteFunc(l, func(x Still) bool { return slices.Contains(in.Also, x.Topic) }), err
}
