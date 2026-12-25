package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What the law asks for about people's data, each one step: tell them what there is, delete it, and
// keep nothing longer than needed.

type customerIn struct {
	Customer int64 `json:"customer"`
}

func (s *Service) privacyOps() {
	op.Add(s.R, op.Op{Name: "collectCustomer", Kind: op.Write, Title: words.T{De: "Auskunft zusammengestellt", En: "Collected what we hold"},
		About: "Collects everything held here about a customer in one readable file: contact, the note about them, every message and file name. For someone who asks which data we have about them (GDPR, article 15). Send the file along with the answer (files)."},
		s.collectCustomer)
	op.Add(s.R, op.Op{Name: "forgetCustomer", Kind: op.Final, Title: words.T{De: "Alles über jemanden gelöscht", En: "Deleted all about someone"},
		About: "Deletes a customer with everything they wrote and every answer, for good, also from the log. For someone who asks for it by law. An answer to them that is on its way goes out first. The mail in the mailbox itself stays."},
		s.forgetCustomer,
		op.Card(func(ctx context.Context, in customerIn) (string, string) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return "", ""
			}
			n, err := s.held1(ctx, c.ID)
			if err != nil {
				return "", ""
			}
			return words.T{De: "Alles über " + c.Called() + " für immer löschen: " + n.In("de"), En: "Delete everything about " + c.Called() + " for good: " + n.In("en")}.In(who.From(ctx).Lang), "customer/" + itoa(c.ID)
		}))
	op.Add(s.R, op.Op{Name: "countOld", Kind: op.Read, Title: words.T{De: "Alte Anfragen gezählt", En: "Counted old requests"},
		About: "How many settled requests forgetAfter would delete right away. Look here before setting it."},
		func(ctx context.Context, in keepIn) (Old, error) {
			if in.Months <= 0 {
				return Old{}, nil
			}
			n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE `+old, s.before(in.Months), noRequest())
			return Old{Requests: n}, err
		})
	op.Add(s.R, op.Op{Name: "forgetAfter", Kind: op.Final, Admin: true, Title: words.T{De: "Festgelegt, wann Altes gelöscht wird", En: "Set when old requests are deleted"},
		About: "Sets after how many months settled requests are deleted for good, with their files and, once nothing else is left, the customer; what was no request at all goes after 30 days. What was learned from them stays in the topics. Zero months: nothing is deleted by itself. From the start it is 36, as long as someone may claim something from it in Germany."},
		func(ctx context.Context, in keepIn) (House, error) {
			if in.Months != 0 && (in.Months < 3 || in.Months > 120) {
				return House{}, fault.Bad("Nach wie vielen Monaten? | | Zwischen 3 und 120, oder 0, damit nichts von selbst gelöscht wird.", "After how many months? | | Between 3 and 120, or 0 so nothing is deleted by itself.")
			}
			if err := s.DB.Update(ctx, "house", 1, store.Set{"keep": in.Months}); err != nil {
				return House{}, err
			}
			return s.house(ctx)
		},
		op.Card(func(ctx context.Context, in keepIn) (string, string) {
			if in.Months == 0 {
				return words.T{De: "Nichts mehr von selbst löschen", En: "Delete nothing by itself any more"}.In(who.From(ctx).Lang), ""
			}
			n, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE `+old, s.before(in.Months), noRequest())
			return words.T{De: fmt.Sprintf("Erledigtes nach %d Monaten für immer löschen, jetzt gleich %d Anfragen", in.Months, n), En: fmt.Sprintf("Delete what is settled for good after %d months, %d requests right away", in.Months, n)}.In(who.From(ctx).Lang), ""
		}))
}

// Old is what is settled for so long that it would go.
type Old struct {
	Requests int `json:"requests"`
}

type keepIn struct {
	Months int `json:"months" jsonschema:"0: nothing is deleted by itself"`
}

// old is a settled request nothing has happened in since a time, or something that was no request at
// all, such as advertising, since another.
const old = `joined=0 AND (state='done' AND last_at<?1 AND done_at<?1 OR state='aside' AND last_at<?2 AND done_at<?2)`

// noRequest: whoever set something aside by mistake notices within a month.
func noRequest() string { return store.Time(now().AddDate(0, 0, -30)) }

func (s *Service) before(months int) string { return store.Time(now().AddDate(0, -months, 0)) }

