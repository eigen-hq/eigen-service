package service

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

// Whoever wants their data gone is told on the page that our mail waits for a word from them (S-101), and what stood
// there before stays.
func TestTheMailThatWaitsIsAnnounced(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Mein Reifen ist immer platt.", "email": "mia@schule.example", "person": true})
	id := w.token(token)
	send := func(text string) {
		do[Sent](w, "sendAnswer", Answer{Request: id, Text: text})
		w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	}
	send("Bring es einfach vorbei.")
	w.adds(srv, token, map[string]any{"text": "Bitte löscht alle meine Daten."})
	w.idle()
	if a := w.at(srv, token); len(a.Turns) != 3 || a.Turns[1].Text != "Bring es einfach vorbei." {
		t.Fatalf("what was said before is gone: %+v", a)
	}
	send("Antworte dafür bitte einmal auf diese Mail, dann löschen wir alles.")
	a := w.at(srv, token)
	if l := a.Turns[len(a.Turns)-1]; !a.Reply || !l.Mailed || l.Text != "" || l.Mine || a.Mail != "m…@schule.example" {
		t.Fatalf("nobody tells them: %+v", a)
	}
	a = w.adds(srv, token, map[string]any{"text": "ist das jetzt gelöscht"})
	if !a.Reply || len(a.Turns) != 5 || !a.Turns[3].Mailed || a.State != "people" {
		t.Fatalf("%+v", a)
	}
}

// A number that cannot be one is asked about, on the first page and on theirs; what was agreed on the phone comes in
// writing where they asked, if somebody wants that, and nobody is told that we call when we did (S-102).
func TestTheNumberAndWhatWasAgreed(t *testing.T) {
	w := start(t)
	srv := w.asks()
	for _, n := range []string{"0171 2233", "0171 99", "+49 151 2345"} {
		var f struct{ Code string }
		if st := w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Ruft mich sofort an.", "email": n, "person": true}, &f); st != 400 || f.Code != "short-number" {
			t.Errorf("%s: %d %+v", n, st, f)
		}
	}
	token, _ := w.ask(srv, map[string]any{"text": "Der Lenker hat sich beim Fahren verdreht.", "email": "0171 2233444", "person": true})
	id := w.token(token)
	if a := w.at(srv, token); a.Grave != "unsafe" || a.SOS != "112" {
		t.Fatalf("no word of the danger: %+v", a)
	}
	if st := w.web(srv, "POST", "/ask/api/at/"+token, map[string]any{"email": "0171 22"}, nil); st != 400 {
		t.Error("taken: ", st)
	}
	w.idle()
	w.adds(srv, token, map[string]any{"email": "0171 2233445"})
	for _, p := range do[Whole](w, "getRequest", map[string]any{"request": id}).Cards {
		if strings.Contains(p.Title+p.Why, "2233444") {
			t.Errorf("the old number is on the card: %s %s", p.Title, p.Why)
		}
	}
	do[CallNoted](w, "noteCall", CallIn{Request: id})
	if a := w.at(srv, token); a.Missed == "" || a.Again == "" || store.Parse(a.Again).Before(time.Now()) {
		t.Fatalf("when do we try again? %+v", a)
	}
	x := do[CallNoted](w, "noteCall", CallIn{Request: id, Reached: true, Write: true, Text: "Tom holt es Montag um 10."})
	if !x.Writes || x.Call {
		t.Fatalf("%+v", x.Request)
	}
	w.idle()
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Abgemacht: Tom holt das Rad am Montag um 10 Uhr."})
	a := w.at(srv, token)
	if l := a.Turns[len(a.Turns)-1]; a.State != "answered" || l.Call || !strings.HasPrefix(l.Text, "Abgemacht") {
		t.Fatalf("%+v", a)
	}
}

// Nobody is here today: that is said, with the day somebody is again, before and after they ask (S-101).
func TestClosedTodayIsSaid(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Passt der Schlauch?", "email": "0171 2233444", "person": true})
	var h struct {
		Closed bool
		Opens  string
	}
	at := time.Date(2027, 3, 9, 11, 0, 0, 0, w.s.Config.Zone) // a Tuesday, no holiday near
	was := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = was })
	w.web(srv, "GET", "/ask/api/house", nil, &h)
	if a := w.at(srv, token); h.Closed || a.Closed {
		t.Fatalf("closed on an ordinary day: %+v %+v", h, a)
	}
	for i := range 12 { // people answer on weekdays in the morning
		if d := at.AddDate(0, 0, -7-i); d.Weekday() != time.Sunday && d.Weekday() != time.Saturday {
			in := store.Time(d.Add(-2 * time.Hour))
			r, err := w.s.DB.Insert(w.ctx, "request", store.Set{"customer": 1, "channel": "mail", "state": "done", "at": in, "last_at": in, "token": secret()})
			w.ok(err)
			for dir, m := range map[string]string{"in": in, "out": store.Time(d)} {
				_, err := w.s.DB.Insert(w.ctx, "message", store.Set{"request": r, "dir": dir, "author": "person", "state": "sent", "text": "x", "at": m, "files": []int64{}})
				w.ok(err)
			}
		}
	}
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Am 9. und 10. März haben wir geschlossen."})
	w.web(srv, "GET", "/ask/api/house", nil, &h)
	if a := w.at(srv, token); !h.Closed || h.Opens != "2027-03-11" || !a.Closed || a.Opens != h.Opens {
		t.Fatalf("%+v %+v", h, a)
	}
}
