package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// A supplier calls: the brake pads come a week later. That is no question, and nobody waits for an answer. But
// whoever asks for brake pads would like to know (S-83).

// noted is a call as a colleague wrote it down: only there someone who is no customer may tell us something.
type noted struct {
	Sorted
	News *Heard `json:"news,omitempty" jsonschema:"only when it was a supplier, a partner or a colleague of ours who told us something customers will ask about, and who wants nothing back: goods that come later, something that is out. Never what a customer says about their own matter"`
}

// Heard is what someone told us that customers would like to know.
type Heard struct {
	Text  string `json:"text" jsonschema:"that, in one sentence as customers may read it, in the company's language, with days written out, and without who told us"`
	About string `json:"about" jsonschema:"the one word customers use for what it is about, such as brake pads"`
	Ends  op.Day `json:"ends,omitempty" jsonschema:"the last day it is true, by what they said"`
}

// news keeps it as no request, and asks whether customers may hear it: with a last day, and with who waits for just that.
func (s *Service) news(ctx context.Context, r Request, n Heard, set store.Set) error {
	set["state"], set["why"], set["waits_since"], set["done_at"] = Aside, words.T{De: "Keine Frage, sondern eine Neuigkeit", En: "No question, but news"}.Both(), "", store.Now()
	if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
		return err
	}
	ends := string(n.Ends)
	if d := store.Parse(ends); d.IsZero() || ends < s.today0() {
		ends = s.dayOf(now().AddDate(0, 0, 14)) // rather a word too few later than one that is no longer true
	}
	on := dated(ends)
	why := words.T{De: "Das kam per Anruf von " + r.Name + ". Bis zum " + on.De + " sage ich es, danach nicht mehr.", En: r.Name + " told us by phone. I say it until " + on.En + ", and not after that."}
	in := noticeIn{Text: strings.TrimSpace(n.Text), Ends: op.Day(ends)}
	l, err := s.waitFor(ctx, n.About, r.ID)
	if err != nil {
		return err
	}
	var names []string
	for _, x := range l {
		in.Requests = append(in.Requests, x.ID)
		names = append(names, x.Name)
	}
	switch k := len(names); {
	case k == 1:
		why.De += " " + names[0] + " fragt gerade danach: Die Antwort schreibe ich dann neu."
		why.En += " " + names[0] + " is asking about it right now: I then write that answer anew."
	case k > 1:
		why.De += " " + strings.Join(names[:k-1], ", ") + " und " + names[k-1] + " fragen gerade danach: Die Antworten schreibe ich dann neu."
		why.En += " " + strings.Join(names[:k-1], ", ") + " and " + names[k-1] + " are asking about it right now: I then write those answers anew."
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	about := first(strings.TrimSpace(n.About), 40)
	title := words.T{De: "Soll ich das allen sagen, die danach fragen?", En: "Shall I tell everyone who asks about it?"}
	if about != "" {
		title = words.T{De: about + ": Soll ich das allen sagen, die danach fragen?", En: about + ": shall I tell everyone who asks about it?"}
	}
	_, err = s.Desk.Propose(ctx, desk.Proposal{Op: "changeNotice", Input: raw, Kind: "news", Ref: "news/" + itoa(r.ID), Rank: 40, Title: title.Both(), Why: why.Both()})
	return err
}

var marks = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "-", "")

// waitFor are those who wait for an answer and speak of it, in the singular or the plural: at most eight, as many as a
// person can look at.
func (s *Service) waitFor(ctx context.Context, about string, but int64) ([]Request, error) {
	var stems []string
	for _, w := range strings.Fields(marks.Replace(strings.ToLower(about))) {
		if x := []rune(w); len(x) >= 4 {
			stems = append(stems, string(x[:max(4, len(x)-2)]))
		}
	}
	if len(stems) == 0 {
		return nil, nil
	}
	l, err := s.list(ctx, `WHERE r.waits_since<>'' AND r.id<>? ORDER BY r.waits_since LIMIT 200`, but)
	if err != nil {
		return nil, err
	}
	var out []Request
	for _, r := range l {
		ms, err := s.messages(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		b := r.Gist
		for _, m := range ms {
			if m.Dir == "in" {
				b += "\n" + m.Subject + "\n" + m.Text
			}
		}
		b = marks.Replace(strings.ToLower(b))
		all := true
		for _, w := range stems {
			all = all && strings.Contains(b, w)
		}
		if all && len(out) < 8 {
			out = append(out, r)
		}
	}
	return out, nil
}
