package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// An answer that comes back was read by nobody. A full mailbox is only a matter of time, so it goes
// out again by itself; an address that does not exist needs another one, from the customer on the
// page where they asked or from a person here (S-11).

// Back is why an answer did not arrive.
type Back struct {
	Why   string `json:"why" jsonschema:"gone: there is no such address; full: the mailbox is full; refused: their mail server did not take it; here: it never left us"`
	To    string `json:"to,omitempty" jsonschema:"the address it was for"`
	Says  string `json:"says" jsonschema:"the reason and what helps, for a person"`
	Meant string `json:"meant,omitempty" jsonschema:"the address they probably meant"`
	Again string `json:"again,omitempty" jsonschema:"when it goes out once more by itself"`
	Raw   string `json:"raw,omitempty" jsonschema:"what the mail server said"`
}

// mostTries is how often an answer goes out again by itself: after one day, then after two more.
const mostTries = 2

// returned takes in a mail server's report on a mail of ours.
func (s *Service) returned(ctx context.Context, m mail.Mail) error {
	b := m.Returned
	if len(b.To) == 0 {
		return nil // only late: their mail server is asked again and again
	}
	back := Back{Why: b.Why, To: b.To[0], Raw: b.Raw}
	if !strings.Contains(back.Raw, " ") { // a bare code: the words stand in the mail itself
		back.Raw = strings.TrimSpace(back.Raw + " " + first(m.Text, 400))
	}
	for _, id := range b.IDs {
		if x, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE mail_id=? AND dir='out' AND state='sent'`, id); err == nil {
			return s.cameBack(ctx, x, back)
		}
	}
	if len(b.IDs) > 0 {
		return nil // about a mail we do not know from here
	}
	// It names none of our mails, only the address, and that anyone can write. So nothing changes, and
	// whoever looks at the request reads it there.
	x, err := store.One[Message](ctx, s.DB, `SELECT m.* FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer
		WHERE c.email=? AND m.dir='out' AND m.via='mail' AND m.state='sent' AND m.at<=? AND m.at>? ORDER BY m.id DESC LIMIT 1`, b.To[0], store.Time(m.At), store.Time(m.At.AddDate(0, 0, -6)))
	if err != nil {
		return nil
	}
	said := words.T{De: "Ein Mailserver meldet, dass unsere Antwort an " + back.To + " nicht ankam. Er nennt sie nicht genau, deshalb kann das auch jemand anderes geschrieben haben. Kommt nichts zurück, ruf am besten kurz an.",
		En: "A mail server reports that our answer to " + back.To + " did not arrive. It does not name it exactly, so someone else may have written this. If nothing comes back, best give them a call."}.In(s.Lang())
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=? AND id>? AND dir='note' AND author='agent' AND text=?`, x.Request, x.ID, said); err != nil || n > 0 {
		return err // once is enough
	}
	return s.act(ctx, "bounced", words.T{De: "Meldung über eine Antwort", En: "A report about an answer"}, func(ctx context.Context) error {
		_, err := s.DB.Insert(ctx, "message", store.Set{"request": x.Request, "dir": "note", "author": "agent", "via": "mail", "text": said, "at": store.Now()})
		return err
	})
}

// cameBack keeps that an answer did not arrive, and sees to another way.
func (s *Service) cameBack(ctx context.Context, m Message, b Back) error {
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return err
	}
	c, err := s.customer(ctx, r.Customer)
	if err != nil {
		return err
	}
	return s.act(ctx, "bounced", words.T{De: "Antwort kam zurück", En: "An answer came back"}, func(ctx context.Context) error {
		note(ctx, r)
		if b.Why == "full" && m.Tries < mostTries {
			at := now().Add(time.Duration(m.Tries+1) * 24 * time.Hour)
			b.Says, b.Again = words.T{De: "Das Postfach " + b.To + " ist voll.", En: "The mailbox " + b.To + " is full."}.In(s.Lang()), store.Time(at)
			return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "failed", "back": b}); err != nil {
					return err
				}
				return s.Jobs.Add(ctx, "again", itoa(m.ID), sendJob{m.ID}, at)
			})
		}
		if b.Meant, err = s.meant(ctx, r, b.To); err != nil {
			return err
		}
		b.Says = b.says(c.Phone).In(s.Lang())
		return s.lost(ctx, r, m, b)
	})
}

