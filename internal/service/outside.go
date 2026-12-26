package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// Some answers lie with someone outside: where a parcel is, whether a part is still made. The agent writes
// them the question, a person lets it go, and what comes back goes on in the same request. The customer sees
// none of it but the answer (S-46).

const (
	asked = "asked" // our question to someone outside
	told  = "told"  // what they wrote back
)

// askAgainAfter is after how many days a question comes back to us when nobody answered it.
const askAgainAfter = 3

// Ask is a question to someone outside.
type Ask struct {
	Request int64   `json:"request"`
	To      string  `json:"to" jsonschema:"their mail address, never the customer's"`
	Name    string  `json:"name,omitempty" jsonschema:"who they are, as one says it here, such as Deutsche Post"`
	Subject string  `json:"subject,omitempty" jsonschema:"what it is about, in three to eight words"`
	Text    string  `json:"text" jsonschema:"the whole mail from the greeting on, without closing words and name: those are added. Of the customer only what they need to find the matter"`
	Files   []int64 `json:"files,omitempty" jsonschema:"files of this request to send along, by number, such as the photo of a part"`
	Days    int     `json:"days,omitempty" jsonschema:"after how many days it comes back when nobody answered; 3 when left out"`
	// With the same yes.
	Meanwhile     string `json:"meanwhile,omitempty" jsonschema:"what the customer hears from us at the same time: that we are asking, in their language, from the greeting on; empty: nothing"`
	MeanwhileOurs string `json:"meanwhileOurs,omitempty" jsonschema:"where that is another language than the company's: the same in the company's"`
}

func (a Ask) called() string { return orElse(a.Name, a.To) }

// whom is who a message from or to someone outside is with.
func (m Message) whom() string {
	if m.Who == nil {
		return ""
	}
	return orElse(m.Who.Name, m.Who.Address)
}

// to is the address a message goes to.
func (m Message) to(r Request) string {
	if m.Who != nil {
		return m.Who.Address
	}
	return r.Email
}

func (s *Service) outsideOps() {
	op.Add(s.R, op.Op{Name: "askOutside", Kind: op.Reach, Counter: "recallAnswer", Does: words.T{De: "Außerhalb nachfragen", En: "Ask someone outside"}, Title: words.T{De: "Außerhalb nachgefragt", En: "Asked someone outside"},
		About: "Asks someone who is neither the customer nor a colleague about a customer's request, by mail: the parcel service, a supplier. What they answer comes into the same request, and the agent writes the customer's answer with it; until then the customer waits for us. To have the agent write the question, tell it with tellAgent whom to ask and at which address. When no customer waits for it: writeFirst."},
		s.askOutside,
		op.Card(func(ctx context.Context, in Ask) (string, string) {
			to := in.To
			if in.Name != "" {
				to = in.Name + " (" + in.To + ")"
			}
			return words.T{De: "Frage an " + to, En: "Question to " + to}.Both(), ref(in.Request)
		}), op.Reads(func(ctx context.Context, in Ask) string {
			out := strings.TrimSpace(in.Text)
			if r, err := s.request(ctx, in.Request); err == nil && in.Meanwhile != "" && r.Email != "" {
				out += "\n\n" + words.T{De: r.Name + " bekommt zugleich:", En: r.Name + " gets at the same time:"}.In(who.From(ctx).Lang) + "\n\n" + also(ctx, in.Meanwhile, in.MeanwhileOurs)
			}
			return out
		}), op.Try(func(ctx context.Context, in Ask) error {
			r, err := s.request(ctx, in.Request)
			if err != nil {
				return err
			}
			return s.mayAskThem(ctx, r, in)
		}), carries(s, func(in Ask) []int64 { return in.Files }))
	op.Add(s.R, op.Op{Name: "listAsked", Kind: op.Read, Title: words.T{De: "Wen wir schon gefragt haben", En: "Whom we asked before"},
		About: "Names the people outside who were asked about a request before, the last ones first, with their mail address: for askOutside."},
		func(ctx context.Context, _ app.None) (Outsiders, error) {
			l, err := s.outsiders(ctx, 100)
			return Outsiders{l}, err
		})
}

