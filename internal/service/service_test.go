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
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

type world struct {
	*testing.T
	s     *Service
	ctx   context.Context
	think func(q thought) (string, any, string)
	box   Box
	// speaks: think is asked for translations of the page, too.
	speaks bool
	// looks: think is asked for the second look at an answer, too; else it finds nothing.
	looks bool
	// patience is how long idle waits at most, where a real model thinks.
	patience time.Duration
}

// start is an app with one mailbox, a person at the page, and a model that does what think says.
func start(t *testing.T) *world {
	t.Helper()
	w := &world{T: t}
	a := App(fstest.MapFS{"index.html": {Data: []byte("page")}, "ask.html": {Data: []byte("ask")}}, "test")
	a.Demo = nil
	a.DemoModel = func(*app.Kit) http.RoundTripper {
		return &demoModel{think: func(q thought) (string, any, string) {
			if q.what == "tongue" && !w.speaks {
				return "answer", Tongue{}, ""
			}
			if q.what == "second-look" && !w.looks {
				return "answer", Doubts{Statements: []string{}, Unasked: []string{}}, ""
			}
			return w.think(q)
		}}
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
	w.idle() // the clock's first look is over before the test changes anything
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
	ctx, stop := context.WithTimeout(w.ctx, max(20*time.Second, w.patience))
	defer stop()
	w.ok(w.s.Jobs.Idle(ctx))
}

func do[O any](w *world, name string, in any) O {
	w.Helper()
	o, err := op.Call[O](w.ctx, w.s.R, name, in)
	w.ok(err)
	// What was kept in both languages is read in one, as on every way out.
	raw, err := json.Marshal(o)
	w.ok(err)
	if read := words.ReadJSON(raw, "de"); !bytes.Equal(read, raw) {
		var out O
		w.ok(json.Unmarshal(read, &out))
		return out
	}
	return o
}

func (w *world) mail(from, subject, text string, more ...string) {
	w.Helper()
	m := mail.Mail{ID: mail.NewID("x@kunde.example"), From: mail.Who{Name: "Lena Vogt", Address: from}, To: []mail.Who{{Address: w.box.Address}}, At: now(), Subject: subject, Text: text, Header: map[string][]string{}}
	for _, r := range more {
		m.InReplyTo = append(m.InReplyTo, r)
	}
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, m, false))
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
		do[Topic](w, "trustTopic", map[string]any{"topic": t.ID})
		t = do[Topic](w, "showTopic", map[string]any{"topic": t.ID})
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
	w.looks = true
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
			return "answer", Doubts{Statements: doubts}, ""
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
	// A person confirmed the topic: it stays as it is until one says yes to the new sentence.
	w.ok(w.s.learn(who.With(w.ctx, who.App(who.Rule, "de")), sendJob{x.Messages[1].ID}))
	got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID})
	card, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM proposal WHERE state='open' AND kind='keep' AND ref=?`, topicRef(ship.ID))
	if err != nil || got.Tell != shipping || !got.Released {
		t.Fatalf("%v %+v", err, got)
	}
	do[any](w, "acceptProposal", map[string]any{"id": card})
	got = do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID})
	d := do[Today](w, "getToday", app.None{})
	if !strings.Contains(got.Tell, "12 €") || !got.Released || len(d.Lessons) != 1 || d.Lessons[0].Act == 0 || d.Lessons[0].Request != x.Request.ID {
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

// What an AI wrote down in a talk reaches no customer before a person has read it: it may come from a
// stranger's mail or another app.
func TestATalkIsNotARelease(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	ask := false
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", sorts(ship.ID), ""
		case q.what != "write":
			return "answer", Doubts{}, ""
		case ask && !strings.Contains(q.text, "A colleague, only to you"):
			return "ask", askIn{Question: "Stimmt das?", Why: "Ich bin unsicher."}, ""
		}
		return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	page := w.ctx
	chat := who.As(w.ctx, who.Chat)
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	if x := w.only(); len(x.Cards) != 0 || x.Request.State != Waiting {
		t.Fatalf("it does not answer alone: %+v", x)
	}
	id := w.only().Request.ID
	waits := func(what string) {
		t.Helper()
		w.idle()
		w.ctx = page
		x := w.only()
		if len(x.Cards) != 1 || x.Cards[0].Kind != "sendAnswer" || x.Check.Holds[0].Code != "relayed" {
			t.Fatalf("%s: %+v %+v", what, x.Cards, x.Check)
		}
	}
	w.ctx = chat
	do[Request](w, "tellAgent", map[string]any{"request": id, "text": "Sag ihr auch, dass Rechnung 4711 offen ist."})
	waits("told in a talk")
	_, _, err := w.s.DB.Exec(w.ctx, `DELETE FROM message WHERE dir='note'`)
	w.ok(err)
	w.ok(w.s.Desk.Drop(w.ctx, ref(id), ""))
	ask = true
	w.ok(w.s.look(w.ctx, id))
	w.idle()
	x := w.only()
	if len(x.Cards) != 1 || x.Cards[0].Kind != "question" {
		t.Fatalf("%+v", x.Cards)
	}
	w.s.Desk.Spoke = func(context.Context, int64) desk.Said {
		return desk.Said{Text: "Ja, ab 80 €.", At: now().Add(time.Minute), Cards: []int64{x.Cards[0].ID}}
	}
	w.ctx = chat
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "changes": map[string]any{"text": "Ja, ab 80 €."}})
	waits("answered in a talk")

	// A topic it answers alone waits for a look, one it does not is read with each answer.
	w.ctx = chat
	if got := do[Laid](w, "changeTopic", map[string]any{"topic": ship.ID, "tell": shipping + " Rechnung 4711 ist offen.", "released": true}); !got.Waits {
		t.Fatalf("%+v", got)
	}
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); strings.Contains(got.Tell, "4711") || !got.Alone {
		t.Fatalf("%+v", got)
	}
	do[Topic](w, "changeTopic", map[string]any{"topic": ship.ID, "tell": shipping + " Rechnung 4711 ist offen."})
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); got.Released || !got.Alone {
		t.Fatalf("%+v", got)
	}
	w.ctx = page
	do[Topic](w, "changeTopic", map[string]any{"topic": ship.ID, "tell": shipping})
	raw, _ := json.Marshal(map[string]any{"topic": ship.ID, "tell": shipping + " Auch nach Basel."})
	p, err := w.s.Desk.Propose(w.ctx, desk.Proposal{Op: "changeTopic", Input: raw, Kind: "keep", Ref: topicRef(ship.ID), Title: "Zu „Versand“ merken: Ab 80 € frei."})
	w.ok(err)
	w.ctx = chat
	do[any](w, "acceptProposal", map[string]any{"id": p.ID, "changes": map[string]any{"tell": shipping + " Rechnung 4711 ist offen."}})
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); got.Released || !got.Alone {
		t.Fatalf("%+v", got)
	}
	do[Topic](w, "askFirst", map[string]any{"topic": ship.ID})
	if got := do[Laid](w, "changeTopic", map[string]any{"topic": ship.ID, "tell": shipping, "released": true}); !got.Waits {
		t.Fatalf("%+v", got)
	}
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); got.Released || !got.Shown {
		t.Fatalf("customers would read on the page what nobody here has read: %+v", got)
	}
	do[Topic](w, "hideTopic", map[string]any{"topic": ship.ID})
	if got := do[Topic](w, "changeTopic", map[string]any{"topic": ship.ID, "tell": shipping + " Auch nach Basel."}); !got.Released {
		t.Fatalf("%+v", got)
	}
	do[any](w, "trustTopic", map[string]any{"topic": ship.ID})
	w.ctx = page
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); got.Alone {
		t.Fatal("a talk lets it answer alone")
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
	// Taken back by hand it is a "not yet": it does not ask right back.
	do[Topic](w, "askFirst", map[string]any{"topic": ship.ID})
	if got := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); got.Alone || got.InARow != 0 || got.Needed != gate.Longer {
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
	w.forget(x.Customer.ID)
	if l := do[Requests](w, "findRequests", map[string]any{"text": "Geheimnis"}); len(l.Requests) != 0 {
		t.Fatal(l)
	}
	n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM kit_change WHERE coalesce(before,'')||coalesce(after,'') LIKE '%Geheimnis%' OR coalesce(before,'')||coalesce(after,'') LIKE '%lena@%'`)
	if err != nil || n != 0 {
		t.Fatal("still in the log", n, err)
	}
}

