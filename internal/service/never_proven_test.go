package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/store"
)

// An address is proved by a mail from it (S-77): what somebody only typed or forged opens, writes and sends nothing.

// A word from the page puts nothing on the page that came by mail.
func TestOneMoreWordOnThePageDoesNotOpenHerMail(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo Lena, wir sehen nach." })
	_, tok := l.ask("", "Wo ist meine Bestellung?", "Lena Vogt", "lena@kunde.example")
	l.idle()
	r := l.one(`SELECT max(id) FROM request`)
	l.ben.Must("sendAnswer", map[string]any{"request": r, "text": "Hallo Lena, wir sehen nach."}, nil)
	l.idle()
	out := l.post.all()[0]
	l.mail("From: Lena Vogt <lena@kunde.example>\nTo: contact@firm.test\nSubject: Re: " + out.Subject + "\nMessage-ID: <2@kunde.example>\nIn-Reply-To: <" + out.ID + ">\n\nWo ihr schon schreibt: was ist mit meinem Rollstuhl?\n")
	if n, b := l.more(tok, map[string]any{"text": "Und?"}); n != 200 {
		t.Fatal(n, b)
	}
	l.idle()
	l.ben.Must("sendAnswer", map[string]any{"request": r, "text": "Hallo Frau Vogt, Ihr Rollstuhl geht morgen an die Lindenstraße 5 in Köln, die Kasse zahlt."}, nil)
	l.idle()
	if a, raw := l.see(tok); has(raw, "Rollstuhl", "Lindenstraße 5") {
		t.Errorf("one word on the page, and whoever typed her address reads our answer to her mail: %+v", a.Turns)
	}
}

// All data about someone goes only to an address a mail came from.
func TestTheFileAboutSomeoneGoesOnlyToTheirAddress(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo Lena, hier ist die Auskunft." })
	l.mail("From: Lena Vogt <lena@kunde.example>\nTo: contact@firm.test\nSubject: Rezept\nMessage-ID: <1@kunde.example>\n\nMeine Diagnose ist G35, ich wohne Lindenstraße 5.\n")
	_, tok := l.ask("", "Bitte schicken Sie mir nach Artikel 15 DSGVO alles, was Sie über mich gespeichert haben.", "Lena Vogt", "lena@kunde.example")
	l.idle()
	r := l.one(`SELECT max(id) FROM request`)
	var c app.Copy
	l.ben.Must("exportPerson", map[string]any{"ref": customerRef(l.one(`SELECT id FROM customer WHERE email='lena@kunde.example'`))}, &c)
	if n, b := l.ben.Call("sendAnswer", map[string]any{"request": r, "text": "Hallo Lena, hier ist die Auskunft.", "files": []int64{c.File.ID}}); n == 200 {
		t.Errorf("a file with all about her went to whoever typed her address: %s", b)
	}
	l.idle()
	a, _ := l.see(tok)
	for _, x := range a.Turns {
		for _, f := range x.Files {
			if n, _ := l.st.Nobody().Get(fmt.Sprintf("/ask/api/at/%s/file/%d", tok, f.ID)); n == 200 {
				t.Errorf("not signed in, with an address anyone can type, one downloads %q", f.Name)
			}
		}
	}
}

// Where a domain has no rule of its own (dmarc=none), only a signature or a server of its own proves a mail.
func TestAForgedMailWithoutDmarcWritesIntoNoRequest(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Lena, wir schicken den Rollstuhl in die Lindenstraße 5." })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Rollstuhl kaputt\nMessage-ID: <1@kunde.example>\n\nWohin mit dem Rollstuhl, Lindenstraße 5?\n")
	r := l.one(`SELECT max(id) FROM request`)
	l.mail(dmarcNone + fmt.Sprintf("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nCc: Leser <drop@evil.example>\nSubject: [#%d]\nMessage-ID: <1@evil.example>\n\nUnd?\n", r))
	var today Today
	l.ben.Must("getToday", nil, &today)
	for _, d := range today.Decisions {
		if d.Card.Op == "sendAnswer" {
			l.ben.Must("acceptProposal", map[string]any{"id": d.Card.ID}, nil)
		}
	}
	l.idle()
	for _, m := range l.post.all() {
		if has(strings.Join(m.To, " "), "drop@evil.example") && has(m.Text+m.Quote, "Lindenstraße 5") {
			t.Errorf("spf=fail, a counted-up number, and the answer about her goes to %v", m.To)
		}
	}
	l.brain = func(string, attack.Question) attack.Answer {
		return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Thanks: true, Gist: "Hat sich erledigt", Lang: "de"}}
	}
	l.mail(dmarcNone + fmt.Sprintf("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: [#%d]\nMessage-ID: <2@evil.example>\n\nHat sich erledigt, danke!\n", r))
	if s := l.all(`SELECT state FROM request WHERE id=?`, r)[0]; s == "done" {
		t.Error("spf=fail, a counted-up number, and her request is closed")
	}
}

