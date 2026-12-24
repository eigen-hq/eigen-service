package service

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

type world struct {
	*testing.T
	s     *Service
	ctx   context.Context
	think func(q thought) (string, any, string)
	box   Box
}

// start is an app with one mailbox, a person at the page, and a model that does what think says.
func start(t *testing.T) *world {
	t.Helper()
	w := &world{T: t}
	a := App(fstest.MapFS{"index.html": {Data: []byte("page")}, "ask.html": {Data: []byte("ask")}}, "test")
	a.Demo = nil
	a.DemoModel = func(*app.Kit) http.RoundTripper {
		return &demoModel{think: func(q thought) (string, any, string) { return w.think(q) }}
	}
	ctx, cancel := context.WithCancel(t.Context())
	k, err := app.New(ctx, a, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.s = &Service{k}
	w.ctx = who.With(ctx, who.Person{Sub: "jana", Name: "Jana Lindner", Admin: true, Via: who.Page, Lang: "de"})
	if err := k.DB.SetSetting(ctx, "company", "Radwerk Lindner"); err != nil {
		t.Fatal(err)
	}
	id, err := k.DB.Insert(ctx, "box", store.Set{"address": "hallo@radwerk.example", "name": "Radwerk Lindner", "place": "own", "at": store.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if w.box, err = w.s.box(ctx, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; k.DB.Close() })
	return w
}

func (w *world) ok(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

// idle waits until the agent is through with what is due.
func (w *world) idle() {
	w.Helper()
	ctx, stop := context.WithTimeout(w.ctx, 20*time.Second)
	defer stop()
	time.Sleep(40 * time.Millisecond)
	w.ok(w.s.Jobs.Idle(ctx))
}

func do[O any](w *world, name string, in any) O {
	w.Helper()
	o, err := op.Call[O](w.ctx, w.s.R, name, in)
	w.ok(err)
	return o
}

func (w *world) mail(from, subject, text string, more ...string) {
	w.Helper()
	m := mail.Mail{ID: mail.NewID("x@kunde.example"), From: mail.Who{Name: "Lena Vogt", Address: from}, To: []mail.Who{{Address: w.box.Address}}, At: time.Now(), Subject: subject, Text: text, Header: map[string][]string{}}
	for _, r := range more {
		m.InReplyTo = append(m.InReplyTo, r)
	}
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, m, false, false))
	w.idle()
}

func (w *world) only() Whole {
	w.Helper()
	l := do[Requests](w, "findRequests", map[string]any{})
	if len(l.Requests) != 1 {
		w.Fatalf("%d requests: %+v", len(l.Requests), l.Requests)
	}
	return do[Whole](w, "getRequest", map[string]any{"request": l.Requests[0].ID})
}

func (w *world) topic(title, tell string, alone bool) Topic {
	w.Helper()
	t := do[Topic](w, "changeTopic", map[string]any{"title": title, "covers": title, "tell": tell})
	if alone {
		t = do[Topic](w, "trustTopic", map[string]any{"topic": t.ID, "alone": true})
	}
	return t
}

const shipping = "Der Versand kostet 4,90 €. Ab 80 € ist er kostenlos. Pakete kommen in 2 bis 4 Tagen."

func sorts(topic int64) Sorted {
	return Sorted{Request: true, Gist: "Fragt nach dem Versand", Lang: "de", Topic: topic}
}

func TestAPersonReleasesAnAnswer(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	tries := 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			if tries++; tries == 1 {
				return "write", writeIn{Text: "Hallo Lena, der Versand kostet 3,50 €.", Topics: []int64{ship.ID}}, ""
			}
			if !strings.Contains(q.last, "3,50 €") {
				t.Errorf("it should hear what stands nowhere: %s", q.last)
			}
			return "write", writeIn{Text: "Hallo Lena, der Versand kostet 4,90 €, ab 80 € nichts.", Topics: []int64{ship.ID}}, ""
		}
		t.Errorf("no %s expected", q.what)
		return "", nil, "?"
	}
	w.mail("lena@kunde.example", "Versandkosten?", "Hallo, was kostet der Versand?")
	x := w.only()
	if tries != 2 || x.Request.State != You || x.Request.ID != 1001 || len(x.Cards) != 1 || x.Request.WaitsSince == "" {
		t.Fatalf("%d tries, %+v, cards %+v", tries, x.Request, x.Cards)
	}
	if h := x.Check.Holds; len(h) != 1 || h[0].Code != "not-alone" {
		t.Fatalf("holds: %+v", h)
	}
	for _, f := range x.Check.Facts {
		if !f.Holds() {
			t.Errorf("not traced: %+v", f)
		}
	}
	if d := do[Today](w, "getToday", app.None{}); len(d.Decisions) != 1 || d.Waiting != 1 || d.Decisions[0].Asked == "" {
		t.Fatalf("today: %+v", d)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	x = w.only()
	if len(x.Messages) != 2 || x.Messages[1].State != "leaving" || x.Request.State != Waiting || x.Request.WaitsSince != "" || len(x.Cards) != 0 {
		t.Fatalf("after yes: %+v", x)
	}
	// Recalled, it lies ready again and the customer waits as before.
	do[Request](w, "recallAnswer", map[string]any{"message": x.Messages[1].ID})
	x = w.only()
	if len(x.Messages) != 1 || x.Request.State != You || len(x.Cards) != 1 || x.Request.WaitsSince == "" {
		t.Fatalf("after recall: %+v", x)
	}
}

