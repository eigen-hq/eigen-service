package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

type waits struct {
	Tasks []struct {
		UID      string `json:"uid"`
		Title    string `json:"title"`
		Priority int    `json:"priority"`
		Links    map[string]struct {
			Href string `json:"href"`
		} `json:"links"`
		Actions []app.Action `json:"cell.internal:actions"`
	} `json:"tasks"`
}

// unread is a request whose answer waits for a person.
func unread(t *testing.T) (*world, Whole) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo Lena, der Versand kostet 4,90 €.", Topics: []int64{ship.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("lena@kunde.example", "Versand", "Was kostet der Versand?")
	return w, w.only()
}

// What waits stands in the one place for all apps: letters open here, and nobody is told twice.
func TestWhatWaits(t *testing.T) {
	w, x := unread(t)
	ask := func() (l waits) {
		raw, err := json.Marshal(do[any](w, "listWaiting", map[string]any{}))
		w.ok(err)
		w.ok(json.Unmarshal(raw, &l))
		return l
	}
	l := ask().Tasks
	if len(l) != 1 || l[0].Title != "An Lena Vogt schreiben: der Versand kostet 4,90 €." || l[0].Priority == 1 || len(l[0].Actions) != 0 || !strings.HasSuffix(l[0].Links["open"].Href, "/to/"+l[0].UID) {
		t.Fatalf("%+v", l)
	}
	// Nothing is written for it: the request itself waits.
	w.ok(w.s.Desk.Drop(w.ctx, ref(x.Request.ID), ""))
	if l = ask().Tasks; len(l) != 1 || l[0].UID != ref(x.Request.ID) {
		t.Fatalf("%+v", l)
	}
	// A mailbox that cannot be read is worth a word, once it is more than a hiccup.
	fail := func(since time.Duration) {
		_, _, err := w.s.DB.Exec(w.ctx, `INSERT OR REPLACE INTO x_box (box,read_at,fault) VALUES (?,?,'{"error":"weg"}')`, w.box.ID, store.Time(time.Now().Add(-since)))
		w.ok(err)
	}
	w.ok(w.s.DB.Update(w.ctx, "box", w.box.ID, store.Set{"at": store.Time(time.Now().AddDate(0, -1, 0))}))
	if fail(time.Minute); len(ask().Tasks) != 1 {
		t.Fatal("told of a hiccup")
	}
	if fail(time.Hour); ask().Tasks[0].UID != "box/"+itoa(w.box.ID) || ask().Tasks[0].Priority != 1 {
		t.Fatalf("%+v", ask())
	}
}

