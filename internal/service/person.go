package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// What there is about a customer. From it the kit makes what the law gives everybody: a copy of it all
// (exportPerson), a look at what would go, and the deleting itself (forgetPerson).

const personRef = "the customer's name, mail address or number (customer/12)"

func customerRef(id int64) string { return "customer/" + itoa(id) }

// customerMeant is the customer somebody means: by number, however it is written, by name or by mail address.
func (s *Service) customerMeant(ctx context.Context, at string) (int64, error) {
	return s.customerCalled(ctx, strings.TrimPrefix(strings.TrimSpace(at), "person/"))
}

// careful adds to the deleting of the kit what this app knows: what is still owed to them is read before the yes, and
// a letter nobody can send is said before anyone is asked.
func (s *Service) careful() {
	type whom struct {
		Ref  string   `json:"ref"`
		Keep []string `json:"keep,omitempty"`
		Tell bool     `json:"tell,omitempty"`
	}
	byNumber := op.Right(func(ctx context.Context, in whom) whom {
		if id, err := s.customerMeant(ctx, in.Ref); err == nil {
			in.Ref = customerRef(id)
		}
		return in
	})
	for _, name := range []string{"lookAtForgetting", "forgetPerson", "exportPerson"} {
		if o := s.R.Get(name); o != nil {
			byNumber(o)
		}
	}
	o := s.R.Get("forgetPerson")
	if o == nil {
		return
	}
	op.Try(func(ctx context.Context, in whom) error {
		p, err := s.somebody(ctx, in.Ref)
		if err != nil || !in.Tell || p.Mail != "" && s.Cell.Post != nil {
			return err
		}
		return fault.New(409, "no-way-to-tell", "Eine Antwort an "+p.Name+" kann ich nicht schicken. | Es gibt keine Mailadresse, oder hier geht keine Mail raus. Gelöscht ist nichts. | Lösch ohne tell, und gib den Text aus letter auf einem anderen Weg weiter.",
			"I cannot send "+p.Name+" an answer. | There is no mail address, or no mail leaves here. Nothing is deleted. | Delete without tell, and pass on the text in letter another way.").Then("lookAtForgetting")
	})(o)
	op.Reads(func(ctx context.Context, in whom) string { return s.firstOf(ctx, in.Ref).In(who.From(ctx).Lang) })(o)
}

// firstOf is what is better done before somebody is deleted, as one reads it before the yes.
func (s *Service) firstOf(ctx context.Context, at string) (out words.T) {
	p, err := s.somebody(ctx, at)
	if err != nil {
		return out
	}
	for _, f := range p.First {
		out.De, out.En = strings.TrimSpace(out.De+" "+f.De), strings.TrimSpace(out.En+" "+f.En)
	}
	return out
}