// forgetOld deletes what is settled for longer than the company keeps it.
func (s *Service) forgetOld(ctx context.Context) error {
	h, err := s.house(ctx)
	if err != nil || h.Keep == 0 {
		return err
	}
	for {
		ids, err := store.All[int64](ctx, s.DB, `SELECT id FROM request WHERE `+old+` ORDER BY id LIMIT 200`, s.before(h.Keep), noRequest())
		if err != nil || len(ids) == 0 {
			return err
		}
		rs, err := s.list(ctx, `WHERE r.id IN (`+numbers(ids)+`)`)
		if err != nil {
			return err
		}
		err = s.act(ctx, "forgetAfter", words.T{De: "Altes gelöscht", En: "Deleted what is old"}, func(ctx context.Context) error {
			store.Note(ctx, "", words.T{De: fmt.Sprintf("%d Anfragen, erledigt seit über %d Monaten oder gar keine", len(rs), h.Keep), En: fmt.Sprintf("%d requests, settled for more than %d months or none at all", len(rs), h.Keep)}.In(s.Lang()))
			return s.forget(ctx, rs)
		})
		if err != nil {
			return err
		}
	}
}

// Forgotten is what went.
type Forgotten struct {
	Requests int `json:"requests"`
	Messages int `json:"messages"`
}

func (f Forgotten) In(lang string) string {
	n := func(n int, one, many string) string {
		if n == 1 {
			return one
		}
		return strconv.Itoa(n) + " " + many
	}
	return words.T{De: n(f.Requests, "eine Anfrage", "Anfragen") + " mit " + n(f.Messages, "einer Nachricht", "Nachrichten"), En: n(f.Requests, "one request", "requests") + " with " + n(f.Messages, "one message", "messages")}.In(lang)
}

// held1 is how much there is of one customer.
func (s *Service) held1(ctx context.Context, customer int64) (Forgotten, error) {
	return store.One[Forgotten](ctx, s.DB, `SELECT (SELECT count(*) FROM request WHERE customer=?1 AND joined=0) AS requests, (SELECT count(*) FROM message m JOIN request r ON r.id=m.request WHERE r.customer=?1) AS messages`, customer)
}

func (s *Service) forgetCustomer(ctx context.Context, in customerIn) (Forgotten, error) {
	c, err := s.customer(ctx, in.Customer)
	if err != nil {
		return Forgotten{}, err
	}
	rs, err := s.list(ctx, `WHERE r.customer=?`, c.ID)
	if err != nil {
		return Forgotten{}, err
	}
	// "We have deleted it all" is mostly still on its way when somebody presses this.
	leaving, err := store.All[int64](ctx, s.DB, `SELECT m.id FROM message m JOIN request r ON r.id=m.request WHERE r.customer=? AND m.state='leaving'`, c.ID)
	if err != nil {
		return Forgotten{}, err
	}
	for _, id := range leaving {
		if _, err := s.Jobs.Drop(ctx, "send", itoa(id)); err != nil {
			return Forgotten{}, err
		}
		if err := s.deliver(ctx, sendJob{id}); err != nil {
			s.Log.Warn("an answer before all is deleted", "error", err)
		}
		if still, err := store.One[bool](ctx, s.DB, `SELECT state='leaving' FROM message WHERE id=?`, id); err != nil || still {
			if again := s.Jobs.Add(ctx, "send", itoa(id), sendJob{id}, now().Add(time.Minute)); err == nil {
				err = again
			}
			if err == nil {
				err = fault.New(409, "one-leaves", "Eine Antwort an "+c.Called()+" ist noch unterwegs. | Der Mailserver nimmt sie gerade nicht an. Lösche ich jetzt alles, kommt sie nie an. | Warte ein paar Minuten, oder hol sie zurück.",
					"An answer to "+c.Called()+" is still on its way. | The mail server does not take it right now. If I delete everything now, it never arrives. | Wait a few minutes, or recall it.").Then("recallAnswer")
			}
			return Forgotten{}, err
		}
	}
	out, err := s.held1(ctx, c.ID)
	if err != nil {
		return Forgotten{}, err
	}
	// What stayed of them when they got another address: no request leads there any more.
	left, err := store.All[int64](ctx, s.DB, `SELECT id FROM customer c WHERE id<>? AND NOT EXISTS (SELECT 1 FROM request r WHERE r.customer=c.id) AND (name<>'' AND name=? OR phone<>'' AND phone=?)`, c.ID, c.Name, c.Phone)
	if err != nil {
		return Forgotten{}, err
	}
	return out, s.forget(ctx, rs, append(left, c.ID)...)
}

