package service

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// S-96: whoever wants to be gone hears it from us, in our tone, and only what is true.
func TestTheyHearItBeforeTheyGo(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	do[any](w, "changeHouse", map[string]any{"voice": "Wir duzen."})
	w.mail("rosa@kunde.example", "Bestellung 48213", "Meine Bestellung ist da, danke. Bis wann ist die Durchsicht dran?")
	w.mail("rosa@kunde.example", "Meine Daten", "Bitte löscht alles, was ihr über mich gespeichert habt.")
	rosa := do[Requests](w, "findRequests", map[string]any{"text": "rosa@kunde.example"}).Requests[0].Customer
	p := do[Parting](w, "partingWords", map[string]any{"customer": rosa})
	if !p.Asked || p.To != "rosa@kunde.example" || !strings.Contains(p.Text, "du hast uns gebeten") || !strings.Contains(p.Text, "Rechnungen zu deinen Käufen heben wir weiter auf") || strings.Contains(p.Text, "Mehr hatten wir") {
		t.Fatalf("%+v", p)
	}
	look := do[app.Forgetting](w, "lookAtForgetting", whose(rosa))
	if s := strings.Join(look.First, "\n"); look.Letter != nil || len(look.Stays) != 1 || !strings.Contains(s, "wartet noch auf eine Antwort: „Meine Bestellung ist da") || strings.Contains(s, "nur eingetippt") {
		t.Fatalf("%+v", look)
	}
	// An assistant gets no page with the answer below it: it hears that nobody was told.
	if l, err := op.Call[app.Forgetting](who.As(w.ctx, who.Assistant), w.s.R, "lookAtForgetting", whose(rosa)); err != nil || !strings.Contains(l.First[0], "weiß noch nichts davon") {
		t.Fatalf("%v %+v", err, l.First)
	}
	m := do[Sent](w, "sendAnswer", map[string]any{"request": p.Request, "text": p.Text})
	if p = do[Parting](w, "partingWords", map[string]any{"customer": rosa}); p.Text != "" || p.Asked || m.Message == 0 {
		t.Fatalf("told twice: %+v", p)
	}
	w.forget(rosa)
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message`); err != nil || n != 0 {
		t.Fatal(n, err)
	}

	// Somebody who never bought anything hears nothing of invoices, and formally where the house writes so.
	do[any](w, "changeHouse", map[string]any{"voice": "Freundlich, wir siezen."})
	w.mail("ole@kunde.example", "Frage", "Habt ihr am Samstag offen?")
	ole := do[Requests](w, "findRequests", map[string]any{"text": "ole@kunde.example"}).Requests[0].Customer
	if p = do[Parting](w, "partingWords", map[string]any{"customer": ole}); p.Asked || strings.Contains(p.Text, "Rechnung") || !strings.Contains(p.Text, "über Sie") {
		t.Fatalf("%+v", p)
	}
}

// S-94, S-95: what an answer promises is said on its card, and what the company always wants to see never leaves
// alone, however sure everything in it is.
func TestWhatItNeverDoesAlone(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	text, vows := "Hallo Lena, ab 80 € ist der Versand kostenlos.", []string(nil)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: text, Topics: []int64{ship.ID}, Vows: vows}, ""
		case "second-look":
			return "answer", Doubts{Statements: []string{}}, ""
		}
		return "", nil, "?"
	}
	last := func() Whole {
		return do[Whole](w, "getRequest", map[string]any{"request": do[Requests](w, "findRequests", map[string]any{}).Requests[0].ID})
	}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	if x := last(); len(x.Messages) != 2 {
		t.Fatalf("it does not leave alone: %+v", x.Check)
	}

	text, vows = "Hallo Lena, ab 80 € ist der Versand\nkostenlos. Wir bringen dir\ndas Paket selbst vorbei.", []string{"Wir bringen dir das Paket selbst vorbei", "Ab 80 € ist er kostenlos", "Und noch ein Rabatt", "gern"}
	w.mail("mia@kunde.example", "Paket", "Kommt mein Paket noch, und was kostet der Versand?")
	x := last()
	if len(x.Messages) != 1 || x.Check == nil || len(x.Check.Vows) != 1 || x.Check.Vows[0] != "Wir bringen dir\ndas Paket selbst vorbei" || !strings.Contains(x.Check.Holds[0].Says, "vorbei") {
		t.Fatalf("%+v", x.Check)
	}

	// Own words: in what they ask or in what we write, inside longer words, too.
	text, vows = "Hallo Lena, ab 80 € ist der Versand kostenlos.", nil
	if h := do[House](w, "changeHouse", map[string]any{"never": []string{"Rabatt", " rabatt", "Leihrad"}}); len(h.Never) != 2 || len(h.Always) < 4 {
		t.Fatalf("%+v", h)
	}
	w.mail("ida@kunde.example", "Versand", "Was kostet der Versand, und gibt es Mengenrabatte?")
	if x = last(); len(x.Messages) != 1 || x.Check == nil || x.Check.Holds[0].Code != "own" || !strings.Contains(x.Check.Holds[0].Says, "Rabatt") {
		t.Fatalf("%+v", x.Check)
	}
	if _, err := op.Call[House](w.ctx, w.s.R, "changeHouse", map[string]any{"never": []string{"ab"}}); err == nil {
		t.Fatal("a word of two letters stands in everything")
	}
}

// The page never opens without saying whose it is, and trusting a topic changes that one thing.
func TestOneSwitchChangesOneThing(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.ok(w.s.DB.SetSetting(w.ctx, "company", ""))
	if _, err := op.Call[House](w.ctx, w.s.R, "changeHouse", map[string]any{"page": true}); fault.Of(err).Code != "no-name" {
		t.Fatal(err)
	}
	if h := do[House](w, "changeHouse", map[string]any{"page": true, "name": "Blumen Ida"}); !h.Page || h.Name != "Blumen Ida" {
		t.Fatalf("%+v", h)
	}
	x := w.topic("Versand", shipping, false)
	if a := do[Topic](w, "trustTopic", map[string]any{"topic": x.ID}); !a.Alone || a.Shown {
		t.Fatalf("%+v", a)
	}
	do[any](w, "showTopic", map[string]any{"topic": x.ID})
	if a := do[Topic](w, "askFirst", map[string]any{"topic": x.ID}); a.Alone || !a.Shown {
		t.Fatalf("%+v", a)
	}
}

// A topic is found by any word in it, with the sentence that has it.
func TestATopicIsFoundByItsWords(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.topic("Versand", shipping, false)
	do[Topic](w, "changeTopic", map[string]any{"title": "Werkstatt", "covers": "Reparatur und Wartung", "tell": "Wir reparieren jedes Rad. Eine Durchsicht kostet 69 €. Bring dein Rad ohne Termin.", "how": "Leihräder gibt es nur für Stammkunden."})
	for q, want := range map[string]string{"durchsicht": "Eine Durchsicht kostet 69 €.", "Was kostet eine Durchsicht?": "Eine Durchsicht kostet 69 €.", "leihräder": "Leihräder gibt es nur für Stammkunden."} {
		l := do[FoundTopics](w, "findTopics", map[string]any{"text": q}).Topics
		if len(l) != 1 || l[0].Title != "Werkstatt" || l[0].Says != want || l[0].Internal != (q == "leihräder") {
			t.Errorf("%s: %+v", q, l)
		}
	}
	if l := do[FoundTopics](w, "findTopics", map[string]any{"text": "Ruderboot"}).Topics; len(l) != 0 {
		t.Errorf("%+v", l)
	}
}
