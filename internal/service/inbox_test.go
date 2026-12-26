package service

import (
	"bytes"
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

type lit struct{ *bytes.Reader }

func (l lit) Size() int64 { return int64(l.Reader.Len()) }

// inbox gives a mailbox an IMAP server with these mails in it.
func inbox(t *testing.T, s *Service, box Box, raws ...string) Box {
	t.Helper()
	return inboxWith(t, s, box, map[string][]string{"INBOX": raws})
}

// inboxWith is the same with more folders.
func inboxWith(t *testing.T, s *Service, box Box, folders map[string][]string) Box {
	t.Helper()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("x", "pw")
	for f, raws := range folders {
		ok(u.Create(f, nil))
		for _, r := range raws {
			_, err := u.Append(f, lit{bytes.NewReader([]byte(strings.ReplaceAll(r, "\n", "\r\n")))}, &imap.AppendOptions{Time: time.Now()})
			ok(err)
		}
	}
	mem.AddUser(u)
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	ok(err)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close() })
	ctx := who.With(t.Context(), who.App(who.Rule, "de"))
	sealed, err := auth.Seal(s.Auth.Box(), "pw")
	ok(err)
	ok(s.DB.Update(ctx, "box", box.ID, store.Set{"imap": mail.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLS: "none"}, "login": "x", "password": sealed}))
	box, err = s.box(ctx, box.ID)
	ok(err)
	return box
}

// One mail that cannot be opened holds up nobody after it, and someone here hears of it.
func TestAMailThatCannotBeOpened(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	defer func(was func([]byte) (mail.Mail, error)) { parse = was }(parse)
	parse = func(raw []byte) (mail.Mail, error) {
		if strings.Contains(string(raw), "Subject: Stuck") {
			panic("as if the container had been stopped")
		}
		return mail.Parse(raw)
	}
	w.box = inbox(t, w.s, w.box,
		"From: Mia <mia@kunde.example>\nTo: hallo@radwerk.example\nSubject: Stuck\nMessage-ID: <s@kunde.example>\n\nHallo\n",
		"From: Lena <lena@kunde.example>\nTo: hallo@radwerk.example\nSubject: Versand\nMessage-ID: <h@kunde.example>\n\nAb wann umsonst?\n")
	for range 3 {
		func() {
			defer func() { _ = recover() }()
			w.s.watch(who.With(w.ctx, who.App(who.Rule, "de")), w.box, false)
		}()
	}
	w.idle()
	l := do[Requests](w, "findRequests", map[string]any{}).Requests
	if len(l) != 2 || !slices.ContainsFunc(l, func(r Request) bool { return r.Subject == "Versand" }) {
		t.Fatalf("%+v", l)
	}
	for _, r := range l {
		if x := do[Whole](w, "getRequest", map[string]any{"request": r.ID}); r.Subject == "Stuck" && (r.State != You || x.Customer.Email != "mia@kunde.example" || len(x.Cards) != 1 || x.Cards[0].Kind != "handover") {
			t.Fatalf("%+v %+v", r, x)
		}
	}
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM x_place WHERE next=3 AND tries=0`); err != nil || n != 1 {
		t.Fatal("it would be read again", n, err)
	}
}

// What came along and is not here is said, and no answer leaves as if it had been read.
func TestAnAttachmentThatIsMissing(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	raw := "From: Lena <lena@kunde.example>\nTo: hallo@radwerk.example\nSubject: Versand\nMessage-ID: <1@kunde.example>\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\nAb wann umsonst?\n"
	for i := range 21 {
		raw += "--b\nContent-Type: application/x-thing\nContent-Disposition: attachment; filename=f" + itoa(int64(i)) + ".bin\n\nx\n"
	}
	m, err := mail.Parse([]byte(strings.ReplaceAll(raw+"--b--\n", "\n", "\r\n")))
	w.ok(err)
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, m, false))
	w.idle()
	if x := w.only(); x.Request.State != You || !slices.Equal(x.Messages[0].Lost, []string{"f20.bin"}) {
		t.Fatalf("%+v %+v", x.Request, x.Messages)
	}
}

// The date in a mail is what its sender wrote there.
func TestWhenAMailCame(t *testing.T) {
	got := time.Now().Add(-time.Hour)
	for says, want := range map[time.Time]time.Time{
		{}:                        got,
		got.AddDate(0, 0, -2):     got.AddDate(0, 0, -2),
		got.AddDate(-3, 0, 0):     got,
		time.Now().Add(time.Hour): got,
	} {
		if w := when(says, got); !w.Equal(want) {
			t.Errorf("%v: %v, want %v", says, w, want)
		}
	}
}

// A name inside our house is no address on the internet, and it is not even looked up.
func TestNamesInsideTheHouse(t *testing.T) {
	defer func(was func(context.Context, string) bool) { takesMail = was }(takesMail)
	var asked []string
	takesMail = func(_ context.Context, d string) bool { asked = append(asked, d); return true }
	w := start(t)
	w.s.Demo = false
	for a, dead := range map[string]bool{"a@localhost": true, "a@db.cell-system.svc": true, "a@db.cell-system.svc.cluster.local": true, "a@kunde.example": false} {
		if d := w.s.doubt(w.ctx, a, false); (d != nil && d.Dead) != dead {
			t.Errorf("%s: %+v", a, d)
		}
	}
	if !slices.Equal(asked, []string{"kunde.example"}) {
		t.Error("looked up", asked)
	}
}
