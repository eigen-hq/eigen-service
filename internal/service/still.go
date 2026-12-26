package service

import (
	"context"
	"slices"
	"strings"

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
	Tell  string `json:"tell" jsonschema:"its whole new text for customers"`
}

type OldPrices struct {
	Still []Still `json:"still"`
}

func (s *Service) oldPrices(ctx context.Context, in oldPricesIn) (OldPrices, error) {
	t, err := s.topic(ctx, in.Topic)
	if err != nil {
		return OldPrices{}, err
	}
	l, err := s.stillTold(ctx, t.ID, proof.Swapped(t.Tell, in.Tell))
	if l == nil {
		l = []Still{}
	}
	return OldPrices{l}, err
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