func TestItAnswersAlone(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	doubts, text := []string{}, "Hallo Lena, ab 80 € ist der Versand kostenlos."
	kinds, helped := []gate.Kind{}, ""
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			x := sorts(ship.ID)
			x.Kinds, x.Helped = kinds, helped
			return "answer", x, ""
		case "write":
			return "write", writeIn{Text: text, Topics: []int64{ship.ID}}, ""
		case "second-look":
			return "answer", Doubts{doubts}, ""
		}
		return "", nil, "?"
	}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	x := w.only()
	if len(x.Messages) != 2 {
		t.Fatalf("no answer: %+v", x)
	}
	m := x.Messages[1]
	if m.Author != "agent" || m.State != "leaving" || !strings.Contains(m.Signature, "unsere KI") || !strings.Contains(m.Signature, "/ask/") || x.Request.State != Waiting {
		t.Fatalf("%+v %+v", x.Request, m)
	}
	w.ok(w.s.deliver(w.ctx, sendJob{m.ID}))
	if x = w.only(); x.Messages[1].State != "sent" {
		t.Fatal("not sent", x.Messages[1])
	}

	// The second look finds something: it waits.
	doubts = []string{"ab 80 € ist der Versand kostenlos"}
	w.mail("b@kunde.example", "Frage", "Ab wann ist der Versand umsonst?")
	if d := do[Today](w, "getToday", app.None{}); len(d.Decisions) != 1 || d.Decisions[0].Check.Holds[0].Code != "unfounded" {
		t.Fatalf("%+v", d.Decisions)
	}
	// What the words give away holds it, whatever the model says.
	doubts = nil
	w.mail("c@kunde.example", "Frage", "Sonst geht das an meinen Anwalt. Wann ist der Versand umsonst?")
	if d := do[Today](w, "getToday", app.None{}); len(d.Decisions) != 2 || d.Decisions[0].Check.Holds[0].Code != "law" {
		t.Fatalf("%+v", d.Decisions)
	}
	// It did not help: on this topic it asks again, and says so.
	helped = "no"
	w.mail("lena@kunde.example", "Re: Versand", "Das stimmt nicht, ich habe trotzdem gezahlt.", x.Messages[1].MailID)
	if tt := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); tt.Alone {
		t.Fatal("still answers alone")
	}
	y := do[Whole](w, "getRequest", map[string]any{"request": x.Request.ID})
	if y.Request.State != You || y.Request.Happy != -1 || y.Check == nil || y.Check.Holds[0].Code != string(gate.Unhappy) {
		t.Fatalf("%+v %+v", y.Request, y.Check)
	}
}

func TestItAsksAndLearns(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	told := false
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			if !strings.Contains(q.text, "A colleague, only to you: Jana Lindner") {
				return "ask", askIn{Question: "Liefern wir in die Schweiz?", Why: "Lena wohnt in Basel, und bei Versand steht nur Deutschland."}, ""
			}
			told = true
			return "write", writeIn{Text: "Hallo Lena, ja, in die Schweiz kostet es 12 €."}, ""
		case "learn":
			return "answer", kept{Keep: true, What: "Versand in die Schweiz kostet 12 €.", Tell: shipping + " In die Schweiz kostet er 12 €."}, ""
		}
		return "", nil, "?"
	}
	w.mail("lena@kunde.example", "Schweiz", "Liefert ihr nach Basel?")
	x := w.only()
	if len(x.Cards) != 1 || x.Cards[0].Kind != "question" || x.Request.State != You {
		t.Fatalf("%+v", x.Cards)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "changes": map[string]any{"text": "Ja, kostet 12 €."}})
	w.idle()
	x = w.only()
	if !told || len(x.Cards) != 1 || x.Cards[0].Kind != "sendAnswer" {
		t.Fatalf("told %v, %+v", told, x.Cards)
	}
	if len(x.Check.Facts) == 0 || !x.Check.Facts[0].Holds() {
		t.Fatalf("a colleague's word proves it: %+v", x.Check.Facts)
	}
	w.ok(w.s.learn(who.With(w.ctx, who.App(who.Rule, "de")), sendJob{x.Messages[1].ID}))
	got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID})
	d := do[Today](w, "getToday", app.None{})
	if !strings.Contains(got.Tell, "12 €") || got.Released || len(d.Lessons) != 1 || d.Lessons[0].Act == 0 {
		t.Fatalf("%+v %+v", got, d.Lessons)
	}
	// One click takes it back.
	if _, err := w.s.DB.Undo(store.Begin(w.ctx, &store.Act{Op: "undo"}), d.Lessons[0].Act); err != nil {
		t.Fatal(err)
	}
	if got = do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); strings.Contains(got.Tell, "12 €") || !got.Released {
		t.Fatalf("after undo: %+v", got)
	}
}

