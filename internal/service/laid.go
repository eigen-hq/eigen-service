package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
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
	Hint    string        `json:"hint,omitempty" jsonschema:"tell the person this before they say yes"`
	Lost    []string      `json:"lost,omitempty" jsonschema:"facts that go with this change: say it, and put back what should have stayed"`
}

// trustable says why a topic cannot be answered alone from now on.
func trustable(t Topic) error {
	switch {
	case strings.TrimSpace(t.Tell) == "":
		return nothingToTell()
	case t.Alone && t.Released:
		return fault.New(409, "already-alone", "„"+t.Title+"“ beantworte ich schon allein. | | Soll ich wieder vorher fragen, sag es mir.", "I answer “"+t.Title+"” by myself already. | | If I should ask first again, tell me.").Then("askFirst")
	}
	return nil
}

func nothingToTell() *fault.Fault {
	return fault.New(409, "nothing-to-tell",
		"Zu diesem Thema weiß ich noch nichts. | Was ich Kunden dazu sagen darf, ist leer. | Schreib es mir in einem Satz, dann kann ich allein antworten.",
		"I know nothing about this topic yet. | What I may tell customers about it is empty. | Tell me in a sentence, then I can answer alone.").Then("changeTopic")
}

// laying gives what an assistant lays ready about a request the weight that request has, and says what is in
// an answer beside its text. The kit knows neither.
func (s *Service) laying() {
	ask := s.R.Ask
	s.R.Ask = func(ctx context.Context, o *op.Op, in json.RawMessage, w op.Wait) (any, error) {
		kind, id := split(w.Ref)
		var c *Checked
		switch o.Name {
		case "trustTopic", "forgetPerson", "changeNotice": // the text itself stands on the card, or in the title
			beside := s.beside(ctx, o.Name, in)
			w.Why = strings.TrimSpace(beside + w.Why)
			out, err := ask(ctx, o, in, w)
			if waits, ok := out.(desk.Waiting); ok && err == nil {
				return Laid{Waiting: waits, Hint: strings.TrimSpace(words.Read(beside, who.From(ctx).Lang))}, nil
			}
			return out, err
		case "changeTopic":
			var x TopicChange
			if err := json.Unmarshal(in, &x); err != nil {
				return nil, err
			}
			t, tell, _, _ := s.turned(ctx, x)
			out, err := ask(ctx, o, in, w)
			if waits, ok := out.(desk.Waiting); ok && err == nil {
				return Laid{Waiting: waits, Lost: lost(t.Tell, tell)}, nil
			}
			return out, err
		}
		if kind != "request" {
			return ask(ctx, o, in, w)
		}
		r, err := s.request(ctx, id)
		if err != nil {
			return nil, err
		}
		var a Answer
		if o.Name == "sendAnswer" {
			if err := json.Unmarshal(in, &a); err != nil {
				return nil, err
			}
			if c, err = s.check(ctx, a); err != nil {
				return nil, err
			}
			if len(c.Holds) > 0 {
				w.Why = strings.TrimSpace(c.Holds[0].Says + " " + w.Why)
			}
			w.Why = about(r, w.Why)
		}
		out, err := ask(ctx, o, in, w)
		waits, ok := out.(desk.Waiting)
		if err != nil || !ok {
			return out, err
		}
		if err := s.DB.Update(store.Begin(ctx, &store.Act{Op: "-"}), "proposal", waits.Proposal, store.Set{"rank": rank(r)}); err != nil {
			return nil, err
		}
		if c == nil {
			return out, nil
		}
		l := Laid{Waiting: waits, To: c.To, Copies: c.Copies, Holds: c.Holds, Hint: s.unkept(ctx, a)}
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

// beside is what somebody should know before they say yes to one of these, wherever they are asked.
func (s *Service) beside(ctx context.Context, name string, raw json.RawMessage) string {
	switch name {
	case "trustTopic":
		var in topicIn
		if json.Unmarshal(raw, &in) != nil {
			return ""
		}
		t, err := s.topic(ctx, in.Topic)
		if err != nil {
			return ""
		}
		out := s.record(ctx, t.ID).Both()
		if !t.Released {
			out = strings.TrimSpace(words.T{De: "Mit deinem Ja sagst du auch, dass das stimmt.", En: "Your yes also says that this is right."}.Both() + " " + out)
		}
		return out + " "
	case "forgetPerson":
		var in struct{ Ref string }
		if json.Unmarshal(raw, &in) != nil {
			return ""
		}
		return s.firstOf(ctx, in.Ref).Both() + "\n\n" // the page lists these beside what goes, and leaves them out here
	case "changeNotice":
		var in noticeIn
		if json.Unmarshal(raw, &in) != nil {
			return ""
		}
		return s.saidAlready(ctx, in).Both() + " "
	}
	return ""
}

// ourDoing finds who does something: we, or I, or one of us by name.
func (s *Service) ourDoing(ctx context.Context) *regexp.Regexp {
	names := "wir|ich|we|i"
	if ps, err := s.Auth.People(ctx); err == nil {
		for _, p := range ps {
			if name := strings.Fields(p.Name); len(name) > 0 {
				names += "|" + regexp.QuoteMeta(name[0])
			}
		}
	}
	return regexp.MustCompile(`(?i)\b(` + names + `)\b`)
}

// unkept says that an answer tells somebody we do something on a day to come, while nobody noted that day.
func (s *Service) unkept(ctx context.Context, a Answer) string {
	if a.Promise != "" || a.PromiseDay != "" {
		return ""
	}
	ours := s.ourDoing(ctx)
	for _, x := range sentences(a.Text) {
		if !ours.MatchString(x) || shut.MatchString(x) || open.MatchString(x) {
			continue
		}
		for _, d := range proof.Named(x, now().In(s.Config.Zone)) {
			if day(d) <= s.today0() {
				continue
			}
			on := dated(day(d))
			return words.T{De: "„" + first(x, 120) + "“ klingt nach einer Zusage für den " + on.De + ". Notiert ist keine. Mit promise und promiseDay kommt die Anfrage an dem Tag wieder; ist die Antwort schon raus, mit changeRequest (due, dueWhy).",
				En: "“" + first(x, 120) + "” sounds like a promise for " + on.En + ". None is noted. With promise and promiseDay the request comes back on that day; once the answer is out, with changeRequest (due, dueWhy)."}.In(who.From(ctx).Lang)
		}
	}
	return ""
}

// record is how the answers to a topic went: how many went out as they were, and how many a person changed.
func (s *Service) record(ctx context.Context, topic int64) words.T {
	type row struct {
		N       int `json:"n"`
		Changed int `json:"changed"`
	}
	r, err := store.One[row](ctx, s.DB, `SELECT count(*) AS n, coalesce(sum(draft<>text),0) AS changed FROM message WHERE dir='out' AND author='person' AND draft<>'' AND topic=? AND at>=?`, topic, store.Time(now().AddDate(0, 0, -90)))
	if err != nil || r.N == 0 {
		return words.T{De: "Dazu habt ihr noch keine Antwort von mir gelesen.", En: "You have not read an answer of mine on it yet."}
	}
	return words.T{De: fmt.Sprintf("In 90 Tagen gingen %d Antworten dazu unverändert raus, %d habt ihr vorher geändert.", r.N-r.Changed, r.Changed),
		En: fmt.Sprintf("In 90 days %d answers on it went out unchanged, %d you changed first.", r.N-r.Changed, r.Changed)}
}

// readAnswer is an answer as someone reads it who says yes elsewhere than in the app: its text, and what the
// app shows around it. The address and the files stand in the title.
func (s *Service) readAnswer(ctx context.Context, a Answer) string {
	out := also(ctx, a.Text, a.Ours)
	// The one that lies ready is read with what was said of it since.
	at, err := store.One[string](ctx, s.DB, `SELECT at FROM proposal WHERE ref=? AND op='sendAnswer' AND state IN ('open','later') AND json_extract(input,'$.text')=? ORDER BY id DESC LIMIT 1`, ref(a.Request), a.Text)
	if err != nil {
		at = store.Now()
	}
	c, err := s.checkLaid(ctx, a, at)
	if err != nil {
		return out
	}
	var more []words.T
	if c.Missing != nil {
		more, c.Holds = append(more, words.T{De: c.Holds[0].Says, En: c.Holds[0].Says}), c.Holds[1:]
	}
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