type Outsiders struct {
	People []Outsider `json:"people"`
}

// Outsider is someone we asked before.
type Outsider struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	About   string `json:"about" jsonschema:"what we asked them last"`
	At      string `json:"at"`
}

func (s *Service) outsiders(ctx context.Context, n int) ([]Outsider, error) {
	l, err := store.All[Outsider](ctx, s.DB, `SELECT coalesce(json_extract(who,'$.name'),'') AS name, json_extract(who,'$.address') AS address, subject AS about, max(at) AS at FROM message
		WHERE dir='asked' AND state='sent' GROUP BY 2 ORDER BY 4 DESC LIMIT ?`, n)
	for i := range l {
		l[i].About = letter.Subject(l[i].About)
	}
	return l, err
}

// mayAskThem says what stands in the way of this question.
func (s *Service) mayAskThem(ctx context.Context, r Request, a Ask) error {
	to := letter.Address(a.To).Address
	switch {
	case strings.TrimSpace(a.Text) == "":
		return fault.Bad("Was soll ich fragen? | | Ein Satz genügt.", "What shall I ask? | | One sentence is enough.")
	case to == "":
		return badAddress()
	case strings.EqualFold(to, r.Email):
		return fault.Bad("Das ist die Adresse von "+r.Name+". | Diese Mail ist für jemand anderen, der es wissen könnte. | Trag dessen Adresse ein, oder schreib "+r.Name+" eine Antwort.",
			"That is the address of "+r.Name+". | This mail is for someone else who may know. | Put in their address, or write "+r.Name+" an answer.").Then("sendAnswer")
	case slices.ContainsFunc(s.ours(ctx), func(o string) bool { return strings.EqualFold(o, to) }):
		return fault.Bad("Das ist eure eigene Adresse. | Die Mail käme hier wieder an. | Trag die Adresse von jemandem ein, der es weiß.",
			"That is your own address. | The mail would come back here. | Put in the address of someone who knows.")
	}
	ms, err := s.messages(ctx, r.ID)
	if err == nil && slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == asked && m.State == "leaving" }) {
		err = oneLeaves()
	}
	return err
}

func (s *Service) askOutside(ctx context.Context, a Ask) (Sent, error) {
	r, err := s.request(ctx, a.Request)
	if err != nil {
		return Sent{}, err
	}
	a.Text = strings.TrimSpace(a.Text)
	if err := s.mayAskThem(ctx, r, a); err != nil {
		return Sent{}, err
	}
	a.To = letter.Address(a.To).Address
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return Sent{}, err
	}
	box, err := s.boxFor(ctx, r)
	if err != nil {
		return Sent{}, err
	}
	me, at := who.From(ctx), now().Add(personWait)
	set := store.Set{"request": r.ID, "dir": asked, "author": "person", "by_sub": me.Sub, "by_name": me.Name, "who": mail.Who{Name: first(a.Name, 80), Address: a.To}, "text": a.Text, "files": orNone(a.Files),
		"signature": s.ending(ctx, Request{Lang: s.Lang()}, me, false, a.Text), "subject": letter.Begins(orElse(a.Subject, words.T{De: "Eine Frage von " + s.Company(ctx), En: "A question from " + s.Company(ctx)}.In(s.Lang())), r.ID), "via": "mail", "mail_id": mail.NewID(box.Address), "state": "leaving", "send_at": store.Time(at), "at": store.Now()}
	for _, m := range ms {
		if m.Who != nil && strings.EqualFold(m.Who.Address, a.To) && m.MailID != "" && m.State != "failed" { // it goes on where we were with them
			set["refs"], set["subject"] = append(append([]string{}, m.Refs...), m.MailID), letter.WithNumber(m.Subject, r.ID)
		}
	}
	out := Sent{LeavesAt: store.Time(at)}
	return out, s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		note(ctx, r)
		if out.Message, err = s.DB.Insert(ctx, "message", set); err != nil {
			return err
		}
		q := store.Set{"state": Waiting, "asks": a.called(), "last_at": store.Now(), "done_at": "", "why": ""}
		if !lawful(r) {
			maps.Copy(q, s.askedUntil(a.called(), a.Days))
		}
		if err := s.DB.Update(ctx, "request", r.ID, q); err != nil {
			return err
		}
		if a.Meanwhile = strings.TrimSpace(a.Meanwhile); a.Meanwhile != "" && r.Email != "" {
			if err := s.word(ctx, r, store.Set{"author": "person", "by_sub": me.Sub, "by_name": me.Name, "text": a.Meanwhile, "ours": a.MeanwhileOurs, "signature": s.ending(ctx, r, me, false, a.Meanwhile)}, at); err != nil {
				return err
			}
		}
		if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
			return err
		}
		if err := s.reindex(ctx, r.ID); err != nil {
			return err
		}
		return s.Jobs.Add(ctx, "send", itoa(out.Message), sendJob{out.Message}, at)
	})
}

