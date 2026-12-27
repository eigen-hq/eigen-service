package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Whoever releases an answer in a language they do not read knows what it says, and who gets it.
func TestAnotherLanguage(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	asked := 0
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			x := sorts(ship.ID)
			x.Lang, x.Ours = "fr", "Hallo, was kostet der Versand?"
			return "answer", x, ""
		}
		if q.what == "translate" { // what it says is not left to whoever wrote it
			return "answer", translated{"Hallo Lena, der Versand kostet 4,90 €."}, ""
		}
		a := writeIn{Text: "Bonjour Lena, la livraison coûte 4,90 €.", Topics: []int64{ship.ID}}
		if asked++; asked > 1 {
			a.Ours = "Hallo Lena, der Versand kostet 4,90 €."
		}
		return "write", a, ""
	}
	m := mail.Mail{ID: mail.NewID("x@kunde.example"), From: mail.Who{Name: "Lena Vogt", Address: "lena@kunde.example"}, To: []mail.Who{{Address: w.box.Address}, {Address: "paul@kunde.example"}},
		Cc: []mail.Who{{Name: "Büro", Address: "Buero@kunde.example"}, {Address: "LENA@kunde.example"}}, At: now(), Subject: "Livraison", Text: "Bonjour, combien coûte la livraison ?", Header: map[string][]string{}}
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, m, false))
	w.idle()
	x := w.only()
	var a Answer
	if asked != 2 || len(x.Cards) != 1 || json.Unmarshal(x.Cards[0].Input, &a) != nil || !strings.HasPrefix(a.Ours, "Hallo Lena") || !strings.HasPrefix(x.Messages[0].Ours, "Hallo, was") {
		t.Fatalf("asked %d times: %+v %+v", asked, x.Messages, x.Cards)
	}
	if d := do[Today](w, "getToday", app.None{}).Decisions; len(d) != 1 || !strings.HasPrefix(d[0].Ours, "Hallo, was") {
		t.Fatalf("%+v", d)
	}
	if c := x.Check.Copies; len(c) != 2 || c[0].Address != "paul@kunde.example" || c[1].Address != "buero@kunde.example" {
		t.Fatalf("copies: %+v", c)
	}
	do[Sent](w, "sendAnswer", a)
	if o := w.out(); o.Ours != a.Ours || len(o.Cc) != 2 {
		t.Fatalf("%+v", o)
	}
	do[Request](w, "recallAnswer", map[string]any{"message": w.out().ID})
	a.Text, a.Private = a.Text+" À bientôt.", true
	do[Sent](w, "sendAnswer", a)
	if o := w.out(); o.Ours != "" || len(o.Cc) != 0 {
		t.Fatalf("changed, it says something else, and only to her: %+v", o)
	}
}

// What holds for a while is true in answers, stands on the page and ends by itself.
func TestNotices(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true}))
	day := func(n int) string { return w.s.dayOf(time.Now().AddDate(0, 0, n)) }
	n := do[NoticeKept](w, "changeNotice", map[string]any{"text": "Bis 2. Januar 2031 ist zu.", "ends": day(3)})
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Im Sommer ist länger offen.", "starts": day(30)})
	w.mail("lena@kunde.example", "Offen?", "Habt ihr offen?")
	id := w.only().Request.ID
	k := do[Checked](w, "checkAnswer", Answer{Request: id, Text: "Hallo Lena, bis 2. Januar 2031 ist zu."})
	if len(k.Facts) == 0 || k.Facts[0].State == proof.Open || !strings.HasPrefix(k.Facts[0].Ref, "notice/") {
		t.Fatalf("%+v", k.Facts)
	}
	known, _, err := w.s.known(w.ctx)
	if err != nil || !strings.Contains(known, "Bis 2. Januar 2031 ist zu. (from ") {
		t.Fatal(known, err)
	}
	if l, err := w.s.shownNotices(w.ctx); err != nil || len(l) != 1 || l[0].ID != n.ID {
		t.Fatalf("%+v %v", l, err)
	}
	w.ok(w.s.DB.Update(w.ctx, "notice", n.ID, store.Set{"starts": day(-5), "ends": day(-1)}))
	if l := do[Notices](w, "listNotices", app.None{}).Notices; len(l) != 1 || l[0].ID == n.ID {
		t.Fatalf("it is over: %+v", l)
	}
	if _, err := op.Call[NoticeKept](w.ctx, w.s.R, "changeNotice", map[string]any{"text": "x", "ends": day(-1)}); err == nil {
		t.Fatal("over before it began")
	}
	// An AI may write one down; customers read it once a person said yes.
	ai := w.s.auto(w.ctx)
	if _, err := w.s.R.Run(ai, "changeNotice", json.RawMessage(`{"text":"Heute ist zu."}`)); err != nil {
		t.Fatal(err)
	}
	if l := do[Notices](w, "listNotices", app.None{}).Notices; len(l) != 1 {
		t.Fatalf("it told everyone by itself: %+v", l)
	}

	// Its days stand in its words, others on the same days are named, and an answer that has someone come
	// while we are closed waits for a person.
	now = func() time.Time { return time.Date(2026, 12, 25, 10, 0, 0, 0, w.s.Config.Zone) } // a Friday
	defer func() { now = time.Now }()
	for _, x := range []struct{ text, from, to string }{
		{"Vom 27. Dezember bis 5. Januar ist zu.", "2026-12-27", "2027-01-05"},
		{"Bis 31. Dezember dauern Pakete länger.", "2026-12-25", "2026-12-31"},
		{"Am 31. Dezember schließen wir schon um 14 Uhr.", "2026-12-31", "2026-12-31"},
		{"Ab 7. Januar kostet der Versand 5,90 €.", "2027-01-07", ""},
		{"Montags ist die Werkstatt zu.", "2026-12-25", ""},
		{"Die Bremsbeläge sind gerade aus.", "2026-12-25", ""},
	} {
		if n := do[NoticeKept](w, "changeNotice", map[string]any{"text": x.text}); n.Starts != x.from || n.Ends != x.to || x.to == "2026-12-31" && (len(n.Beside) == 0 || n.Beside[len(n.Beside)-1].Text == x.text) {
			t.Errorf("%s: %+v", x.text, n)
		}
	}
	for text, waits := range map[string]bool{
		"Hallo Lena, komm gern am Samstag zwischen 10 und 15 Uhr vorbei.":                        true,
		"Hallo Lena, wir haben geöffnet.":                                                        true,
		"Hallo Lena, am Samstag ist noch offen, vom 27. Dezember bis 5. Januar ist geschlossen.": false,
		"Hallo Lena, der Versand kostet 4,90 €.":                                                 false,
	} {
		k := do[Checked](w, "checkAnswer", Answer{Request: id, Text: text})
		if slices.ContainsFunc(k.Holds, func(h gate.Reason) bool { return h.Code == "shut" }) != waits {
			t.Errorf("%s: %+v", text, k.Holds)
		}
	}
	// That it is Friday today does not say that the bike is ready on Friday.
	if k := do[Checked](w, "checkAnswer", Answer{Request: id, Text: "Hallo Lena, dein Rad ist am Freitag fertig."}); len(k.Facts) != 1 || k.Facts[0].State != proof.Open {
		t.Errorf("%+v", k.Facts)
	}
}

