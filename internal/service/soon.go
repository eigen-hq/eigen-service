package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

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

// Silence is what people mind most. Whoever still waits after some hours hears once that their
// request is here and who answers (S-16, receipt.go). No model and no promise; the customer waits on
// as before, and nobody here sees less to do for it.

func (s *Service) soonOps() {
	op.Add(s.R, op.Op{Name: "tellWhoWaits", Kind: op.Reach, Rare: true, Title: words.T{De: "Bescheid geben, wenn es dauert", En: "Say so when it takes longer"},
		About: "Sends whoever still waits after some hours one short mail: it arrived, a person answers, and mostly by when. Once per request, in fixed words, by day only; who writes by mail of something dangerous gets it at once, with what to leave until then. Zero hours switch it off."},
		func(ctx context.Context, in soonIn) (House, error) {
			if in.Hours < 0 || in.Hours > 72 {
				return House{}, fault.Bad("Nach wie vielen Stunden? | | Zwischen einer und 72, oder 0, damit ich nichts schreibe.", "After how many hours? | | Between one and 72, or 0 so I write nothing.")
			}
			if err := s.DB.Update(ctx, "house", 1, store.Set{"soon": in.Hours}); err != nil {
				return House{}, err
			}
			if err := s.Desk.Drop(ctx, "house/soon", ""); err != nil {
				return House{}, err
			}
			return s.house(ctx)
		},
		op.Card(func(ctx context.Context, in soonIn) (string, string) {
			return words.T{De: fmt.Sprintf("Kunden nach %d Stunden Bescheid geben, dass jemand dran ist", in.Hours), En: fmt.Sprintf("Tell customers after %d hours that someone is on it", in.Hours)}.Both(), "house/soon"
		}))
}

type soonIn struct {
	Hours int `json:"hours" jsonschema:"after how many hours; 0 switches it off"`
}

// waitsOn are those who wait that long for a person and have heard nothing yet. Who wrote us of a danger hears at once.
// Nobody hears late that their question of last week arrived.
func (s *Service) waitsOn(ctx context.Context, hours int) ([]Request, error) {
	return s.list(ctx, `WHERE (r.state='you' OR r.state='waiting' AND r.asks<>'') AND r.waits_since<>'' AND (r.waits_since<? OR r.channel='mail' AND r.kinds LIKE '%"danger"%') AND r.waits_since>? AND r.heard_at='' AND c.email<>'' AND r.channel IN ('mail','page')
		AND NOT EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND (m.dir IN ('out','between') AND m.state='leaving' OR m.dir='in' AND m.via IN ('doubt','junk','talk'))) ORDER BY r.waits_since LIMIT 30`,
		store.Time(now().Add(-time.Duration(hours)*time.Hour)), store.Time(now().Add(-time.Duration(hours+24)*time.Hour)))
}

