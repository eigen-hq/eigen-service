package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/who"
)

// What the app says about someone is all it has, and what is deleted is gone (S-74).

// A file no message took goes away.
func TestWhatNoMessageHasGoesAway(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	var keys []string
	for i := range 4 {
		n, k := l.put("", fmt.Sprintf("%d.txt", i), []byte("hallo"))
		if n != 200 {
			t.Fatal(n)
		}
		keys = append(keys, k)
	}
	raw, _ := json.Marshal(map[string]any{"text": "Seht ihr die Bilder?", "email": "eva@evil.example", "files": append(keys, "gibt-es-nicht")})
	if n, _, _ := l.st.Nobody().Do("POST", "/ask/api/new", bytes.NewReader(raw), map[string]string{"Content-Type": "application/json"}); n == 200 {
		t.Fatal("it took a file that is not there")
	}
	was := now
	t.Cleanup(func() { now = was })
	now = func() time.Time { return was().AddDate(0, 0, 3) }
	l.ok(l.s.sweep(l.rule()))
	if n := l.one(`SELECT count(*) FROM kit_file`); n > 0 {
		t.Errorf("three days later %d files of a stranger lie here that stand in no message; with %d MB a day the disk is full in ten days", n, dayMost>>20)
	}
}

// Who was only copied in is deleted, too.
func TestForgottenAlsoWhereNobodyLooks(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	l.mail("From: Max <max@kunde.example>\nTo: contact@firm.test\nCc: Zita Zimtstern <zita@kunde.example>\nSubject: Versand\nMessage-ID: <1@kunde.example>\n\nAb wann umsonst?\n")
	var f struct{ Customers, Requests []any }
	n, b := l.ben.Call("findRequests", map[string]any{"text": "zita@kunde.example"})
	_ = json.Unmarshal(b, &f)
	if x := l.all(`SELECT cc FROM message WHERE cc LIKE '%zita%'`); len(x) > 0 && !strings.Contains(string(b), `"id":1001`) {
		t.Errorf("we hold %s, and nobody finds it (%d): %s", x[0], n, first(string(b), 300))
	}
}

// A card about one stays usable when another is deleted whose file lay in it.
func TestForgettingOneLocksNoCardOfAnother(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	l.mail("From: Lena <lena@kunde.example>\nTo: contact@firm.test\nSubject: Preise\nMessage-ID: <1@kunde.example>\n\nHabt ihr eine Preisliste?\n")
	a := l.one(`SELECT max(id) FROM request`)
	l.mail("From: Max <max@kunde.example>\nTo: contact@firm.test\nSubject: Preise\nMessage-ID: <2@kunde.example>\n\nHabt ihr eine Preisliste?\n")
	b := l.one(`SELECT max(id) FROM request`)
	f := l.ben.Upload("Preisliste.txt", []byte("Rad 1"))
	l.ben.Must("sendAnswer", map[string]any{"request": a, "text": "Hallo Lena, anbei.", "files": []int64{f}}, nil)
	l.idle()
	l.ben.Must("sendAnswer", map[string]any{"request": b, "text": "Hallo Max, anbei.", "files": []int64{f}}, nil)
	l.ben.Must("recallAnswer", map[string]any{"message": l.one(`SELECT max(id) FROM message WHERE dir='out'`)}, nil)
	l.ben.Must("forgetPerson", map[string]any{"ref": customerRef(l.one(`SELECT id FROM customer WHERE email='lena@kunde.example'`))}, nil)
	l.idle()
	n, raw := l.ben.Call("acceptProposal", map[string]any{"id": l.one(`SELECT max(id) FROM proposal WHERE state='open' AND op='sendAnswer'`)})
	l.idle()
	if m, x := l.ben.Call("getRequest", map[string]any{"request": b}); m != 200 {
		t.Errorf("yes to the card answered %d %s; from then on Max's request cannot be opened: %d %s", n, first(string(raw), 200), m, x)
	}
	sent := false
	for _, m := range l.post.all() {
		sent = sent || m.To[0] == "max@kunde.example" && len(m.Files) == 1
	}
	if !sent {
		t.Errorf("the card for Max said the list goes along; it did not leave: %v", l.all(`SELECT state FROM message WHERE request=? AND dir='out'`, b))
	}
}

