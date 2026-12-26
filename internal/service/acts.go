package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// A card is called what a yes to it does (S-91). In an assistant, on a phone and in the platform's list the title is
// all somebody reads before they say yes, so it says who gets what. What it is about stands below it.

// salute is a line that only greets.
var salute = regexp.MustCompile(`^[^.?:\n]{1,60}[,!]$`)

// hail is a greeting on the line the text goes on in.
var hail = regexp.MustCompile(`(?i)^(hallo|hi|hey|moin|guten (tag|morgen|abend)|liebe[r]?|sehr geehrte[r]?|hello|dear|good (morning|afternoon|evening)|bonjour|hola|buongiorno|dzień dobry|olá|merhaba)\b[^,!.?\n]{0,60}[,!]\s*`)

// begun is how a text for a customer begins, without the greeting.
func begun(text string, n int) string {
	head, rest, ok := strings.Cut(strings.TrimSpace(text), "\n")
	if ok && salute.MatchString(strings.TrimSpace(head)) {
		text = rest
	}
	return first(hail.ReplaceAllString(strings.TrimSpace(text), ""), n)
}

// writes is what a yes to an answer does: whom it goes to, how it begins, and what stands nowhere in it.
func (s *Service) writes(ctx context.Context, r Request, a Answer, c *Checked) words.T {
	who, says := r.Name, begun(orElse(a.Ours, a.Text), 130)
	t := words.T{De: "An " + who + " schreiben", En: "Write to " + who}
	to := r.Email
	if a.To != "" && !strings.EqualFold(a.To, r.Email) {
		to = a.To
	}
	switch {
	case to == "" && r.Writes:
		t = words.T{De: "An " + who + " schreiben, auf die Seite mit der Frage", En: "Write to " + who + ", on the page where they asked"}
	case to == "": // nobody to write to: a yes says that somebody told them
		t = words.T{De: who + " hat es am Telefon gehört", En: who + " has heard it on the phone"}
	case c != nil && c.Back != nil && c.Back.Why != "box" && c.Back.Why != "here":
		t = words.T{De: "Noch einmal an " + who + " schreiben", En: "Write to " + who + " once more"}
	}
	if to != r.Email {
		t.De, t.En = t.De+", jetzt an die neue Adresse "+to, t.En+", now at the new address "+to
	}
	var with []string
	for _, id := range a.Files {
		if f, err := s.Files.Get(ctx, id); err == nil {
			with = append(with, f.Name)
		}
	}
	if len(with) > 0 {
		t.De, t.En = t.De+", mit "+strings.Join(with, ", "), t.En+", with "+strings.Join(with, ", ")
	}
	t.De, t.En = t.De+": "+says, t.En+": "+says
	var open []string
	if c != nil {
		for _, f := range c.Facts {
			if f.State == proof.Open && !slices.Contains(open, f.Text) {
				open = append(open, f.Text)
			}
		}
	}
	if len(open) > 0 {
		l := strings.Join(open[:min(3, len(open))], "“, „")
		t.De += " („" + l + "“ steht nirgends)"
		t.En += " (“" + strings.ReplaceAll(strings.ReplaceAll(l, "“", "”"), "„", "“") + "” stands nowhere)"
	}
	return t
}

// written is that title for an answer laid ready without a look at its facts yet.
func (s *Service) written(ctx context.Context, r Request, a Answer) words.T {
	c, err := s.check(ctx, a)
	if err != nil {
		c = nil
	}
	return s.writes(ctx, r, a, c)
}

// about puts what the customer wants before the reason a card waits: the title says what goes out.
func about(r Request, why string) string {
	g := strings.TrimSpace(r.Gist)
	if g == "" {
		return why
	}
	if !strings.ContainsAny(g[len(g)-1:], ".!?") {
		g += "."
	}
	return strings.TrimSpace(g + " " + why)
}

// toAll is what a yes to one message for many does.
func toAll(n int, text string) words.T {
	says := begun(text, 160)
	if n == 1 {
		return words.T{De: "Einem Menschen schreiben: " + says, En: "Write to one person: " + says}
	}
	return words.T{De: fmt.Sprintf("%d Menschen schreiben: ", n) + says, En: fmt.Sprintf("Write to %d people: ", n) + says}
}

// ended is what a yes to a card about a cause says: that somebody did it.
func ended(t Topic, end string) words.T {
	if end = first(end, 200); end == "" {
		return words.T{De: "Erledigt? Was so viele nach „" + t.Title + "“ fragen lässt", En: "Done? What makes so many ask about “" + t.Title + "”"}
	}
	return words.T{De: "Erledigt? " + end, En: "Done? " + end}
}