// lawful: the day this request is due is the law's, and nothing moves it.
func lawful(r Request) bool { return slices.Contains(r.Kinds, gate.Privacy) }

// rights is what they want about their data: "erase", "copy" for hearing what there is, or "both".
func rights(r Request, ms []Message) string {
	if !lawful(r) {
		return ""
	}
	var said strings.Builder
	for _, m := range ms {
		if m.Dir == "in" {
			said.WriteString(m.Subject + "\n" + m.Text + "\n")
		}
	}
	switch erases, asks := gate.Rights(said.String()); {
	case erases && asks:
		return "both"
	case erases:
		return "erase"
	}
	return "copy"
}

// guessed: someone typed the address on the public page or into a form, and nothing ever came from it.
func guessed(r Request, ms []Message) bool {
	return r.Email != "" && slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && (m.Via == string(ByPage) || m.Via == byForm) }) &&
		!slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && m.Via == string(ByMail) })
}

// askedUntil is the day a question to someone outside comes back when they stay silent.
func (s *Service) askedUntil(name string, days int) store.Set {
	if days <= 0 {
		days = askAgainAfter
	}
	return store.Set{"due_at": day(now().In(s.Config.Zone).AddDate(0, 0, min(days, 60))), "due_why": words.T{De: name + " hat noch nicht geantwortet", En: name + " has not answered yet"}.Both()}
}

// unasked is what is true of a request once nobody outside is waited for any more.
func unasked(r Request) store.Set {
	set := store.Set{"asks": ""}
	if r.Asks != "" && !lawful(r) {
		set["due_at"], set["due_why"] = "", ""
	}
	return set
}

type outsideIn struct {
	To        string  `json:"to" jsonschema:"their mail address, letter for letter as it stands there"`
	Name      string  `json:"name" jsonschema:"who they are, as a colleague would say it, such as Deutsche Post"`
	Why       string  `json:"why" jsonschema:"for the colleague who lets it go: what is missing and why they know it, in one sentence, in the company's language"`
	Subject   string  `json:"subject" jsonschema:"what it is about, in three to eight words"`
	Text      string  `json:"text" jsonschema:"the whole mail to them from the greeting on, without closing words and name: those are added below it"`
	Files     []int64 `json:"files,omitempty" jsonschema:"files the customer sent that they need to see, by the number in the conversation"`
	Meanwhile string  `json:"meanwhile,omitempty" jsonschema:"what the customer hears at the same time, since this takes days: one to three sentences in their language, from the greeting on: that we are asking, and that we write as soon as we know. What we need from them for it may be asked there. No day, no result, nothing that stands nowhere. The post or a parcel service may be named, a supplier is our supplier. Leave it out where they have heard that from us already"`
	Ours      string  `json:"meanwhileOurs,omitempty" jsonschema:"only when that is another language than the company's: the same in the company's language"`
}

