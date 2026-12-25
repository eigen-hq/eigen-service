package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// Before anyone lets it answer alone, they want to see what it says. A try goes the whole way a real
// question goes, with the same model, the same proof and the same rule at the end; it keeps nothing
// and sends nothing.

// Tried is what would happen with a question.
type Tried struct {
	Does string `json:"does" jsonschema:"answers: it writes this; asks: it would ask a colleague; hands: a person has to do something first; outside: it would ask someone outside; aside: it takes this for no request"`
	Text string `json:"text" jsonschema:"the answer, the question or the step"`
	Why  string `json:"why,omitempty"`
	Ours string `json:"ours,omitempty" jsonschema:"the answer in the company's language, where it is in another one"`
	Word
	Before  string      `json:"before,omitempty" jsonschema:"what a colleague should know or look at before it leaves"`
	Besides string      `json:"besides,omitempty" jsonschema:"what a colleague would have to do beside the answer"`
	Topic   *Topic      `json:"topic,omitempty" jsonschema:"the topic it takes it for; none: it would found a new one"`
	Named   string      `json:"named,omitempty" jsonschema:"what a new topic would be called"`
	Kinds   []gate.Kind `json:"kinds" jsonschema:"why a person would always look at it"`
	Alone   bool        `json:"alone" jsonschema:"it would leave without anyone reading it"`
	Check   *Checked    `json:"check,omitempty" jsonschema:"where each fact comes from, and why it would wait"`
}

func (s *Service) tryOps() {
	op.Add(s.R, op.Op{Name: "tryQuestion", Kind: op.Read, Does: words.T{De: "Probefrage stellen", En: "Ask a trial question"}, Title: words.T{De: "Probefrage gestellt", En: "Asked a trial question"},
		About: "Shows what the agent would answer to a customer's question, where each fact comes from, and whether it would leave without anyone reading it. Nothing is kept or sent. Use it to check a topic after changing it, or when someone wants to see how answers sound."},
		s.try)
}

type tryIn struct {
	Text string `json:"text" jsonschema:"the question, as a customer would write it"`
	Name string `json:"name,omitempty" jsonschema:"the customer's name"`
}

func (s *Service) try(ctx context.Context, in tryIn) (Tried, error) {
	out := Tried{Kinds: []gate.Kind{}}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return out, fault.Bad("Was würde ein Kunde fragen? | | Ein Satz genügt.", "What would a customer ask? | | One sentence is enough.")
	}
	if !s.AI.Ready() {
		return out, ai.None()
	}
	lang := who.From(ctx).Lang
	r := Request{Name: orElse(in.Name, words.T{De: "Alex Beispiel", En: "Alex Example"}.In(s.Lang())), Email: "alex@example.com", Channel: ByPage, State: Working, Kinds: []gate.Kind{}, At: store.Now(), LastAt: store.Now()}
	ms := []Message{{Dir: "in", Author: "customer", ByName: r.Name, Via: string(ByPage), Text: first2(in.Text, textMost), At: store.Now()}}
	x, ts, err := s.reading(ctx, r, ms, nil, nil)
	if err != nil {
		return out, err
	}
	r.Kinds = kindsOf(slices.Concat(gate.Signs(in.Text), gate.Signs(x.Ours)), x.Kinds)
	r.Lang, r.Gist, r.Topic, out.Kinds = x.Lang, x.Gist, s.fits(ts, x), r.Kinds
	if !x.Request && len(r.Kinds) == 0 {
		out.Does, out.Text = "aside", orElse(x.What, words.T{De: "Keine Anfrage", En: "No request"}.In(lang))
		return out, nil
	}
	if t, err := s.topic(ctx, r.Topic); err == nil {
		out.Topic = &t
	} else {
		out.Named = x.NewTopic
	}
	bad := func(err error) error { return fault.Bad("", "That does not fit the form.").With(err) }
	done, err := s.compose(ctx, r, ms, func(at context.Context, c ai.Call) (string, bool, error) {
		switch c.Name {
		case "write":
			var w writeIn
			if err := json.Unmarshal(c.Args, &w); err != nil || strings.TrimSpace(w.Text) == "" {
				return "", false, bad(err)
			}
			a := Answer{Text: strings.TrimSpace(w.Text), Ours: strings.TrimSpace(w.Ours), Topics: w.Topics, Files: w.Files, Before: strings.TrimSpace(w.Before), Besides: strings.TrimSpace(w.Besides), Vows: w.Vows}
			if err := s.attachable(at, r, a.Topics, a.Files); err != nil {
				return "", false, err
			}
			k, err := s.checkIn(ctx, r, ms, a)
			if err != nil {
				return "", false, err
			}
			if err := s.first(at, r, a, k); err != nil {
				return "", false, err
			}
			if s.foreign(r) { // as with a real one: see prepareAnswer
				a.Ours = orElse(s.inOurs(ctx, a.Text), a.Ours)
				if k, err = s.checkIn(ctx, r, ms, a); err != nil {
					return "", false, err
				}
			}
			if len(k.Holds) == 0 { // the last look before one leaves alone
				d, err := s.secondLook(ctx, r, ms, a)
				if err != nil {
					return "", false, err
				}
				a.Doubts, a.Unasked = d.Statements, d.Unasked
				if k, err = s.checkIn(ctx, r, ms, a); err != nil {
					return "", false, err
				}
			}
			out.Does, out.Text, out.Ours, out.Before, out.Besides, out.Check, out.Alone = "answers", a.Text, a.Ours, a.Before, a.Besides, k, len(k.Holds) == 0
			k.Ending = s.ending(ctx, r, who.From(ctx), out.Alone, a.Text)
			return "ok", true, nil
		case "ask":
			var q askIn
			if err := json.Unmarshal(c.Args, &q); err != nil {
				return "", false, bad(err)
			}
			out.Does, out.Text, out.Why, out.Word = "asks", q.Question, q.Why, Word(q.hold)
			return "ok", true, nil
		case "handOver":
			var h handIn
			if err := json.Unmarshal(c.Args, &h); err != nil {
				return "", false, bad(err)
			}
			out.Does, out.Text, out.Why, out.Word = "hands", h.What, h.Found, Word(h.hold)
			return "ok", true, nil
		case "askOutside":
			var o outsideIn
			if err := json.Unmarshal(c.Args, &o); err != nil {
				return "", false, bad(err)
			}
			out.Does, out.Text, out.Why, out.Word = "outside", askTitle(Ask{Name: o.Name, To: o.To}).In(lang)+"\n\n"+o.Text, o.Why, Word{Meanwhile: o.Meanwhile, MeanwhileOurs: o.Ours}
			return "ok", true, nil
		case "readTopic":
			var t readIn
			if err := json.Unmarshal(c.Args, &t); err != nil {
				return "", false, bad(err)
			}
			x, err := s.another(at, t.Topic)
			return x, false, err
		}
		return "", false, bad(nil)
	})
	if err == nil && !done {
		out.Does, out.Text = "hands", words.T{De: "Bitte selbst antworten", En: "Please answer this yourself"}.In(lang)
	}
	return out, err
}