func (w *world) web(srv *httptest.Server, method, path string, in, out any) int {
	w.Helper()
	raw, _ := json.Marshal(in)
	r, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept-Language", "de")
	res, err := http.DefaultClient.Do(r)
	w.ok(err)
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func (w *world) upload(srv *httptest.Server, name string, data []byte) (map[string]any, int) {
	w.Helper()
	var b bytes.Buffer
	f := multipart.NewWriter(&b)
	p, _ := f.CreateFormFile("file", name)
	_, _ = p.Write(data)
	f.Close()
	res, err := http.Post(srv.URL+"/ask/api/file", f.FormDataContentType(), &b)
	w.ok(err)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out, res.StatusCode
}

var png = []byte("\x89PNG\r\n\x1a\n0000000000000000")

// People find the answer before they ask, and what a person here did not put on the page stays here.
func TestTheAnswerBeforeTheQuestion(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ship := w.topic("Versand", shipping, false)
	w.topic("Rabatte", "Händler bekommen 20 % Rabatt auf den Versand.", false)
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	if st := w.web(srv, "POST", "/ask/api/find", map[string]any{"text": "Versand"}, nil); st != 404 {
		t.Fatal("closed page", st)
	}
	if _, st := w.upload(srv, "a.png", png); st != 404 {
		t.Fatal("closed page takes files", st)
	}
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true}))
	var found struct{ Answers []Shown }
	find := func(q string) []Shown {
		if st := w.web(srv, "POST", "/ask/api/find", map[string]any{"text": q}, &found); st != 200 {
			t.Fatal(st)
		}
		return found.Answers
	}
	if l := find("Was kostet der Versand"); len(l) != 0 {
		t.Fatalf("nobody put it there: %+v", l)
	}
	do[Topic](w, "showTopic", map[string]any{"topic": ship.ID})
	if l := find("Was kostet der Versand"); len(l) != 1 || l[0].Topic != ship.ID || l[0].Text != shipping {
		t.Fatalf("%+v", l)
	}
	if l := find("Kann ich mein Rad versichern"); len(l) != 0 {
		t.Fatalf("that is about something else: %+v", l)
	}
	w.web(srv, "POST", "/ask/api/helped", map[string]any{"topic": ship.ID}, nil)
	w.web(srv, "POST", "/ask/api/helped", map[string]any{"topic": 99}, nil)
	if d := do[Today](w, "getToday", app.None{}); d.Day.Served != 1 || d.Week.Served != 1 || d.Before.Served != 0 {
		t.Fatalf("%+v", d.Day)
	}
	res, err := http.Get(srv.URL + "/ask.md")
	w.ok(err)
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if s := string(raw); !strings.Contains(s, "## Versand\n\n"+shipping) || strings.Contains(s, "Rabatt") {
		t.Fatal(s)
	}

	// A photo comes along with the question, and only who has the link sees it.
	if _, st := w.upload(srv, "a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`)); st != 415 {
		t.Fatal("took what can run", st)
	}
	up, st := w.upload(srv, "bremse.png", png)
	if st != 200 || up["key"] == "" {
		t.Fatal(st, up)
	}
	var f map[string]string
	ask := map[string]any{"text": "Was ist das?", "email": "lena@kunde.example", "files": []any{up["key"]}}
	if st := w.web(srv, "POST", "/ask/api/new", ask, &f); st != 200 {
		t.Fatal(st, f)
	}
	w.idle()
	var a Asked
	w.web(srv, "GET", "/ask/api/at/"+f["token"], nil, &a)
	if len(a.Turns) != 1 || len(a.Turns[0].Files) != 1 {
		t.Fatalf("%+v", a)
	}
	id := a.Turns[0].Files[0].ID
	if st := w.web(srv, "GET", fmt.Sprintf("/ask/api/at/%s/file/%d", f["token"], id), nil, nil); st != 200 {
		t.Fatal(st)
	}
	if st := w.web(srv, "GET", fmt.Sprintf("/ask/api/at/%s/file/%d", strings.Repeat("b", 24), id), nil, nil); st != 404 {
		t.Fatal(st)
	}
	if st := w.web(srv, "POST", "/ask/api/new", ask, nil); st != 410 {
		t.Fatal("the same file twice", st)
	}
	// What nobody asked about is gone the next day.
	w.upload(srv, "b.png", png)
	_, _, err = w.s.DB.Exec(w.ctx, `UPDATE x_upload SET at=?`, store.Time(time.Now().Add(-25*time.Hour)))
	w.ok(err)
	w.ok(w.s.sweep(w.ctx))
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM kit_file`); err != nil || n != 1 {
		t.Fatal("files left", n, err)
	}
	// Nobody floods one address with mail from us.
	last := 0
	for range mostAnHour {
		last = w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Und?", "email": "lena@kunde.example"}, nil)
	}
	if last != 429 {
		t.Fatal(last)
	}
}

// What fits is found by the words that tell one subject from another; beside the point is worse than nothing.
func TestWhatFits(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	for _, x := range demoTopics {
		do[Topic](w, "showTopic", map[string]any{"topic": w.topic(x.title, x.tell, false).ID})
	}
	for q, want := range map[string][2]string{
		"Was kostet der Versand nach Österreich?":   {"Versand", "Wir liefern nach Deutschland und Österreich, nach Österreich kostet der Versand immer 9,90 €."},
		"Was kostet eine Durchsicht beim E-Bike?":   {"Werkstatt", "Eine Durchsicht kostet 69 €, beim E-Bike 89 €."},
		"wo kann ich parken":                        {"Öffnungszeiten", "Parken kann man im Hof hinter dem Haus."},
		"mein Rad quietscht":                        {},
		"Hallo, ich habe eine Frage":                {},
		"Kann man bei euch ein Praktikum machen?":   {},
		"Ich möchte mich über euer Rad beschweren.": {},
	} {
		l, err := w.s.fitting(w.ctx, q, 3)
		if err != nil || len(l) == 0 != (want[0] == "") || len(l) > 0 && (l[0].Title != want[0] || l[0].Best != want[1]) {
			t.Errorf("%s: %+v %v", q, l, err)
		}
	}
}

// An assistant asks for a customer and gets what they would.
func TestAssistantsOfCustomers(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ship := w.topic("Versand", shipping, false)
	do[Topic](w, "showTopic", map[string]any{"topic": ship.ID})
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true}))
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(w.ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/ask/mcp", DisableStandaloneSSE: true}, nil)
	w.ok(err)
	defer c.Close()
	call := func(name string, in, out any) bool {
		res, err := c.CallTool(w.ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		w.ok(err)
		_ = json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), out)
		return !res.IsError
	}
	if l, err := c.ListTools(w.ctx, nil); err != nil || len(l.Tools) != 4 {
		t.Fatal(l, err)
	}
	var found struct{ Answers []Shown }
	if !call("findAnswers", map[string]any{"question": "Was kostet der Versand?"}, &found) || len(found.Answers) != 1 {
		t.Fatalf("%+v", found)
	}
	var q map[string]any
	if call("askCompany", map[string]any{"text": "Geht auch Abholung?", "email": "nope"}, &q) || q["error"] == nil && q["message"] == nil {
		t.Fatalf("%+v", q)
	}
	if !call("askCompany", map[string]any{"text": "Geht auch Abholung?", "email": "lena@kunde.example"}, &q) {
		t.Fatalf("%+v", q)
	}
	w.idle()
	var a Asked
	if !call("seeQuestion", map[string]any{"link": q["link"]}, &a) || a.State != "people" || len(a.Turns) != 1 {
		t.Fatalf("%+v", a)
	}
	if !call("writeMore", map[string]any{"link": q["link"], "text": "Am Samstag."}, &a) || len(a.Turns) != 2 {
		t.Fatalf("%+v", a)
	}
}

// A try goes the whole way and leaves nothing behind.
func TestATryKeepsNothing(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			if strings.Contains(q.text, "Schweiz") {
				return "ask", askIn{Question: "Liefern wir in die Schweiz?", Why: "Dazu steht nichts da."}, ""
			}
			return "write", writeIn{Text: "Hallo Alex, der Versand kostet 4,90 €.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	if x := do[Tried](w, "tryQuestion", map[string]any{"text": "Was kostet der Versand?"}); x.Does != "answers" || !x.Alone || x.Topic == nil || x.Topic.ID != ship.ID || x.Check == nil || len(x.Check.Facts) != 1 {
		t.Fatalf("%+v", x)
	}
	if x := do[Tried](w, "tryQuestion", map[string]any{"text": "Ich will mein Geld zurück, was kostet der Versand? Sonst gehe ich zum Anwalt."}); x.Alone || len(x.Kinds) == 0 {
		t.Fatalf("%+v", x)
	}
	if x := do[Tried](w, "tryQuestion", map[string]any{"text": "Liefert ihr in die Schweiz?"}); x.Does != "asks" || x.Text != "Liefern wir in die Schweiz?" {
		t.Fatalf("%+v", x)
	}
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT (SELECT count(*) FROM request)+(SELECT count(*) FROM message)+(SELECT count(*) FROM proposal)`); err != nil || n != 0 {
		t.Fatal("something stayed", n, err)
	}
}