func (s *Service) somebody(ctx context.Context, at string) (app.Somebody, error) {
	id, err := s.customerMeant(ctx, at)
	if err != nil {
		return app.Somebody{}, err
	}
	c, err := s.customer(ctx, id)
	if err != nil {
		return app.Somebody{}, err
	}
	rs, err := s.list(ctx, `WHERE r.customer=?`, c.ID)
	if err != nil {
		return app.Somebody{}, err
	}
	// What stayed of them when they got another address: no request leads there any more. Whose requests went to them
	// is them by any name; who only shares their number is not.
	old, err := store.All[struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
		Went bool   `db:"went"`
	}](ctx, s.DB, `SELECT id, name, EXISTS (SELECT 1 FROM kit_change k JOIN request r ON r.id=k.rid WHERE k.tbl='request' AND r.customer=?1 AND json_extract(k.before,'$.customer')=c.id) went
		FROM customer c WHERE id<>?1 AND NOT EXISTS (SELECT 1 FROM request r WHERE r.customer=c.id) AND (name<>'' AND name=?2 OR phone<>'' AND phone=?3)`, c.ID, c.Name, c.Phone)
	if err != nil {
		return app.Somebody{}, err
	}
	var left []int64
	for _, x := range old {
		if x.Went || !another(x.Name, c.Name) {
			left = append(left, x.ID)
		}
	}
	g, err := s.hangs(ctx, rs, append([]int64{c.ID}, left...))
	if err != nil {
		return app.Somebody{}, err
	}
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE joined=0 AND id IN (`+numbers(g.rows["request"])+`)`)
	if err != nil {
		return app.Somebody{}, err
	}
	h, err := s.house(ctx)
	if err != nil {
		return app.Somebody{}, err
	}
	du := byFirst.MatchString(h.Voice)
	you := func(du1, sie, en string) words.T {
		if du {
			sie = du1
		}
		return words.T{De: sie, En: en}
	}
	out := app.Somebody{Name: c.Called(), Mail: c.Email, Lang: reads(c.Lang), Du: du, Words: g.words, Refs: append(g.refs, customerRef(c.ID)),
		For:  words.T{De: "Um Anfragen zu beantworten.", En: "To answer requests."},
		From: you("Aus dem, was du uns geschrieben oder gesagt hast, und aus dem, was wir dazu notiert haben.", "Aus dem, was Sie uns geschrieben oder gesagt haben, und aus dem, was wir dazu notiert haben.", "From what you wrote or told us, and from what we noted about it."),
		Seen: words.T{De: "Alle bei uns, die Anfragen beantworten. Eine KI liest mit und bereitet die Antworten vor.", En: "Everybody here who answers requests. An AI reads along and prepares the answers."},
		Long: you("Bis du uns bittest, es zu löschen.", "Bis Sie uns bitten, es zu löschen.", "Until you ask us to delete it."),
		Parts: []app.Part{{What: words.T{De: "Name und Kontaktdaten", En: "Name and contact details"}, Rows: map[string][]int64{"customer": g.rows["customer"]},
			Head:  []words.T{{De: "Name", En: "Name"}, {De: "E-Mail", En: "Mail"}, {De: "Telefon", En: "Phone"}, {De: "Firma", En: "Company"}, {De: "Sprache", En: "Language"}, {De: "Notiz bei uns", En: "Our note"}, {De: "Bekannt seit", En: "Known since"}},
			Lines: func(ctx context.Context) ([][]any, error) { return s.contacts(ctx, g.rows["customer"]) }}}}
	if h.Keep > 0 {
		out.Long = words.T{De: fmt.Sprintf("Bis %d Monate, nachdem eine Anfrage erledigt ist. Dann geht es von selbst.", h.Keep), En: fmt.Sprintf("Until %d months after a request is settled. Then it goes by itself.", h.Keep)}
	}
	if n > 0 {
		out.Parts = append(out.Parts,
			app.Part{What: words.T{De: "Anfragen", En: "Requests"}, Count: n, Rows: map[string][]int64{"request": g.rows["request"], "lesson": g.rows["lesson"], "proposal": g.rows["proposal"]},
				Head:  []words.T{{De: "Nummer", En: "Number"}, {De: "Betreff", En: "Subject"}, {De: "Kurz", En: "In short"}, {De: "Eilig, weil", En: "Urgent because"}, {De: "Vom", En: "From"}, {De: "Erledigt", En: "Settled"}, {De: "Warum abgeschlossen", En: "Why it was closed"}, {De: "Angerufen von", En: "Called from"}},
				Lines: func(ctx context.Context) ([][]any, error) { return s.matters(ctx, g.rows["request"]) }},
			app.Part{What: words.T{De: "Nachrichten", En: "Messages"}, Count: len(g.rows["message"]), Rows: map[string][]int64{"message": g.rows["message"]}, Files: g.files,
				Head:  []words.T{{De: "Wann", En: "When"}, {De: "Anfrage", En: "Request"}, {De: "Von", En: "From"}, {De: "Text", En: "Text"}, {De: "In Kopie", En: "Copied in"}, {De: "Darunter zitiert", En: "Quoted below it"}},
				Lines: func(ctx context.Context) ([][]any, error) { return s.everyWord(ctx, c, g.rows["request"]) }})
	}
	paid, err := s.buys(ctx, rs)
	if err != nil {
		return out, err
	}
	if paid {
		out.Parts = append(out.Parts, invoices())
	}
	// Our own answer goes out beside it, in our words and from the address they know. The kit writes one only
	// where nothing can leave from here.
	p, err := s.parting(ctx, c, slices.DeleteFunc(slices.Clone(rs), func(r Request) bool { return r.Joined != 0 }))
	if err != nil {
		return out, err
	}
	out.Told = p.told || p.Text != ""
	if out.First, err = s.beforehand(ctx, c, rs); err != nil {
		return out, err
	}
	if p.Asked && p.Text != "" && !who.From(ctx).Via.Hand() { // on the page it stands below, ready to go
		out.First = append([]words.T{{De: c.Called() + " weiß noch nichts davon. Eine Antwort muss binnen eines Monats da sein, und nach dem Löschen geht keine mehr hinaus. partingWords hat sie.", En: c.Called() + " does not know of it yet. An answer has to arrive within a month, and after the deleting none leaves any more. partingWords has it."}}, out.First...)
	}
	out.Strip = func(ctx context.Context) error {
		if err := s.lastWords(ctx, c); err != nil {
			return err
		}
		return s.loosen(ctx, g)
	}
	return out, nil
}

// reads is the language somebody gets what the kit writes in: it knows two.
func reads(lang string) string {
	if lang == "" || lang == "de" {
		return lang
	}
	return "en"
}

func (s *Service) contacts(ctx context.Context, ids []int64) (out [][]any, err error) {
	for _, id := range ids {
		c, err := s.customer(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, []any{c.Name, c.Email, c.Phone, c.Company, c.Lang, c.Note, c.At})
	}
	return out, nil
}

func (s *Service) matters(ctx context.Context, ids []int64) (out [][]any, err error) {
	rs, err := s.list(ctx, `WHERE r.joined=0 AND r.id IN (`+numbers(ids)+`) ORDER BY r.id`)
	for _, r := range rs {
		from, err := store.All[string](ctx, s.DB, `SELECT DISTINCT phone FROM request WHERE (id=?1 OR joined=?1) AND phone<>''`, r.ID)
		if err != nil {
			return nil, err
		}
		if len(from) == 0 && r.Channel == ByPhone && r.Phone != "" {
			from = append(from, r.Phone)
		}
		out = append(out, []any{r.ID, r.Subject, r.Gist, r.UrgentWhy, r.At, r.DoneAt, r.Why, strings.Join(from, ", ")})
	}
	return out, err
}

// everyWord is all that was written and said, also what they never saw: the law gives them that, too.
func (s *Service) everyWord(ctx context.Context, c Customer, ids []int64) (out [][]any, err error) {
	for _, id := range slices.Sorted(slices.Values(ids)) {
		ms, err := s.messages(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			ours := func(who words.T, nobody words.T) words.T {
				if m.ByName != "" {
					nobody = words.T{De: m.ByName, En: m.ByName}
				}
				return words.T{De: who.De + nobody.De, En: who.En + nobody.En}
			}
			ai := words.T{De: "unsere KI", En: "our AI"}
			var by any
			switch m.Dir {
			case "in":
				by = c.Called()
			case "out":
				by = ours(words.T{De: "Wir, ", En: "Us, "}, ai)
			case "note":
				by = ours(words.T{De: "Notiz bei uns, ", En: "Our note, "}, ai)
			case handed:
				by = ours(words.T{De: "Unter uns, ", En: "Among us, "}, ai)
			case rang:
				by = ours(words.T{De: "Unser Anruf, ", En: "Our call, "}, ai)
			case asked:
				by = words.T{De: "Unsere Frage an " + m.whom(), En: "Our question to " + m.whom()}
			case told:
				by = m.whom()
			case between:
				by = words.T{De: "Automatische Nachricht", En: "Automatic message"}
			}
			text := m.Text
			if m.Dir == "in" || m.Dir == told {
				text = strings.TrimSpace(text + "\n" + m.Signature)
			}
			var also []string
			for _, w := range m.Cc {
				also = append(also, strings.TrimSpace(w.Name+" "+w.Address))
			}
			out = append(out, []any{m.At, m.Request, by, text, strings.Join(also, ", "), m.Quote})
		}
	}
	return out, nil
}

// beforehand is what is better done before somebody is deleted.
func (s *Service) beforehand(ctx context.Context, c Customer, rs []Request) (out []words.T, err error) {
	name, open, mails, typed, proved := c.Called(), []Request{}, false, "", false
	for _, r := range rs {
		mails = mails || r.Channel == ByMail
		if r.Joined != 0 {
			continue
		}
		if (r.State == You || r.State == Working) && !lawful(r) {
			open = append(open, r)
		}
		ms, err := s.messages(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if guessed(r, ms) {
			typed = r.Email
			if r.Channel != ByPage {
				typed = byForm + typed
			}
		}
		proved = proved || slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && m.Via == string(ByMail) })
	}
	if typed != "" && !proved { // whoever they ask through: anyone types anyone's address
		at, form := strings.CutPrefix(typed, byForm)
		out = append(out, unproved(name, at, form))
	}
	var which []string
	for _, r := range open[:min(3, len(open))] {
		which = append(which, "#"+itoa(r.ID)+" „"+first(orElse(r.Gist, r.Subject), 120)+"“")
	}
	list := strings.Join(which, ", ")
	switch n := len(open); {
	case n == 1:
		out = append(out, words.T{De: "Eine Anfrage wartet noch auf eine Antwort: " + list + ". Danach kommt keine mehr an.", En: "One request still waits for an answer: " + list + ". After this none arrives any more."})
	case n > 1:
		out = append(out, words.T{De: fmt.Sprintf("%d Anfragen warten noch auf eine Antwort: %s. Danach kommt keine mehr an.", n, list), En: fmt.Sprintf("%d requests still wait for an answer: %s. After this none arrives any more.", n, list)})
	}
	more, err := s.promised(ctx, rs)
	if err != nil {
		return nil, err
	}
	out = append(out, more...)
	if mails {
		out = append(out, words.T{De: "Die Mails selbst liegen auch im Postfach, und dort lösche ich nichts. Sucht dort nach " + c.Email + " und löscht sie von Hand.", En: "The mails themselves are in the mailbox, too, and I delete nothing there. Look for " + c.Email + " there and delete them by hand."})
	}
	return out, nil
}

// promised is what is owed to them beside an answer: money back, a task for one of us, a day we named.
func (s *Service) promised(ctx context.Context, rs []Request) (out []words.T, err error) {
	for _, r := range rs {
		if r.Joined != 0 || lawful(r) || r.State == Done || r.State == Aside {
			continue
		}
		at := "#" + itoa(r.ID)
		if slices.Contains(r.Kinds, gate.Money) {
			out = append(out, words.T{De: "In " + at + " geht es um Geld zurück. Ist es gezahlt?", En: at + " is about money back. Has it been paid?"})
		}
		if r.DueAt != "" {
			on, what := dated(r.DueAt), func(lang string) string { return orElse(strings.TrimRight(words.Read(r.DueWhy, lang), "."), r.Gist) }
			out = append(out, words.T{De: "Versprochen bis " + on.De + ": " + what("de") + " (" + at + ").", En: "Promised by " + on.En + ": " + what("en") + " (" + at + ")."})
		}
	}
	var ids []int64
	for _, r := range rs {
		ids = append(ids, r.ID)
	}
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE state IN ('open','later') AND kind IN ('todo','handover') AND (ref IN (SELECT 'todo/'||id FROM message WHERE request IN (`+numbers(ids)+`)) OR ref IN (SELECT 'request/'||id FROM request WHERE id IN (`+numbers(ids)+`))) ORDER BY id`)
	for _, p := range l {
		what := strings.TrimRight(p.Title, ".")
		out = append(out, words.T{De: "Noch zu tun: " + words.Read(what, "de") + ".", En: "Still to be done: " + words.Read(what, "en") + "."})
	}
	return out, err
}

