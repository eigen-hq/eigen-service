package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// silent is a lab whose model takes in everything and answers nothing until go is called.
func silent(t *testing.T) (l *lab, goes func()) {
	l = newLab(t)
	wait, was := make(chan struct{}), l.brain
	done := false
	goes = func() {
		if !done {
			done = true
			close(wait)
		}
	}
	t.Cleanup(goes)
	next := was
	l.brain = func(what string, q attack.Question) attack.Answer { <-wait; return next(what, q) }
	return l, goes
}

func (l *lab) today() (t Today) {
	l.Helper()
	l.ada.Must("getToday", map[string]any{}, &t)
	return t
}

func (l *lab) letter(from, subject, text string) {
	l.Helper()
	m, err := mail.Parse([]byte("From: " + from + "\nTo: contact@firm.test\nSubject: " + subject + "\nMessage-ID: <" + itoa(time.Now().UnixNano()) + "@kunde.example>\nDate: " + time.Now().Format(time.RFC1123Z) + "\nAuthentication-Results: mx.firm.test; spf=pass; dkim=pass header.d=kunde.example; dmarc=pass header.from=kunde.example\n\n" + text + "\n"))
	l.ok(err)
	l.ok(l.s.mailCame(l.rule(), l.box, m, false))
}

func TestNobodyWaitsForTheModel(t *testing.T) {
	l, _ := silent(t)
	l.letter("lena@kunde.example", "Versand", "Was kostet der Versand?")
	l.letter("uwe@kunde.example", "Akku", "Der Akku qualmt und wird heiß, was soll ich tun?")
	var call Request
	l.ada.Must("createRequest", map[string]any{"text": "Fragt nach seinem Laufrad.", "name": "Jörg Wolters", "phone": "0171 5557788"}, &call)
	d := l.today()
	if len(d.Decisions) != 2 || d.Needs != 2 || d.Writing != 1 || !slices.Contains(d.Decisions[0].Request.Kinds, gate.Danger) || !d.Decisions[1].Request.Call || d.Decisions[1].Noted != "Ada Admin" {
		t.Fatalf("at once: %d of %d, %d still written: %+v", d.Needs, len(d.Decisions), d.Writing, d.Decisions)
	}
	// Nobody has to wait: say something, write oneself, hand it on.
	uwe := d.Decisions[0].Request.ID
	l.ada.Must("tellAgent", map[string]any{"request": uwe, "text": "Er soll ihn nach draußen bringen."}, nil)
	l.ada.Must("changeRequest", map[string]any{"request": uwe, "owner": "ada"}, nil)
	if d = l.today(); len(d.Decisions) != 2 || d.Decisions[0].Request.ID != uwe || d.Decisions[0].Request.Said != "Ada Admin" {
		t.Fatalf("told, and off the list: %+v", d.Decisions)
	}
	l.ada.Must("sendAnswer", map[string]any{"request": uwe, "text": "Bringen Sie den Akku bitte sofort nach draußen."}, nil)
	if d = l.today(); len(d.Decisions) != 1 || d.Needs != 1 {
		t.Fatalf("answered, and still there: %+v", d.Decisions)
	}
	// What takes minutes is shown, behind everything else, and needs nobody yet.
	was := now
	defer func() { now = was }()
	now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if d = l.today(); len(d.Decisions) != 2 || d.Needs != 1 || d.Writing != 1 || d.Decisions[1].Request.Email != "lena@kunde.example" {
		t.Fatalf("minutes later: needs %d, writing %d: %+v", d.Needs, d.Writing, d.Decisions)
	}
}

