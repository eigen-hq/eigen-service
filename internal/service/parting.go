package service

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/words"
)

// Whoever wants their data gone hears it in our own words, from the address they wrote to (S-96): what goes here, and
// what the law keeps elsewhere. The answer leaves right before the deleting, which sends it first (lastWords).

// Parting is the answer to somebody whose data goes.
type Parting struct {
	Request int64  `json:"request,omitempty" jsonschema:"where the answer belongs: sendAnswer with it, right before forgetPerson"`
	Name    string `json:"name"`
	To      string `json:"to,omitempty" jsonschema:"missing: there is no address, so somebody has to tell them another way"`
	Text    string `json:"text,omitempty" jsonschema:"missing: they have their answer already"`
	Asked   bool   `json:"asked,omitempty" jsonschema:"they asked for it: the law gives them an answer within a month"`

	told bool
}

func (s *Service) partingOps() {
	op.Add(s.R, op.Op{Name: "partingWords", Kind: op.Read, Rare: true, Title: words.T{De: "Antwort zum Löschen angesehen", En: "Looked at the answer about deleting"},
		About: "The answer for a customer whose data is about to be deleted, in the company's tone. It sends nothing: sendAnswer does, right before forgetPerson."},
		func(ctx context.Context, in struct {
			Customer int64 `json:"customer"`
		}) (Parting, error) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return Parting{}, fault.Missing("Diesen Kunden", "This customer").With(err)
			}
			rs, err := s.list(ctx, `WHERE r.customer=? AND r.joined=0 ORDER BY r.last_at DESC`, c.ID)
			if err != nil {
				return Parting{}, err
			}
			return s.parting(ctx, c, rs)
		})
}

// bought: somebody ordered or paid something, so there are papers the law keeps, and not in here.
var bought = regexp.MustCompile(`(?i)(\bbestellt|bestell(ung|nummer|nr)|auftrag|\brechnung|\bgekauft|\bquittung|\border(ed)?\b|\bmy order|\binvoice|\breceipt|\bbought|\bpurchase)`)

func (s *Service) buys(ctx context.Context, rs []Request) (bool, error) {
	for _, r := range rs {
		ms, err := s.messages(ctx, r.ID)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(ms, func(m Message) bool {
			return (m.Dir == "in" || m.Dir == "out") && bought.MatchString(m.Subject+"\n"+m.Text)
		}) {
			return true, nil
		}
	}
	return false, nil
}

// invoices are what stays elsewhere of somebody who bought something: said, for it is not ours to delete.
func invoices() app.Part {
	why := words.T{De: "Solche Papiere liegen nicht hier. Das Gesetz verlangt, sie aufzubewahren (§ 147 AO).", En: "Such papers are not in here. The law wants them kept (section 147 of the German Fiscal Code)."}
	return app.Part{What: words.T{De: "Rechnungen zu Käufen", En: "Invoices for what was bought"}, Why: why,
		Head: []words.T{{De: "Hinweis", En: "Note"}}, Lines: func(context.Context) ([][]any, error) { return [][]any{{why}}, nil }}
}

// asksToGo is the request they ask in to be deleted, and whether an answer to it has left.
func (s *Service) asksToGo(ctx context.Context, rs []Request) (asked Request, answered bool, err error) {
	for _, r := range rs {
		if !lawful(r) {
			continue
		}
		ms, err := s.messages(ctx, r.ID)
		if err != nil {
			return asked, false, err
		}
		if x := rights(r, ms); x != "erase" && x != "both" {
			continue
		}
		last := ms[len(ms)-1]
		for i := len(ms) - 1; i >= 0; i-- {
			if ms[i].Dir == "in" || ms[i].Dir == "out" && ms[i].State != "failed" {
				last = ms[i]
				break
			}
		}
		return r, last.Dir == "out", nil
	}
	return asked, false, nil
}

