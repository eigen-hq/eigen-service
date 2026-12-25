package service

import (
	"context"
	"sort"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-kit/store"
)

// Knows is a topic with the sentence of it someone looks for.
type Knows struct {
	Topic    int64  `json:"topic"`
	Title    string `json:"title"`
	Says     string `json:"says" jsonschema:"the sentence that fits best"`
	Internal bool   `json:"internal,omitempty" jsonschema:"that sentence is how we go about it, not for customers"`
	Sure     bool   `json:"sure" jsonschema:"a person here confirmed what the topic tells customers"`
}

type FoundTopics struct {
	Topics []Knows `json:"topics"`
}

type findTopicsIn struct {
	Text  string `json:"text" jsonschema:"what it is about, in a few words"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most so many, 2 when left out"`
}

// findTopics finds topics by any word in them, not only by their name: whoever has a customer on the phone looks
// for "Durchsicht", and the topic is called Werkstatt.
func (s *Service) findTopics(ctx context.Context, in findTopicsIn) (FoundTopics, error) {
	out, asked := FoundTopics{Topics: []Knows{}}, terms(first(in.Text, 600))
	if len(asked) == 0 {
		return out, nil
	}
	if in.Limit <= 0 {
		in.Limit = 2
	}
	l, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 ORDER BY id`)
	if err != nil {
		return out, err
	}
	own := make([]string, len(l))
	for i, t := range l {
		own[i] = strings.Join([]string{t.Title, t.Covers, t.Tell, t.How}, " ")
	}
	score, at := weigh(own, asked), make([]int, len(l))
	for i, t := range l {
		at[i] = i
		score[i] += weigh([]string{t.Title}, asked)[0] / 4 // one that is called so comes first
	}
	sort.SliceStable(at, func(i, j int) bool { return score[at[i]] > score[at[j]] })
	for _, i := range at {
		if score[i] >= enough && score[i] >= 0.6*score[at[0]] && len(out.Topics) < in.Limit {
			out.Topics = append(out.Topics, knows(l[i], asked))
		}
	}
	if len(out.Topics) > 0 {
		return out, nil
	}
	// Customers have words of their own for it: what those who used this one asked about.
	found, err := s.search(ctx, in.Text)
	if err != nil || len(found) < 2 {
		return out, err
	}
	ids := make([]int64, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	most, err := store.One[int64](ctx, s.DB, `SELECT CASE WHEN 2*count(*)>? AND count(*)>1 THEN topic ELSE 0 END FROM request WHERE topic<>0 AND id IN (`+numbers(ids)+`) GROUP BY topic ORDER BY count(*) DESC LIMIT 1`, len(ids))
	if err != nil {
		return out, nil // none of them has a topic
	}
	for _, t := range l {
		if t.ID == most {
			out.Topics = append(out.Topics, knows(t, asked))
		}
	}
	return out, nil
}

// knows picks the sentence that has most of the words; of two alike the one with a price or a number in it, for
// that is what people look up. What customers may hear goes before how we go about it.
func knows(t Topic, asked []string) Knows {
	out, top := Knows{Topic: t.ID, Title: t.Title, Sure: t.Released}, -1.0
	for i, text := range []string{t.Tell, t.How} {
		for _, one := range sentences(text) {
			n, low := 0.0, strings.ToLower(one)
			for _, w := range asked {
				n += holds(low, w)
			}
			if i > 0 && n == 0 {
				continue
			}
			if strings.ContainsFunc(one, unicode.IsDigit) {
				n += 0.25
			}
			if n > top+0.3*float64(i) {
				top, out.Says, out.Internal = n, one, i > 0
			}
		}
	}
	return out
}