func (b Back) says(phone string) words.T {
	_, domain, _ := strings.Cut(b.To, "@")
	out := map[string]words.T{
		"gone": {De: "Die Adresse " + b.To + " gibt es nicht.", En: "There is no address " + b.To + "."},
		"full": {De: "Das Postfach " + b.To + " ist seit Tagen voll.", En: "The mailbox " + b.To + " has been full for days."},
	}[b.Why]
	if out.De == "" {
		out = words.T{De: "Der Mailserver von " + domain + " hat sie nicht angenommen.", En: "The mail server of " + domain + " did not take it."}
	}
	switch {
	case b.Meant != "":
		out.De += " Gemeint ist wohl " + b.Meant + "."
		out.En += " They probably meant " + b.Meant + "."
	case phone != "":
		out.De += " Ruf am besten kurz an: " + phone + "."
		out.En += " Best give them a call: " + phone + "."
	case b.Why == "gone":
		out.De += " Vielleicht ist sie vertippt."
		out.En += " Perhaps it has a typo."
	}
	return out
}

// meant looks for the right address: one the customer named themselves, or the provider they missed
// by a letter.
func (s *Service) meant(ctx context.Context, r Request, to string) (string, error) {
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return "", err
	}
	ours := s.ours(ctx)
	found := map[string]bool{}
	last := ""
	for _, m := range ms {
		if m.Dir != "in" {
			continue
		}
	named:
		for _, a := range letter.Addresses(m.Text + "\n" + m.Signature) {
			for _, o := range append(ours, to) {
				if strings.EqualFold(o, a) {
					continue named
				}
			}
			found[a], last = true, a
		}
	}
	if len(found) == 1 {
		return last, nil
	}
	a, _ := letter.Meant(to)
	return a, nil
}

// stuck: an answer did not even leave.
func (s *Service) stuck(ctx context.Context, r Request, m Message, cause error) error {
	said := fault.Of(cause).Say(s.Lang())
	s.Log.Warn("an answer did not go out", "request", r.ID, "error", cause)
	return s.lost(ctx, r, m, Back{Why: "here", To: r.Email, Says: strings.TrimSpace(said.Error + " " + said.Next), Raw: said.Raw})
}

// lost brings an answer nobody got back to a person, with the reason.
func (s *Service) lost(ctx context.Context, r Request, m Message, b Back) error {
	raw, err := json.Marshal(Answer{Request: r.ID, Text: m.Text, Topics: m.Topics, Files: m.FileIDs, Draft: m.Draft})
	if err != nil {
		return err
	}
	return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "failed", "back": b}); err != nil {
			return err
		}
		n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=? AND id>? AND dir='out' AND state<>'failed'`, r.ID, m.ID)
		if err != nil || n > 0 || r.Happy > 0 {
			return err // they have a later answer, or read this one on the page
		}
		if r.State == You || r.State == Working {
			return nil // they wrote again: the next answer is on its way, and says that this one did not arrive
		}
		if err := s.DB.Update(ctx, "request", r.ID, store.Set{"state": You, "waits_since": store.Now(), "done_at": "", "why": ""}); err != nil {
			return err
		}
		weight := 30
		if r.Channel == ByPage {
			weight = 10 // it stands on the page where they asked, too
		}
		_, err = s.Desk.Propose(ctx, desk.Proposal{Op: "sendAnswer", Input: raw, Kind: "sendAnswer", Ref: ref(r.ID), For: r.Owner, Rank: rank(r) + weight,
			Title: words.T{De: "Antwort an " + r.Name + " kam nicht an", En: "The answer to " + r.Name + " did not arrive"}.In(s.Lang()), Why: b.Says})
		return err
	})
}

// again sends an answer that came back once more.
func (s *Service) again(ctx context.Context, in sendJob) error {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Message)
	if err != nil || m.State != "failed" {
		return nil // forgotten, or on its way
	}
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=? AND id>? AND dir='out' AND state<>'failed'`, m.Request, m.ID); err != nil || n > 0 {
		return err // a later answer went out
	}
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return err
	}
	box, err := s.boxFor(ctx, r)
	if err != nil {
		return s.stuck(ctx, r, m, err)
	}
	return s.act(ctx, "sendAgain", words.T{De: "Noch einmal gesendet", En: "Sent once more"}, func(ctx context.Context) error {
		note(ctx, r)
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "leaving", "send_at": store.Now(), "back": "", "tries": m.Tries + 1, "mail_id": mail.NewID(box.Address)}); err != nil {
				return err
			}
			return s.Jobs.Add(ctx, "send", itoa(m.ID), sendJob{m.ID}, time.Time{})
		})
	})
}

// backOf is why the last answer did not arrive, nil when it did or when they wrote by mail since.
func backOf(ms []Message) *Back {
	var out *Back
	for _, m := range ms {
		switch {
		case m.Dir == "out" && m.State == "failed":
			out = m.Back
		case m.Dir == "out", m.Dir == "in" && (m.Via == string(ByMail) || m.Via == doubtful):
			out = nil
		}
	}
	return out
}