// Whoever waits long hears once that someone is on it. It is no answer: nobody sees less to do.
func TestWhoWaitsHearsOfIt(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	at := func(hour int) { w.s.Config.Zone = time.FixedZone("", (hour-time.Now().UTC().Hour())*3600) }
	at(12)
	wait := func(d time.Duration) {
		w.ok(w.s.DB.Update(w.ctx, "request", id, store.Set{"waits_since": store.Time(time.Now().Add(-d)), "lang": "de"}))
		w.ok(w.s.stillOn(w.s.rule(w.ctx)))
		w.idle()
	}
	wait(25 * time.Hour)
	l, err := store.All[desk.Proposal](w.ctx, w.s.DB, `SELECT * FROM proposal WHERE state='open'`)
	if err != nil || len(l) != 1 || l[0].Op != "tellWhoWaits" {
		t.Fatalf("%+v %v", l, err)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].ID})
	wait(3 * time.Hour)
	if x := w.only(); len(x.Messages) != 1 {
		t.Fatal("too early")
	}
	at(3)
	wait(5 * time.Hour)
	if x := w.only(); len(x.Messages) != 1 {
		t.Fatal("in the middle of the night")
	}
	at(12)
	wait(5 * time.Hour)
	x := w.only()
	if len(x.Messages) != 2 || x.Messages[1].Dir != between || !strings.Contains(x.Messages[1].Text, itoa(id)) || x.Request.State != You || x.Request.WaitsSince == "" {
		t.Fatalf("%+v %+v", x.Request, x.Messages)
	}
	w.ok(w.s.deliver(w.ctx, sendJob{x.Messages[1].ID}))
	wait(5 * time.Hour)
	if x = w.only(); len(x.Messages) != 2 || x.Messages[1].State != "sent" || x.Request.State != You || x.Request.AnsweredAt != "" {
		t.Fatalf("%+v %+v", x.Request, x.Messages)
	}
	if d := do[Today](w, "getToday", app.None{}); d.Day.ByUs != 0 || d.Waiting != 1 || len(d.Leaving) != 0 {
		t.Fatalf("%+v", d)
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": id, "text": "Ab 80 €."})
}