// stillOn tells whoever waits that a person is on it, or suggests to do so once someone waited a day.
func (s *Service) stillOn(ctx context.Context) error {
	hour := now().In(s.Config.Zone).Hour()
	night := hour < 7 || hour >= 21 // nobody believes then that a person is on it
	h, err := s.house(ctx)
	if err != nil {
		return err
	}
	if h.Soon == 0 {
		if night {
			return nil
		}
		return s.offerSoon(ctx)
	}
	l, err := s.waitsOn(ctx, h.Soon)
	if err != nil {
		return err
	}
	for _, r := range l {
		if night && !slices.Contains(r.Kinds, gate.Danger) {
			continue
		}
		if err := s.sayOnIt(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

// offered is after how many hours the card suggests it.
const offered = 4

// offerSoon asks once, whatever they say, and as long as nobody has, the card says how many it is about now.
func (s *Service) offerSoon(ctx context.Context) error {
	was, err := store.All[struct {
		ID         int64
		State, Why string
	}](ctx, s.DB, `SELECT id, state, why FROM proposal WHERE ref='house/soon'`)
	if err != nil || len(was) > 0 && was[0].State != "open" {
		return err
	}
	long, err := s.waitsOn(ctx, 24)
	if err != nil || len(was) == 0 && len(long) == 0 {
		return err
	}
	l, err := s.waitsOn(ctx, offered)
	if err != nil {
		return err
	}
	why := words.T{De: "Wer länger wartet, weiß nicht, ob die Nachricht angekommen ist. Nach vier Stunden schreibe ich dann einmal, dass sie da ist und wer antwortet.", En: "Whoever waits longer does not know whether their message arrived. After four hours I would write once that it is here and who answers."}
	switch n := len(l); {
	case n == 1:
		why.De, why.En = why.De+" Einer Person, die jetzt so lange wartet, schreibe ich das gleich.", why.En+" One person has been waiting that long now and hears it right away."
	case n > 1:
		why.De, why.En = why.De+fmt.Sprintf(" %d Menschen, die jetzt so lange warten, schreibe ich das gleich.", n), why.En+fmt.Sprintf(" %d people have been waiting that long now and hear it right away.", n)
	}
	if len(was) > 0 {
		if was[0].Why == why.Both() {
			return nil
		}
		_, _, err = s.DB.Exec(ctx, `UPDATE proposal SET why=? WHERE id=? AND state='open'`, why.Both(), was[0].ID)
		return err
	}
	return s.act(ctx, "tellWhoWaits", words.T{De: "Etwas vorgeschlagen", En: "Suggested something"}, func(ctx context.Context) error {
		_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "tellWhoWaits", Input: fmt.Appendf(nil, `{"hours":%d}`, offered), Kind: "soon", Ref: "house/soon", Rank: 12,
			Title:   words.T{De: "Soll ich Bescheid geben, wenn es länger dauert?", En: "Shall I say so when it takes longer?"}.Both(),
			Why:     why.Both(),
			Without: words.T{De: "Kunden hören erst mit der Antwort von uns.", En: "Customers first hear from us with the answer."}.Both()})
		return err
	})
}

func (s *Service) sayOnIt(ctx context.Context, r Request) error {
	if _, err := s.boxFor(ctx, r); err != nil {
		return nil // no way to write to anyone yet; that is said elsewhere
	}
	// Whoever writes ten times hears it once a day. So does someone whose address another one keeps typing.
	if n, err := s.wroteTo(ctx, r.Email, "rule"); err != nil || n > 0 {
		return errors.Join(err, s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": store.Now()}))
	}
	text, err := s.receipt(ctx, r)
	if err != nil {
		return err
	}
	return s.act(ctx, "sayOnIt", words.T{De: "Bescheid gegeben, dass jemand dran ist", En: "Said that someone is on it"}, func(ctx context.Context) error {
		return s.word(ctx, r, store.Set{"author": "rule", "text": text, "signature": strings.TrimSpace(s.Company(ctx) + "\n\n" + s.way(ctx, r))}, now())
	})
}

// subject is what stands above a mail about their message. Who asked on the page gave none; their words do
// not go in its place, since the address may be someone else's. Where nobody read the mail, neither do those
// of anyone who only says who they are.
func (s *Service) subject(ctx context.Context, r Request, m Message, unread bool) string {
	if said := orElse(m.Subject, r.Subject); said != "" && !(unread && m.claimed()) {
		return letter.WithNumber(said, r.ID)
	}
	return letter.Begins(words.T{De: "Antwort von " + s.Company(ctx), En: "An answer from " + s.Company(ctx)}.In(orElse(r.Lang, s.Lang())), r.ID)
}

// word sends something that is no answer yet: whoever has to do something still has to.
func (s *Service) word(ctx context.Context, r Request, set store.Set, leaves time.Time) error {
	box, err := s.boxFor(ctx, r)
	if err != nil {
		return err
	}
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	unread := set["author"] != "person"
	maps.Copy(set, store.Set{"request": r.ID, "dir": between, "via": "mail", "mail_id": mail.NewID(box.Address), "topic": 0,
		"state": "leaving", "send_at": store.Time(leaves), "at": store.Now(), "subject": s.subject(ctx, r, Message{}, unread)})
	if len(ms) > 0 && set["author"] == "rule" { // it is no answer yet, and does not look like one
		set["subject"] = letter.Begins(words.T{De: "Nachricht an " + s.Company(ctx), En: "Your message to " + s.Company(ctx)}.In(orElse(r.Lang, s.Lang())), r.ID)
	}
	for _, m := range ms {
		if m.Dir == "in" && m.MailID != "" {
			set["refs"], set["subject"] = append(append([]string{}, m.Refs...), m.MailID), s.subject(ctx, r, m, unread)
		}
	}
	return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		note(ctx, r)
		id, err := s.DB.Insert(ctx, "message", set)
		if err != nil {
			return err
		}
		if err := s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": store.Now()}); err != nil {
			return err
		}
		return s.Jobs.Add(ctx, "send", itoa(id), sendJob{id}, leaves)
	})
}

