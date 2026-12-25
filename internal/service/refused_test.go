package service

import (
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// post is a mail server that says what a test wants to hear.
type post struct {
	sync.Mutex
	from func() error
	to   func(address string) error
	got  []string // the recipients of what it took, one line per mail
	rcpt []string
	keep func(raw []byte)
}

func (p *post) NewSession(*smtp.Conn) (smtp.Session, error) { return p, nil }
func (p *post) Reset()                                      { p.rcpt = nil }
func (p *post) Logout() error                               { return nil }
func (p *post) Mail(string, *smtp.MailOptions) error {
	p.Lock()
	defer p.Unlock()
	p.rcpt = nil
	return p.from()
}
func (p *post) Rcpt(to string, _ *smtp.RcptOptions) error {
	p.Lock()
	defer p.Unlock()
	if err := p.to(to); err != nil {
		return err
	}
	p.rcpt = append(p.rcpt, to)
	return nil
}
func (p *post) Data(r io.Reader) error {
	p.Lock()
	defer p.Unlock()
	p.got = append(p.got, strings.Join(p.rcpt, " "))
	b, err := io.ReadAll(r)
	if p.keep != nil {
		p.keep(b)
	}
	return err
}

// listen has the test's mailbox send through it.
func (p *post) listen(w *world) {
	w.Helper()
	srv := smtp.NewServer(p)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	w.ok(err)
	go func() { _ = srv.Serve(l) }()
	w.Cleanup(func() { _ = srv.Close() })
	sealed, err := auth.Seal(w.s.Auth.Box(), "")
	w.ok(err)
	w.ok(w.s.DB.Update(w.ctx, "box", w.box.ID, store.Set{"place": "own", "smtp": mail.Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, TLS: "none"}, "password": sealed}))
	w.s.Demo = false
}

func says(code int, enhanced smtp.EnhancedCode, text string) error {
	return &smtp.SMTPError{Code: code, EnhancedCode: enhanced, Message: text}
}

// What mail servers answer when they do not take a mail, as Stalwart, Postfix, Exchange and Google word it.
func TestWhoseFaultItIs(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{says(550, smtp.EnhancedCode{5, 1, 2}, "Mailbox does not exist."), "gone"},
		{says(550, smtp.EnhancedCode{5, 1, 1}, "<lena@kunde.example>: Recipient address rejected: User unknown in virtual mailbox table"), "gone"},
		{says(550, smtp.EnhancedCodeNotSet, "No such user here"), "gone"},
		{says(552, smtp.EnhancedCode{5, 2, 2}, "Mailbox full"), "full"},
		{says(554, smtp.EnhancedCode{5, 7, 1}, "<lena@kunde.example>: Recipient address rejected: Access denied"), "refused"},
		{says(501, smtp.EnhancedCode{5, 5, 4}, "You are not allowed to send from this address."), "box"},
		{says(553, smtp.EnhancedCode{5, 7, 1}, "<kontakt@firma.example>: Sender address rejected: not owned by user app"), "box"},
		{says(550, smtp.EnhancedCode{5, 7, 60}, "SMTP; Client does not have permissions to send as this sender"), "box"},
		{says(554, smtp.EnhancedCode{5, 7, 1}, "<lena@kunde.example>: Relay access denied"), "box"},
		{says(554, smtp.EnhancedCode{5, 7, 1}, "Message rejected as spam"), "here"},
		{says(552, smtp.EnhancedCode{5, 3, 4}, "Message size exceeds fixed limit"), "here"},
		{fault.New(401, "mailbox-refused", "", ""), "box"},
		{fault.New(409, "no-box", "", ""), "box"},
		{errors.New("something else"), "here"},
	} {
		if fault.Of(c.err).Code == "ours" { // as the mailbox hands it on
			c.err = fault.New(502, "mail-refused", "", "").With(c.err)
		}
		if b := refusal(c.err, "lena@kunde.example"); b.Why != c.want {
			t.Errorf("%v: %s, want %s", c.err, b.Why, c.want)
		}
	}
}