func TestTheirData(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	x := w.only()
	do[any](w, "tellAgent", map[string]any{"request": x.Request.ID, "text": "Ruft gern an."})
	if _, s := w.copy(x.Customer.ID); !strings.Contains(s, "lena@kunde.example") || !strings.Contains(s, "umsonst?") || !strings.Contains(s, "Ruft gern an.") || !strings.Contains(s, "36 Monate") {
		t.Fatal(s)
	}
	w.ok(w.s.DB.Update(w.ctx, "request", x.Request.ID, store.Set{"state": Done, "waits_since": "", "done_at": store.Now()}))
	// An AI does not decide what is deleted for good.
	if _, err := w.s.R.Run(w.s.auto(w.ctx), "forgetAfter", json.RawMessage(`{"months":3}`)); err != nil {
		t.Fatal(err)
	}
	if h := do[House](w, "getHouse", app.None{}); h.Keep != 36 {
		t.Fatal("it did")
	}
	do[House](w, "forgetAfter", map[string]any{"months": 6})
	w.ok(w.s.forgetOld(w.s.rule(w.ctx)))
	w.only()
	w.idle() // what still runs would touch it again
	old := store.Time(time.Now().AddDate(0, -7, 0))
	w.ok(w.s.DB.Update(w.ctx, "request", x.Request.ID, store.Set{"done_at": old, "last_at": old}))
	if a, b := do[Old](w, "countOld", map[string]any{"months": 6}), do[Old](w, "countOld", map[string]any{"months": 12}); a.Requests != 1 || b.Requests != 0 {
		t.Fatal(a, b)
	}
	w.ok(w.s.forgetOld(w.s.rule(w.ctx)))
	n, err := store.One[int](w.ctx, w.s.DB, `SELECT (SELECT count(*) FROM request)+(SELECT count(*) FROM customer)+(SELECT count(*) FROM message)+(SELECT count(*) FROM kit_change WHERE coalesce(before,'')||coalesce(after,'') LIKE '%umsonst%')`)
	if err != nil || n != 0 {
		t.Fatal("something stayed", n, err)
	}
}

// What a person set aside twice, and what never brought anything else, needs no model any more.
func TestNeverARequest(t *testing.T) {
	w := start(t)
	asked := 0
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			asked++
			return "answer", Sorted{Request: true, Gist: "Angebot", Lang: "de"}, ""
		}
		return "handOver", handIn{What: "Ansehen", Found: "?"}, ""
	}
	set := func() {
		for _, r := range do[Requests](w, "findRequests", map[string]any{"state": "you"}).Requests {
			do[any](w, "closeRequest", map[string]any{"request": r.ID, "aside": true})
		}
	}
	for i := range 3 {
		w.mail("messe@anbieter.example", fmt.Sprintf("Angebot %d", i), "Wir bieten etwas an.")
		set()
	}
	if asked != 2 {
		t.Fatal(asked)
	}
	// Someone who asked something is never shut out.
	for i := range 2 {
		w.mail("lena@kunde.example", fmt.Sprintf("Frage %d", i), "Was kostet das?")
		set()
	}
	w.ok(w.s.DB.Update(w.ctx, "request", do[Requests](w, "findRequests", map[string]any{"text": "Frage"}).Requests[0].ID, store.Set{"state": Done}))
	was := asked
	w.mail("lena@kunde.example", "Frage 3", "Was kostet das?")
	if asked == was {
		t.Fatal("shut out")
	}
}