// putOutside lays a question the agent wrote to someone outside in front of a person.
func (s *Service) putOutside(ctx context.Context, r Request, in outsideIn) error {
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	in.To = letter.Address(in.To).Address
	who, err := s.reachable(ctx, r, ms)
	if err != nil {
		return err
	}
	if !slices.Contains(who, in.To) {
		return fault.New(409, "unknown-address", "Diese Adresse hat niemand von uns aufgeschrieben. | | Nimm eine, die unter „Wie wir es machen“ oder in einer Notiz steht, oder gib es an jemanden aus dem Team.",
			"Nobody here wrote this address down. | An address only the customer names is none we write to. | Take one that stands under \"How we go about it\" or in a colleague's note, or use handOver.")
	}
	for _, f := range in.Files {
		if !slices.ContainsFunc(ms, func(m Message) bool { return slices.Contains(m.FileIDs, f) }) {
			return fault.Bad("Diese Datei gehört nicht zu der Anfrage.", "File "+itoa(f)+" does not belong to this request.")
		}
	}
	// Whom somebody outside sends us on to, nobody here knows yet: whoever says yes hears where it comes from.
	if who, err = s.reachable(ctx, r, slices.DeleteFunc(slices.Clone(ms), func(m Message) bool { return m.Dir == told && !letter.SameHouse(m.Who.Address, in.To) })); err != nil {
		return err
	}
	if !slices.Contains(who, in.To) {
		in.Why = words.T{De: "Die Adresse " + in.To + " kommt aus der Antwort, die wir bekommen haben. ", En: "The address " + in.To + " comes from the answer we got. "}.Both() + in.Why
	}
	a := Ask{To: in.To, Name: first(in.Name, 80), Subject: first(in.Subject, 120), Text: strings.TrimSpace(in.Text), Files: in.Files, Meanwhile: in.Meanwhile, MeanwhileOurs: in.Ours}
	return s.act(ctx, "askColleague", words.T{De: "Frage nach außen geschrieben", En: "Wrote a question to someone outside"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			return s.offerAsk(ctx, r, a, askTitle(a), in.Why)
		})
	})
}

func askTitle(a Ask) words.T {
	return words.T{De: "Soll ich bei " + a.called() + " nachfragen?", En: "Shall I ask " + a.called() + "?"}
}

// offerAsk is that card.
func (s *Service) offerAsk(ctx context.Context, r Request, a Ask, title words.T, why string) error {
	if a.Meanwhile = strings.TrimSpace(a.Meanwhile); a.Meanwhile == "" || r.Email == "" {
		a.Meanwhile, a.MeanwhileOurs = "", ""
	}
	a.Request = r.ID
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	note(ctx, r)
	if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
		return err
	}
	if _, err := s.Desk.Propose(ctx, desk.Proposal{Op: "askOutside", Input: raw, Kind: "askOutside", Ref: ref(r.ID), For: r.Owner, Rank: rank(r), Title: words.T{De: first(title.De, 200), En: first(title.En, 200)}.Both(), Why: why}); err != nil {
		return err
	}
	set := unasked(r)
	set["state"] = You
	return s.DB.Update(ctx, "request", r.ID, set)
}

// ask is the question again, as it was put.
func (m Message) ask() Ask {
	return Ask{Request: m.Request, To: m.Who.Address, Name: m.Who.Name, Subject: letter.Subject(m.Subject), Text: m.Text, Files: m.FileIDs}
}