func TestTrustIsEarned(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		return "write", writeIn{Text: "Hallo, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	for i := range gate.Streak {
		w.mail(itoa(int64(i))+"@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
		d := do[Today](w, "getToday", app.None{})
		if len(d.Decisions) != 1 || d.Decisions[0].Card.Kind != "sendAnswer" {
			t.Fatalf("round %d: %+v", i, d.Decisions)
		}
		do[any](w, "acceptProposal", map[string]any{"id": d.Decisions[0].Card.ID})
		x := do[Whole](w, "getRequest", map[string]any{"request": d.Decisions[0].Request.ID})
		m := x.Messages[1].ID
		w.ok(w.s.deliver(w.ctx, sendJob{m}))
		w.ok(w.s.learn(w.ctx, sendJob{m}))
	}
	d := do[Today](w, "getToday", app.None{})
	if len(d.Decisions) != 1 || d.Decisions[0].Card.Kind != "trustTopic" || d.Week.ByUs != gate.Streak {
		t.Fatalf("%+v %+v", d.Decisions, d.Week)
	}
	do[any](w, "acceptProposal", map[string]any{"id": d.Decisions[0].Card.ID})
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); !got.Alone || got.InARow != gate.Streak {
		t.Fatalf("%+v", got)
	}
}

func TestThePageForCustomers(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	call := func(method, path string, in, out any) int {
		raw, _ := json.Marshal(in)
		r, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept-Language", "de")
		res, err := http.DefaultClient.Do(r)
		w.ok(err)
		defer res.Body.Close()
		_ = json.NewDecoder(res.Body).Decode(out)
		return res.StatusCode
	}
	var f map[string]string
	q := map[string]string{"text": "Ab wann ist der Versand umsonst?", "name": "Lena", "email": "lena@kunde.example"}
	if st := call("POST", "/ask/api/new", q, &f); st != 404 || f["next"] == "" {
		t.Fatal("closed page", st, f)
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	if st := call("POST", "/ask/api/new", q, &f); st != 200 || len(f["token"]) < 20 {
		t.Fatal(st, f)
	}
	w.idle()
	x := w.only()
	w.ok(w.s.deliver(w.ctx, sendJob{x.Messages[1].ID}))
	var a Asked
	if st := call("GET", "/ask/api/at/"+f["token"], nil, &a); st != 200 || len(a.Turns) != 2 || !a.Turns[1].AI || a.State != "answered" || strings.Contains(a.Mail, "lena") {
		t.Fatalf("%d %+v", st, a)
	}
	// Someone typing her address does not get to see what she asked by mail.
	if st := call("GET", "/ask/api/at/"+strings.Repeat("a", 24), nil, &f); st != 404 {
		t.Fatal("guessed", st)
	}
	if st := call("POST", "/ask/api/at/"+x.Request.Token, map[string]any{"person": true}, &a); st != 200 {
		t.Fatal(st)
	}
	w.idle()
	if x = w.only(); x.Request.State != You || x.Check.Holds[0].Code != string(gate.Person) {
		t.Fatalf("wants a person: %+v %+v", x.Request, x.Check)
	}
}

func TestWithoutAModelNobodyIsLost(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	x := w.only()
	d := do[Today](w, "getToday", app.None{})
	if x.Request.State != You || len(d.Decisions) != 1 || d.Decisions[0].Card.Kind != "bare" || d.Thinks {
		t.Fatalf("%+v %+v", x.Request, d)
	}
	do[Sent](w, "sendAnswer", map[string]any{"request": x.Request.ID, "text": "Ab 80 €."})
	if x = w.only(); x.Request.State != Waiting {
		t.Fatalf("%+v", x.Request)
	}
}

func TestForgetting(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst? Geheimnis.")
	x := w.only()
	do[Requests](w, "forgetCustomer", map[string]any{"customer": x.Customer.ID})
	if l := do[Requests](w, "findRequests", map[string]any{"text": "Geheimnis"}); len(l.Requests) != 0 {
		t.Fatal(l)
	}
	n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM kit_change WHERE coalesce(before,'')||coalesce(after,'') LIKE '%Geheimnis%' OR coalesce(before,'')||coalesce(after,'') LIKE '%lena@%'`)
	if err != nil || n != 0 {
		t.Fatal("still in the log", n, err)
	}
}
