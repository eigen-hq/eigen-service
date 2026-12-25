package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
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
	if len(l) != 1 || !strings.Contains(l[0].Title, x.Request.Gist) || l[0].Priority == 1 || len(l[0].Actions) != 0 || !strings.HasSuffix(l[0].Links["open"].Href, "/to/"+l[0].UID) {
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
