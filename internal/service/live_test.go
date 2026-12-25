package service

import (
	"crypto/tls"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
)

// TestLiveMail reads and answers a shared mailbox on the mail server cells run. LIVE_MAIL names a file
// with the logins: {"app":"password of service@svc.test", "mia":"password of mia@svc.test"}; the app service may read
// and answer kontakt@svc.test, and mia@ is the customer. The server listens on 18193 (IMAPS), 18165
// (SMTPS) and 18225 (for apps, no TLS).
func TestLiveMail(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("LIVE_MAIL"))
	if err != nil {
		t.Skip("LIVE_MAIL is not set")
	}
	var live struct{ App, Mia string }
	if err := json.Unmarshal(raw, &live); err != nil {
		t.Fatal(err)
	}
	w := start(t)
	own := &tls.Config{InsecureSkipVerify: true} // the test server's own certificate
	imap := mail.Server{Host: "localhost", Port: 18193, TLS: "tls"}
	w.s.Demo = false
	w.s.Cell.Post = &mail.Box{IMAP: imap, SMTP: mail.Server{Host: "localhost", Port: 18225, TLS: "none"}, User: "service@svc.test", Password: live.App, Address: "service@svc.test", Config: own}
	mia := &mail.Box{IMAP: imap, SMTP: mail.Server{Host: "localhost", Port: 18165, TLS: "tls"}, User: "mia@svc.test", Password: live.Mia, Address: "mia@svc.test", Name: "Mia Vogt", Config: own}
	w.ok(w.s.DB.Delete(w.ctx, "box", w.box.ID))
	id, err := w.s.DB.Insert(w.ctx, "box", store.Set{"address": "kontakt@svc.test", "name": "Radwerk Lindner", "place": "cell", "at": store.Now()})
	w.ok(err)
	ship := w.topic("Versand", shipping, false)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo Mia,\n\nder Versand kostet 4,90 €, ab 80 € nichts.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", kept{}, ""
	}
	ctx := w.ctx
	w.ok(w.s.Jobs.Add(ctx, "readBox", itoa(id), boxJob{id}, time.Time{}))
	until := func(what string, d time.Duration, f func() bool) {
		t.Helper()
		began := time.Now()
		for !f() {
			if time.Since(began) > d {
				b, _ := w.s.box(ctx, id)
				t.Fatalf("%s: not within %s; the mailbox says %+v", what, d, b.Fault)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("%s after %s", what, time.Since(began).Round(100*time.Millisecond))
	}
	run := mail.NewID("x@svc.test")[:8]

	png := []byte("\x89PNG\r\n\x1a\n0000")
	first, err := mia.Send(ctx, mail.Out{To: []mail.Who{{Address: "kontakt@svc.test"}}, Subject: "Versand nach Hause " + run, Text: "Hallo,\n\nwas kostet der Versand? Ein Bild liegt bei.\n\nViele Grüße\nMia", Files: []mail.Attachment{{Name: "rad.png", Mime: "image/png", Data: png}}})
	w.ok(err)
	var x Whole
	find := func() bool {
		l := do[Requests](w, "findRequests", map[string]any{"text": run})
		if len(l.Requests) == 0 {
			return false
		}
		x = do[Whole](w, "getRequest", map[string]any{"request": l.Requests[0].ID})
		return true
	}
	until("the request with its answer", 15*time.Second, func() bool { return find() && len(x.Cards) == 1 })
	if x.Customer.Email != "mia@svc.test" || x.Customer.Name != "Mia Vogt" || len(x.Messages[0].Files) != 1 || x.Messages[0].Files[0].Name != "rad.png" {
		t.Fatalf("%+v %+v", x.Customer, x.Messages)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	until("sent", 40*time.Second, func() bool { return find() && x.Messages[len(x.Messages)-1].State == "sent" })

	// What Mia got.
	got := func() (out mail.Mail, ok bool) {
		c, err := mia.Open(ctx)
		w.ok(err)
		defer c.Close()
		fs, err := c.Folders()
		w.ok(err)
		heads, _, err := c.Since(mail.Role(fs, "inbox"), mail.Place{}, time.Now().AddDate(0, 0, -1))
		w.ok(err)
		var uids []uint32
		for _, h := range heads {
			uids = append(uids, h.UID)
		}
		if len(uids) == 0 {
			return
		}
		raws, err := c.Read(uids)
		w.ok(err)
		for _, r := range raws {
			if m, err := mail.Parse(r.Body); err == nil && strings.Contains(m.Subject, run) {
				out, ok = m, true
			}
		}
		return
	}
	var m mail.Mail
	until("in Mia's mailbox", 10*time.Second, func() (ok bool) { m, ok = got(); return })
	asked, err := mail.Parse(first)
	w.ok(err)
	if m.From.Address != "kontakt@svc.test" || m.From.Name != "Radwerk Lindner" || len(m.InReplyTo) != 1 || m.InReplyTo[0] != asked.ID || !strings.Contains(m.Text, "4,90 €") || !strings.HasPrefix(m.Subject, "Re: ") {
		t.Fatalf("Mia got %+v", m)
	}

	// Mia answers, and it lands in the same request: all of her words, without what she quotes.
	_, err = mia.Send(ctx, mail.Out{To: []mail.Who{{Address: "kontakt@svc.test"}}, Subject: m.Subject, InReplyTo: m.ID, References: m.InReplyTo, Text: "Und nach Österreich?\n\nDanke für die schnelle Antwort.\nMein alter Rahmen ist gebrochen, es eilt.\n\nAm 24.12.2026 um 20:10 schrieb Radwerk Lindner <kontakt@svc.test>:\n> Hallo Mia,\n> der Versand kostet 4,90 €.\n>\n> Welche Größe hat der Rahmen?\n\n56 cm"})
	w.ok(err)
	until("her reply in the same request", 15*time.Second, func() bool { return find() && len(x.Messages) == 3 && len(x.Cards) == 1 })
	if q := x.Messages[2]; q.Text != "Und nach Österreich?\n\nDanke für die schnelle Antwort.\nMein alter Rahmen ist gebrochen, es eilt.\n\n> Welche Größe hat der Rahmen?\n56 cm" || q.Quote == "" {
		t.Fatalf("%+v", q)
	}

	// Someone answers it in a mail program: a copy lies among the sent mail, and the request is settled.
	box, err := w.s.mailbox(Box{Address: "kontakt@svc.test", Name: "Radwerk Lindner", Place: "cell"})
	w.ok(err)
	out := mail.Out{ID: mail.NewID("kontakt@svc.test"), To: []mail.Who{{Address: "mia@svc.test"}}, Subject: m.Subject, InReplyTo: m.ID, Text: "Ja, für 9,90 €."}
	copyOf, _, err := out.Build(box)
	w.ok(err)
	w.ok(box.File(ctx, copyOf, out.ID))
	w.ok(w.s.Jobs.Add(ctx, "readBox", itoa(id), boxJob{id}, time.Time{})) // else the round of the next minute does
	until("answered elsewhere", 70*time.Second, func() bool { return find() && x.Request.State == Waiting && len(x.Cards) == 0 })
	if l := x.Messages[len(x.Messages)-1]; l.Dir != "out" || l.Text != "Ja, für 9,90 €." {
		t.Fatalf("%+v", l)
	}

	// An answer to an address that does not exist comes back, and the request says so.
	lost := do[Request](w, "createRequest", map[string]any{"text": "Ab wann ist der Versand umsonst?", "name": "Lena", "email": "lena" + run + "@nowhere.invalid"})
	do[Sent](w, "sendAnswer", Answer{Request: lost.ID, Text: "Ab 80 €."})
	w.ok(w.s.deliver(ctx, sendJob{w.out().ID}))
	until("came back", 90*time.Second, func() bool { m := w.out(); return m.State == "failed" })
	if o := w.out(); o.Back == nil || o.Back.Why != "gone" || o.Back.To != "lena"+strings.ToLower(run)+"@nowhere.invalid" {
		t.Fatalf("%+v", o.Back)
	} else {
		t.Logf("the report says %+v", *o.Back)
	}
	if b, _ := w.s.box(ctx, id); b.Fault != nil || b.ReadAt == "" {
		t.Errorf("the mailbox: %+v", b)
	}

	// The server knows at once that there is no such address in its own domain.
	lost = do[Request](w, "createRequest", map[string]any{"text": "Ab wann ist der Versand umsonst?", "name": "Lena", "email": "lena" + run + "@svc.test"})
	do[Sent](w, "sendAnswer", Answer{Request: lost.ID, Text: "Ab 80 €."})
	w.ok(w.s.deliver(ctx, sendJob{w.out().ID}))
	if o := w.out(); o.Back == nil || o.Back.Why != "gone" {
		t.Fatalf("%+v %+v", o, o.Back)
	} else {
		t.Logf("refused at once: %+v", *o.Back)
	}

	// Our mailbox is gone: it says so in plain words, and what waits for it leaves once it is back.
	w.ok(w.s.DB.Update(ctx, "box", id, store.Set{"address": "weg@svc.test"}))
	mias := do[Request](w, "createRequest", map[string]any{"text": "Habt ihr am Montag offen?", "name": "Mia", "email": "mia@svc.test"})
	do[Sent](w, "sendAnswer", Answer{Request: mias.ID, Text: "Ja, von 10 bis 18 Uhr."})
	if err := w.s.deliver(ctx, sendJob{w.out().ID}); fault.Of(err).Wait == 0 {
		t.Errorf("a new mailbox gets a moment: %v", err)
	}
	w.ok(w.s.DB.Update(ctx, "box", id, store.Set{"at": store.Time(time.Now().Add(-time.Hour))}))
	w.ok(w.s.deliver(ctx, sendJob{w.out().ID}))
	if o := w.out(); o.Back == nil || o.Back.Why != "box" {
		t.Fatalf("%+v %+v", o, o.Back)
	} else {
		t.Logf("not allowed: %+v", *o.Back)
	}
	w.ok(w.s.readBox(ctx, boxJob{id}))
	b, err := w.s.box(ctx, id)
	w.ok(err)
	if b.Fault == nil || b.Fault.Code != "mailbox-gone" {
		t.Errorf("the mailbox: %+v", b.Fault)
	}
	w.ok(w.s.DB.Update(ctx, "box", id, store.Set{"address": "kontakt@svc.test"}))
	w.ok(w.s.readBox(ctx, boxJob{id}))
	until("sent once the mailbox is back", 20*time.Second, func() bool { return w.out().State == "sent" })

	// Someone outside is asked, gets the mail as from anyone, and what they answer comes into the request.
	open := do[Request](w, "createRequest", map[string]any{"text": "Gibt es den Kettenschutz noch?", "name": "Henrik", "email": "henrik@nowhere.invalid"})
	run = mail.NewID("x@svc.test")[:8]
	do[Sent](w, "askOutside", map[string]any{"request": open.ID, "to": "mia@svc.test", "name": "Berg Großhandel", "subject": "Kettenschutz " + run, "text": "Guten Tag,\n\nhaben Sie den Kettenschutz noch?"})
	last := func() Message {
		x := do[Whole](w, "getRequest", map[string]any{"request": open.ID})
		return x.Messages[len(x.Messages)-1]
	}
	w.ok(w.s.deliver(ctx, sendJob{last().ID}))
	until("asked", 10*time.Second, func() (ok bool) { m, ok = got(); return })
	_, err = mia.Send(ctx, mail.Out{To: []mail.Who{{Address: "kontakt@svc.test"}}, Subject: "Re: " + m.Subject, InReplyTo: m.ID, Text: "Ja, zweimal, für 24,90 €."})
	w.ok(err)
	until("their reply", 70*time.Second, func() bool { l := last(); return l.Dir == told && l.Text == "Ja, zweimal, für 24,90 €." })
}