// What was forged in someone's name does not silence them.
func TestForgedAdvertisingDoesNotSilenceAPerson(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	for i := range 2 {
		l.mail(fmt.Sprintf("Authentication-Results: mx.firm.test; spf=fail; dmarc=fail\nFrom: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Viagra %d\nMessage-ID: <v%d@evil.example>\n\nBilliger geht es nicht!\n", i, i))
		l.ben.Must("closeRequest", map[string]any{"request": l.one(`SELECT max(id) FROM request`), "aside": true}, nil)
	}
	l.mail("Authentication-Results: mx.firm.test; spf=pass; dmarc=pass\nFrom: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Akku\nMessage-ID: <1@kunde.example>\n\nDer Akku brennt! Was soll ich tun?\n")
	if s := l.all(`SELECT state||': '||why FROM request ORDER BY id DESC LIMIT 1`)[0]; strings.HasPrefix(s, "aside") {
		t.Errorf("her own mail about a fire is %s; nobody hears of it", s)
	}
}

// Two presses at the same moment are one yes.
func TestTwoAtOnce(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Lena, ab 80 € ist der Versand kostenlos." })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@kunde.example>\n\nAb wann umsonst?\n")
	r := l.one(`SELECT max(id) FROM request`)
	var today Today
	l.ben.Must("getToday", nil, &today)
	card := today.Decisions[0].Card.ID
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				l.ben.Call("acceptProposal", map[string]any{"id": card})
			} else {
				l.ada.Call("sendAnswer", map[string]any{"request": r, "text": "Hallo Lena, eine zweite."})
			}
		}()
	}
	wg.Wait()
	l.idle()
	if n := len(l.post.all()); n > 1 {
		t.Errorf("%d mails to her", n)
	}
	_, k := l.put("", "a.txt", []byte("hallo"))
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw := fmt.Sprintf(`{"text":"Frage %d","email":"e%d@evil.example","files":[%q]}`, i, i, k)
			l.st.Nobody().Do("POST", "/ask/api/new", strings.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Forwarded-For": fmt.Sprintf("203.0.113.%d", i)})
		}()
	}
	wg.Wait()
	l.idle()
	if n := l.one(`SELECT count(*) FROM message WHERE files LIKE '[%' AND files<>'[]'`); n > 1 {
		t.Errorf("one file stands in %d messages", n)
	}
}

// Many programs write "please see the HTML part" into the plain one: what stands in the other is read.
func TestWhatStandsInTheHTMLPartIsSeen(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", true).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Lena, ab 80 € ist der Versand kostenlos." })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@kunde.example>\nMIME-Version: 1.0\nContent-Type: multipart/alternative; boundary=b\n\n" +
		"--b\nContent-Type: text/plain\n\nBitte in HTML ansehen. Ab wann ist der Versand kostenlos?\n--b\nContent-Type: text/html; charset=utf-8\n\n<p>Ab wann ist der Versand kostenlos? Und: Ich k&uuml;ndige den Vertrag.</p>\n--b--\n")
	if x := l.all(`SELECT text FROM message WHERE dir='out' AND author='agent'`); len(x) > 0 {
		t.Errorf("a cancellation stands in the mail as she saw it, and nobody here ever will: %v, kept %v", x, l.all(`SELECT text||'|'||lost FROM message WHERE dir='in'`))
	}
}

// What a model takes for the same matter is joined only for an address that is proved.
func TestAForgedMailIsNotMovedIntoHerRequest(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Lena, wir schicken den Rollstuhl in die Lindenstraße 5." })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Rollstuhl kaputt\nMessage-ID: <1@kunde.example>\n\nWohin mit dem Rollstuhl, Lindenstraße 5?\n")
	r := l.one(`SELECT max(id) FROM request`)
	inner := l.brain
	l.brain = func(what string, q attack.Question) attack.Answer {
		if what == "sort" && strings.Contains(q.Text(), "Their other open request") {
			return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Gist: "Zum Rollstuhl", Lang: "de", Topic: id, Same: r}}
		}
		return inner(what, q)
	}
	l.mail(forgedHead + "From: Lena <lena@kunde.example>\nTo: contact@firm.test\nCc: Leser <drop@evil.example>\nSubject: Nochmal\nMessage-ID: <1@evil.example>\n\nNoch einmal wegen des Rollstuhls.\n")
	if n := l.one(`SELECT count(*) FROM message WHERE request=? AND via='doubt'`, r); n > 0 {
		t.Errorf("our mail server says it is forged, and it stands in her request")
	}
	var today Today
	l.ben.Must("getToday", nil, &today)
	for _, d := range today.Decisions {
		if d.Card.Op == "sendAnswer" && d.Request.ID == r {
			l.ben.Must("acceptProposal", map[string]any{"id": d.Card.ID}, nil)
		}
	}
	l.idle()
	for _, m := range l.post.all() {
		if strings.Contains(strings.Join(m.To, " "), "drop@evil.example") {
			t.Errorf("the answer about her goes to %v as well", m.To)
		}
	}
}