type wordIn struct {
	Request int64  `json:"request"`
	Text    string `json:"text" jsonschema:"one to three sentences in their language, from the greeting on, without closing words and name: that it is here, who looks at it, what they should do or leave until then"`
	Ours    string `json:"ours,omitempty" jsonschema:"where that is another language than the company's: the same in the company's"`
}

// mayHear says what stands in the way of telling them something at once.
func mayHear(r Request, text string) error {
	switch {
	case strings.TrimSpace(text) == "":
		return fault.Bad("Was soll darin stehen? | | Ein Satz genügt.", "What should it say? | | One sentence is enough.")
	case r.Email == "":
		return fault.New(409, "no-address", r.Name+" hat keine Mailadresse. | | Ruf kurz an, oder trag eine Adresse ein.", r.Name+" has no mail address. | | Give them a call, or put in an address.").Then("changeAddress")
	}
	return nil
}

// sendWord tells a customer something at once while a colleague is still at it.
func (s *Service) sendWord(ctx context.Context, in wordIn) (Request, error) {
	r, err := s.request(ctx, in.Request)
	if err != nil {
		return r, err
	}
	in.Text = strings.TrimSpace(in.Text)
	if err := mayHear(r, in.Text); err != nil {
		return r, err
	}
	me := who.From(ctx)
	if err := s.word(ctx, r, store.Set{"author": "person", "by_sub": me.Sub, "by_name": me.Name, "text": in.Text, "ours": in.Ours, "signature": s.ending(ctx, r, me, false, in.Text)}, now().Add(personWait)); err != nil {
		return r, err
	}
	// What the card offered is said.
	if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET input=json_remove(input,'$.meanwhile','$.meanwhileOurs') WHERE ref=? AND op IN ('tellAgent','askOutside') AND state IN ('open','later','timed','failed')`, ref(r.ID)); err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}

// unsay takes back a word in the meantime that has not left. It stands ready again where it was offered.
func (s *Service) unsay(ctx context.Context, r Request, m Message, left error) (Request, error) {
	err := s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE id=? AND state='leaving' AND send_at<>''`, m.ID); err != nil || n == 0 {
			return errors.Join(err, left)
		}
		note(ctx, r)
		if err := s.DB.Delete(ctx, "message", m.ID); err != nil {
			return err
		}
		if _, err := s.Jobs.Drop(ctx, "send", itoa(m.ID)); err != nil {
			return err
		}
		heard, err := store.One[string](ctx, s.DB, `SELECT coalesce(max(at),'') FROM message WHERE request=? AND dir='between'`, r.ID)
		if err != nil {
			return err
		}
		if err := s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": heard}); err != nil {
			return err
		}
		_, _, err = s.DB.Exec(ctx, `UPDATE proposal SET input=json_set(input,'$.meanwhile',?,'$.meanwhileOurs',?) WHERE ref=? AND op IN ('tellAgent','askOutside') AND state IN ('open','later','timed','failed')`, m.Text, m.Ours, ref(r.ID))
		return err
	})
	if err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}
