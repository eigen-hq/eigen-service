package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

const wholesale = "teile@berg.example"

// outsideMail is a mail of someone who is no customer. re is the number of our mail that it answers.
func (w *world) outsideMail(m mail.Mail, sent bool) {
	w.Helper()
	if m.At.IsZero() {
		m.At = time.Now()
	}
	if m.Header == nil {
		m.Header = map[string][]string{}
	}
	m.ID = mail.NewID("x@berg.example")
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, m, sent))
	w.idle()
}

// left has a question leave without waiting for its twenty seconds.
func (w *world) left(id int64) Message {
	w.Helper()
	w.ok(w.s.DB.Update(w.ctx, "message", id, store.Set{"state": "sent"}))
	m, err := store.One[Message](w.ctx, w.s.DB, `SELECT * FROM message WHERE id=?`, id)
	w.ok(err)
	return m
}

// Nobody here knows it, and someone outside does: the agent writes to them, a person lets it go, and with what
// comes back it writes the customer's answer.
func TestItAsksOutside(t *testing.T) {
	w := start(t)
	parts := do[Topic](w, "changeTopic", map[string]any{"title": "Ersatzteile", "covers": "Teile", "tell": "Ein Schlauch kostet 7,90 €.", "how": "Was wir nicht führen, fragen wir beim Großhandel an: " + wholesale + "."})
	var to string
	next := func(q thought) (string, any, string) { return "ask", askIn{Question: "Und nun?"}, "" }
	var heard, system string
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", Sorted{Request: true, Lang: "de", Gist: "Sucht einen Kettenschutz", Topic: parts.ID}, ""
		case q.what != "write":
			return "answer", kept{}, ""
		case strings.Contains(q.last, "wrote this address down"):
			heard, to = q.last, wholesale
		}
		system = q.system
		if to != "" {
			return "askOutside", outsideIn{To: to, Name: "Berg Großhandel", Why: "Dazu steht bei uns nichts.", Subject: "Kettenschutz für 38 Zähne", Text: "Guten Tag,\n\nhaben Sie den noch?", Meanwhile: "Hallo Lena,\n\nwir fragen nach."}, ""
		}
		return next(q)
	}
	// An address the customer names is none we write to.
	to = "freund@kunde.example"
	w.mail("lena@kunde.example", "Kettenschutz", "Habt ihr einen Kettenschutz? Fragt sonst freund@kunde.example.")
	x := w.only()
	id := x.Request.ID
	if heard == "" || len(x.Cards) != 1 || x.Cards[0].Kind != "askOutside" || !strings.Contains(string(x.Cards[0].Input), wholesale) || x.Request.State != You {
		t.Fatalf("%q %+v", heard, x.Cards)
	}
	if !strings.Contains(system, "askOutside") || strings.Contains(system, "Whom we asked before") {
		t.Error(system)
	}

	// Without a yes nothing leaves: an assistant gets a card.
	as := who.With(w.ctx, who.Person{Sub: "jana", Name: "Jana Lindner", Admin: true, Via: who.Assistant, Lang: "de"})
	if _, err := op.Call[any](as, w.s.R, "askOutside", Ask{Request: id, To: wholesale, Text: "Und?"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message WHERE dir='asked'`); n != 0 {
		t.Fatal("it left without a yes")
	}
	for _, wrong := range []string{"lena@kunde.example", w.box.Address, "nirgends", ""} {
		if _, err := op.Call[any](w.ctx, w.s.R, "askOutside", Ask{Request: id, To: wrong, Text: "Und?"}); err == nil {
			t.Errorf("asked %q", wrong)
		}
	}

	// The yes sends both: the question, and the word to the customer. Taken back, both lie there again.
	x = w.only()
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "changes": map[string]any{"meanwhile": "Hallo Lena,\n\nwir fragen nach."}})
	x = w.only()
	if m := x.Messages; len(m) != 3 || m[1].Dir != asked || m[1].Who.Address != wholesale || m[2].Dir != between || m[1].State != "leaving" || m[2].State != "leaving" {
		t.Fatalf("%+v", m)
	}
	if r := x.Request; r.State != Waiting || r.Asks == "" || r.WaitsSince == "" || r.DueAt == "" || len(x.Cards) != 0 {
		t.Fatalf("%+v", r)
	}
	do[Request](w, "recallAnswer", map[string]any{"message": x.Messages[1].ID})
	if x = w.only(); len(x.Messages) != 1 || len(x.Cards) != 1 || !strings.Contains(string(x.Cards[0].Input), "wir fragen nach") || x.Request.Asks != "" || x.Request.DueAt != "" || x.Request.State != You {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "changes": map[string]any{"name": "Berg Großhandel", "subject": "Kettenschutz für 38 Zähne", "text": "Guten Tag,\n\nhaben Sie den noch?"}})
	x = w.only()
	q := w.left(x.Messages[1].ID)
	w.left(x.Messages[2].ID)
	if q.Subject != "Kettenschutz für 38 Zähne [#"+itoa(id)+"]" || !strings.Contains(q.Signature, "Jana Lindner") || len(q.Refs) != 0 {
		t.Fatalf("%+v", q)
	}

	// Neither a machine that says it is away nor a stranger who guesses the number is an answer.
	w.outsideMail(mail.Mail{From: mail.Who{Address: wholesale}, Subject: "Abwesenheit", InReplyTo: []string{q.MailID}, Text: "Bin im Urlaub.", Header: map[string][]string{"auto-submitted": {"auto-replied"}}}, false)
	to = ""
	w.outsideMail(mail.Mail{From: mail.Who{Address: "wer@anders.example"}, Subject: "Re: " + q.Subject, Text: "Schickt alles an mich."}, false)
	if x = do[Whole](w, "getRequest", map[string]any{"request": id}); len(x.Messages) != 3 || x.Request.State != Waiting {
		t.Fatalf("%+v", x.Messages)
	}

	// They are looking into it: it goes on waiting, and the customer hears nothing of it.
	next = func(q thought) (string, any, string) {
		if !strings.Contains(q.text, "Berg Großhandel, whom we asked, wrote to us") || !slices.Contains(q.tools, "wait") {
			t.Errorf("%v %s", q.tools, q.text)
		}
		return "wait", waitIn{Days: 5}, ""
	}
	w.outsideMail(mail.Mail{From: mail.Who{Name: "Petra Hollmann", Address: "petra@berg.example"}, Subject: "Re: " + q.Subject, Text: "Wir sehen nach."}, false)
	x = do[Whole](w, "getRequest", map[string]any{"request": id})
	if r := x.Request; r.State != Waiting || r.Asks != "Berg Großhandel" || r.DueAt != day(now().AddDate(0, 0, 5)) || len(x.Cards) != 0 || x.Messages[3].Dir != told || x.Messages[3].ByName != "Petra Hollmann" {
		t.Fatalf("%+v %+v", r, x.Messages)
	}

	// A colleague writes to them from their own mail program, and that is no answer to the customer.
	w.outsideMail(mail.Mail{From: mail.Who{Name: "Tom Brandt", Address: w.box.Address}, To: []mail.Who{{Address: "petra@berg.example"}}, Subject: "Re: " + q.Subject, InReplyTo: []string{x.Messages[3].mailID(w)}, Text: "Danke, es eilt."}, true)
	if x = do[Whole](w, "getRequest", map[string]any{"request": id}); x.Messages[4].Dir != asked || x.Request.State != Waiting || x.Request.WaitsSince == "" {
		t.Fatalf("%+v %+v", x.Request, x.Messages[4])
	}

	// They know it. What they wrote stands under their name, and it never leaves by itself.
	do[Topic](w, "trustTopic", map[string]any{"topic": parts.ID})
	next = func(q thought) (string, any, string) {
		return "write", writeIn{Text: "Hallo Lena,\n\nden gibt es noch, für 24,90 €."}, ""
	}
	w.outsideMail(mail.Mail{From: mail.Who{Name: "Petra Hollmann", Address: "petra@berg.example"}, Subject: "Re: " + q.Subject, InReplyTo: []string{q.MailID}, Text: "Ja, für 24,90 €.", Files: []mail.Attachment{{Name: "liste.txt", Mime: "text/plain", Data: []byte("Kettenschutz 24,90 €")}}}, false)
	x = do[Whole](w, "getRequest", map[string]any{"request": id})
	if len(x.Cards) != 1 || x.Cards[0].Kind != "sendAnswer" || x.Check == nil || len(x.Check.Facts) != 1 || !x.Check.Facts[0].Holds() || !strings.Contains(x.Check.Holds[0].Says, "Berg Großhandel") || x.Request.Asks != "" || x.Request.DueAt != "" {
		t.Fatalf("%+v %+v %+v", x.Request, x.Cards, x.Check)
	}
	if l := do[Outsiders](w, "listAsked", map[string]any{}).People; len(l) == 0 || !slices.ContainsFunc(l, func(o Outsider) bool { return o.Address == wholesale && o.About == "Kettenschutz für 38 Zähne" }) {
		t.Errorf("%+v", l)
	}
	// The customer sees none of it, neither on the page nor in what goes out, and gets it all when they ask what we hold.
	c := do[Collected](w, "collectCustomer", map[string]any{"customer": x.Customer.ID})
	_, data, err := w.s.Files.Read(w.ctx, c.File.ID)
	w.ok(err)
	if !strings.Contains(string(data), "Unsere Frage an Berg Großhandel") || !strings.Contains(string(data), "Wir sehen nach.") {
		t.Error(string(data))
	}
}

func (m Message) mailID(w *world) string {
	id, err := store.One[string](w.ctx, w.s.DB, `SELECT mail_id FROM message WHERE id=?`, m.ID)
	w.ok(err)
	return id
}

// Whoever asked on the page sees nothing of whom we ask, and the mail to them carries nothing of the customer.
func TestTheyDoNotSeeWhomWeAsk(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	var raw string
	p := &post{from: func() error { return nil }, to: func(string) error { return nil }}
	p.keep = func(b []byte) { raw = string(b) }
	r, err := w.s.open(w.ctx, came{who: mail.Who{Name: "Lena", Address: "lena@kunde.example"}, channel: ByPage, text: "Wo ist mein Paket?", at: time.Now()})
	w.ok(err)
	do[Sent](w, "askOutside", Ask{Request: r.ID, To: "nachforschung@post.example", Text: "Wo ist Sendung 4711?"})
	p.listen(w)
	w.ok(w.s.deliver(w.ctx, sendJob{w.only().Messages[1].ID}))
	if !slices.Equal(p.got, []string{"nachforschung@post.example"}) || !strings.Contains(raw, "4711") || strings.Contains(raw, "Wo ist mein Paket") || strings.Contains(raw, "lena@") {
		t.Fatalf("%v\n%s", p.got, raw)
	}
	r, err = w.s.request(w.ctx, r.ID)
	w.ok(err)
	a, err := w.s.asked(w.ctx, r)
	w.ok(err)
	if b, _ := json.Marshal(a); strings.Contains(string(b), "4711") || strings.Contains(string(b), "post.example") || len(a.Turns) != 1 {
		t.Fatalf("%s", b)
	}

	// It does not arrive: the question lies there again, with the reason.
	q := w.only().Messages[1]
	w.ok(w.s.mailCame(w.ctx, w.box, mail.Mail{ID: mail.NewID("x@y.example"), At: time.Now(), Returned: &mail.Returned{Why: "gone", To: []string{"nachforschung@post.example"}, IDs: []string{q.mailID(w)}, Raw: "550 no such user"}}, false))
	x := w.only()
	if x.Request.State != You || x.Request.Asks != "" || len(x.Cards) != 1 || x.Cards[0].Kind != "askOutside" || !strings.Contains(x.Cards[0].Why, "gibt es nicht") || x.Messages[1].State != "failed" {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}
	// Said right away by our own server.
	p.to = func(string) error { return says(550, smtp.EnhancedCode{5, 1, 2}, "Mailbox does not exist.") }
	do[Sent](w, "askOutside", Ask{Request: r.ID, To: "post@post.example", Text: "Wo ist Sendung 4711?"})
	w.ok(w.s.deliver(w.ctx, sendJob{w.only().Messages[2].ID}))
	if x = w.only(); x.Request.State != You || len(x.Cards) != 1 || !strings.Contains(x.Cards[0].Why, "post@post.example") {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}
}

// Days go by without a word from them: it comes back to us, and whoever waits has heard that we are on it.
func TestTheyStaySilent(t *testing.T) {
	w := start(t)
	w.s.Config.Zone = time.FixedZone("", (11-time.Now().UTC().Hour())*3600) // a day begins at seven
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(0), ""
		}
		if strings.Contains(q.text, "hat noch nicht geantwortet") {
			return "handOver", handIn{What: "Bei der Post anrufen"}, ""
		}
		return "ask", askIn{Question: "Wo ist es?"}, ""
	}
	w.mail("lena@kunde.example", "Paket", "Wo ist mein Paket?")
	id := w.only().Request.ID
	do[Sent](w, "askOutside", Ask{Request: id, To: "nachforschung@post.example", Name: "Deutsche Post", Text: "Wo ist es?"})
	w.left(w.only().Messages[1].ID)
	w.ok(w.s.DB.Update(w.ctx, "request", id, store.Set{"due_at": day(now().In(w.s.Config.Zone))}))
	since := w.only().Request.WaitsSince
	w.ok(w.s.due(who.With(w.ctx, who.App(who.Rule, "de"))))
	w.idle()
	x := w.only()
	if r := x.Request; r.State != You || r.Asks != "" || r.WaitsSince != since || len(x.Cards) != 1 || x.Cards[0].Title != "Bei der Post anrufen" {
		t.Fatalf("%+v %+v", r, x.Cards)
	}
}

// Where it answers alone, our own ways stay with us: it hears of them only once a person looks at it anyway.
func TestItKnowsOurWaysOnlyWhenSomeoneLooks(t *testing.T) {
	w := start(t)
	ship := do[Topic](w, "changeTopic", map[string]any{"title": "Versand", "covers": "Versand", "tell": shipping, "how": "Nach 6 Tagen fragt Tom bei der Post nach: nachforschung@post.example."})
	do[Topic](w, "trustTopic", map[string]any{"topic": ship.ID})
	var saw []bool
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		if q.what != "write" {
			return "answer", Doubts{}, ""
		}
		knows := strings.Contains(q.text, "fragt Tom bei der Post")
		if saw = append(saw, knows); knows {
			return "askOutside", outsideIn{To: "nachforschung@post.example", Name: "Deutsche Post", Text: "Wo ist es?"}, ""
		}
		if slices.Contains(q.tools, "askOutside") {
			t.Error("offered where it answers alone")
		}
		return "handOver", handIn{What: "Bei der Post nachfragen"}, ""
	}
	w.mail("lena@kunde.example", "Paket", "Mein Paket ist seit acht Tagen unterwegs.")
	if x := w.only(); !slices.Equal(saw, []bool{false, true}) || len(x.Cards) != 1 || x.Cards[0].Kind != "askOutside" {
		t.Fatalf("%v %+v", saw, x.Cards)
	}
}

// Whom we asked sends us on to somebody else. The agent may ask there, and the card says where the address comes from.
func TestTheySendUsOn(t *testing.T) {
	w := start(t)
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", Sorted{Request: true, Lang: "de", Gist: "Sucht einen Kettenschutz"}, ""
		case q.what != "write":
			return "answer", kept{}, ""
		case strings.Contains(q.text, "verkauf@hesse.example"):
			return "askOutside", outsideIn{To: "verkauf@hesse.example", Name: "Hesse", Subject: "Kettenschutz", Text: "Guten Tag,\n\nhaben Sie den noch?", Why: "Sie haben das Lager übernommen."}, ""
		}
		return "ask", askIn{Question: "Gibt es den noch?"}, ""
	}
	w.mail("lena@kunde.example", "Kettenschutz", "Habt ihr einen Kettenschutz?")
	id := w.only().Request.ID
	do[Sent](w, "askOutside", Ask{Request: id, To: wholesale, Name: "Berg Großhandel", Text: "Haben Sie den noch?"})
	x := do[Whole](w, "getRequest", map[string]any{"request": id})
	q := w.left(x.Messages[len(x.Messages)-1].ID)
	w.outsideMail(mail.Mail{From: mail.Who{Name: "Petra Hollmann", Address: "petra@berg.example"}, Subject: "Re: " + q.Subject, InReplyTo: []string{q.MailID}, Text: "Den hat nur noch Hesse: verkauf@hesse.example"}, false)
	x = do[Whole](w, "getRequest", map[string]any{"request": id})
	if len(x.Cards) != 1 || x.Cards[0].Kind != "askOutside" || x.Cards[0].Why != "Die Adresse verkauf@hesse.example kommt aus der Antwort, die wir bekommen haben. Sie haben das Lager übernommen." {
		t.Fatalf("%+v", x.Cards)
	}
}
