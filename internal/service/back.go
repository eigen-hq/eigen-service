package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// An answer that comes back was read by nobody. A full mailbox is only a matter of time, so it goes
// out again by itself; an address that does not exist needs another one, from the customer on the
// page where they asked or from a person here (S-11).

// Back is why an answer did not arrive.
type Back struct {
	Why   string `json:"why" jsonschema:"gone: there is no such address; full: the mailbox is full; refused: their mail server did not take it; box: our own mailbox sends nothing right now, and it leaves by itself once that works; here: it never left us for another reason"`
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
		if x, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE mail_id=? AND dir IN ('out','asked') AND state='sent'`, id); err == nil {
			if x.Dir == asked {
				return s.unheard(ctx, x, back)
			}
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
			b.Says, b.Again = words.T{De: "Das Postfach " + b.To + " ist voll.", En: "The mailbox " + b.To + " is full."}.Both(), store.Time(at)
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
		b.Says = b.says(c.Phone).Both()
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

// stuck: an answer did not even leave. The mail server says no to the customer's address right away, then
// it came back like any other; or it says no to us, then the answer waits for our mailbox.
func (s *Service) stuck(ctx context.Context, r Request, m Message, box string, cause error) error {
	s.Log.Warn("an answer did not go out", "request", r.ID, "error", cause)
	b := refusal(cause, m.to(r))
	if m.Dir == asked {
		if b.Says = b.says("").Both(); onUs(b.Why) {
			b.Says = reason(cause)
		}
		return s.unheard(ctx, m, b)
	}
	if m.Dir == between { // only a word in the meantime: the answer itself is still to come
		b.Says = fault.Of(cause).Both().Error
		return s.DB.Update(ctx, "message", m.ID, store.Set{"state": "failed", "back": b})
	}
	switch {
	case onUs(b.Why) && b.Why != "box":
		b.Says = reason(cause)
	case b.Why != "box":
		return s.cameBack(ctx, m, b)
	case box == "":
		b.Says = words.T{De: "Es ist kein Postfach mehr verbunden. Sobald eines verbunden ist, geht die Antwort von selbst hinaus.", En: "No mailbox is connected any more. Once one is, the answer leaves by itself."}.Both()
	default:
		b.Says = words.T{De: "Es liegt an uns: Von " + box + " kann ich gerade nichts senden. Verbinde das Postfach neu, dann geht die Antwort von selbst hinaus.", En: "It is on our side: I cannot send from " + box + " right now. Connect the mailbox again, and the answer leaves by itself."}.Both()
	}
	return s.lost(ctx, r, m, b)
}

// reason is what went wrong and what helps, for whoever reads it later.
func reason(cause error) string {
	said := fault.Of(cause).Both()
	return strings.TrimSpace(said.Error + " " + said.Next)
}

// onUs: the customer's address has nothing to do with it.
func onUs(why string) bool { return why == "here" || why == "box" }

var (
	notFrom = regexp.MustCompile(`(?i)\b(not|n't) (allowed|authori[sz]ed|permitted|own)\b[^.;]{0,40}\b(send|sender|from|relay)|sender\b[^.;]{0,60}\b(reject|denied|not owned|not allowed|refused)|sendasdenied|relay(ing)?( access)? denied|authentication (is )?required`)
	notTo   = regexp.MustCompile(`(?i)(user|recipient|mailbox|address|account|domain)\b[^.;]{0,40}(unknown|not found|does(n't| not) exist|no longer|disabled|invalid)|(no such|unknown|invalid) (user|recipient|mailbox|address|domain)|\bno mx\b|nxdomain`)
)

// refusal reads what our own mail server said when it did not take an answer to this address.
func refusal(cause error, to string) Back {
	f := fault.Of(cause)
	b := Back{Why: "here", To: to, Raw: f.Say("en").Raw}
	var e *smtp.SMTPError
	answered := errors.As(cause, &e)
	switch f.Code {
	case "no-box", "no-cell-mail", "mailbox-refused", "mailbox-gone", "mailbox-no-passwords", "mailbox-not-allowed":
		b.Why = "box"
	case "mailbox-away":
		if !answered {
			b.Why = "box"
		}
	}
	if !answered {
		return b
	}
	if b.Raw = strings.TrimSpace(e.Message); !strings.HasPrefix(b.Raw, itoa(int64(e.Code))) {
		b.Raw = itoa(int64(e.Code)) + " " + b.Raw
	}
	class, detail := e.EnhancedCode[1], e.EnhancedCode[2]
	switch {
	case b.Why == "box", f.Code == "mail-too-big":
	case class == 1 && (detail == 7 || detail == 8), class == 7 && detail == 60, e.Code == 530, e.Code == 535, notFrom.MatchString(e.Message):
		b.Why = "box"
	case class == 2 && detail == 2:
		b.Why = "full"
	case class == 1, class == 4 && detail == 4, notTo.MatchString(e.Message):
		b.Why = "gone"
	case class == 2, class == 4 && detail == 1, strings.Contains(strings.ToLower(e.Message), "recipient"), to != "" && strings.Contains(strings.ToLower(e.Message), strings.ToLower(to)):
		b.Why = "refused"
	}
	return b
}

// How long an answer waits for a mail server that does not answer, or says "later", and how often it asks.
const (
	askAgainIn = 5 * time.Minute
	longEnough = 24 * time.Hour
)

// notTaken: a mail server did not take an answer. What passes by itself is waited for; a person hears of the rest.
func (s *Service) notTaken(ctx context.Context, r Request, m Message, b Box, cause error) error {
	passes := true // away, or it says "later"
	switch fault.Of(cause).Code {
	case "mail-refused", "mail-too-big", "mailbox-refused", "mailbox-gone", "mailbox-no-passwords", "mailbox-not-allowed":
		passes = false
	}
	due := cmp.Or(m.SendAt, m.At)
	switch {
	case s.young(b) && onUs(refusal(cause, m.to(r)).Why):
		return fault.Of(cause).After(15 * time.Second)
	case passes && now().Sub(store.Parse(due)) < longEnough:
		return fault.Of(cause).After(askAgainIn)
	}
	return s.stuck(ctx, r, m, b.Address, cause)
}

// lost brings an answer nobody got back to a person, with the reason.
func (s *Service) lost(ctx context.Context, r Request, m Message, b Back) error {
	// Where the right address is plain, one yes puts it right and sends the answer there.
	a := Answer{Request: r.ID, Text: m.Text, To: b.Meant, Subject: r.Subject, Written: day(store.Parse(m.At).In(s.Config.Zone)), Topics: m.Topics, Files: m.FileIDs, Draft: m.Draft}
	raw, err := json.Marshal(a)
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
			Title: s.written(ctx, r, a).Both(), Why: words.T{De: "Die letzte Antwort kam nicht an. ", En: "The last answer did not arrive. "}.Both() + b.Says})
		return err
	})
}