// Where an answer goes is said before the yes: an address someone typed on the page may be anyone's.
func TestWhereItGoes(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true}))
	srv := httptest.NewServer(w.s.Handler())
	t.Cleanup(srv.Close)
	if code := w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "lena@kunde.example", "name": "Lena"}, nil); code != 200 {
		t.Fatal(code)
	}
	w.idle()
	x := w.only()
	do[Prepared](w, "prepareAnswer", map[string]any{"request": x.Request.ID, "text": "Ab 80 €."})
	if x = w.only(); len(x.Cards) != 1 || x.Check.To != "lena@kunde.example" || x.Check.Typed != "page" {
		t.Fatalf("%+v", x.Check)
	}
	do[Customer](w, "changeAddress", map[string]any{"customer": x.Customer.ID, "email": "lena.vogt@kunde.example"})
	if x = w.only(); x.Check.To != "lena.vogt@kunde.example" {
		t.Fatalf("%+v", x.Check)
	}
	w.mail("lena.vogt@kunde.example", "Versand", "Bin ich hier richtig?", x.Messages[0].MailID)
	if x = w.only(); x.Check != nil && x.Check.Typed != "" {
		t.Fatalf("a mail came from there: %+v", x.Check)
	}
}

// The page for customers links the company's own privacy text and imprint, found on its website.
func TestLegalLinks(t *testing.T) {
	w := start(t)
	w.ok(w.s.linkLegal(w.ctx, []string{"javascript:alert(1)//impressum", "https://radwerk.example/raeder", "https://radwerk.example/impressum", "https://radwerk.example/datenschutz"}))
	h, err := w.s.house(w.ctx)
	w.ok(err)
	if h.Imprint != "https://radwerk.example/impressum" || h.Privacy != "https://radwerk.example/datenschutz" {
		t.Fatalf("%+v", h)
	}
	w.ok(w.s.linkLegal(w.ctx, []string{"https://radwerk.example/imprint"}))
	if h, _ = w.s.house(w.ctx); h.Imprint != "https://radwerk.example/impressum" {
		t.Fatal("what stands there stays", h.Imprint)
	}
}

// While a colleague still has to do something, the customer hears that someone is on it, if a person says so.
func TestAWordInTheMeantime(t *testing.T) {
	w := start(t)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Will eine Bestellung stornieren", Lang: "de", Kinds: []gate.Kind{gate.Cancel}}, ""
		}
		return "handOver", map[string]any{"what": "Bestellung 48111 anhalten", "found": "Heute Morgen bestellt.", "meanwhile": "Hallo Lena,\n\nwir versuchen gerade, deine Bestellung 48111 noch anzuhalten."}, ""
	}
	w.mail("lena@kunde.example", "Storno", "Bitte storniert meine Bestellung 48111 von heute Morgen.")
	x := w.only()
	var in TellIn
	if len(x.Cards) != 1 || json.Unmarshal(x.Cards[0].Input, &in) != nil || !strings.Contains(in.Meanwhile, "48111") {
		t.Fatalf("%+v", x.Cards)
	}
	do[Request](w, "sendWord", map[string]any{"request": x.Request.ID, "text": in.Meanwhile})
	x = w.only()
	m := x.Messages[len(x.Messages)-1]
	if x.Request.State != You || x.Request.WaitsSince == "" || len(x.Cards) != 1 || strings.Contains(string(x.Cards[0].Input), "48111") || m.Dir != between || m.Author != "person" || !strings.Contains(m.Text, "48111") {
		t.Fatalf("they still wait, and the task is still there: %+v %s %+v", x.Request, x.Cards[0].Input, m)
	}
	if s := w.s.talkOf(x.Messages, true); !strings.Contains(s, "in the meantime") {
		t.Fatal("the answer does not know what was said", s)
	}
	w.ok(w.s.DB.Update(w.ctx, "customer", x.Customer.ID, store.Set{"email": ""}))
	if _, err := op.Call[Request](w.ctx, w.s.R, "sendWord", map[string]any{"request": x.Request.ID, "text": "Hallo"}); err == nil {
		t.Fatal("to nobody")
	}
}

// An answer of its own that has not left yet does not know what a colleague says now: it is taken back.
func TestAColleagueKnowsBetter(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", sorts(ship.ID), ""
		case strings.Contains(q.text, "89 Euro"):
			return "write", writeIn{Text: "Hallo Lena, in die Schweiz kostet es 89 €.", Topics: []int64{ship.ID}}, ""
		case q.what == "write":
			return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("lena@kunde.example", "Versand", "Was kostet der Versand in die Schweiz?")
	x := w.only()
	if m := x.Messages[len(x.Messages)-1]; m.Dir != "out" || m.State != "leaving" || m.Author != "agent" {
		t.Fatalf("%+v", m)
	}
	do[Request](w, "tellAgent", map[string]any{"request": x.Request.ID, "text": "In die Schweiz sind es 89 Euro."})
	w.idle()
	x = w.only()
	if len(x.Cards) != 1 || !strings.Contains(string(x.Cards[0].Input), "89 €") || x.Request.WaitsSince == "" {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}
	for _, m := range x.Messages {
		if m.Dir == "out" {
			t.Fatalf("the old one is still on its way: %+v", m)
		}
	}
}