// Agreed for tomorrow it leaves tomorrow, unless someone takes it back or the customer writes again.
func TestAnAnswerForLater(t *testing.T) {
	w, x := unread(t)
	at := store.Time(time.Now().Add(10 * time.Hour))
	yes := func() Whole {
		do[any](w, "acceptProposal", map[string]any{"id": w.only().Cards[0].ID, "at": at})
		return w.only()
	}
	y := yes()
	d := do[Today](w, "getToday", map[string]any{})
	if len(y.Messages) != 1 || y.Cards[0].State != "timed" || len(d.Decisions) != 0 || len(d.Leaving) != 1 || d.Leaving[0].Card != x.Cards[0].ID || d.Leaving[0].At != at || d.Waiting != 1 {
		t.Fatalf("%+v\n%+v", y.Cards, d)
	}
	w.ok(w.s.catchUp(w.ctx))
	w.idle()
	if len(w.only().Cards) != 1 {
		t.Fatal("prepared once more")
	}
	do[any](w, "postponeProposal", map[string]any{"id": x.Cards[0].ID, "until": store.Now()})
	if d = do[Today](w, "getToday", map[string]any{}); len(d.Decisions) != 1 || len(d.Leaving) != 0 {
		t.Fatalf("%+v", d)
	}
	yes()
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE proposal SET until=?`, store.Now())
	w.ok(err)
	w.ok(w.s.Desk.Wake(w.ctx))
	if y = w.only(); len(y.Messages) != 2 || y.Messages[1].State != "leaving" || y.Messages[1].ByName != "Jana Lindner" || y.Request.State != Waiting {
		t.Fatalf("%+v", y)
	}
}

// Someone is on holiday: a colleague opens their request and sends the answer.
func TestAColleagueStepsIn(t *testing.T) {
	w, x := unread(t)
	do[Request](w, "changeRequest", map[string]any{"request": x.Request.ID, "owner": "me"})
	w.ctx = who.With(w.ctx, who.Person{Sub: "tom", Name: "Tom Brandt", Via: who.Page, Lang: "de"})
	if d := do[Today](w, "getToday", map[string]any{}); len(d.Decisions) != 0 {
		t.Fatal("it is Jana's")
	}
	do[any](w, "acceptProposal", map[string]any{"id": w.only().Cards[0].ID})
	if y := w.only(); len(y.Messages) != 2 || y.Messages[1].ByName != "Tom Brandt" {
		t.Fatalf("%+v", y)
	}
}

// Handed to a colleague with a word: they read it on the card. The agent does nothing because of it, and it
// proves nothing in an answer.
func TestAWordToAColleague(t *testing.T) {
	w, x := unread(t)
	w.think = func(thought) (string, any, string) { t.Error("nobody asked the agent"); return "answer", Doubts{}, "" }
	w.ok(w.s.DB.Do(w.ctx, func(ctx context.Context, _ *store.Tx) error {
		_, _, err := w.s.DB.Exec(ctx, `INSERT INTO kit_person (sub, name) VALUES ('tom', 'Tom Brandt') ON CONFLICT DO NOTHING`)
		return err
	}))
	r := do[Request](w, "changeRequest", map[string]any{"request": x.Request.ID, "owner": "tom", "word": " Schau bitte, ob L noch da ist, sonst 180 €. "})
	w.idle()
	if r.State != You || len(w.only().Cards) != 1 || w.only().Cards[0].ID != x.Cards[0].ID {
		t.Fatalf("%+v", w.only())
	}
	w.ctx = who.With(w.ctx, who.Person{Sub: "tom", Name: "Tom Brandt", Via: who.Page, Lang: "de"})
	d := do[Today](w, "getToday", map[string]any{}).Decisions
	if len(d) != 1 || d[0].Handed == nil || *d[0].Handed != (Handed{"Jana Lindner", "Schau bitte, ob L noch da ist, sonst 180 €."}) {
		t.Fatalf("%+v", d)
	}
	ms, err := w.s.messages(w.ctx, r.ID)
	w.ok(err)
	if s := w.s.talkOf(ms, true); strings.Contains(s, "180") {
		t.Fatalf("the agent reads it: %s", s)
	}
	if c := do[Checked](w, "checkAnswer", map[string]any{"request": r.ID, "text": "Er kostet 180 €."}); len(c.Facts) != 1 || c.Facts[0].State != proof.Open {
		t.Fatalf("%+v", c.Facts)
	}
}

// Put off until tomorrow, the answer stays where the conversation is, and says when it comes back.
func TestPutOff(t *testing.T) {
	w, x := unread(t)
	until := store.Time(time.Now().Add(20 * time.Hour))
	do[any](w, "postponeProposal", map[string]any{"id": x.Cards[0].ID, "until": until})
	y := w.only()
	if y.Request.Later != until || len(y.Cards) != 1 || y.Cards[0].State != "later" || y.Check == nil {
		t.Fatalf("%+v", y)
	}
	if d := do[Today](w, "getToday", map[string]any{}); len(d.Decisions) != 0 {
		t.Fatalf("%+v", d.Decisions)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	if y = w.only(); y.Request.Later != "" || y.Request.State != Waiting {
		t.Fatalf("%+v", y.Request)
	}
}

// An assistant lays something ready and hears what the person will see: where it goes, what stands nowhere,
// and that nothing it wrote down is confirmed yet.
func TestAnAssistantHearsTheTruth(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ship := w.topic("Versand", shipping, false)
	w.mail("lena@kunde.example", "Akku", "Der Akku brennt! Was kostet der Versand zurück?")
	id := w.only().Request.ID
	as := who.As(w.ctx, who.Assistant)
	call := func(name string, in any, out any) error {
		w.Helper()
		raw, err := json.Marshal(in)
		w.ok(err)
		x, err := w.s.R.Run(as, name, raw)
		if err != nil {
			return err
		}
		raw, err = json.Marshal(x)
		w.ok(err)
		return json.Unmarshal(raw, out)
	}
	var l Laid
	w.ok(call("sendAnswer", map[string]any{"request": id, "text": "Hallo Lena, der Versand kostet 7,77 €.", "why": "Sie hat gefragt."}, &l))
	if !l.Waits || l.To != "lena@kunde.example" || len(l.Nowhere) != 1 || l.Nowhere[0] != "7,77 €" || len(l.Holds) == 0 || l.Holds[0].Code != string(gate.Danger) {
		t.Fatalf("%+v", l)
	}
	x := w.only()
	if len(x.Cards) != 1 || x.Cards[0].Rank < pressing || !strings.Contains(x.Cards[0].Why, "Hier könnte jemand") || !strings.HasSuffix(x.Cards[0].Why, "Sie hat gefragt.") {
		t.Fatalf("%+v", x.Cards)
	}
	var kept Topic
	w.ok(call("changeTopic", map[string]any{"title": "Garantie", "tell": "Zwei Jahre."}, &kept))
	if kept.Released || !strings.HasSuffix(kept.Next, "/to/topic/"+itoa(kept.ID)) {
		t.Fatalf("%+v", kept)
	}
	var c desk.Waiting
	w.ok(call("trustTopic", map[string]any{"topic": kept.ID}, &c))
	if p := do[desk.Proposal](w, "getProposal", map[string]any{"id": c.Proposal}); !strings.Contains(p.Why, "dass das stimmt") || !strings.Contains(p.Title, "Seite für Kunden") {
		t.Fatalf("%+v", p)
	}
	do[Topic](w, "trustTopic", map[string]any{"topic": ship.ID})
	if err := call("trustTopic", map[string]any{"topic": ship.ID}, &c); fault.Of(err).Code != "already-alone" {
		t.Fatal(err)
	}
	// What nobody has confirmed waits where all that waits stands.
	var all waits
	raw, _ := json.Marshal(do[any](w, "listWaiting", map[string]any{}))
	w.ok(json.Unmarshal(raw, &all))
	there := false
	for _, x := range all.Tasks {
		there = there || x.UID == topicRef(kept.ID)
	}
	if !there {
		t.Fatalf("%+v", all)
	}
}

// Whoever is asked for a yes in their own assistant reads there what goes out and what is wrong with it, and
// is not asked for what cannot work.
func TestAYesElsewhere(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ship := w.topic("Versandkosten", shipping, false)
	w.topic("Versand ins Ausland", "In die Schweiz 9,90 €.", false)
	w.mail("lena@kunde.example", "Akku", "Was kostet der Versand zurück?")
	id := w.only().Request.ID
	as := who.As(w.ctx, who.Assistant)
	run := func(ctx context.Context, name string, in map[string]any) (any, error) {
		w.Helper()
		raw, err := json.Marshal(in)
		w.ok(err)
		return w.s.R.Run(ctx, name, raw)
	}
	asked := func(name string, in map[string]any) (q op.Question, err error) {
		w.Helper()
		if _, err = run(op.Asking(as, "", false), name, in); !errors.As(err, &q) {
			return q, err
		}
		return q, nil
	}
	refused := func(code, name string, in map[string]any) {
		w.Helper()
		if _, err := asked(name, in); fault.Of(err).Code != code {
			w.Fatalf("%s: %v", name, err)
		}
	}
	// Things go by their names.
	mail := map[string]any{"request": "lena@kunde.example", "text": "Hallo Lena, der Versand kostet 7,77 €."}
	q, err := asked("sendAnswer", mail)
	w.ok(err)
	if q.Title != "An Lena Vogt schreiben: der Versand kostet 7,77 €. („7,77 €“ steht nirgends)" || !strings.Contains(q.Text, "der Versand kostet 7,77 €.") || !strings.Contains(q.Text, "„7,77 €“ steht hier nirgends.") {
		t.Fatalf("%+v", q)
	}
	q, err = asked("trustTopic", map[string]any{"topic": "versandkosten"})
	w.ok(err)
	if !strings.Contains(q.Title, "„Versandkosten“") {
		t.Fatalf("%+v", q)
	}
	refused("which-topic", "askFirst", map[string]any{"topic": "Versand"})
	refused("no-such-topic", "askFirst", map[string]any{"topic": "Garantie"})
	refused("nothing-open", "tellAgent", map[string]any{"request": "Max", "text": "Ja."})
	do[Topic](w, "trustTopic", map[string]any{"topic": ship.ID})
	refused("already-alone", "trustTopic", map[string]any{"topic": ship.ID})
	refused("input", "changeNotice", map[string]any{"text": "Wir haben zu.", "starts": "2026-01-05", "ends": "2026-01-02"})
	refused("input", "sendWord", map[string]any{"request": id, "text": " "})
	refused("input", "askOutside", map[string]any{"request": id, "to": "lena@kunde.example", "text": "Wo ist es?"})
	// With their yes to these words it leaves, and to no others.
	q, err = asked("sendAnswer", mail)
	w.ok(err)
	mail["text"] = "Hallo Lena, der Versand kostet 8,88 €."
	if _, err := run(op.Asking(as, q.State(), false), "sendAnswer", mail); !errors.As(err, &q) || !strings.Contains(q.Text, "8,88") {
		t.Fatal(err)
	}
	_, err = run(op.Asking(as, q.State(), false), "sendAnswer", mail)
	w.ok(err)
	refused("one-leaves", "sendAnswer", mail)
}