// freed has the answers leave that waited only for this mailbox: they have their yes.
func (s *Service) freed(ctx context.Context, b Box) error {
	l, err := store.All[Message](ctx, s.DB, `SELECT * FROM message WHERE dir='out' AND state='failed' AND json_extract(back,'$.why')='box'`)
	if err != nil {
		return err
	}
	for _, m := range l {
		r, err := s.request(ctx, m.Request)
		if err != nil {
			return err
		}
		if x, err := s.boxFor(ctx, r); err != nil || x.ID != b.ID {
			continue
		}
		if err := s.Jobs.Add(ctx, "again", itoa(m.ID), sendJob{m.ID}, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}

// untouched says whether an answer that waits for our mailbox still lies there as it was released. One
// somebody changed, or that speaks of a "today" gone by, needs a person's eyes again.
func (s *Service) untouched(ctx context.Context, r Request, m Message) bool {
	p, err := store.One[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE ref=? AND op='sendAnswer' AND state IN ('open','later')`, ref(r.ID))
	var a Answer
	if err != nil || r.State != You || json.Unmarshal(p.Input, &a) != nil || a.Text != m.Text {
		return false
	}
	return len(daysOff(s.calendar(a, proof.Check(a.Text, nil)), "en")) == 0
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
	waited := m.Back != nil && m.Back.Why == "box"
	if waited && !s.untouched(ctx, r, m) {
		return nil
	}
	box, err := s.boxFor(ctx, r)
	if err != nil {
		return s.stuck(ctx, r, m, "", err)
	}
	ctx = store.Begin(ctx, &store.Act{Op: "sendAgain", Title: words.T{De: "Noch einmal gesendet", En: "Sent once more"}, Counter: "recallAnswer"})
	note(ctx, r)
	return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "leaving", "send_at": store.Now(), "back": "", "tries": m.Tries + 1, "mail_id": mail.NewID(box.Address)}); err != nil {
			return err
		}
		if waited {
			if err := s.DB.Update(ctx, "request", r.ID, store.Set{"state": Waiting, "waits_since": ""}); err != nil {
				return err
			}
			if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
				return err
			}
		}
		return s.Jobs.Add(ctx, "send", itoa(m.ID), sendJob{m.ID}, time.Time{})
	})
}

// backOf is why the last answer did not arrive, nil when it did or when they wrote by mail since.
func backOf(ms []Message) *Back {
	var out *Back
	for _, m := range ms {
		switch {
		case m.Dir == "out" && m.State == "failed":
			out = m.Back
		case m.Dir == "out", m.Dir == "in" && (m.Via == string(ByMail) || m.Via == doubtful || m.Via == junked):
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
		// Where they called from goes along: the one we know may have another number.
		if _, _, err := s.DB.Exec(ctx, `UPDATE request SET customer=?1, phone=CASE WHEN phone='' AND ?3<>(SELECT phone FROM customer WHERE id=?1) THEN ?3 ELSE phone END WHERE customer=?2`, o, c.ID, c.Phone); err != nil {
			return c, err
		}
		return s.customer(ctx, o)
	}
	if err := s.DB.Update(ctx, "customer", c.ID, store.Set{"email": a}); err != nil {
		return c, err
	}
	return s.customer(ctx, c.ID)
}

// unsent: nothing has left yet for the address somebody typed on the page, so whoever has the link can still
// put it right: nobody but them has it. Once a mail is out, the link lies in it. A call brings nobody the link, so a
// number stays theirs to put right until we reached them there.
func unsent(r Request, ms []Message) bool {
	return r.Channel == ByPage && r.Joined == 0 && r.Email+r.Phone != "" && !slices.ContainsFunc(ms, func(m Message) bool {
		return m.Dir == "in" && m.Via != string(ByPage) || m.Dir == "called" && m.Via == "reached" ||
			(m.Dir == "out" || m.Dir == between) && m.Via != string(ByPhone) && (m.State != "leaving" || m.Tries > 0)
	})
}

// elsewhere: on the page where they asked, a customer puts right where the answer goes, or gives a number to be called
// at instead. Only this request moves: whoever typed an address here before may be someone else.
func (s *Service) elsewhere(ctx context.Context, r Request, a string) error {
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	b, tel := backOf(ms), letter.Phone(a)
	switch a = letter.Address(a).Address; {
	case a == "" && b != nil:
		return badAddress()
	case a+tel == "":
		return noWhere()
	}
	if b == nil && unsent(r, ms) && (a != r.Email || tel != "" && tel != r.Phone) {
		return s.correct(ctx, r, ms, a, tel)
	}
	if b == nil || r.Channel != ByPage {
		return nil // it arrived after all
	}
	if slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && m.Via != string(ByPage) }) {
		return nil // whoever wrote by mail wrote about themselves: that is not for someone who only has this link
	}
	if err := s.mayAsk(ctx, a); err != nil {
		return err
	}
	if a == b.To && b.Why == "gone" {
		return fault.New(409, "same-address", "Dort kommt nichts an. | Diese Adresse gibt es nicht, unsere Mail kam zurück. | Bitte noch einmal genau hinsehen, oder eine andere nehmen.",
			"Nothing arrives there. | This address does not exist, our mail came back. | Please look closely once more, or take another one.")
	}
	return s.act(ctx, "elsewhere", words.T{De: "Mailadresse berichtigt", En: "Put the mail address right"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			// What we know of whoever had the address before says nothing about who has this one.
			p, err := s.person(ctx, came{who: mail.Who{Name: asker(r, ms), Address: a}, channel: ByPage})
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

// correct puts right where the answer to a question goes, as long as nothing went there: to a mail address, or to a
// number where a person calls.
func (s *Service) correct(ctx context.Context, r Request, ms []Message, a, tel string) error {
	if err := s.mayAsk(ctx, a+tel); err != nil {
		return err
	}
	return s.act(ctx, "elsewhere", words.T{De: "Adresse berichtigt", En: "Put the address right"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			note(ctx, r)
			gist := strings.TrimPrefix(r.Gist, s.wantsCall(r, ""))
			// Whom we know only from this question had the wrong one all along; everyone else keeps theirs.
			n, err := store.One[int](ctx, s.DB, `SELECT (SELECT count(*) FROM request WHERE customer=?1)+(SELECT count(*) FROM customer WHERE email=?2 AND (?2<>'' OR phone=?3) AND id<>?1)`, r.Customer, a, tel)
			if err != nil {
				return err
			}
			if n == 1 {
				set := store.Set{"email": a}
				if tel != "" {
					set["phone"] = tel
				}
				err = s.DB.Update(ctx, "customer", r.Customer, set)
			} else {
				var p Customer
				if p, err = s.person(ctx, came{who: mail.Who{Name: self(ms), Address: a}, phone: tel, channel: ByPage}); err != nil {
					return err
				}
				err = s.DB.Update(ctx, "request", r.ID, store.Set{"customer": p.ID})
			}
			if err != nil {
				return err
			}
			if err := s.DB.Update(ctx, "request", r.ID, store.Set{"phone": ""}); err != nil { // what they put in now holds
				return err
			}
			now, err := s.request(ctx, r.ID)
			if err != nil {
				return err
			}
			set := store.Set{"gist": first(s.wantsCall(now, gist), 200)}
			if tel != "" { // nobody but a person calls
				set["person"], set["kinds"] = true, kindsOf([]gate.Kind{gate.Person}, now.Kinds)
			}
			if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
				return err
			}
			if r.Phone != "" && tel != "" { // what lies ready names the number to call, too
				if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET title=replace(title,?1,?2), why=replace(why,?1,?2) WHERE ref=?3 AND state IN ('open','later','failed')`, r.Phone, tel, ref(r.ID)); err != nil {
					return err
				}
			}
			return s.reindex(ctx, r.ID)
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
var inHouse = regexp.MustCompile(`(?i)\.(local|internal|localhost|lan|home|corp|svc|cluster|intranet)$`)

// Doubt is a question back about an address before a question is sent to it.
type Doubt struct {
	Meant string `json:"meant,omitempty"` // the one they probably meant
	Dead  bool   `json:"dead,omitempty"`  // nothing arrives at the one they typed
	Never bool   `json:"never,omitempty"` // no address looks like that: saying it is right makes it none
}

// doubt asks back about an address that looks wrong. sure: they said it is right as it is, and that settles
// it unless there is no such address at all.
func (s *Service) doubt(ctx context.Context, a string, sure bool) *Doubt {
	_, domain, _ := strings.Cut(a, "@")
	d := Doubt{Never: !letter.Ends(domain)}
	if sure && !d.Never {
		return nil
	}
	meant, sure := letter.Meant(a)
	if d.Dead = d.Never; !d.Never && !s.Demo && domain == strings.Map(ascii, domain) {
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