func (s *Service) parting(ctx context.Context, c Customer, rs []Request) (Parting, error) {
	asked, answered, err := s.asksToGo(ctx, rs)
	if err != nil {
		return Parting{}, err
	}
	out := Parting{Name: c.Called(), Asked: asked.ID != 0 && !answered, told: answered}
	if len(rs) == 0 || c.Email == "" || answered {
		return out, nil
	}
	r := rs[0]
	if asked.ID != 0 {
		r = asked
	}
	if _, err := s.boxFor(ctx, r); err != nil {
		return out, nil // nothing leaves from here yet, so the text is for taking along: see Somebody.Told
	}
	paid, err := s.buys(ctx, rs)
	if err != nil {
		return out, err
	}
	h, err := s.house(ctx)
	if err != nil {
		return out, err
	}
	lang, du := orElse(reads(r.Lang), orElse(reads(c.Lang), s.Lang())), byFirst.MatchString(h.Voice)
	t := func(du1, sie, en string) string {
		if du {
			sie = du1
		}
		return words.T{De: sie, En: en}.In(lang)
	}
	l := []string{t("wir löschen jetzt, was wir hier über dich gespeichert haben: deinen Namen, deine Adresse, deine Anfragen und was wir uns dazu geschrieben haben.",
		"wir löschen jetzt, was wir hier über Sie gespeichert haben: Ihren Namen, Ihre Adresse, Ihre Anfragen und was wir uns dazu geschrieben haben.",
		"we are now deleting what we hold about you here: your name, your address, your requests and what we wrote to each other about them.")}
	if asked.ID != 0 {
		l[0] = t("du hast uns gebeten, deine Daten zu löschen. Das tun wir jetzt: dein Name, deine Adresse, deine Anfragen und was wir uns dazu geschrieben haben, gehen hier für immer.",
			"Sie haben uns gebeten, Ihre Daten zu löschen. Das tun wir jetzt: Ihr Name, Ihre Adresse, Ihre Anfragen und was wir uns dazu geschrieben haben, gehen hier für immer.",
			"you asked us to delete your data. We are doing it now: your name, your address, your requests and what we wrote to each other about them go here for good.")
	}
	if paid {
		l = append(l, t("Rechnungen zu deinen Käufen heben wir weiter auf, so lange das Gesetz es verlangt.", "Rechnungen zu Ihren Käufen heben wir weiter auf, so lange das Gesetz es verlangt.", "We go on keeping the invoices for what you bought, for as long as the law wants it."))
	}
	l = append(l, t("In unseren Sicherungen steht es noch, bis sie überschrieben werden. Bist du nicht einverstanden, schreib uns einfach. Du kannst dich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an deinem Wohnort.",
		"In unseren Sicherungen steht es noch, bis sie überschrieben werden. Sind Sie nicht einverstanden, schreiben Sie uns einfach. Sie können sich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an Ihrem Wohnort.",
		"Our backups still hold it until they are written over. If you do not agree, just write to us. You can also complain to a data protection authority, such as the one where you live."))
	r.Lang = lang
	out.Request, out.To, out.Text = r.ID, c.Email, s.greets(ctx, r)+"\n\n"+strings.Join(l, "\n\n")
	return out, nil
}

// unproved says that nobody knows whether the one who writes from an address is who they say.
func unproved(name, address string, form bool) words.T {
	at := words.T{De: "auf eurer Seite", En: "on your page"}
	if form {
		at = words.T{De: "in ein Formular", En: "into a form"}
	}
	return words.T{De: "Ob wirklich " + name + " darum bittet, weiß noch niemand: " + address + " wurde " + at.De + " nur eingetippt, und von dort kam nie eine Mail. Bitte erst um eine kurze Mail von dort.",
		En: "Nobody knows yet whether it is really " + name + " who asks: " + address + " was only typed " + at.En + ", and no mail ever came from it. Ask for a short mail from there first."}
}
