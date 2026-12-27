package service

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// asks is a shop whose page is open, with a topic the AI answers alone.
func (w *world) asks() *httptest.Server {
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			x := sorts(ship.ID)
			x.Thanks = strings.Contains(q.text[max(0, len(q.text)-200):], "Vielen Dank")
			return "answer", x, ""
		}
		return "write", writeIn{Text: "Ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	w.Cleanup(srv.Close)
	return srv
}

func (w *world) adds(srv *httptest.Server, token string, in map[string]any) (a Asked) {
	w.Helper()
	if st := w.web(srv, "POST", "/ask/api/at/"+token, in, &a); st != 200 {
		w.Fatal(st, in)
	}
	return a
}

func (w *world) rang(token, how, note string) {
	w.Helper()
	_, err := w.s.DB.Insert(w.ctx, "message", store.Set{"request": w.token(token), "dir": "called", "author": "person", "by_name": "Jana Lindner", "via": how, "text": note, "files": []int64{}, "at": store.Now()})
	w.ok(err)
}

// Who asked for a person, or heard from one, is never handed back to the machine; and a thank-you is still no work.
func TestOnceAPersonAlwaysAPerson(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "lena@kunde.example", "person": true})
	id := w.token(token)
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Ab 80 €."})
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	if a := w.adds(srv, token, map[string]any{"text": "Und ab wann ist er umsonst nach Wien?"}); a.State != "people" {
		t.Fatalf("handed back: %+v", a)
	}
	w.idle()
	x := do[Whole](w, "getRequest", map[string]any{"request": id})
	if x.Request.State != You || slices.Contains(x.Request.Kinds, gate.Person) || !slices.ContainsFunc(x.Check.Holds, func(r gate.Reason) bool { return r.Code == "stays" }) {
		t.Fatalf("answered by the machine: %+v %+v", x.Request, x.Check)
	}
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Auch ab 80 €."})
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	if a := w.adds(srv, token, map[string]any{"text": "Ja, das passt so. Vielen Dank"}); a.State != "people" {
		t.Fatalf("%+v", a)
	}
	w.idle()
	if a := w.at(srv, token); a.State != "done" {
		t.Fatalf("thanks became work: %+v", a)
	}
	w.think = func(q thought) (string, any, string) {
		t.Error("read by a model: ", q.what)
		return "", nil, ""
	}
	if a := w.adds(srv, token, map[string]any{"text": "Super, vielen Dank!"}); a.State != "done" || a.Happy != 1 {
		t.Fatalf("%+v", a)
	}
	w.idle()
	for text, want := range map[string]bool{"Danke!": true, "Thank you so much 🙂": true, "Danke für nichts": false, "Danke, und am Samstag?": false, "Dankeschön": true} {
		if onlyThanks.MatchString(text) != want {
			t.Error(text)
		}
	}
}

// A call is said when there was one, never what a colleague noted of it, and the answer we had for it stands there.
func TestTheCallOnTheirPage(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, a := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "0341 555 01 23", "person": true})
	if a.State != "people" || !a.Unsent {
		t.Fatalf("%+v", a)
	}
	do[Sent](w, "sendAnswer", Answer{Request: w.token(token), Text: "Ab 80 € ist er kostenlos."})
	w.rang(token, "missed", "Mailbox, klingt nach Ärger")
	a = w.at(srv, token)
	if a.State != "people" || a.Missed == "" || len(a.Turns) != 1 {
		t.Fatalf("%+v", a)
	}
	w.rang(token, "reached", "War sauer, vorsichtig sein")
	a = w.at(srv, token)
	if a.State != "answered" || a.Missed != "" || a.Unsent || len(a.Turns) != 2 || !a.Turns[1].Call || a.Turns[1].By != "Jana" || a.Turns[1].Text != "Ab 80 € ist er kostenlos." {
		t.Fatalf("%+v", a)
	}
}

// A mail address becomes a number and back, as long as nothing went out; afterwards a number is a wish they write.
func TestAMailBecomesACall(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Bitte liefern Sie nach Wien.", "name": "Ernst Wolter", "email": "wolter@kunde.example", "person": true})
	id := w.token(token)
	if a := w.adds(srv, token, map[string]any{"email": "0341 555 01 23"}); a.Phone != "… 123" || a.Mail != "" || a.State != "people" {
		t.Fatalf("%+v", a)
	}
	r, err := w.s.request(w.ctx, id)
	w.ok(err)
	if r.Phone != "0341 555 01 23" || r.Email != "" || r.Name != "Ernst Wolter" || !strings.HasPrefix(r.Gist, "Möchte angerufen werden, 0341 555 01 23: ") {
		t.Fatalf("%+v", r)
	}
	w.adds(srv, token, map[string]any{"email": "0341 555 99"})
	if r, _ = w.s.request(w.ctx, id); !strings.HasPrefix(r.Gist, "Möchte angerufen werden, 0341 555 99: ") || strings.Count(r.Gist, "angerufen") != 1 {
		t.Fatalf("%+v", r)
	}
	if a := w.adds(srv, token, map[string]any{"email": "wolter@kunde.example", "sure": true}); a.Mail == "" || a.Phone != "" {
		t.Fatalf("%+v", a)
	}
	if r, _ = w.s.request(w.ctx, id); strings.Contains(r.Gist, "angerufen") || !r.Person {
		t.Fatalf("%+v", r)
	}
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Gern."})
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	a := w.adds(srv, token, map[string]any{"email": "0341 555 01 23"})
	if r, _ = w.s.request(w.ctx, id); r.Email != "wolter@kunde.example" || a.Turns[len(a.Turns)-1].Text != "Ich möchte bitte angerufen werden: 0341 555 01 23" {
		t.Fatalf("%+v %+v", r, a)
	}
}