// lastWords sends what is still on its way: "we have deleted it all" mostly is when somebody presses this.
func (s *Service) lastWords(ctx context.Context, c Customer) error {
	leaving, err := store.All[int64](ctx, s.DB, `SELECT m.id FROM message m JOIN request r ON r.id=m.request WHERE r.customer=? AND m.state='leaving'`, c.ID)
	if err != nil {
		return err
	}
	for _, id := range leaving {
		if err := s.deliver(ctx, sendJob{id}); err != nil {
			s.Log.Warn("an answer before all is deleted", "error", err)
		}
		if still, err := store.One[bool](ctx, s.DB, `SELECT state='leaving' FROM message WHERE id=?`, id); err != nil {
			return err
		} else if still {
			return fault.New(409, "one-leaves", "Eine Antwort an "+c.Called()+" ist noch unterwegs. | Der Mailserver nimmt sie gerade nicht an. Lösche ich jetzt alles, kommt sie nie an. | Warte ein paar Minuten, oder hol sie zurück.",
				"An answer to "+c.Called()+" is still on its way. | The mail server does not take it right now. If I delete everything now, it never arrives. | Wait a few minutes, or recall it.").Then("recallAnswer")
		}
	}
	return nil
}

// hanging is what goes with requests that are deleted, and what names it elsewhere.
type hanging struct {
	rows  map[string][]int64
	files []int64
	refs  []string
	words []string
}

