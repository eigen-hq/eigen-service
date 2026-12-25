package service

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

func TestWeWriteFirst(t *testing.T) {
	w := start(t)
	heard := ""
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "write":
			heard = q.text
			if strings.Contains(q.text, "bis 18 Uhr") {
				return "write", beginIn{Subject: "Dein Rad ist fertig", writeIn: writeIn{Text: "Hallo Mara,\n\ndein Rad ist fertig. Du kannst es bis 18 Uhr abholen."}}, ""
			}
			return "write", writeIn{Text: "Hallo Mara,\n\njoa, morgen geht es auch."}, ""
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Fragt, ob es morgen auch geht", Lang: "de"}, ""
		}
		t.Errorf("no %s expected", q.what)
		return "", nil, "?"
	}
	for _, in := range []BeginIn{{Say: "Rad ist fertig"}, {Say: "Rad ist fertig", Email: "mara(at)kunde"}, {Email: "mara@kunde.example"}} {
		if _, err := op.Call[Request](w.ctx, w.s.R, "writeFirst", in); fault.Of(err).Status != 400 {
			t.Errorf("%+v: %v", in, err)
		}
	}
	do[Request](w, "writeFirst", BeginIn{Name: "Mara Klein", Email: "Mara@kunde.example", Say: "Rad ist fertig, abholen geht heute bis 18 Uhr"})
	w.idle()
	x := w.only()
	if x.Request.State != You || x.Request.WaitsSince != "" || x.Request.Subject != "Dein Rad ist fertig" || len(x.Cards) != 1 || !x.Check.First || x.Check.Holds[0].Code != "ours" {
		t.Fatalf("%+v, cards %+v, check %+v", x.Request, x.Cards, x.Check)
	}
	if !strings.Contains(heard, "nobody has asked us anything") || !strings.Contains(heard, "abholen geht heute bis 18 Uhr") {
		t.Errorf("it heard: %s", heard)
	}
	if len(x.Check.Facts) == 0 || !x.Check.Facts[0].Holds() {
		t.Errorf("what the colleague said is where it stands: %+v", x.Check.Facts)
	}
	day := do[Today](w, "getToday", nil)
	if day.Waiting != 0 || day.Day.Came != 0 || len(day.Decisions) != 1 || !strings.HasPrefix(day.Decisions[0].Tells, "Rad ist fertig") {
		t.Errorf("nobody waits, and one thing to decide: %+v", day)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "changes": map[string]any{"subject": "Dein Rad steht\nbereit"}})
	x = w.only()
	out := x.Messages[len(x.Messages)-1]
	if out.Subject != "Dein Rad steht bereit [#1001]" || x.Request.Gist != "Dein Rad steht bereit" || x.Request.State != Waiting {
		t.Fatalf("%q, %+v", out.Subject, x.Request)
	}
	// Taken back it keeps its subject, and still nobody waits.
	do[Request](w, "recallAnswer", map[string]any{"message": out.ID})
	if x = w.only(); !strings.Contains(string(x.Cards[0].Input), "Dein Rad steht bereit") || x.Request.WaitsSince != "" || !x.Check.First {
		t.Fatalf("after recall: %+v", x)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	x = w.only()
	w.ok(w.s.deliver(w.ctx, sendJob{x.Messages[len(x.Messages)-1].ID}))

	if m := x.Messages[len(x.Messages)-1]; opens(x.Request, []Message{m}) || !opens(x.Request, []Message{{Dir: "out", State: "failed"}}) {
		t.Error("it begins with the first mail that arrives")
	}

	// They answer, and it goes on like any other request.
	w.mail("mara@kunde.example", "Re: Dein Rad steht bereit [#1001]", "Super, geht es morgen auch?")
	x = w.only()
	if x.Request.State != You || x.Request.WaitsSince == "" || len(x.Cards) != 1 || x.Check.First || strings.Contains(heard, "nobody has asked us anything") {
		t.Fatalf("their answer: %+v, check %+v", x.Request, x.Check)
	}
	found := do[struct {
		Customers []Known `json:"customers"`
	}](w, "findCustomers", map[string]any{"text": "klein"}).Customers
	if len(found) != 1 || found[0].Email != "mara@kunde.example" || found[0].Open != 1001 {
		t.Errorf("found %+v", found)
	}

	// Said in a talk, an AI wrote it down: that stands there, too.
	talk := who.With(w.ctx, who.Person{Sub: "jana", Name: "Jana Lindner", Via: who.Chat, Lang: "de"})
	r, err := op.Call[Request](talk, w.s.R, "writeFirst", BeginIn{Customer: found[0].ID, Say: "Sie kann bis 18 Uhr kommen"})
	w.ok(err)
	w.idle()
	x = do[Whole](w, "getRequest", map[string]any{"request": r.ID})
	if x.Messages[0].Via != relayed || len(x.Check.Holds) < 2 {
		t.Errorf("%+v, %+v", x.Messages[0], x.Check.Holds)
	}
}
