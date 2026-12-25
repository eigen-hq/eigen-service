package service

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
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
	Topics   []Knows `json:"topics"`
	SayFirst string  `json:"sayFirst,omitempty" jsonschema:"the words tell of danger: what the customer has to hear before anything else"`
}

// sayFirst is what somebody in danger has to hear first (S-105). Code knows it, so it is there while they are still on
// the phone, whatever the model says later.
func sayFirst(text string, kinds []gate.Kind) words.T {
	switch {
	case harm.MatchString(text):
		return words.T{De: "Sag zuerst: Gut, dass du anrufst. Bleib dran, bis jemand bei ihnen ist. Ist es ernst, hol Hilfe über die 112.", En: "Say first: good that you called. Stay on the line until someone is with them. If it is serious, get help at 112."}
	case slices.Contains(kinds, gate.Danger):
		return words.T{De: "Sag zuerst: nicht mehr benutzen, bei Feuer, Rauch oder Verletzten die 112.", En: "Say first: stop using it, and with fire, smoke or anyone hurt, call 112."}
	}
	return words.T{}
}

type findTopicsIn struct {
	Text  string `json:"text" jsonschema:"what it is about, in a few words"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most so many, 2 when left out"`
}

// findTopics finds topics by any word in them, not only by their name: whoever has a customer on the phone looks
// for "Durchsicht", and the topic is called Werkstatt.
func (s *Service) findTopics(ctx context.Context, in findTopicsIn) (FoundTopics, error) {
	out, asked := FoundTopics{Topics: []Knows{}, SayFirst: sayFirst(in.Text, gate.Signs(in.Text)).In(who.From(ctx).Lang)}, terms(first(in.Text, 600))
	if len(asked) == 0 {
		return out, nil
	}
	l, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 ORDER BY id`)
	if err != nil {
		return out, err
	}
	own := make([]string, len(l))
	for i, t := range l {
		own[i] = strings.Join([]string{t.Title, t.Covers, t.Tell, t.How}, " ")
	}
	// Whoever asks two things hears two sentences: each question has a look of its own.
	if in.Limit <= 0 {
		in.Limit = 2
	}
	var each []Knows
	if parts := questions(in.Text); len(parts) > 1 {
		whole := weigh(own, asked)
		for _, part := range parts {
			best, top := -1, 0.0
			for i, x := range weigh(own, part) {
				if x += weigh([]string{l[i].Title}, part)[0] / 4; x >= enough && x+whole[i]/2 > top {
					best, top = i, x+whole[i]/2
				}
			}
			if best < 0 || len(each) == in.Limit {
				continue
			}
			if k := knows(l[best], part); !slices.ContainsFunc(each, func(o Knows) bool { return o.Topic == k.Topic && o.Says == k.Says }) {
				each = append(each, k)
			}
		}
		if len(each) > 1 {
			out.Topics = each
			return out, nil
		}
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
	if len(out.Topics) == 0 {
		out.Topics = append(out.Topics, each...)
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

// nextQuestion is where one question ends and the next begins.
var nextQuestion = regexp.MustCompile(`(?i)[.?!;:]\s|[,\n]|\s(?:und|and|sowie|außerdem|also|plus)\s`)

// questions are the words of each thing a note asks for. Who is to call back is none.
func questions(text string) (out [][]string) {
	for _, line := range nextQuestion.Split(first(text, 600), -1) {
		if l := terms(line); len(l) > 0 && !wantsBack.MatchString(line) && !settledBy(line) {
			out = append(out, l)
		}
	}
	return out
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