// unask takes a question back that has not left, with what the customer was to hear beside it, and lays it
// ready again.
func (s *Service) unask(ctx context.Context, r Request, m Message) (Request, error) {
	err := s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		a, gone := m.ask(), []int64{m.ID}
		if w, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE request=? AND dir='between' AND author='person' AND state='leaving' ORDER BY id DESC LIMIT 1`, r.ID); err == nil {
			a.Meanwhile, a.MeanwhileOurs, gone = w.Text, w.Ours, append(gone, w.ID)
			if err := s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": ""}); err != nil {
				return err
			}
		}
		for _, id := range gone {
			if err := s.DB.Delete(ctx, "message", id); err != nil {
				return err
			}
			if _, err := s.Jobs.Drop(ctx, "send", itoa(id)); err != nil {
				return err
			}
		}
		return s.offerAsk(ctx, r, a, askTitle(a), words.T{De: "Du hast sie zurückgeholt.", En: "You recalled it."}.Both())
	})
	if err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}

// unheard: a question to someone outside did not reach them. It lies ready again, with the reason.
func (s *Service) unheard(ctx context.Context, m Message, b Back) error {
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return err
	}
	if b.To = m.Who.Address; b.Says == "" {
		b.Says = b.says("").Both()
	}
	a := m.ask()
	return s.act(ctx, "bounced", words.T{De: "Frage kam zurück", En: "A question came back"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "failed", "back": b}); err != nil {
				return err
			}
			if r.State != Waiting || r.Asks == "" { // it went on without them
				return s.DB.Update(ctx, "request", r.ID, unasked(r))
			}
			return s.offerAsk(ctx, r, a, words.T{De: "Soll ich noch einmal bei " + a.called() + " nachfragen?", En: "Shall I ask " + a.called() + " once more?"}, words.T{De: "Die Frage kam nicht an. ", En: "The question did not arrive. "}.Both()+b.Says)
		})
	})
}

// fromOutside takes a mail that goes on with a question we asked someone outside. took: it was one.
func (s *Service) fromOutside(ctx context.Context, m mail.Mail, ours []string, sent bool) (took bool, err error) {
	q, err := s.goesOnWith(ctx, m, ours)
	if err != nil || q == nil {
		return false, err
	}
	r, err := s.request(ctx, q.Request)
	if err != nil {
		return false, err
	}
	is := func(w mail.Who) bool { return r.Email != "" && strings.EqualFold(w.Address, r.Email) }
	if sent && slices.ContainsFunc(append(slices.Clone(m.To), m.Cc...), is) || !sent && is(letter.Customer(m, ours)) {
		return false, nil // between us and the customer
	}
	if !sent {
		switch letter.Sort(m, ours, true) {
		case letter.Own, letter.AutoReply:
			return true, nil // nobody says anything
		case letter.Bounce:
			if q.Dir != asked || q.State != "sent" {
				return true, nil
			}
			return true, s.unheard(ctx, *q, Back{Why: "refused", Raw: first(m.Text, 400)})
		}
	}
	return true, s.heardOutside(ctx, m, r, *q, ours, sent)
}

// goesOnWith finds the question to someone outside that a mail belongs to. Our mail's own number is known only
// to whoever got it. The request's number in the subject is easily guessed: then the sender has to be the one
// we asked, or of the same house.
func (s *Service) goesOnWith(ctx context.Context, m mail.Mail, ours []string) (*Message, error) {
	for _, a := range letter.Answers(m) {
		x, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE mail_id=?`, a)
		if errors.Is(err, store.ErrNone) {
			continue
		}
		if err != nil || x.Who == nil {
			return nil, err
		}
		return &x, nil
	}
	if letter.Doubtful(m, ours) {
		return nil, nil
	}
	from := letter.Customer(m, ours).Address
	for _, n := range letter.Numbers(m.Subject) {
		l, err := store.All[Message](ctx, s.DB, `SELECT * FROM message WHERE dir='asked' AND state='sent' AND request=(SELECT CASE joined WHEN 0 THEN id ELSE joined END FROM request WHERE id=?) ORDER BY id DESC`, n)
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			if letter.SameHouse(x.Who.Address, from) {
				return &x, nil
			}
		}
	}
	return nil, nil
}