func TestAMailServerSaysNo(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	p := &post{from: func() error { return nil }}
	p.listen(w)
	r, err := w.s.open(w.ctx, came{who: mail.Who{Name: "Lena", Address: "lena@gmial.com"}, channel: ByPage, text: "Ab wann ist der Versand umsonst?", at: time.Now()})
	w.ok(err)
	see := func() Asked {
		w.Helper()
		r, err := w.s.request(w.ctx, r.ID)
		w.ok(err)
		a, err := w.s.asked(w.ctx, r)
		w.ok(err)
		return a
	}

	// No such address, said at once: the customer reads the answer on the page and can put it right there.
	p.to = func(a string) error {
		if a == "lena@gmial.com" {
			return says(550, smtp.EnhancedCode{5, 1, 2}, "Mailbox does not exist.")
		}
		return nil
	}
	if m := w.sent(r.ID, "Ab 80 €.", ""); m.State != "failed" || m.Back.Why != "gone" || m.Back.Meant != "lena@gmail.com" {
		t.Fatalf("%+v", m.Back)
	} else if m.Subject != "Antwort von Radwerk Lindner [#1001]" { // whoever asks on the page gives no subject
		t.Fatal(m.Subject)
	}
	if a := see(); !a.Lost || a.State != "answered" || len(a.Turns) != 2 {
		t.Fatalf("%+v", a)
	}
	r, err = w.s.request(w.ctx, r.ID)
	w.ok(err)
	w.ok(w.s.elsewhere(w.ctx, r, "lena@gmail.com"))
	w.idle()
	if a := see(); a.Lost || w.out().State != "sent" || !slices.Equal(p.got, []string{"lena@gmail.com"}) {
		t.Fatalf("%+v %v", a, p.got)
	}

	// Our own mailbox may not send any more: that is no matter of the address. The answer stands on the
	// page, and leaves by itself as soon as the mailbox works.
	p.from = func() error {
		return says(501, smtp.EnhancedCode{5, 5, 4}, "You are not allowed to send from this address.")
	}
	m := w.sent(r.ID, "Und ab 100 € gibt es eine Klingel dazu.", "")
	x := w.only()
	if m.Back == nil || m.Back.Why != "box" || !strings.Contains(m.Back.Says, w.box.Address) || x.Request.State != You || len(x.Cards) != 1 {
		t.Fatalf("%+v %+v", m.Back, x)
	}
	if a := see(); a.Lost || a.State != "answered" || len(a.Turns) != 3 {
		t.Fatalf("%+v", a)
	}
	p.from = func() error { return nil }
	b, err := w.s.box(w.ctx, w.box.ID)
	w.ok(err)
	w.ok(w.s.freed(w.ctx, b))
	w.idle()
	if x = w.only(); w.out().State != "sent" || x.Request.State != Waiting || len(x.Cards) != 0 || len(p.got) != 2 {
		t.Fatalf("%+v %+v", w.out(), x)
	}
	// It is out: undo does not lay it there once more.
	act, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM kit_act WHERE op='sendAgain'`)
	w.ok(err)
	if _, err := w.s.DB.Undo(store.Begin(w.ctx, &store.Act{Op: "undo"}), act); err == nil {
		t.Error("undone after it left")
	}

	// It says "later": nobody has to hear of that, unless it goes on for a day.
	p.to = func(string) error { return says(451, smtp.EnhancedCode{4, 7, 1}, "Greylisted, try again later") }
	do[Sent](w, "sendAnswer", Answer{Request: r.ID, Text: "Bis Freitag."})
	m = w.out()
	if err := w.s.deliver(w.ctx, sendJob{m.ID}); fault.Of(err).Wait == 0 || w.out().State != "leaving" {
		t.Fatal(err, w.out())
	}
	w.ok(w.s.DB.Update(w.ctx, "message", m.ID, store.Set{"send_at": store.Time(time.Now().Add(-25 * time.Hour))}))
	w.ok(w.s.deliver(w.ctx, sendJob{m.ID}))
	if m = w.out(); m.State != "failed" || m.Back.Why != "here" {
		t.Fatalf("%+v", m)
	}
}

// Who was copied in may have an address that does not exist. The customer has their answer all the same.
func TestACopyThatIsNotTaken(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	p := &post{from: func() error { return nil }, to: func(a string) error {
		if a == "chef@kunde.example" {
			return says(550, smtp.EnhancedCode{5, 1, 1}, "No such user")
		}
		return nil
	}}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Ab 80 €."})
	w.ok(w.s.DB.Update(w.ctx, "message", w.out().ID, store.Set{"cc": []mail.Who{{Address: "chef@kunde.example"}}}))
	p.listen(w)
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	x := w.only()
	if m := w.out(); m.State != "sent" || len(m.Cc) != 0 || !slices.Equal(p.got, []string{"lena@kunde.example"}) || !strings.Contains(x.Messages[len(x.Messages)-1].Text, "chef@kunde.example") {
		t.Fatalf("%+v %v %+v", m, p.got, x.Messages)
	}
}

// "We have deleted it all" reaches them before all is deleted, and while it cannot, nothing goes.
func TestForgettingWaitsForTheAnswer(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	fine := func(string) error { return nil }
	p := &post{from: func() error { return nil }, to: fine}
	p.listen(w)
	w.mail("lena@kunde.example", "Daten", "Bitte löscht meine Daten.")
	x := w.only()
	do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Hallo Lena, wir haben alles gelöscht."})
	p.to = func(string) error { return says(451, smtp.EnhancedCode{4, 7, 1}, "Try again later") }
	if _, err := op.Call[app.Forgetting](w.ctx, w.s.R, "forgetPerson", whose(x.Customer.ID)); fault.Of(err).Code != "one-leaves" || len(w.only().Messages) != 2 {
		t.Fatalf("%v", err)
	}
	p.to = fine
	was := len(p.got)
	if f := w.forget(x.Customer.ID); len(f.Goes) != 3 || f.Goes[2].Count != 2 || len(p.got) != was+1 || len(do[Requests](w, "findRequests", map[string]any{}).Requests) != 0 {
		t.Fatalf("%+v, %d mails", f, len(p.got))
	}
}

func TestTheirRights(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	p := &post{from: func() error { return nil }, to: func(string) error { return nil }}
	p.listen(w)
	w.mail("lena@kunde.example", "Daten", "Bitte löscht meine Daten.")
	x := w.only()
	c := do[Checked](w, "checkAnswer", map[string]any{"request": x.Request.ID, "text": "Hallo Lena, wir löschen jetzt alles."})
	if c.Rights != "erase" || c.Typed != "" {
		t.Fatalf("%+v", c)
	}
	// What the answer says is laid ready to be done, and goes with the answer when that comes back.
	erasing := func() []desk.Proposal {
		return slices.DeleteFunc(w.only().Cards, func(c desk.Proposal) bool { return c.Op != "forgetPerson" })
	}
	m := do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Hallo Lena, wir löschen jetzt alles.", "besides": "Newsletter abmelden"})
	if l := erasing(); len(l) != 1 || l[0].Without == "" {
		t.Fatalf("%+v", l)
	}
	do[Request](w, "recallAnswer", map[string]any{"message": m.Message})
	if l := w.only().Cards; len(erasing()) != 0 || len(l) != 1 || !strings.Contains(string(l[0].Input), "Newsletter") {
		t.Fatalf("%+v", l)
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Hallo Lena, wir löschen jetzt alles."})
	// Thanks do not take it off the desk.
	w.mail("lena@kunde.example", "Re: Daten", "Danke!")
	today := do[Today](w, "getToday", map[string]any{})
	if !slices.ContainsFunc(today.Decisions, func(d Decision) bool { return d.Card.Op == "forgetPerson" && d.Request != nil }) {
		t.Fatalf("%+v", today.Decisions)
	}
	yes := erasing()[0].ID
	if got := do[desk.Accepted](w, "acceptProposal", map[string]any{"id": yes}); !strings.Contains(string(got.Result), `"count":3`) {
		t.Fatalf("%+v", got)
	}
	if n := len(do[Today](w, "getToday", map[string]any{}).Decisions); n != 0 {
		t.Fatalf("%d left", n)
	}

	// Somebody typed an address on the page: nobody knows whether it is theirs, so nothing is told and nothing goes.
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true}))
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	token, _ := w.ask(srv, map[string]any{"name": "Mara", "email": "mara@kunde.example", "sure": true, "text": "Welche Daten habt ihr über mich gespeichert?"})
	r := w.token(token)
	c = do[Checked](w, "checkAnswer", map[string]any{"request": r, "text": "Antworte bitte kurz auf diese Mail."})
	if c.Rights != "copy" || c.Typed == "" {
		t.Fatalf("%+v", c)
	}
	mara := w.only().Customer.ID
	file, _ := w.copy(mara)
	first := func() string {
		return strings.Join(do[app.Forgetting](w, "lookAtForgetting", whose(mara)).First, "\n")
	}
	if _, err := op.Call[Sent](w.ctx, w.s.R, "sendAnswer", map[string]any{"request": r, "text": "Anbei alles.", "files": []int64{file}}); fault.Of(err).Code != "who-is-it" || !strings.Contains(first(), "nur eingetippt") {
		t.Fatalf("%v; %s", err, first())
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": r, "text": "Antworte bitte kurz auf diese Mail."})
	if l := erasing(); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	w.mail("mara@kunde.example", "Re: Daten [#"+itoa(r)+"]", "Ja, das bin ich.")
	if s := first(); strings.Contains(s, "nur eingetippt") {
		t.Fatal(s)
	}
	// What there is about one never reaches another, whoever attaches it.
	w.mail("max@kunde.example", "Daten", "Welche Daten habt ihr über mich?")
	other := do[Requests](w, "findRequests", map[string]any{"text": "max@kunde.example"}).Requests[0].ID
	if _, err := op.Call[Sent](w.ctx, w.s.R, "sendAnswer", map[string]any{"request": other, "text": "Anbei alles.", "files": []int64{file}}); fault.Of(err).Code != "somebody-elses-data" {
		t.Fatal(err)
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": r, "text": "Anbei alles.", "files": []int64{file}})
}