// A second question goes where the first one did, and the device needs to know no address for it.
func TestTheNextQuestionKnowsTheAddress(t *testing.T) {
	w := start(t)
	srv := w.asks()
	first, _ := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "name": "James", "email": "james@kunde.example"})
	next, a := w.ask(srv, map[string]any{"text": "Und nach Wien?", "like": first})
	r, err := w.s.request(w.ctx, w.token(next))
	w.ok(err)
	if r.Email != "james@kunde.example" || r.Name != "James" || a.Mail != "j…@kunde.example" || next == first {
		t.Fatalf("%+v %+v", r, a)
	}
	if st := w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Und nach Wien?", "like": strings.Repeat("a", 24)}, nil); st != 400 {
		t.Fatal(st)
	}
}

// How the page sounds follows from what they wrote, before anyone read it.
func TestHowThePageSounds(t *testing.T) {
	for text, want := range map[string]string{
		"Der Lenker hat sich beim Fahren gedreht. Mein Kind saß drauf!!! Unverschämt!": "sorry",
		"Mein Sohn ist mit dem Rad gestürzt.":                                          "unsafe",
		"The brakes don't work.":                                                       "unsafe",
		"Ich will nicht mehr leben.":                                                   "sorry",
		"Ich bin sehr enttäuscht von euch.":                                            "sorry",
		"Ab wann ist der Versand umsonst?":                                             "",
	} {
		if got := tone([]string{text}, nil); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// When nobody answered today, a holiday counts as closed for "in the next hour" too; the agent that takes long is said.
func TestAHolidayPromisesNothingForToday(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	defer func(was func() time.Time) { now = was }(now)
	now = func() time.Time { return time.Date(2026, 12, 25, 10, 0, 0, 0, w.s.Config.Zone) } // a Friday
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	token, _ := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "lena@kunde.example"})
	put := func(in time.Time) {
		id, err := w.s.DB.Insert(w.ctx, "request", store.Set{"customer": w.only2(token).Customer, "channel": ByMail, "token": secret(), "state": Done, "at": store.Time(in), "last_at": store.Time(in)})
		w.ok(err)
		for _, m := range []store.Set{{"dir": "in", "author": "customer", "at": store.Time(in)}, {"dir": "out", "author": "person", "state": "sent", "at": store.Time(in.Add(20 * time.Minute))}} {
			m["request"], m["text"], m["files"] = id, "x", []int64{}
			_, err = w.s.DB.Insert(w.ctx, "message", m)
			w.ok(err)
		}
	}
	for d := 7; d < 25; d++ {
		if in := time.Date(2026, 12, d, 10, 0, 0, 0, w.s.Config.Zone); in.Weekday() != time.Saturday && in.Weekday() != time.Sunday {
			put(in)
		}
	}
	w.ok(w.s.DB.Update(w.ctx, "request", w.token(token), store.Set{"waits_since": store.Time(now())}))
	if a := w.at(srv, token); a.Usually != "bis Montagmittag" {
		t.Fatalf("nobody is there on 25 December: %+v", a)
	}
	put(time.Date(2026, 12, 25, 8, 0, 0, 0, w.s.Config.Zone)) // somebody is, after all
	if a := w.at(srv, token); a.Usually != "in der nächsten Stunde" {
		t.Fatalf("%+v", a)
	}
	w.ok(w.s.DB.Update(w.ctx, "request", w.token(token), store.Set{"state": Working, "waits_since": store.Time(now().Add(-3 * time.Minute))}))
	if _, _, err := w.s.DB.Exec(w.ctx, `DELETE FROM proposal`); err != nil {
		t.Fatal(err)
	}
	if a := w.at(srv, token); a.State != "working" || !a.Late {
		t.Fatalf("%+v", a)
	}
}

func (w *world) only2(token string) Request {
	r, err := w.s.request(w.ctx, w.token(token))
	w.ok(err)
	return r
}

// Most write their address into the question. Whoever has the link reads the question, and the address only in part.
func TestTheLinkNamesNoAddress(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	srv := w.asks()
	for _, x := range []struct{ email, text, want string }{
		{"peter.brandt@kunde.example", "Wo bleibt Auftrag 2291? Peter Brandt, peter.brandt@kunde.example.", "Wo bleibt Auftrag 2291? Peter Brandt, p…@kunde.example."},
		{"0341 555 1234", "Wo bleibt Auftrag 22915? 0341 555 1234", "Wo bleibt Auftrag 22915? … 234"},
	} {
		token, a := w.ask(srv, map[string]any{"text": x.text, "email": x.email, "person": true})
		if a.Turns[0].Text != x.want {
			t.Errorf("%q", a.Turns[0].Text)
		}
		if ms := do[Whole](w, "getRequest", map[string]any{"request": w.token(token)}).Messages; ms[0].Text != x.text {
			t.Errorf("a colleague reads it as it was written: %q", ms[0].Text)
		}
	}
}