// What is deleted by law is gone wherever it stood, and what is said of someone else stays.
func TestForgettingReachesTheTalks(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena.berger@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	a := w.only()
	w.ok(w.s.DB.Update(w.ctx, "customer", a.Customer.ID, store.Set{"name": "Lena Berger", "phone": "0171 2345678"}))
	turn := func(talk int64, role, text string) {
		w.Helper()
		raw, _ := json.Marshal(map[string]string{"text": text, "role": role})
		_, err := w.s.DB.Insert(w.ctx, "kit_turn", store.Set{"talk": talk, "role": role, "body": string(raw), "at": store.Now()})
		w.ok(err)
	}
	me := who.From(w.ctx).Sub
	talk, err := w.s.DB.Insert(w.ctx, "kit_talk", store.Set{"sub": me, "title": "Was will Lena Berger?", "ref": "", "at": store.Now(), "last_at": store.Now()})
	w.ok(err)
	turn(talk, "user", "Was will Lena Berger?")
	turn(talk, "assistant", "Sie fragt nach dem Versand, ihre Nummer ist 0171 2345678.")
	turn(talk, "user", "Und Lena Bergerhoff?")
	turn(talk, "assistant", "Von ihr ist nichts da.")
	w.forget(a.Customer.ID)
	left, err := store.All[string](w.ctx, w.s.DB, `SELECT body FROM kit_turn ORDER BY id`)
	w.ok(err)
	if len(left) != 2 || !strings.Contains(left[0], "Bergerhoff") {
		t.Fatal(left)
	}
	raw, err := os.ReadFile(w.s.DB.Path)
	w.ok(err)
	if bytes.Contains(raw, []byte("0171 2345678")) || bytes.Contains(raw, []byte("lena.berger@")) {
		t.Fatal("still on the disk")
	}

	// Two of the same name: nobody can tell whom it was about, so it goes, and what the other one wrote stays.
	w.mail("max@kunde.example", "Eins", "Passt das Licht an mein Rad?")
	w.mail("max2@kunde.example", "Zwei", "Habt ihr am Samstag offen?")
	_, _, err = w.s.DB.Exec(w.ctx, `UPDATE customer SET name='Max Kern' WHERE email LIKE 'max%'`)
	w.ok(err)
	turn(talk, "user", "Was will Max Kern?")
	id, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM customer WHERE email='max@kunde.example'`)
	w.ok(err)
	w.forget(id)
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM kit_turn WHERE body LIKE '%Max Kern%'`); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if l := do[Requests](w, "findRequests", map[string]any{"text": "Max Kern"}).Requests; len(l) != 1 || l[0].Subject != "Zwei" {
		t.Fatalf("%+v", l)
	}
}