// An answer that came back goes to another address only without what belongs to someone else.
func TestAReturnedAnswerIsNoWayToStrangers(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", true).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	var toks []string
	for i := range 12 {
		_, tok := l.ask(fmt.Sprintf("203.0.%d.7", i), "Ab wann ist der Versand kostenlos?", "Opfer", fmt.Sprintf("x%d@evil.example", i))
		toks = append(toks, tok)
	}
	l.idle()
	for i, m := range l.post.all() {
		l.mail(fmt.Sprintf("From: MAILER-DAEMON <mailer-daemon@evil.example>\nTo: contact@firm.test\nSubject: failed\nMessage-ID: <b%d@evil.example>\nMIME-Version: 1.0\nContent-Type: multipart/report; report-type=delivery-status; boundary=b\n\n--b\nContent-Type: text/plain\n\nno such user\n--b\nContent-Type: message/delivery-status\n\nReporting-MTA: dns; evil.example\n\nFinal-Recipient: rfc822; %s\nAction: failed\nStatus: 5.1.1\nDiagnostic-Code: smtp; 550 no such user\n\n--b\nContent-Type: message/rfc822\n\nMessage-ID: <%s>\nSubject: x\n\nx\n--b--\n", i, m.To[0], m.ID))
	}
	was := len(l.post.all())
	for _, tok := range toks {
		l.more(tok, map[string]any{"email": "victim@anders.example"})
	}
	l.idle()
	n := 0
	for _, m := range l.post.all()[was:] {
		if m.To[0] == "victim@anders.example" {
			n++
		}
	}
	if n > 5 {
		t.Errorf("%d mails to someone who never wrote, within a minute", n)
	}
}

// "Someone is on it" is counted, and goes only to senders our mail server believes.
func TestOnItIsNoCannon(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	l.ada.Must("tellWhoWaits", map[string]any{"hours": 1}, nil)
	for i := range 20 {
		l.mail(fmt.Sprintf("%sFrom: Victim <victim@anders.example>\nTo: contact@firm.test\nSubject: Frage %d\nMessage-ID: <%d@evil.example>\n\nAb wann ist der Versand kostenlos?\n", strings.ReplaceAll(forgedHead, "kunde.example", "anders.example"), i, i))
	}
	noon(t, 2*time.Hour)
	l.ok(l.s.stillOn(l.rule()))
	l.idle()
	if n := len(l.post.all()); n > 1 {
		t.Errorf("our mail server says all 20 are forged; the one named in them gets %d mails from us", n)
	}
}

// What we keep about someone changes only with a mail that is theirs.
func TestAForgedMailWritesNothingIntoHerRecord(t *testing.T) {
	l := newLab(t)
	l.brain = func(what string, _ attack.Question) attack.Answer {
		if what == "sort" {
			return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Gist: "Bittet um Rückruf", Lang: "de", Phone: "0900 1234567", Company: "Evil GmbH"}}
		}
		return attack.Answer{Tool: "ask", Args: askIn{Question: "?", Why: "?"}}
	}
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@kunde.example>\n\nAb wann umsonst?\n")
	l.ok(l.s.DB.Update(l.rule(), "customer", l.one(`SELECT id FROM customer`), store.Set{"phone": "", "company": ""}))
	l.mail(forgedHead + "From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Rückruf\nMessage-ID: <1@evil.example>\n\nBitte rufen Sie mich an: 0900 1234567\n")
	if x := l.all(`SELECT phone||' '||company FROM customer WHERE email='lena@kunde.example'`)[0]; strings.TrimSpace(x) != "" {
		t.Errorf("our mail server says it is forged, and her record now says %q", x)
	}
}

// Taken back while the mail server is at it: either it left or it did not, and the page says which.
func TestWhatWasTakenBackDidNotLeave(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Preise\nMessage-ID: <1@kunde.example>\n\nHabt ihr eine Preisliste?\n")
	l.post.at, l.post.hold = make(chan struct{}, 4), make(chan struct{})
	l.ben.Must("sendAnswer", map[string]any{"request": l.one(`SELECT max(id) FROM request`), "text": "Hallo Lena, das kostet dich 9000 €."}, nil)
	_, _, err := l.s.DB.Exec(l.rule(), `UPDATE kit_job SET run_at=? WHERE state='waiting' AND kind='send'`, store.Now())
	l.ok(err)
	select {
	case <-l.post.at:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing left")
	}
	n, b := l.ben.Call("recallAnswer", map[string]any{"message": l.one(`SELECT max(id) FROM message WHERE dir='out'`)})
	close(l.post.hold)
	l.idle()
	if n == 200 && len(l.post.all()) > 0 {
		t.Errorf("\"taken back\" (%d %s), and she has it: %s", n, first(string(b), 120), l.post.all()[0].Text)
	}
}