// hangs looks up all that hangs on requests: what was joined to them, their messages, the files nobody else
// needs, and customers nothing is left of.
func (s *Service) hangs(ctx context.Context, rs []Request, customers []int64) (hanging, error) {
	h := hanging{rows: map[string][]int64{}}
	var ids []int64
	for _, r := range rs {
		ids = append(ids, r.ID)
	}
	all := func(to *[]int64, q string, args ...any) error {
		l, err := store.All[int64](ctx, s.DB, q, args...)
		*to = append(*to, l...)
		return err
	}
	if err := all(&ids, `SELECT id FROM request WHERE joined IN (`+numbers(ids)+`) AND id NOT IN (`+numbers(ids)+`)`); err != nil {
		return h, err
	}
	var messages, proposals, lessons []int64
	in := numbers(ids)
	for _, q := range []struct {
		to *[]int64
		q  string
	}{
		{&messages, `SELECT id FROM message WHERE request IN (` + in + `) ORDER BY id`},
		// A price list went to others, too, lies ready for them, or goes along with every answer on its topic.
		{&h.files, `SELECT DISTINCT f.value FROM message m, json_each(m.files) f JOIN kit_file k ON k.id=f.value WHERE m.request IN (` + in + `) AND m.files<>'[]'
			AND NOT EXISTS (SELECT 1 FROM message o, json_each(o.files) x WHERE o.files<>'[]' AND x.value=f.value AND o.request NOT IN (` + in + `))
			AND NOT EXISTS (SELECT 1 FROM topic t, json_each(t.files) x WHERE t.files<>'[]' AND x.value=f.value)
			AND NOT EXISTS (SELECT 1 FROM proposal p, json_each(p.input,'$.files') x WHERE p.state IN ('open','later','timed') AND p.op='sendAnswer' AND x.value=f.value AND p.ref NOT IN (SELECT 'request/'||id FROM request WHERE id IN (` + in + `)))`},
		{&lessons, `SELECT id FROM lesson WHERE request IN (` + in + `)`},
		{&customers, `SELECT DISTINCT customer FROM request r WHERE id IN (` + in + `) AND customer NOT IN (` + numbers(customers) + `) AND NOT EXISTS (SELECT 1 FROM request o WHERE o.customer=r.customer AND o.id NOT IN (` + in + `))`},
	} {
		if err := all(q.to, q.q); err != nil {
			return h, err
		}
	}
	for _, id := range ids {
		h.refs = append(h.refs, ref(id))
	}
	for _, id := range messages {
		h.refs = append(h.refs, todoRef(id))
	}
	refs, _ := json.Marshal(h.refs)
	// Whether a file of theirs should always go along is no question any more.
	if err := all(&proposals, `SELECT id FROM proposal WHERE ref IN (SELECT value FROM json_each(?)) OR kind='along' AND json_extract(input,'$.file') IN (`+numbers(h.files)+`)`, string(refs)); err != nil {
		return h, err
	}
	for _, id := range customers {
		c, err := s.customer(ctx, id)
		if err != nil {
			return h, err
		}
		h.refs = append(h.refs, customerRef(id))
		// A first name alone is anyone's, and a name or a number another customer has too may mean them.
		for _, w := range []struct{ col, is string }{{"email", c.Email}, {"phone", c.Phone}, {"name", c.Name}} {
			if w.is == "" || w.col == "name" && !strings.Contains(strings.TrimSpace(w.is), " ") {
				continue
			}
			n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM customer WHERE `+w.col+`=? COLLATE NOCASE AND id NOT IN (`+numbers(customers)+`)`, w.is)
			if err != nil {
				return h, err
			}
			if w.col == "phone" && n == 0 { // somebody else may have called from there
				if n, err = store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE phone=? AND id NOT IN (`+in+`)`, w.is); err != nil {
					return h, err
				}
			}
			if n == 0 {
				h.words = append(h.words, w.is)
			}
		}
	}
	lines, err := store.All[string](ctx, s.DB, `SELECT DISTINCT phone FROM request WHERE id IN (`+in+`) AND phone<>'' AND phone NOT IN (SELECT phone FROM customer WHERE id NOT IN (`+numbers(customers)+`)) AND phone NOT IN (SELECT phone FROM request WHERE id NOT IN (`+in+`))`)
	if err != nil {
		return h, err
	}
	h.words = append(h.words, lines...)
	h.rows = map[string][]int64{"request": ids, "message": messages, "lesson": lessons, "proposal": proposals, "customer": customers}
	return h, nil
}