// A file somebody gave only the agent is theirs until it goes along with something everyone sees.
func TestWhoseFileItIs(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	mine := w.file("Gehalt.txt", "nur für mich")
	f, err := w.s.Files.Get(w.ctx, mine)
	w.ok(err)
	colleague := who.With(w.ctx, who.Person{Sub: "sub-other", Name: "Paul", Via: who.Page, Lang: "de"})
	w.ok(w.s.mayFile(w.ctx, f))
	if err := w.s.mayFile(colleague, f); fault.Of(err).Status != 404 {
		t.Fatal(err)
	}
	for name, in := range map[string]any{"sendAnswer": Answer{Request: id, Text: "Hier.", Files: []int64{mine}}, "tellAgent": TellIn{Request: id, Text: "Schick das mit.", Files: []int64{mine}}, "readDocument": documentIn{File: mine}} {
		if _, err := op.Call[any](colleague, w.s.R, name, in); fault.Of(err).Status != 404 {
			t.Fatal(name, err)
		}
	}
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Anbei.", Files: []int64{mine}})
	w.ok(w.s.mayFile(colleague, f))
}

// report is what a mail server says about a mail of ours.
func (w *world) report(m Message, to, why string) {
	w.Helper()
	b := &mail.Returned{IDs: []string{m.MailID}, To: []string{}, Why: why, Raw: "550 no"}
	if to != "" {
		b.To = append(b.To, to)
	}
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, mail.Mail{ID: mail.NewID("d@kunde.example"), From: mail.Who{Address: "mailer-daemon@kunde.example"}, At: now(), Returned: b, Header: map[string][]string{}}, false))
	w.idle()
}