// heardOutside takes in what someone outside wrote about a request, or what a colleague wrote them from
// their own mail program.
func (s *Service) heardOutside(ctx context.Context, m mail.Mail, r Request, q Message, ours []string, sent bool) error {
	set := store.Set{"request": r.ID, "via": "mail", "text": m.Text, "signature": m.Signature, "quote": m.Quote, "subject": m.Subject, "mail_id": m.ID,
		"refs": append(append([]string{}, m.References...), m.InReplyTo...), "at": store.Time(m.At)}
	if sent {
		set["dir"], set["author"], set["by_name"], set["who"], set["state"] = asked, "person", m.From.Name, *q.Who, "sent"
	} else {
		from := letter.Customer(m, ours)
		if letter.SameHouse(from.Address, q.Who.Address) {
			from.Name = q.Who.Name // the company; who of them wrote stands below the mail
		}
		from.Name = first(orElse(from.Name, q.Who.Name), 80)
		set["dir"], set["author"], set["by_name"], set["who"] = told, "outside", orElse(m.From.Name, from.Address), from
		if letter.Doubtful(m, ours) {
			set["via"] = doubtful
		}
	}
	files, lost := s.keepFiles(ctx, m)
	set["files"], set["lost"] = orNone(files), append([]string{}, lost...)
	return s.act(ctx, "receive", words.T{De: "Mail bekommen", En: "Got a mail"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			note(ctx, r)
			if _, err := s.DB.Insert(ctx, "message", set); err != nil {
				return err
			}
			if err := s.reindex(ctx, r.ID); err != nil || sent {
				return err
			}
			// What was prepared does not know this yet.
			if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
				return err
			}
			now := unasked(r)
			now["state"], now["last_at"], now["done_at"], now["why"] = Working, store.Now(), "", ""
			if r.WaitsSince == "" && r.State == Waiting { // we said that we are on it: now there is something to say
				now["waits_since"] = store.Now()
			}
			if err := s.DB.Update(ctx, "request", r.ID, now); err != nil {
				return err
			}
			return s.look(ctx, r.ID)
		})
	})
}

type waitIn struct {
	Days int `json:"days,omitempty" jsonschema:"after how many days we ask again when nothing comes: the day they named, else leave it out"`
}

// waitOn goes on waiting for someone outside: what they wrote was no answer yet.
func (s *Service) waitOn(ctx context.Context, r Request, days int) error {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE request=? AND dir='told' ORDER BY id DESC LIMIT 1`, r.ID)
	if err != nil {
		return err
	}
	return s.act(ctx, "waitOn", words.T{De: "Auf Antwort von außen gewartet", En: "Waited for someone outside"}, func(ctx context.Context) error {
		note(ctx, r)
		set := store.Set{"state": Waiting, "asks": m.whom()}
		if !lawful(r) {
			maps.Copy(set, s.askedUntil(m.whom(), days))
		}
		return s.DB.Update(ctx, "request", r.ID, set)
	})
}

// reachable are the addresses the agent may write to: a colleague wrote them down or asked there before, or
// whoever we asked named one in their own house. A customer's text gives it none.
func (s *Service) reachable(ctx context.Context, r Request, ms []Message) ([]string, error) {
	var out []string
	add := func(text string, ok func(a string) bool) {
		for _, a := range letter.Addresses(text) {
			if !slices.Contains(out, a) && ok(a) {
				out = append(out, a)
			}
		}
	}
	ours := s.ours(ctx)
	any := func(a string) bool {
		return !strings.EqualFold(a, r.Email) && !slices.ContainsFunc(ours, func(o string) bool { return strings.EqualFold(o, a) })
	}
	for _, m := range ms {
		switch {
		case m.Dir == "note" && m.Author == "person":
			add(m.Text, any)
		case m.Dir == told:
			add(m.Who.Address+"\n"+m.Text+"\n"+m.Signature, any) // a new one: the card says who named it
		}
	}
	ts, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 AND how LIKE '%@%'`)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		add(t.How, any)
	}
	l, err := s.outsiders(ctx, 100)
	if err != nil {
		return nil, err
	}
	for _, o := range l {
		add(o.Address, any)
	}
	return out, nil
}