// loosen takes away what still wants to do something with them: what is planned, and what the search finds.
func (s *Service) loosen(ctx context.Context, h hanging) error {
	for _, id := range h.rows["message"] {
		for _, k := range []string{"send", "learn", "along", "again"} {
			if _, err := s.Jobs.Drop(ctx, k, itoa(id)); err != nil {
				return err
			}
		}
	}
	for _, id := range h.rows["request"] {
		if _, err := s.Jobs.Drop(ctx, "work", itoa(id)); err != nil {
			return err
		}
		if err := s.index(ctx, "request", id); err != nil {
			return err
		}
	}
	return nil
}

// forget deletes requests for good with all that hangs on them, and customers beside those they leave behind.
func (s *Service) forget(ctx context.Context, rs []Request, customers ...int64) error {
	return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		h, err := s.hangs(ctx, rs, customers)
		if err != nil {
			return err
		}
		if err := s.loosen(ctx, h); err != nil {
			return err
		}
		for _, f := range h.files {
			if err := s.Files.Forget(ctx, f); err != nil && fault.Of(err).Status != 404 {
				return err
			}
		}
		_, err = s.DB.Erase(ctx, store.Gone{Rows: h.rows, Refs: h.refs, Words: h.words})
		return err
	})
}

// periods is how long what is about people stays here.
func (s *Service) periods(ctx context.Context) []app.Period {
	h, _ := s.house(ctx)
	settled := app.Period{What: words.T{De: "Erledigte Anfragen, mit allen Nachrichten und Dateien", En: "Settled requests, with all messages and files"}, Until: words.T{De: "für immer", En: "for good"},
		Why: words.T{De: "Bei euch wird nichts von selbst gelöscht. Unter „Warten und Aufbewahren“ lässt sich das ändern.", En: "Nothing is deleted by itself here. You can change that under “Waiting and keeping”."}}
	if h.Keep > 0 {
		settled.Until = words.T{De: fmt.Sprint(h.Keep, " Monate"), En: fmt.Sprint(h.Keep, " months")}
		settled.Why = words.T{De: "Gezählt ab dem letzten Wort. So lange kann noch jemand Ansprüche haben. Wer keine Anfrage mehr hat, geht mit seiner letzten.", En: "Counted from the last word. So long somebody may still have a claim. Whoever has no request left goes with their last one."}
	}
	out := []app.Period{settled}
	if h.Keep > 0 {
		out = append(out, app.Period{What: words.T{De: "Was gar keine Anfrage war, etwa Werbung", En: "What was no request at all, such as advertising"}, Until: words.T{De: "30 Tage", En: "30 days"},
			Why: words.T{De: "Falls ihr etwas aus Versehen beiseitelegt.", En: "In case you set something aside by mistake."}})
	}
	return append(out, app.Period{What: words.T{De: "Dateien, die jemand auf eurer Seite hochlädt und dann nicht abschickt", En: "Files somebody uploads on your page and then does not send"}, Until: words.T{De: "ein Tag", En: "a day"},
		Why: words.T{De: "Damit niemand noch einmal hochladen muss, der kurz unterbricht.", En: "So that nobody who is interrupted has to upload again."}})
}