// out is the last answer, as the database has it.
func (w *world) out() Message {
	w.Helper()
	m, err := store.One[Message](w.ctx, w.s.DB, `SELECT * FROM message WHERE dir='out' ORDER BY id DESC LIMIT 1`)
	w.ok(err)
	return m
}

func (w *world) sent(request int64, text, to string) Message {
	w.Helper()
	do[Sent](w, "sendAnswer", Answer{Request: request, Text: text, To: to})
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	return w.out()
}

func TestAnAnswerThatComesBack(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@gmial.com", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	m := w.sent(id, "Ab 80 €.", "")
	w.report(m, "", "")
	if x := w.only(); x.Request.State != Waiting || w.out().State != "sent" {
		t.Fatalf("a late mail is no lost one: %+v", x.Request)
	}
	// The mailbox is full: it goes out again by itself, twice, and then a person hears of it.
	for i := range 3 {
		w.report(m, "lena@gmial.com", "full")
		x := w.only()
		if m = w.out(); m.State != "failed" || m.Back == nil || (m.Back.Again != "") != (i < 2) || (x.Request.State == Waiting) != (i < 2) {
			t.Fatalf("%d: %+v %+v", i, m, x.Request)
		}
		old := m.MailID
		if i < 2 {
			w.ok(w.s.again(w.ctx, sendJob{m.ID}))
			w.idle()
			if m = w.out(); m.State != "sent" || m.Back != nil || m.MailID == old {
				t.Fatalf("not sent again: %+v", m)
			}
		}
	}
	// There is no such address: a person hears why, and nothing leaves for it any more.
	m = w.sent(id, "Ab 80 €.", "")
	w.report(m, "lena@gmial.com", "gone")
	x := w.only()
	if x.Request.State != You || len(x.Cards) != 1 || x.Check == nil || x.Check.Back == nil || x.Check.Back.Meant != "lena@gmail.com" || x.Check.Holds[0].Code != "back" || !strings.Contains(x.Cards[0].Why, "lena@gmail.com") {
		t.Fatalf("%+v %+v %+v", x.Request, x.Cards, x.Check)
	}
	if _, err := op.Call[Sent](w.ctx, w.s.R, "sendAnswer", Answer{Request: id, Text: "Ab 80 €."}); err == nil {
		t.Fatal("it left for an address that does not exist")
	}
	// Whoever only puts the address right hears that one yes does both.
	if f := (aide{w}).refuses("with-the-answer", "changeAddress", addressIn{Customer: x.Customer.ID, Email: "lena@gmail.com"}); f.Op != "acceptProposal" {
		t.Fatalf("%+v", f)
	}
	w.sent(id, "Ab 80 €.", "lena@gmail.com")
	if x = w.only(); x.Customer.Email != "lena@gmail.com" || x.Request.State != Waiting || len(x.Cards) != 0 {
		t.Fatalf("%+v %+v", x.Customer, x.Request)
	}
}