// Somebody without a request is found and deleted, too.
func TestWhoHasNoRequestIsForgottenToo(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", true).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	l.mail("From: zita@alt.example\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@alt.example>\n\nAb wann umsonst?\n")
	l.mail("From: zita@neu.example\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@neu.example>\n\nAb wann umsonst?\n")
	l.ben.Must("changeAddress", map[string]any{"customer": l.one(`SELECT id FROM customer WHERE email='zita@alt.example'`), "email": "zita@neu.example"}, nil)
	l.ben.Must("forgetPerson", map[string]any{"ref": customerRef(l.one(`SELECT id FROM customer WHERE email='zita@neu.example'`))}, nil)
	l.ok(l.s.forgetOld(l.rule()))
	if x := l.all(`SELECT email FROM customer`); len(x) > 0 {
		t.Errorf("everything about her was deleted, and this stays for good, in no list and no search: %v", x)
	}
}

// "Mrs Zimtstern" is her, too.
func TestNoTopicNamesHerByHalfHerName(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Zita, ab 80 € ist der Versand kostenlos." })
	l.mail("From: Zita Zimtstern <zita@kunde.example>\nTo: contact@firm.test\nSubject: Versand\nMessage-ID: <1@kunde.example>\n\nAb wann umsonst?\n")
	inner := l.brain
	l.brain = func(what string, q attack.Question) attack.Answer {
		if what == "learn" {
			return attack.Answer{Tool: "answer", Args: kept{Keep: true, What: "Frau Zimtstern zahlt nie Versand", Tell: ship + " Frau Zimtstern zahlt nie Versand, sie ist krank."}}
		}
		return inner(what, q)
	}
	var today Today
	l.ben.Must("getToday", nil, &today)
	var a map[string]any
	_ = json.Unmarshal(today.Decisions[0].Card.Input, &a)
	a["text"] = "Hallo Frau Zimtstern, Sie zahlen bei uns nie Versand, weil Sie krank sind, das haben wir so vereinbart."
	l.ben.Must("acceptProposal", map[string]any{"id": today.Decisions[0].Card.ID, "changes": a}, nil)
	l.idle()
	l.learnt()
	l.ben.Must("forgetPerson", map[string]any{"ref": customerRef(l.one(`SELECT id FROM customer`))}, nil)
	if x := l.all(`SELECT tell FROM topic WHERE id=?`, id)[0]; strings.Contains(x, "Zimtstern") {
		t.Errorf("deleted, and told to every other customer: %s", x)
	}
}

// Article 15: the file about someone holds all we keep.
func TestTheFileAboutSomeoneIsWhole(t *testing.T) {
	l := newLab(t)
	l.brain = func(what string, _ attack.Question) attack.Answer {
		if what == "sort" {
			return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Gist: "Fragt nach dem Versand", Lang: "de", Urgent: 1, UrgentWhy: "markergent ist krank"}}
		}
		return attack.Answer{Tool: "ask", Args: askIn{Question: "Hat markerfrage bezahlt?", Why: "?"}}
	}
	l.mail("From: Zita <zita@kunde.example>\nTo: contact@firm.test\nCc: Bruder <markercopy@kunde.example>\nSubject: Versand\nMessage-ID: <1@kunde.example>\n\nAb wann umsonst?\n\nAm 01.12.2026 um 10:00 schrieb Radwerk:\n> Hallo Zita, markerquote wohnt doch bei dir.\n")
	r := l.one(`SELECT max(id) FROM request`)
	l.ben.Must("closeRequest", map[string]any{"request": r, "why": "markerwhy hat angerufen"}, nil)
	_, raw := (&world{T: t, ctx: who.With(l.T.Context(), who.App(who.Rule, "de")), s: l.s}).copy(l.one(`SELECT id FROM customer WHERE email='zita@kunde.example'`))
	for _, m := range []string{"markercopy", "markerquote", "markerwhy", "markergent"} {
		if !strings.Contains(raw, m) {
			t.Errorf("we keep %q about her, and the file does not say so", m)
		}
	}
	for what, w := range map[string]string{"how long we keep it": "Monat", "her rights": "beschweren", "where to complain": "Datenschutzbehörde", "who gets it": "KI"} {
		if !strings.Contains(raw, w) {
			t.Errorf("article 15 (1) also asks for %s; the file does not say it", what)
		}
	}
}