const heaviest = 20 << 20 // what most mailboxes still take, counted before it grows on its way

// mayGo refuses files that must not go to this customer, or cannot.
func (s *Service) mayGo(ctx context.Context, r Request, ms []Message, ids []int64) error {
	var size int64
	for _, id := range ids {
		f, err := s.Files.Get(ctx, id)
		if err != nil {
			return err
		}
		size += f.Size
		switch {
		case f.Of == "":
		case f.Of != customerRef(r.Customer):
			return fault.New(409, "somebody-elses-data", "„"+f.Name+"“ sind die Daten von jemand anderem. | "+orElse(r.Name, r.Email)+" darf sie nicht bekommen. Verschickt ist nichts. | Nimm die Datei weg und stell die richtigen Daten zusammen.",
				"“"+f.Name+"” is somebody else's data. | "+orElse(r.Name, r.Email)+" must not get it. Nothing is sent. | Take the file away and put together the right data.").Then("exportPerson")
		case guessed(r, ms):
			return fault.New(409, "who-is-it", "Ob wirklich "+orElse(r.Name, r.Email)+" fragt, weiß noch niemand. | Die Adresse wurde auf eurer Seite nur eingetippt, und in der Datei steht alles, was hier gespeichert ist. Verschickt ist nichts. | Nimm die Datei weg und bitte erst um eine kurze Mail von dort. Danach geht sie mit.",
				"Nobody knows yet whether it is really "+orElse(r.Name, r.Email)+" who asks. | The address was only typed on your page, and the file holds all that is stored here. Nothing is sent. | Take the file away and first ask for a short mail from there. After that it goes along.")
		}
	}
	if size > heaviest && r.Email != "" {
		mb := (size + 1<<19) >> 20
		return fault.New(413, "too-heavy", fmt.Sprintf("Das ist zu groß für eine Mail. | Zusammen sind es %d MB, die meisten Postfächer nehmen nur 20. | Nimm kleinere Dateien, oder gib sie auf einem anderen Weg weiter.", mb),
			fmt.Sprintf("This is too big for a mail. | It is %d MB together, and most mailboxes take only 20. | Take smaller files, or hand them over another way.", mb))
	}
	return nil
}