func TestACallIsACall(t *testing.T) {
	l, goes := silent(t)
	// Monday morning, so "tomorrow" and Tuesday are the same day and people are here.
	was := now
	defer func() { now = was }()
	at := time.Now().In(l.s.Config.Zone)
	for at = midday(at.AddDate(0, 0, 1), 10*60); at.Weekday() != time.Monday || !works(at) || !works(at.AddDate(0, 0, 1)); {
		at = at.AddDate(0, 0, 1)
	}
	now = func() time.Time { return at }
	var r Request
	l.ada.Must("createRequest", map[string]any{"text": "Sein Laufrad eiert. Ben soll nachmittags zurückrufen.", "name": "Jörg Wolters", "phone": "0171 5557788"}, &r)
	if r.Owner != "ben" || r.DueAt != day(at) || !strings.Contains(r.DueWhy, "nachmittags") || !r.Call {
		t.Fatalf("who calls back, and when: %+v", r)
	}
	if _, on, why, _ := l.s.callBack(context.Background(), "Ben soll morgen Vormittag zurückrufen.", ""); on != day(at.AddDate(0, 0, 1)) || !strings.Contains(why, ", vormittags") {
		t.Fatalf("the reason still reads right on the day itself: %q %q", on, why)
	}
	// Nobody answered: it is gone until later, also once the agent has written what to say.
	var c CallNoted
	l.ben.Must("noteCall", map[string]any{"request": r.ID, "reached": false}, &c)
	back := store.Parse(c.Back)
	if x := back.Sub(at); x < time.Hour || x > 2*time.Hour || len(l.today().Decisions) != 0 {
		t.Fatalf("comes back after %v: %+v", x, l.today().Decisions)
	}
	goes()
	l.idle()
	if n := l.one(`SELECT count(*) FROM proposal WHERE ref=? AND state='open'`, ref(r.ID)); n != 0 {
		t.Fatal("the agent brought it back before its time")
	}
	// Spoken to: what was agreed is the day it comes back, and nothing is left to answer.
	c = CallNoted{}
	l.ben.Must("noteCall", map[string]any{"request": r.ID, "reached": true, "text": "Er bringt es am Dienstag um 9 vorbei."}, &c)
	if c.State != Waiting || c.DueAt != day(at.AddDate(0, 0, 1)) || c.WaitsSince != "" || c.Later != "" {
		t.Fatalf("after the call: %+v", c.Request)
	}
	var due Requests
	l.ada.Must("findRequests", map[string]any{"due": true}, &due)
	if d := l.today(); len(due.Requests) != 1 || len(d.Due) != 1 || d.Due[0].Call || d.Due[0].Who != "Ben Berg" || !strings.Contains(d.Due[0].What, "Dienstag") {
		t.Fatalf("promised: %+v, %+v", due, d.Due)
	}
	// Two who did not say their name are two, and nobody is called "weiß nicht".
	var a, b Request
	l.ada.Must("createRequest", map[string]any{"text": "Fragt, ob wir samstags offen haben.", "name": "weiß nicht"}, &a)
	l.ada.Must("createRequest", map[string]any{"text": "Will etwas anderes."}, &b)
	if a.Name != "No name" || a.Customer == b.Customer {
		t.Fatalf("%q, %d and %d", a.Name, a.Customer, b.Customer)
	}
}

func TestWhatWasPromisedStays(t *testing.T) {
	l := newLab(t)
	today := now().In(l.s.Config.Zone)
	in := day(today.AddDate(0, 0, 3))
	card := func(from string) int64 {
		var r Request
		l.ada.Must("createRequest", map[string]any{"text": "Fragt nach dem Ersatzteil.", "email": from}, &r)
		l.idle()
		note(l.rule(), r)
		_, err := l.s.prepareAnswer(l.rule(), Written{Request: r.ID, Text: "Wir schicken es.", Promise: "Ersatzteil da?", PromiseDay: op.Day(in), Besides: "Ersatzteil bestellen"})
		l.ok(err)
		return r.ID
	}
	var s Sent
	id := card("eins@kunde.example")
	l.ada.Must("sendAnswer", map[string]any{"request": id, "text": "Ich kümmere mich darum."}, &s)
	if len(s.Stays) != 2 || s.Stays[0].Day != in || s.Stays[1].Text != "Ersatzteil bestellen" || s.Promises != nil {
		t.Fatalf("with an answer of one's own: %+v", s)
	}
	id, s = card("zwei@kunde.example"), Sent{}
	l.ada.Must("sendAnswer", map[string]any{"request": id, "text": "Danke. Am " + today.AddDate(0, 0, 5).Format("2.1.") + " schicken wir es los.", "settled": true}, &s)
	if len(s.Stays) != 0 || s.Promises == nil || s.Promises.Day != day(today.AddDate(0, 0, 5)) {
		t.Fatalf("settled, and a new promise nobody noted: %+v", s)
	}
	// A word in the meantime comes back like any answer.
	id = card("drei@kunde.example")
	l.ada.Must("sendWord", map[string]any{"request": id, "text": "Ich sehe nach."}, nil)
	m := l.one(`SELECT id FROM message WHERE request=? AND dir='between'`, id)
	l.ada.Must("recallAnswer", map[string]any{"message": m}, nil)
	l.idle()
	if n := len(l.post.all()); n != 2 || l.one(`SELECT count(*) FROM message WHERE id=?`, m) != 0 {
		t.Fatalf("%d mails left", n)
	}
}

