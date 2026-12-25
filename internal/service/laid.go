package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Laid is what an assistant hears about an answer it laid ready for a person's yes: the same that person sees.
type Laid struct {
	desk.Waiting
	To      string        `json:"to,omitempty" jsonschema:"the address it goes to"`
	Copies  []mail.Who    `json:"copies,omitempty" jsonschema:"who gets a copy too, because the customer copied them in"`
	Files   []string      `json:"files,omitempty" jsonschema:"what goes along"`
	Nowhere []string      `json:"nowhere,omitempty" jsonschema:"facts in it that stand nowhere here: tell the person before they say yes"`
	Holds   []gate.Reason `json:"holds,omitempty" jsonschema:"what the person should look at first"`
}

// trustable says why a topic cannot be answered alone from now on.
func trustable(t Topic) error {
	switch {
	case strings.TrimSpace(t.Tell) == "":
		return fault.New(409, "nothing-to-tell",
			"Zu diesem Thema weiß ich noch nichts. | Was ich Kunden dazu sagen darf, ist leer. | Schreib es mir in einem Satz, dann kann ich allein antworten.",
			"I know nothing about this topic yet. | What I may tell customers about it is empty. | Tell me in a sentence, then I can answer alone.").Then("changeTopic")
	case t.Alone && t.Released:
		return fault.New(409, "already-alone", "„"+t.Title+"“ beantworte ich schon allein. | | Soll ich wieder vorher fragen, sag es mir.", "I answer “"+t.Title+"” by myself already. | | If I should ask first again, tell me.").Then("askFirst")
	}
	return nil
}

// laying gives what an assistant lays ready about a request the weight that request has, and says what is in
// an answer beside its text. The kit knows neither.
func (s *Service) laying() {
	ask := s.R.Ask
	s.R.Ask = func(ctx context.Context, o *op.Op, in json.RawMessage, title, about, why string) (any, error) {
		kind, id := split(about)
		if o.Name == "trustTopic" && o.Text(ctx, in) != "" { // the text itself stands on the card
			why = strings.TrimSpace(words.T{De: "Mit deinem Ja sagst du auch, dass das stimmt.", En: "Your yes also says that this is right."}.In(who.From(ctx).Lang) + " " + why)
		}
		if kind != "request" {
			return ask(ctx, o, in, title, about, why)
		}
		r, err := s.request(ctx, id)
		if err != nil {
			return nil, err
		}
		var c *Checked
		if o.Name == "sendAnswer" {
			var a Answer
			if err := json.Unmarshal(in, &a); err != nil {
				return nil, err
			}
			if c, err = s.check(ctx, a); err != nil {
				return nil, err
			}
			if len(c.Holds) > 0 {
				why = strings.TrimSpace(c.Holds[0].Says + " " + why)
			}
		}
		out, err := ask(ctx, o, in, title, about, why)
		w, ok := out.(desk.Waiting)
		if err != nil || !ok {
			return out, err
		}
		if err := s.DB.Update(store.Begin(ctx, &store.Act{Op: "-"}), "proposal", w.Proposal, store.Set{"rank": rank(r)}); err != nil {
			return nil, err
		}
		if c == nil {
			return out, nil
		}
		l := Laid{Waiting: w, To: c.To, Copies: c.Copies, Holds: c.Holds}
		for _, f := range c.Files {
			l.Files = append(l.Files, f.Name)
		}
		for _, f := range c.Facts {
			if f.State == proof.Open {
				l.Nowhere = append(l.Nowhere, f.Text)
			}
		}
		return l, nil
	}
}

// readAnswer is an answer as someone reads it who says yes elsewhere than in the app: its text, and what the
// app shows around it. The address and the files stand in the title.
func (s *Service) readAnswer(ctx context.Context, a Answer) string {
	out := also(ctx, a.Text, a.Ours)
	c, err := s.check(ctx, a)
	if err != nil {
		return out
	}
	var more []words.T
	if len(c.Copies) > 0 {
		var to []string
		for _, w := range c.Copies {
			to = append(to, orElse(w.Name, w.Address))
		}
		more = append(more, words.T{De: "Eine Kopie bekommt " + strings.Join(to, ", ") + ".", En: "A copy goes to " + strings.Join(to, ", ") + "."})
	}
	for _, f := range c.Facts {
		if f.State == proof.Open {
			more = append(more, words.T{De: "„" + f.Text + "“ steht hier nirgends.", En: "“" + f.Text + "” stands nowhere here."})
		}
	}
	for _, h := range c.Holds {
		more = append(more, words.T{De: h.Says, En: h.Says})
	}
	for i, m := range more {
		if i == 0 {
			out += "\n\n" + words.T{De: "Vor deinem Ja:", En: "Before your yes:"}.In(who.From(ctx).Lang)
		}
		out += "\n- " + m.In(who.From(ctx).Lang)
	}
	return out
}

// also is a text for a customer, with what it says in the company's language below where that is another one.
func also(ctx context.Context, text, ours string) string {
	if text, ours = strings.TrimSpace(text), strings.TrimSpace(ours); ours == "" {
		return text
	}
	return text + "\n\n" + words.T{De: "Das heißt:", En: "That means:"}.In(who.From(ctx).Lang) + "\n\n" + ours
}