// forget deletes requests for good with all that hangs on them, and customers nothing is left of.
func (s *Service) forget(ctx context.Context, rs []Request, customers ...int64) error {
	return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		rows, refs, ids := map[string][]int64{}, []string{}, []int64{}
		for _, r := range rs {
			ids = append(ids, r.ID)
		}
		// What was joined to one of them goes with it.
		if more, err := s.list(ctx, `WHERE r.joined IN (`+numbers(ids)+`) AND r.id NOT IN (`+numbers(ids)+`)`); err != nil {
			return err
		} else {
			rs = append(slices.Clone(rs), more...)
		}
		ids = nil
		for _, r := range rs {
			ids, refs = append(ids, r.ID), append(refs, ref(r.ID))
		}
		for _, r := range rs {
			ms, err := s.messages(ctx, r.ID)
			if err != nil {
				return err
			}
			for _, m := range ms {
				rows["message"] = append(rows["message"], m.ID)
				for _, f := range m.FileIDs {
					// A price list went to others, too, or goes along with every answer on its topic.
					n, err := store.One[int](ctx, s.DB, `SELECT (SELECT count(*) FROM message m WHERE m.request NOT IN (`+numbers(ids)+`) AND EXISTS (SELECT 1 FROM json_each(m.files) WHERE value=?1)) + (SELECT count(*) FROM topic t, json_each(t.files) WHERE value=?1)`, f)
					if err != nil {
						return err
					}
					if n > 0 {
						continue
					}
					// Whether it should always go along is no question any more.
					ps, err := store.All[int64](ctx, s.DB, `SELECT id FROM proposal WHERE kind='along' AND json_extract(input,'$.file')=?`, f)
					if err != nil {
						return err
					}
					rows["proposal"] = append(rows["proposal"], ps...)
					if err := s.Files.Forget(ctx, f); err != nil && fault.Of(err).Status != 404 {
						return err
					}
				}
				for _, k := range []string{"send", "learn", "along", "again"} {
					if _, err := s.Jobs.Drop(ctx, k, itoa(m.ID)); err != nil {
						return err
					}
				}
			}
			ps, err := store.All[int64](ctx, s.DB, `SELECT id FROM proposal WHERE ref=? OR ref IN (SELECT 'todo/'||id FROM message WHERE request=?)`, ref(r.ID), r.ID)
			if err != nil {
				return err
			}
			rows["proposal"] = append(rows["proposal"], ps...)
			ls, err := store.All[int64](ctx, s.DB, `SELECT id FROM lesson WHERE request=?`, r.ID)
			if err != nil {
				return err
			}
			rows["lesson"] = append(rows["lesson"], ls...)
			if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
				return err
			}
			if err := s.index(ctx, "request", r.ID); err != nil {
				return err
			}
			if !slices.Contains(customers, r.Customer) {
				n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE customer=? AND id NOT IN (`+numbers(ids)+`)`, r.Customer)
				if err != nil {
					return err
				}
				if n == 0 {
					customers = append(customers, r.Customer)
				}
			}
		}
		rows["request"], rows["customer"] = ids, customers
		var words []string
		for _, id := range customers {
			c, err := s.customer(ctx, id)
			if err != nil {
				return err
			}
			refs = append(refs, "customer/"+itoa(id))
			// A first name alone is anyone's, and a name or a number another customer has too may mean them.
			for _, w := range []struct{ col, is string }{{"email", c.Email}, {"phone", c.Phone}, {"name", c.Name}} {
				if w.col == "name" && !strings.Contains(strings.TrimSpace(w.is), " ") {
					continue
				}
				n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM customer WHERE `+w.col+`=? COLLATE NOCASE AND id NOT IN (`+numbers(customers)+`)`, w.is)
				if err != nil {
					return err
				}
				if n == 0 {
					words = append(words, w.is)
				}
			}
		}
		_, err := s.DB.Erase(ctx, store.Gone{Rows: rows, Refs: refs, Words: words})
		return err
	})
}

// Collected is the file with all about someone.
type Collected struct {
	File     files.File `json:"file"`
	Requests int        `json:"requests"`
	Messages int        `json:"messages"`
	Unsure   bool       `json:"unsure,omitempty" jsonschema:"whoever asks for this only typed the address on the public page: nobody knows whether it is theirs. Send it only once they have replied by mail"`
}