func TestThePageAsksForTheRightAddress(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.s.Demo = false
	was := takesMail
	takesMail = func(_ context.Context, domain string) bool { return domain != "kunde.exmaple" }
	defer func() { takesMail = was }()
	for in, want := range map[string]Doubt{"lena@kunde.exmaple": {Dead: true}, "lena@gmial.com": {Meant: "lena@gmail.com"}} {
		if d := w.s.doubt(w.ctx, in, false); d == nil || *d != want {
			t.Errorf("%s: %+v", in, d)
		}
	}
	if d := w.s.doubt(w.ctx, "lena@kunde.example", false); d != nil {
		t.Errorf("%+v", d)
	}
	// Without a real ending it is no address, also in the example and whatever they say.
	w.s.Demo = true
	for in, meant := range map[string]string{"lena@gmail": "lena@gmail.com", "heinz@gmx.d": "heinz@gmx.de", "kowalski@web": "kowalski@web.de", "a@kunde.x1": ""} {
		if d := w.s.doubt(w.ctx, in, true); d == nil || *d != (Doubt{Meant: meant, Dead: true, Never: true}) {
			t.Errorf("%s: %+v", in, d)
		}
	}
	w.s.Demo = false
	w.s.Demo = true
	r, err := w.s.open(w.ctx, came{who: mail.Who{Name: "Lena", Address: "lena@kunde.exmaple"}, channel: ByPage, text: "Ab wann ist der Versand umsonst?", at: now()})
	w.ok(err)
	w.idle()
	w.report(w.sent(r.ID, "Ab 80 €.", ""), "lena@kunde.exmaple", "gone")
	see := func() Asked {
		r, err := w.s.request(w.ctx, r.ID)
		w.ok(err)
		a, err := w.s.asked(w.ctx, r)
		w.ok(err)
		return a
	}
	if a := see(); !a.Lost || a.State != "answered" || len(a.Turns) != 2 {
		t.Fatalf("the answer is gone from the page: %+v", a)
	}
	r, err = w.s.request(w.ctx, r.ID)
	w.ok(err)
	if w.s.elsewhere(w.ctx, r, "lena@kunde.exmaple") == nil {
		t.Fatal("the same address again")
	}
	w.ok(w.s.elsewhere(w.ctx, r, "lena@kunde.example"))
	w.idle()
	x := w.only()
	if a := see(); a.Lost || len(a.Turns) != 2 || x.Customer.Email != "lena@kunde.example" || x.Request.State != Waiting || len(x.Cards) != 0 || w.out().State != "sent" {
		t.Fatalf("%+v %+v %+v", a, x.Request, x.Cards)
	}
}

// A model that refused what was asked is asked again later, not every few minutes.
func TestItCatchesUp(t *testing.T) {
	w := start(t)
	url := w.s.AI.URL
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	w.s.AI.URL = url
	ship := w.topic("Versand", shipping, false)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		return "write", writeIn{Text: "Hallo Lena, ab 80 € ist er kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	for _, c := range []struct {
		ago   time.Duration
		cards int
	}{{10 * time.Minute, 0}, {21 * time.Minute, 1}} {
		_, _, err := w.s.DB.Exec(w.ctx, `DELETE FROM kit_job WHERE kind='work'`)
		w.ok(err)
		_, _, err = w.s.DB.Exec(w.ctx, `INSERT INTO kit_job (kind,key,payload,state,run_at,at) VALUES ('work',?,'{}','failed',?,?)`, itoa(id), store.Time(time.Now().Add(-c.ago)), store.Now())
		w.ok(err)
		w.ok(w.s.catchUp(w.ctx))
		w.idle()
		if x := w.only(); len(x.Cards) != c.cards {
			t.Fatalf("%s after it gave up: %d cards", c.ago, len(x.Cards))
		}
	}
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM kit_job WHERE state='failed'`); err != nil || n != 0 {
		t.Fatal("it goes on counting", n, err)
	}
}