const askingOutside = `
Someone outside may know what is missing. Then askOutside is one more way to end, and where you know their address it goes before the others, also for a parcel somebody has to search for: your mail to them, which a colleague reads and sends with one press. It is for what they know or can look up (where a parcel is, whether a part can still be had), at an address that stands under "How we go about it", in a colleague's note, in what they wrote back or in the list below, never at one only the customer names.
- That mail says in a few sentences what we need to know and by when (in two or three working days, if nothing says otherwise), with what they need to find it: our order number, the part, a photo. Of the customer only what they cannot do without; where the parcel is, they need the address on it, whether a part is there, nobody's name. For a part ask also what customers pay for it. In the company's language, or in the one they wrote to us in.
- What they wrote back is for us. Say to the customer what follows from it as our own word; a supplier is not named, the post may be. A price they ask is what we pay, and the customer never hears it. Only one they name for customers (retail price, UVP) may go into the answer, and then before says to look at it; else ask a colleague what the customer pays. Did they answer half of it? Ask them again. Did they send us on to someone else? Ask there, at the address they gave.
- They have not answered in time? Ask once more, shorter. Still nothing? Then handOver: a colleague calls them.
`

// outside is what the agent hears about asking outside; empty: there is nobody it could ask.
func (s *Service) outside(ctx context.Context, r Request, ms []Message) (string, error) {
	l, err := s.reachable(ctx, r, ms)
	if err != nil || len(l) == 0 {
		return "", err
	}
	before, err := s.outsiders(ctx, 15)
	if err != nil || len(before) == 0 {
		return askingOutside + "\n", err
	}
	var b strings.Builder
	b.WriteString(askingOutside + "\nWhom we asked before:\n")
	for _, o := range before {
		fmt.Fprintf(&b, "- %s, on %s: %s\n", strings.TrimSpace(o.Name+" <"+o.Address+">"), o.At[:10], o.About)
	}
	return b.String() + "\n", nil
}

type insideKey struct{}

// inside: a person looks at this one whatever comes of it, so the agent may know how we go about things
// although it answers the topic alone.
func inside(ctx context.Context) bool { return ctx.Value(insideKey{}) != nil }

// shy: on this topic the agent answers alone, so our own ways were kept from it, and there are some that bear
// on what it wants to put to a colleague.
func (s *Service) shy(ctx context.Context, r Request, ms []Message) bool {
	t, err := s.topic(ctx, r.Topic)
	if err != nil || !t.Alone || !t.Released {
		return false
	}
	if strings.TrimSpace(t.How) != "" {
		return true
	}
	if soon, err := s.spoken(ctx); err == nil && soon[t.ID].Tell != nil {
		return true // a colleague has said something on it that nobody has confirmed for everyone
	}
	l, err := s.reachable(ctx, r, ms)
	return err == nil && len(l) > 0
}

// demoWait is how long someone outside takes to answer in the example.
const demoWait = 4 * time.Second

// demoTold answers for them.
func (s *Service) demoTold(ctx context.Context, in sendJob) error {
	q, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Message)
	if err != nil || q.State != "sent" {
		return nil // recalled, or put back to the start
	}
	r, err := s.request(ctx, q.Request)
	if err != nil {
		return err
	}
	text, by := "Guten Tag,\n\nwir haben nachgesehen: Das ist morgen erledigt, spätestens übermorgen.", "Der Kundendienst"
	if strings.Contains(q.Who.Address, "grosshandel") {
		text, by = "Hallo zusammen,\n\nden Kettenschutz haben wir noch zweimal da, Artikel 4471. Er passt für Räder mit 38 Zähnen. Empfohlener Verkaufspreis 24,90 €. Bestellt ihr bis 15 Uhr, ist er übermorgen bei euch.", "Petra Hollmann"
	}
	return s.heardOutside(ctx, mail.Mail{ID: secret() + "@mail.example", From: *q.Who, Subject: "Re: " + q.Subject, InReplyTo: []string{q.MailID}, At: now(), Text: text, Signature: "Viele Grüße\n" + by + "\n" + q.Who.Name}, r, q, nil, false)
}