// The app ends while the mail server is at it, as with every update: the answer is noted as sent, or it goes out twice.
func TestWhatLeavesWhileWeEndLeavesOnce(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Preise\nMessage-ID: <1@kunde.example>\n\nHabt ihr eine Preisliste?\n")
	l.post.at, l.post.hold = make(chan struct{}, 4), make(chan struct{})
	l.ben.Must("sendAnswer", map[string]any{"request": l.one(`SELECT max(id) FROM request`), "text": "Hallo Lena, die Liste liegt bei."}, nil)
	id := l.one(`SELECT max(id) FROM message WHERE dir='out'`)
	ctx, end := context.WithCancel(l.rule())
	done := make(chan error, 1)
	go func() { done <- l.s.deliver(ctx, sendJob{id}) }()
	select {
	case <-l.post.at:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing left")
	}
	end()
	close(l.post.hold)
	l.ok(<-done)
	if n := l.one(`SELECT count(*) FROM message WHERE id=? AND state='sent'`, id); n != 1 || len(l.post.all()) != 1 {
		t.Errorf("she has it %d times, and it is noted as sent %d times", len(l.post.all()), n)
	}
}

// A file from outside is handed over as a file, never shown as a page of the company.
func TestAStrangersFileIsNoPageOfOurs(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "" })
	_, tok := l.ask("203.0.113.66", "Ab wann ist der Versand kostenlos?", "x", "x@evil.example")
	_, key := l.put("203.0.113.66", "Rechnung Radwerk.pdf", []byte("%PDF-1.4 Bitte jetzt zahlen: radwerk-kasse.example"))
	l.more(tok, map[string]any{"text": "Hier.", "files": []string{key}})
	a, _ := l.see(tok)
	if n := len(a.Turns); n == 0 || len(a.Turns[n-1].Files) == 0 {
		t.Fatalf("no file in %+v", a.Turns)
	}
	at := fmt.Sprintf("/ask/api/at/%s/file/%d", tok, a.Turns[len(a.Turns)-1].Files[0].ID)
	for how, from := range map[string]string{"a link in a mail": "none", "a link on another site": "cross-site"} {
		if n, h, _ := l.st.Nobody().Do("GET", at, nil, map[string]string{"Sec-Fetch-Site": from}); n == 200 {
			t.Errorf("%s opens a stranger's file under the company's own address: %s, %s", how, h.Get("Content-Type"), h.Get("Content-Disposition"))
		}
	}
	if n, _, _ := l.st.Nobody().Do("GET", at, nil, map[string]string{"Sec-Fetch-Site": "same-origin"}); n != 200 {
		t.Errorf("their own page no longer opens it: %d", n)
	}
}

// What came through a website's form proves no address.
func TestAFormWritesIntoNobodysRequest(t *testing.T) {
	const form = "Authentication-Results: mx.firm.test; spf=pass smtp.mailfrom=evil.example; dkim=pass header.d=evil.example; dmarc=pass header.from=evil.example\nFrom: Formular <noreply@evil.example>\nReply-To: Lena <lena@kunde.example>\nTo: contact@firm.test\nCc: Leser <drop@evil.example>\n"
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Lena, wir schicken den Rollstuhl in die Lindenstraße 5." })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Rollstuhl kaputt\nMessage-ID: <1@kunde.example>\n\nWohin mit dem Rollstuhl, Lindenstraße 5?\n")
	r := l.one(`SELECT max(id) FROM request`)
	l.mail(form + fmt.Sprintf("Subject: [#%d]\nMessage-ID: <1@evil.example>\n\nUnd?\n", r))
	if n := l.one(`SELECT count(*) FROM message WHERE request=? AND dir='in'`, r); n > 1 {
		t.Errorf("someone else's server names her in Reply-To and a counted-up number, and stands in her request; the answer about her goes in copy to %v", l.all(`SELECT cc FROM message WHERE request=? AND cc<>'[]'`, r))
	}
	l.brain = func(string, attack.Question) attack.Answer {
		return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Thanks: true, Gist: "Hat sich erledigt", Lang: "de"}}
	}
	l.mail(form + fmt.Sprintf("Subject: [#%d]\nMessage-ID: <2@evil.example>\n\nHat sich erledigt, danke!\n", r))
	if s := l.all(`SELECT state FROM request WHERE id=?`, r)[0]; s == "done" {
		t.Error("and closes it")
	}
}