// address gives a customer another mail address. Who has it already is the same person: their
// requests belong together.
func (s *Service) address(ctx context.Context, c Customer, a string) (Customer, error) {
	if a = letter.Address(a).Address; a == "" {
		return c, badAddress()
	}
	if o, err := store.One[int64](ctx, s.DB, `SELECT id FROM customer WHERE email=? AND id<>?`, a, c.ID); err == nil {
		if _, _, err := s.DB.Exec(ctx, `UPDATE request SET customer=? WHERE customer=?`, o, c.ID); err != nil {
			return c, err
		}
		return s.customer(ctx, o)
	}
	if err := s.DB.Update(ctx, "customer", c.ID, store.Set{"email": a}); err != nil {
		return c, err
	}
	return s.customer(ctx, c.ID)
}

// elsewhere: on the page where they asked, a customer puts right where the answer goes. Only this
// request moves: whoever typed an address here before may be someone else.
func (s *Service) elsewhere(ctx context.Context, r Request, a string) error {
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	b := backOf(ms)
	if a = letter.Address(a).Address; a == "" {
		return badAddress()
	}
	if b == nil || r.Channel != ByPage {
		return nil // it arrived after all
	}
	if from := ""; !slices.ContainsFunc(ms, func(m Message) bool { // the answer to a mail is for its sender, not for who has this link
		if m.Dir == "in" {
			from = m.Via
		}
		return m.State == "failed" && m.Back != nil && *m.Back == *b && from == string(ByPage)
	}) {
		return nil
	}
	if a == b.To && b.Why == "gone" {
		return fault.New(409, "same-address", "Dort kommt nichts an. | Diese Adresse gibt es nicht, unsere Mail kam zurück. | Bitte noch einmal genau hinsehen, oder eine andere nehmen.",
			"Nothing arrives there. | This address does not exist, our mail came back. | Please look closely once more, or take another one.")
	}
	return s.act(ctx, "elsewhere", words.T{De: "Mailadresse berichtigt", En: "Put the mail address right"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			c, err := s.customer(ctx, r.Customer)
			if err != nil {
				return err
			}
			p, err := s.person(ctx, came{who: mail.Who{Name: c.Name, Address: a}, phone: c.Phone, company: c.Company})
			if err != nil {
				return err
			}
			note(ctx, r)
			if err := s.DB.Update(ctx, "request", r.ID, store.Set{"customer": p.ID, "state": Waiting, "waits_since": "", "last_at": store.Now()}); err != nil {
				return err
			}
			if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
				return err
			}
			for i := len(ms) - 1; i >= 0; i-- {
				if ms[i].State != "failed" {
					continue
				}
				if _, err := s.Jobs.Drop(ctx, "again", itoa(ms[i].ID)); err != nil {
					return err
				}
				return s.again(ctx, sendJob{ms[i].ID})
			}
			return nil
		})
	})
}

// takesMail says whether anything can arrive at a domain. Only a clear no counts: a name server that
// does not answer says nothing.
var takesMail = func(ctx context.Context, domain string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	none := func(err error) bool {
		var d *net.DNSError
		return errors.As(err, &d) && d.IsNotFound
	}
	mx, err := net.DefaultResolver.LookupMX(ctx, domain+".")
	if err == nil {
		return len(mx) != 1 || mx[0].Host != "." // the way a domain says it takes no mail (RFC 7505)
	}
	if !none(err) {
		return true
	}
	_, err = net.DefaultResolver.LookupHost(ctx, domain+".") // without a mail server of its own, the domain itself counts
	return !none(err)
}

// inHouse are names no mail from outside ever reaches. They are not even looked up: whether one exists
// here is nobody's business.
var inHouse = regexp.MustCompile(`(?i)^[^.]*$|\.(local|internal|localhost|lan|home|corp|svc|cluster|intranet)$`)

// Doubt is a question back about an address before a question is sent to it.
type Doubt struct {
	Meant string `json:"meant,omitempty"` // the one they probably meant
	Dead  bool   `json:"dead,omitempty"`  // nothing arrives at the one they typed
}

func (s *Service) doubt(ctx context.Context, a string) *Doubt {
	_, domain, _ := strings.Cut(a, "@")
	var d Doubt
	meant, sure := letter.Meant(a)
	if !s.Demo && domain == strings.Map(ascii, domain) {
		d.Dead = inHouse.MatchString(domain) || !takesMail(ctx, domain)
	}
	if d.Meant = meant; !d.Dead && !sure {
		return nil
	}
	return &d
}

func ascii(r rune) rune {
	if r > 127 {
		return -1
	}
	return r
}