// keeps is what a yes to a suggested change of a topic keeps, in its words.
func keeps(t Topic, c TopicChange) words.T {
	if c.Tell != nil {
		if fresh := without(*c.Tell, t.Tell); len(fresh) > 0 {
			what := first(strings.Join(fresh, " "), inTitle)
			return words.T{De: "Zu „" + t.Title + "“ merken: " + what, En: "Keep on “" + t.Title + "”: " + what}
		}
		if gone := without(t.Tell, *c.Tell); len(gone) > 0 {
			what := first(strings.Join(gone, " "), inTitle)
			return words.T{De: "Aus „" + t.Title + "“ streichen: " + what, En: "Take out of “" + t.Title + "”: " + what}
		}
	}
	if c.How != nil {
		what := first(strings.Join(without(*c.How, t.How), " "), inTitle)
		return words.T{De: "Zu „" + t.Title + "“ nur für uns merken: " + what, En: "Keep on “" + t.Title + "”, only for us: " + what}
	}
	return words.T{De: "„" + t.Title + "“ ändern", En: "Change “" + t.Title + "”"}
}

// counted keeps the number right in the title of a message to many: whoever writes next because of the same gets
// it too.
func (s *Service) counted(ctx context.Context, topic int64) error {
	l, err := s.cards(ctx, topicRef(topic))
	for _, p := range l {
		var in ManyIn
		if p.Op != "answerMany" || json.Unmarshal(p.Input, &in) != nil {
			continue
		}
		ids, err := s.many(ctx, in)
		if err != nil {
			return err
		}
		if t := toAll(len(ids), in.Text).Both(); len(ids) > 0 && t != p.Title {
			if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET title=? WHERE id=?`, t, p.ID); err != nil {
				return err
			}
		}
	}
	return err
}

// yes says what a yes to a card does, where its title alone may be read as something else; "" where it says it.
func (s *Service) yes(ctx context.Context, p desk.Proposal) words.T {
	switch p.Kind {
	case "sendAnswer":
		_, id := split(p.Ref)
		r, err := s.request(ctx, id)
		if err != nil {
			return words.T{}
		}
		out := words.T{De: "Ein Ja schickt genau diesen Text.", En: "A yes sends exactly this text."}
		if r.Email == "" {
			out = words.T{De: "Ein Ja heißt: Das hat jemand am Telefon gesagt.", En: "A yes says that someone said this on the phone."}
		}
		if missing, _ := s.lacks(ctx, id); missing {
			out = words.T{De: "Was seitdem gesagt wurde, fehlt darin. " + out.De + " Mit tellAgent ohne Text wird er neu geschrieben.", En: "What was said since is not in it. " + out.En + " tellAgent without a text has it written anew."}
		}
		return out
	case "question":
		return words.T{De: "Hier hilft kein Ja: Sag mir die Antwort mit tellAgent.", En: "A yes does not help here: tell the answer with tellAgent."}
	case "handover":
		return words.T{De: "Das macht ein Mensch. Ist es getan, sag es mit tellAgent, dann schreibe ich die Antwort.", En: "A person does this. Once it is done, say so with tellAgent, and the answer is written."}
	case "todo":
		return words.T{De: "Ein Ja heißt: ist erledigt. Tun muss es ein Mensch.", En: "A yes says that it is done. A person has to do it."}
	case "growing":
		return words.T{De: "Ein Ja heißt: ist gemacht. Ich ändere nichts daran und sehe in zwei Wochen nach, ob weniger fragen.", En: "A yes says that it is done. The agent changes nothing itself and looks in two weeks whether fewer ask."}
	case "trustTopic":
		return words.T{De: "Ab dann gehen Antworten dazu raus, ohne dass jemand sie liest. askFirst nimmt es zurück.", En: "From then on answers on it leave without anyone reading them. askFirst takes it back."}
	case "often":
		return words.T{De: "Ab dann lesen es Kunden dort, bevor sie schreiben. hideTopic nimmt es zurück.", En: "From then on customers read it there before they write. hideTopic takes it back."}
	case "sudden":
		if p.Op == "" {
			return words.T{De: "Ein Ja heißt nur: gesehen.", En: "A yes only says: seen."}
		}
		var in ManyIn
		_ = json.Unmarshal(p.Input, &in)
		ids, err := s.many(ctx, in)
		if err != nil {
			return words.T{}
		}
		return words.T{De: fmt.Sprintf("Geht an %d Menschen, jeder mit eigenem Namen.", len(ids)), En: fmt.Sprintf("Goes to %d people, each with their own name.", len(ids))}
	case "keep", "renew", "changeTopic":
		return words.T{De: "Ein Ja heißt: das stimmt. Ab dann gilt es für alle Antworten dazu.", En: "A yes says that it is right. From then on it holds for all answers on it."}
	case "forgetPerson":
		return words.T{De: "Löscht für immer.", En: "Deletes for good."}
	}
	return words.T{}
}

// wayBack: what has a way back of its own says so before anyone is asked for a yes to undo it. Taking freedom back from
// the agent (askFirst) needs none.
func (s *Service) wayBack() {
	op.Try(func(ctx context.Context, in struct {
		Act int64 `json:"act"`
	}) error {
		by, err := store.One[string](ctx, s.DB, `SELECT counter FROM kit_act WHERE id=?`, in.Act)
		if o := s.R.Get(by); err == nil && o != nil {
			return fault.New(409, "lasting", "Dafür gibt es einen eigenen Weg zurück. | "+o.Title.De+". | ", "There is a way back of its own for that. | "+o.Title.En+". | ").Then(by)
		}
		return nil // the undo itself says what is wrong
	})(s.R.Get("undo"))
}
