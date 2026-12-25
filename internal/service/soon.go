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
// request is here and lies with a person (S-16). Fixed words, no model, no promise of a time; the
// customer waits on as before, and nobody here sees less to do for it.

var onIt = map[string]string{
	"de": "Hallo,\n\ndie Nachricht ist bei uns angekommen, als Anfrage %d. Sie liegt jetzt bei einem Menschen aus unserem Team, der antwortet, sobald es geht. Wer noch etwas ergänzen möchte, antwortet einfach auf diese Mail.",
	"en": "Hello,\n\nyour message has arrived, as request %d. It is now with a person on our team, who will answer as soon as they can. If you want to add something, just reply to this mail.",
	"fr": "Bonjour,\n\nvotre message nous est bien parvenu, sous le numéro %d. Il est maintenant entre les mains d'une personne de notre équipe, qui vous répondra dès que possible. Pour ajouter quelque chose, répondez simplement à ce message.",
	"es": "Hola:\n\nHemos recibido su mensaje, con el número %d. Ahora lo tiene una persona de nuestro equipo, que responderá en cuanto pueda. Si quiere añadir algo, responda a este correo.",
	"it": "Buongiorno,\n\nil suo messaggio è arrivato, con il numero %d. Ora è nelle mani di una persona del nostro team, che risponderà appena possibile. Per aggiungere qualcosa, basta rispondere a questa mail.",
	"nl": "Hallo,\n\nuw bericht is aangekomen, als aanvraag %d. Het ligt nu bij iemand van ons team, die zo snel mogelijk antwoordt. Wilt u iets toevoegen, beantwoord dan deze mail.",
	"pl": "Dzień dobry,\n\notrzymaliśmy Państwa wiadomość pod numerem %d. Zajmuje się nią teraz osoba z naszego zespołu i odpowie najszybciej, jak to możliwe. Aby coś dodać, wystarczy odpowiedzieć na tę wiadomość.",
	"pt": "Olá,\n\na sua mensagem chegou, com o número %d. Está agora com uma pessoa da nossa equipa, que responderá assim que possível. Para acrescentar algo, basta responder a este e-mail.",
	"tr": "Merhaba,\n\nmesajınız %d numarasıyla bize ulaştı. Şu anda ekibimizden birinde, en kısa sürede yanıtlayacak. Eklemek istediğiniz bir şey varsa bu e-postayı yanıtlamanız yeterli.",
}

func (s *Service) soonOps() {
	op.Add(s.R, op.Op{Name: "tellWhoWaits", Kind: op.Reach, Rare: true, Title: words.T{De: "Bescheid geben, wenn es dauert", En: "Say so when it takes longer"},
		About: "Sends whoever still waits after some hours one short mail: it arrived and lies with a person. Once per request, in fixed words, by day only. Zero hours switch it off."},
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
			return words.T{De: fmt.Sprintf("Kunden nach %d Stunden Bescheid geben, dass jemand dran ist", in.Hours), En: fmt.Sprintf("Tell customers after %d hours that someone is on it", in.Hours)}.In(who.From(ctx).Lang), "house/soon"
		}))
}

type soonIn struct {
	Hours int `json:"hours" jsonschema:"after how many hours; 0 switches it off"`
}

// stillOn tells whoever waits that a person is on it, or suggests to do so once someone waited a day.
func (s *Service) stillOn(ctx context.Context) error {
	if h := now().In(s.Config.Zone).Hour(); h < 7 || h >= 21 {
		return nil // at night nobody believes that a person is on it
	}
	h, err := s.house(ctx)
	if err != nil {
		return err
	}
	hours := h.Soon
	if hours == 0 {
		hours = 24
	}
	// Nobody hears late that their question of last week arrived.
	l, err := s.list(ctx, `WHERE (r.state='you' OR r.state='waiting' AND r.asks<>'') AND r.waits_since<>'' AND r.waits_since<? AND r.waits_since>? AND r.heard_at='' AND c.email<>'' AND r.channel IN ('mail','page')
		AND NOT EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND (m.dir IN ('out','between') AND m.state='leaving' OR m.dir='in' AND m.via IN ('doubt','talk'))) ORDER BY r.waits_since LIMIT 30`,
		store.Time(now().Add(-time.Duration(hours)*time.Hour)), store.Time(now().Add(-time.Duration(hours+24)*time.Hour)))
	if err != nil || len(l) == 0 {
		return err
	}
	if h.Soon == 0 {
		return s.offerSoon(ctx, len(l))
	}
	for _, r := range l {
		if slices.Contains(r.Kinds, gate.Danger) {
			continue // that needs a person now, not a kind word
		}
		if err := s.sayOnIt(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) offerSoon(ctx context.Context, n int) error {
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref='house/soon'`); err != nil || n > 0 {
		return err // asked once, whatever they said
	}
	return s.act(ctx, "tellWhoWaits", words.T{De: "Etwas vorgeschlagen", En: "Suggested something"}, func(ctx context.Context) error {
		_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "tellWhoWaits", Input: []byte(`{"hours":4}`), Kind: "soon", Ref: "house/soon", Rank: 12,
			Title:   words.T{De: "Soll ich Bescheid geben, wenn es länger dauert?", En: "Shall I say so when it takes longer?"}.Both(),
			Why:     words.T{De: "Jemand wartet seit über einem Tag und weiß nicht, ob die Nachricht angekommen ist. Nach vier Stunden schreibe ich dann einmal, dass sie da ist und bei einem von euch liegt.", En: "Someone has been waiting for more than a day and does not know whether their message arrived. After four hours I would write once that it is here and lies with one of you."}.Both(),
			Without: words.T{De: "Kunden hören erst mit der Antwort von uns.", En: "Customers first hear from us with the answer."}.Both()})
		return err
	})
}

func (s *Service) sayOnIt(ctx context.Context, r Request) error {
	if _, err := s.boxFor(ctx, r); err != nil {
		return nil // no way to write to anyone yet; that is said elsewhere
	}
	lang := r.Lang
	if onIt[lang] == "" {
		if lang = "en"; r.Lang == "" {
			lang = s.Lang()
		}
	}
	// Whoever writes ten times hears it once a day. So does someone whose address another one keeps typing.
	if n, err := s.wroteTo(ctx, r.Email, "rule"); err != nil || n > 0 {
		return errors.Join(err, s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": store.Now()}))
	}
	return s.act(ctx, "sayOnIt", words.T{De: "Bescheid gegeben, dass jemand dran ist", En: "Said that someone is on it"}, func(ctx context.Context) error {
		return s.word(ctx, r, store.Set{"author": "rule", "text": fmt.Sprintf(onIt[lang], r.ID), "signature": strings.TrimSpace(s.Company(ctx) + "\n\n" + s.way(ctx, r))}, now())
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
		heard, _ := store.One[string](ctx, s.DB, `SELECT max(at) FROM message WHERE request=? AND dir='between'`, r.ID)
		if err := s.DB.Update(ctx, "request", r.ID, store.Set{"heard_at": heard}); err != nil {
			return err
		}
		_, _, err := s.DB.Exec(ctx, `UPDATE proposal SET input=json_set(input,'$.meanwhile',?,'$.meanwhileOurs',?) WHERE ref=? AND op IN ('tellAgent','askOutside') AND state IN ('open','later','timed','failed')`, m.Text, m.Ours, ref(r.ID))
		return err
	})
	if err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}