func (s *Service) collectCustomer(ctx context.Context, in customerIn) (Collected, error) {
	var out Collected
	c, err := s.customer(ctx, in.Customer)
	if err != nil {
		return out, err
	}
	rs, err := s.list(ctx, `WHERE r.customer=? AND r.joined=0 ORDER BY r.id`, c.ID)
	if err != nil {
		return out, err
	}
	lang := c.Lang
	if lang != "de" && lang != "en" {
		if lang = "en"; c.Lang == "" {
			lang = s.Lang()
		}
	}
	t := func(de, en string) string { return words.T{De: de, En: en}.In(lang) }
	at := func(iso string) string {
		return store.Parse(iso).In(s.Config.Zone).Format(t("02.01.2006, 15:04 Uhr", "2 January 2006, 15:04"))
	}
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	fmt.Fprintf(&b, "%s\n%s\n\n", t("Auskunft über gespeicherte Daten", "What we hold about you"), strings.Repeat("=", 34))
	line(t("Firma, die sie speichert", "Held by"), s.Company(ctx))
	line(t("Stand", "As of"), at(store.Now()))
	fmt.Fprintf(&b, "\n%s\n\n", t("Wozu: um Anfragen zu beantworten. Woher: aus dem, was uns geschrieben oder gesagt wurde.", "What for: to answer requests. Where from: what was written or told to us."))
	fmt.Fprintf(&b, "%s\n%s\n", t("KONTAKT", "CONTACT"), strings.Repeat("-", 34))
	line(t("Name", "Name"), c.Name)
	line(t("E-Mail", "Email"), c.Email)
	line(t("Telefon", "Phone"), c.Phone)
	line(t("Firma", "Company"), c.Company)
	line(t("Sprache", "Language"), c.Lang)
	line(t("Notiz bei uns", "Our note"), c.Note)
	line(t("Bekannt seit", "Known since"), at(c.At))
	for _, r := range rs {
		ms, err := s.messages(ctx, r.ID)
		if err != nil {
			return out, err
		}
		out.Unsure = out.Unsure || lawful(r) && guessed(r, ms)
		fmt.Fprintf(&b, "\n\n%s %d\n%s\n", t("ANFRAGE", "REQUEST"), r.ID, strings.Repeat("-", 34))
		line(t("Betreff", "Subject"), r.Subject)
		line(t("Kurz", "In short"), r.Gist)
		line(t("Vom", "From"), at(r.At))
		line(t("Erledigt", "Settled"), map[bool]string{true: "", false: at(orElse(r.DoneAt, r.At))}[r.DoneAt == ""])
		for _, m := range ms {
			by := map[string]string{asked: t("Unsere Frage an ", "Our question to ") + m.whom(), told: m.whom(), "in": c.Called(), "out": orElse(m.ByName, t("Unsere KI", "Our AI")), "note": t("Notiz bei uns, ", "Our note, ") + orElse(m.ByName, t("KI", "AI")), handed: t("Unter uns, ", "Among us, ") + m.ByName, between: t("Automatische Nachricht", "Automatic message")}[m.Dir]
			fmt.Fprintf(&b, "\n[%s, %s]\n%s\n", at(m.At), by, strings.TrimSpace(m.Text+"\n"+map[bool]string{true: m.Signature}[m.Dir == "in" || m.Dir == told]))
			for _, f := range m.Files {
				fmt.Fprintf(&b, "%s: %s (%d KB)\n", t("Datei", "File"), f.Name, max(1, f.Size/1024))
			}
			out.Messages++
		}
	}
	out.Requests = len(rs)
	store.Note(ctx, "customer/"+itoa(c.ID), c.Called())
	// The mark in front tells old text editors that this is UTF-8.
	out.File, err = s.Files.Put(ctx, t("Auskunft", "Your data")+" "+s.today0()+".txt", strings.NewReader("\ufeff"+strings.ReplaceAll(b.String(), "\n", "\r\n")))
	if err != nil {
		return out, err
	}
	// It goes along with an answer, or away again after a day.
	_, _, err = s.DB.Exec(ctx, `INSERT INTO x_upload (key,file,at) VALUES (?,?,?)`, secret(), out.File.ID, store.Now())
	return out, err
}