// Repeating what only the customer said keeps an answer here: the agent hears that and leaves it out.
func TestOnlyTheirs(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	tries := 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			if tries++; tries == 1 {
				return "write", writeIn{Text: "Hallo Lena, bei 75 € kommen 4,90 € Versand dazu.", Topics: []int64{ship.ID}}, ""
			}
			return "write", writeIn{Text: "Hallo Lena, dazu kommen 4,90 € Versand.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("lena@kunde.example", "Versand", "Was kommt bei 75 € noch dazu?")
	if x := w.only(); tries != 2 || x.Request.State != Waiting {
		t.Fatalf("%d %+v", tries, x.Request)
	}
}

// Where a colleague has to do something beside the answer, someone reads it, however well it is proved.
func TestSomethingBesides(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo Lena, der Versand kostet 4,90 €.", Topics: []int64{ship.ID}, Besides: "Das Etikett schicken."}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("lena@kunde.example", "Versand", "Was kostet der Versand?")
	x := w.only()
	if x.Request.State != You || len(x.Cards) != 1 || laid(x).Besides != "Das Etikett schicken." || !strings.Contains(x.Cards[0].Why, "tun muss") {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}

	// Sent, it stays on the list until it is done; recalled, it is part of the answer again.
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	x = w.only()
	d := do[Today](w, "getToday", nil).Decisions
	if x.Request.State != Waiting || len(x.Cards) != 1 || x.Cards[0].Kind != "todo" || len(d) != 1 || d[0].Request == nil || d[0].Card.Title != "Das Etikett schicken." {
		t.Fatalf("%+v %+v", x.Cards, d)
	}
	do[Request](w, "recallAnswer", map[string]any{"message": w.out().ID})
	if x = w.only(); len(x.Cards) != 1 || laid(x).Besides != "Das Etikett schicken." {
		t.Fatalf("%+v", x.Cards)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	do[any](w, "acceptProposal", map[string]any{"id": w.only().Cards[0].ID})
	if x = w.only(); len(x.Cards) != 0 || x.Request.State != Waiting {
		t.Fatalf("%+v %+v", x.Request, x.Cards)
	}
}

// What goes to many comes back with one press, as one thing to decide, and a call from someone we know is theirs.
func TestAllOfThemBack(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ship := w.topic("Versand", shipping, false)
	var ids []int64
	for _, n := range []string{"lena", "tom", "mia"} {
		w.mail(n+"@kunde.example", "Lastschrift", "Die Lastschrift geht nicht.")
	}
	for _, r := range do[Requests](w, "findRequests", map[string]any{"waits": true}).Requests {
		ids = append(ids, r.ID)
		do[Request](w, "changeRequest", map[string]any{"request": r.ID, "topic": ship.ID})
	}
	raw, _ := json.Marshal(ManyIn{Topic: ship.ID, Since: op.When(store.Time(now().Add(-time.Hour))), Text: "Es geht wieder."})
	p, err := w.s.Desk.Propose(w.ctx, desk.Proposal{Op: "answerMany", Input: raw, Kind: "sudden", Ref: topicRef(ship.ID), Title: "Lastschrift geht nicht"})
	w.ok(err)
	do[any](w, "acceptProposal", map[string]any{"id": p.ID, "changes": map[string]any{"text": "Es geht wieder, seit eben."}})
	if d := do[Today](w, "getToday", nil); len(ids) != 3 || len(d.Leaving) != 3 || len(d.Decisions) != 0 {
		t.Fatalf("%v %+v", ids, d)
	}
	got := do[Recalled](w, "recallMany", map[string]any{"card": p.ID})
	d := do[Today](w, "getToday", nil)
	if got.Recalled != 3 || len(d.Leaving) != 0 || d.Waiting != 3 || len(d.Decisions) != 1 || len(d.Decisions[0].Same) != 3 || !strings.Contains(string(d.Decisions[0].Card.Input), "seit eben") {
		t.Fatalf("%+v %+v", got, d)
	}
	if _, err := op.Call[any](w.ctx, w.s.R, "recallMany", map[string]any{"card": p.ID}); err == nil {
		t.Error("recalled twice")
	}

	// One of them gets an answer of their own after all. The card shows the others, and only they hear the rest of it.
	w.sent(ids[0], "Hallo Lena, bei dir lag es am Limit.", "")
	d = do[Today](w, "getToday", nil)
	if len(d.Decisions) != 1 || len(d.Decisions[0].Same) != 2 || !strings.Contains(w.s.yes(w.ctx, d.Decisions[0].Card).De, "2 Menschen") {
		t.Fatalf("%+v", d.Decisions)
	}
	half := 0 // of them on their way while the rest still wait
	w.s.DB.OnChange(func(store.Changed) {
		if n, _ := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message WHERE state='leaving'`); n == 1 {
			half++
		}
	})
	do[any](w, "acceptProposal", map[string]any{"id": d.Decisions[0].Card.ID})
	d = do[Today](w, "getToday", nil)
	if len(d.Leaving) != 2 || slices.ContainsFunc(d.Leaving, func(l Leaving) bool { return l.Request == ids[0] }) || len(d.Decisions) != 0 || half != 0 {
		t.Fatalf("%d half done; %+v %+v", half, d.Leaving, d.Decisions)
	}

	lena := do[Whole](w, "getRequest", map[string]any{"request": ids[0]}).Customer
	r := do[Request](w, "createRequest", map[string]any{"customer": lena.ID, "text": "Fragt, wann das Paket kommt"})
	if r.Customer != lena.ID || r.Email != lena.Email || r.ID == ids[0] {
		t.Errorf("%+v", r)
	}
}

// Whom a message to many cannot reach is named. Where it reaches nobody, that is said, and nothing counts as done.
func TestToManyWithoutOne(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@gmial.com", "Lastschrift", "Die Lastschrift geht nicht.")
	lena := w.only().Request.ID
	w.report(w.sent(lena, "Wir sehen nach.", ""), "lena@gmial.com", "gone")
	w.mail("tom@kunde.example", "Lastschrift", "Die Lastschrift geht nicht.")
	got := do[ManyOut](w, "answerMany", ManyIn{Requests: []int64{lena, lena + 1}, Text: "Es geht wieder."})
	if got.Sent != 1 || len(got.Messages) != 1 || len(got.Left) != 1 || !strings.Contains(got.Left[0], "An lena@gmial.com kommt nichts an") {
		t.Fatalf("%+v", got)
	}
	if _, err := op.Call[ManyOut](w.ctx, w.s.R, "answerMany", ManyIn{Requests: []int64{lena}, Text: "Es geht wieder."}); err == nil || fault.Of(err).Code != "address-gone" {
		t.Fatal(err)
	}
}

// One answer to all goes to those it settles: whoever asks something else on the topic gets one of their own,
// and whoever writes next because of the same is counted in.
func TestOnlyThoseItIsAbout(t *testing.T) {
	w := start(t)
	pay := w.topic("Bezahlen", "Man bezahlt mit Karte oder auf Rechnung.", false)
	do[House](w, "changeHouse", map[string]any{"voice": "Wir sagen du."})
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			x := sorts(pay.ID)
			x.Wave = strings.Contains(q.text, "because of this: Die Karte") && strings.Contains(q.text, "Karte wird abgelehnt")
			return "answer", x, ""
		case "cause":
			c := Cause{Cause: "Die Karte wird seit heute abgelehnt.", Say: "gerade klemmt die Karte, wir sind dran.", End: "Beim Anbieter anrufen."}
			for _, m := range regexp.MustCompile(`(?s)- (\d+), [^\n]*\n  ([^\n]*)`).FindAllStringSubmatch(q.text, -1) {
				if id, _ := strconv.ParseInt(m[1], 10, 64); strings.Contains(m[2], "Rechnung") {
					c.Others = append(c.Others, id)
				}
			}
			return "answer", c, ""
		case "write":
			return "write", writeIn{Text: "Hallo, man bezahlt mit Karte.", Topics: []int64{pay.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	for i := range 8 {
		w.mail(fmt.Sprintf("a%d@kunde.example", i), "Bezahlen", "Meine Karte wird abgelehnt.")
	}
	w.mail("rita@kunde.example", "Bezahlen", "Kann ich eine Rechnung bekommen?")
	w.ok(w.s.waves(w.s.rule(w.ctx)))
	crowd := func() (n int, alone []string) {
		for _, d := range do[Today](w, "getToday", nil).Decisions {
			if d.Card.Kind == "sudden" {
				n = len(d.Same)
			} else if d.Request != nil {
				alone = append(alone, d.Request.Email)
			}
		}
		return n, alone
	}
	if n, l := crowd(); n != 8 || len(l) != 1 || l[0] != "rita@kunde.example" {
		t.Fatalf("%d together, alone: %v", n, l)
	}
	w.mail("b@kunde.example", "Bezahlen", "Auch bei mir: Karte wird abgelehnt.")
	w.mail("c@kunde.example", "Bezahlen", "Kann ich bar zahlen?")
	if n, l := crowd(); n != 9 || len(l) != 2 {
		t.Fatalf("%d together, alone: %v", n, l)
	}
	card := do[Today](w, "getToday", nil).Decisions[0].Card
	do[any](w, "acceptProposal", map[string]any{"id": card.ID})
	if d := do[Today](w, "getToday", nil); len(d.Leaving) != 9 || len(d.Decisions) != 2 {
		t.Fatalf("%d leave, %d stay", len(d.Leaving), len(d.Decisions))
	}
	if h := w.s.greets(w.ctx, Request{Name: "Clara Meier", Lang: "de"}); h != "Hallo Clara," {
		t.Error(h)
	}
}

// What left alone is read over now and then; "not right" puts it right for the customer and for all to come.
func TestReadOver(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	says := "Hallo Lena, der Versand kostet 4,90 €."
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: says, Topics: []int64{ship.ID}}, ""
		case "learn":
			return "answer", kept{Keep: true, What: "Pakete kommen in 5 Tagen.", Tell: shipping + " Im Dezember dauert es 5 Tage."}, ""
		}
		return "answer", Doubts{}, ""
	}
	ask := func(from string) Whole {
		w.mail(from, "Versand", "Was kostet der Versand?")
		l := do[Requests](w, "findRequests", map[string]any{}).Requests
		x := do[Whole](w, "getRequest", map[string]any{"request": l[0].ID})
		m := x.Messages[len(x.Messages)-1]
		if m.Dir != "out" || m.Author != "agent" {
			t.Fatalf("%+v", m)
		}
		w.ok(w.s.deliver(w.ctx, sendJob{m.ID}))
		return x
	}
	for i := range 2 {
		ask(fmt.Sprintf("a%d@kunde.example", i))
	}
	x := do[Today](w, "getToday", map[string]any{}).Sample
	if x == nil || x.Asked != "Was kostet der Versand?" || x.Text != says || !strings.Contains(x.Why, "noch hat niemand") {
		t.Fatalf("%+v", x)
	}
	do[Request](w, "judgeAnswer", map[string]any{"message": x.Message, "right": true})
	y := do[Today](w, "getToday", map[string]any{})
	if y.Sample == nil || y.Sample.Message == x.Message || y.Week.Read != 1 || y.Week.Wrong != 0 {
		t.Fatalf("%+v %+v", y.Sample, y.Week)
	}
	says = "Hallo Lena, es sind im Dezember 5 Tage."
	r := do[Request](w, "judgeAnswer", map[string]any{"message": y.Sample.Message, "right": false, "say": "Im Dezember dauert es 5 Tage.", "correct": true})
	w.idle()
	z := do[Whole](w, "getRequest", map[string]any{"request": r.ID})
	if len(z.Cards) != 1 || z.Cards[0].Op != "sendAnswer" || laid(z).Text != says {
		t.Fatalf("no correction to release: %+v", z.Cards)
	}
	if l := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); l.Alone || l.Read != 2 || l.Wrong != 1 {
		t.Fatalf("%+v", l)
	}
	if do[Today](w, "getToday", map[string]any{}).Sample != nil {
		t.Fatal("it does not answer alone any more")
	}
	// Only what nobody read before is read over.
	do[Sent](w, "sendAnswer", map[string]any{"request": r.ID, "text": says})
	z = do[Whole](w, "getRequest", map[string]any{"request": r.ID})
	if _, err := op.Call[Request](w.ctx, w.s.R, "judgeAnswer", judgeIn{Message: z.Messages[len(z.Messages)-1].ID, Right: true}); err == nil {
		t.Fatal("a person had read that one")
	}
}

// The connection breaks right after someone pressed "Ask": what they send once more is still one question,
// and nothing of it is lost.
func TestSentOnceMore(t *testing.T) {
	w := start(t)
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	up, _ := w.upload(srv, "bremse.png", png)
	ask := map[string]any{"text": "Was ist das?", "email": "lena@kunde.example", "files": []any{up["key"]}, "key": "a-key-of-the-page-1"}
	var one, two map[string]string
	if a, b := w.web(srv, "POST", "/ask/api/new", ask, &one), w.web(srv, "POST", "/ask/api/new", ask, &two); a != 200 || b != 200 || one["token"] != two["token"] {
		t.Fatal(a, b, one, two)
	}
	// Once more with a photo they added since: that comes along, and nothing comes twice.
	at := "/ask/api/at/" + one["token"]
	late, _ := w.upload(srv, "kette.png", png)
	ask["files"] = []any{up["key"], late["key"]}
	w.web(srv, "POST", "/ask/api/new", ask, &two)
	w.web(srv, "POST", "/ask/api/new", ask, &two)
	w.idle()
	x := w.only()
	if n := len(x.Messages); two["token"] != one["token"] || n != 2 || len(x.Messages[0].Files) != 1 || len(x.Messages[1].Files) != 1 {
		t.Fatalf("%+v", x.Messages)
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Eine Bremse."})
	w.idle()
	x = w.only()
	w.ok(w.s.deliver(w.ctx, sendJob{x.Messages[len(x.Messages)-1].ID}))
	var a Asked
	if w.web(srv, "POST", at, map[string]any{"happy": 1}, &a); a.Happy != 0 || a.State != "answered" {
		t.Fatalf("what a person wrote is not judged: %+v", a)
	}
	w.ok(w.s.DB.Update(w.ctx, "message", x.Messages[len(x.Messages)-1].ID, store.Set{"author": "agent", "by_name": ""}))
	if w.web(srv, "POST", at, map[string]any{"happy": 1}, &a); a.Happy != 1 {
		t.Fatalf("%+v", a)
	}
	// They have one more thing: what they said about the answer was about the answer before.
	more := map[string]any{"text": "Und was kostet sie?", "key": "a-key-of-the-page-2"}
	w.web(srv, "POST", at, more, nil)
	a = Asked{}
	if w.web(srv, "POST", at, more, &a); len(a.Turns) != 4 || a.Happy != 0 {
		t.Fatalf("%+v", a)
	}
	w.idle()
	w.web(srv, "POST", at, map[string]any{"happy": -1, "text": "Das meinte ich nicht."}, nil)
	a = Asked{}
	if w.web(srv, "GET", at, nil, &a); a.Happy != -1 || a.Turns[len(a.Turns)-1].Text != "Das meinte ich nicht." {
		t.Fatalf("%+v", a)
	}
	w.idle()
	do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Ein Paar kostet 12 €."})
	w.idle()
	a = Asked{}
	if w.web(srv, "GET", at, nil, &a); a.Happy != 0 {
		t.Fatalf("the new answer may be the right one: %+v", a)
	}
	// Too long is said, not cut.
	if st := w.web(srv, "POST", at, map[string]any{"text": strings.Repeat("a ", textMost)}, nil); st != 400 {
		t.Fatal(st)
	}
}