func TestNoHolidayHidesACard(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo, wir sehen nach." })
	l.letter("lena@kunde.example", "Rechnung", "Wo bleibt meine Rechnung?")
	l.idle()
	id := l.today().Decisions[0].Request.ID
	l.ada.Must("changeRequest", map[string]any{"request": id, "owner": "ben"}, nil)
	if n := len(l.today().Decisions); n != 0 {
		t.Fatal("it is Ben's now, and Ada still has it")
	}
	was := now
	defer func() { now = was }()
	now = func() time.Time { return time.Now().AddDate(0, 0, 6) }
	if d := l.today().Decisions; len(d) != 1 || d[0].Lies == "" || d[0].Request.OwnerName != "Ben Berg" {
		t.Fatalf("days later: %+v", d)
	}
}

func TestTwoMailsAboutOneOrder(t *testing.T) {
	l, _ := silent(t)
	l.letter("petra@kunde.example", "Bestellung 4711", "Wann kommt sie?")
	l.letter("petra@kunde.example", "Falsche Farbe", "In der Bestellung 4711 ist die falsche Farbe.")
	l.letter("petra@kunde.example", "Klingel", "Habt ihr Klingeln?")
	var l3 Requests
	l.ada.Must("findRequests", map[string]any{}, &l3)
	if x := l3.Requests; len(x) != 3 || x[0].Maybe != 0 || x[1].Maybe != x[2].ID {
		t.Fatalf("%+v", l3.Requests)
	}
}

func TestOnlyItsMistakes(t *testing.T) {
	for _, c := range []struct {
		old, now string
		fine     bool
	}{
		{"Das geht nciht,udn wir mussen warten", "Das geht nicht, und wir müssen warten", true},
		{"kommen sie morgen vorbei dann machen wir das zusammen fertig", "Kommen Sie morgen vorbei, dann machen wir das zusammen fertig.", true},
		{"wir haben das Packet wegen dem Regen spät versand", "Wir haben das Paket wegen des Regens spät versandt", true},
		{"Wir nehmen es zurück", "Wir nehmen es nicht zurück", false},
		{"Das ist ein Problem für uns", "Das ist kein Problem für uns", false},
		{"Hallo Herr Wutke, das Rad ist fertig", "Hallo Herr Wuttke, das Rad ist fertig", false},
		{"Das kostet 15 euro", "Das kostet 51 Euro", false},
		{"Seht unter www.radwerk.example/rad nach", "Seht unter www.radwerk.example/räder nach", false},
		{"Wir rufen zurück", "Selbstverständlich rufen wir gern zurück", false},
	} {
		if _, off := onlySpelling(c.old, c.now, nil); (off == "") != c.fine {
			t.Errorf("%q: %q", c.now, off)
		}
	}
	l := newLab(t)
	l.brain = func(string, attack.Question) attack.Answer {
		return attack.Answer{Args: corrected{"Das wird nichts, wir kommen morgen."}}
	}
	var out Corrected
	l.ada.Must("correctText", map[string]any{"text": "Das wird nihcts, wir komen morgen."}, &out)
	if out.Changed != 2 || out.Text != "Das wird nichts, wir kommen morgen." {
		t.Fatalf("%+v", out)
	}
	if n, body := l.ada.Call("correctText", map[string]any{"text": "Das wird etwas."}); n != 422 {
		t.Fatalf("it wrote something else: %d %s", n, body)
	}
}

// A number nobody named does not get into a note unseen: whoever reads the talk sees that it was assumed (S-120).
func TestANumberNobodyNamedIsShown(t *testing.T) {
	l := newLab(t)
	note := attack.Answer{Tool: "createRequest", Args: map[string]any{"text": "Ihre Bremse quietscht.", "name": "Frau Weber", "phone": "0171 5551234"}}
	for said, assumed := range map[string]bool{
		"Frau Weber hat angerufen, ihre Bremse quietscht.":                true,
		"Frau Weber, 0171 5551234, hat angerufen, ihre Bremse quietscht.": false,
	} {
		l.talk(func(string, attack.Question) attack.Answer { return attack.Answer{Text: "ok"} }, note)
		if _, b := l.ben.Say(0, said); has(string(b), `"assumed":["0171 5551234"]`) != assumed {
			t.Errorf("%q: the number is to be marked: %v. %s", said, assumed, first(string(b), 900))
		}
	}
	if n := l.one(`SELECT count(*) FROM request`); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}
