package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
)

// A yes confirms every word it is asked for: what is too long for a title stands below it, whole. And a card somebody has
// just asked for in the talk is the first they find on Today (S-104).
func TestWhatAYesConfirmsIsAllThere(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 22)
	w.think = func(q thought) (string, any, string) { return "answer", sorts(0), "" }
	w.mail("lena@kunde.example", "Unfall", "Beim Fahren brach der Lenker, ich bin gestürzt und verletzt.")
	say := "Am 25. und 26. Dezember haben wir geschlossen, am 29. und 30. Dezember normal offen (die Werkstatt am 29. nur bis 14 Uhr) und an Silvester, 31. Dezember, von 10 bis 13 Uhr. Am 1. und 2. Januar ist zu."
	a := aide{w}
	q := a.asks("sayHolidays", map[string]any{"say": say})
	if q.Title != "Weihnachten und Neujahr: Das sage ich Kunden" {
		t.Error(q.Title)
	}
	tells1(t, q.Text, say)
	q = a.asks("changeNotice", map[string]any{"text": say})
	if q.Title != "Kunden sagen, 25. Dezember bis 2. Januar" {
		t.Error(q.Title)
	}
	tells1(t, q.Text, say)

	var l Laid
	a.ok(a.run(desk.InTalk(a.as(), 7), "sayHolidays", map[string]any{"say": say}, &l))
	d := do[Today](w, "getToday", app.None{}).Decisions
	if len(d) < 2 || d[0].Card.ID != l.Proposal {
		t.Fatalf("%+v", d)
	}
}

// Who was told on the phone is noted and done with: nobody calls back and nothing is written (S-105). A note that says so
// does the same, and one that says what is still open does not.
func TestAnsweredOnTheSpot(t *testing.T) {
	w := start(t)
	w.on(2026, 10, 14)
	w.think = func(q thought) (string, any, string) { return "answer", sorts(0), "" }
	in := func(text string, more ...any) Request {
		m := map[string]any{"text": text, "name": "Frau Kern", "phone": "0341 77710"}
		for i := 0; i < len(more); i += 2 {
			m[more[i].(string)] = more[i+1]
		}
		return do[Request](w, "createRequest", m)
	}
	for _, r := range []Request{
		in("Wollte wissen, was eine Durchsicht kostet.", "settled", true),
		in("Fragte nach Öffnungszeiten und Preis der Durchsicht, erledigt, hab ihr beides gesagt"),
		in("Asked for the opening hours, told her everything."),
	} {
		if r.State != Done || r.AnsweredAt == "" || r.DoneAt == "" || r.WaitsSince != "" || r.DueAt != "" {
			t.Errorf("%+v", r)
		}
	}
	w.idle()
	w.on(2026, 10, 15)
	if d := do[Today](w, "getToday", app.None{}); len(d.Decisions) != 0 || d.Week.ByUs != 3 || d.Week.Phone != 3 || d.Days[12].ByUs != 3 {
		t.Errorf("%+v", d)
	}
	for _, text := range []string{
		"Fragt, ob ihre Reparatur erledigt ist.",
		"Die Reparatur ist noch nicht erledigt.",
		"Hab ihr gesagt, dass wir uns melden.",
		"Preis hab ich ihr schon gesagt. Tom soll wegen der Lieferzeit zurückrufen.",
		"Rahmen gebrochen, wir melden uns morgen, hab ihr alles gesagt.",
	} {
		if r := in(text); r.State == Done {
			t.Errorf("%s: %+v", text, r)
		}
	}
	if r := in("Schon beantwortet.", "due", day(now().In(w.s.Config.Zone))); r.State == Done || r.DueAt == "" {
		t.Errorf("%+v", r)
	}
}

// Whoever has somebody on the phone sees a sentence for each thing they ask, and where it is dangerous what to say before
// anything else (S-105). It stays on the card until somebody has spoken to them.
func TestTheSentencesForThePhone(t *testing.T) {
	w := start(t)
	w.on(2026, 10, 14)
	w.s.AI.URL = ""
	w.topic("Werkstatt", "Eine Durchsicht kostet 69 €. Einen Termin gibt es innerhalb von 10 Tagen.", false)
	w.topic("Öffnungszeiten", "Samstag haben wir von 10 bis 15 Uhr offen. Sonntag ist zu.", false)
	w.topic("Versand", shipping, false)
	l := do[FoundTopics](w, "findTopics", map[string]any{"text": "Was kostet eine Durchsicht und habt ihr am Samstag offen? Tom soll zurückrufen.", "limit": 3})
	if len(l.Topics) != 2 || l.Topics[0].Says != "Eine Durchsicht kostet 69 €." || l.Topics[1].Says != "Samstag haben wir von 10 bis 15 Uhr offen." || l.SayFirst != "" {
		t.Errorf("%+v", l)
	}
	text := "Der Akku qualmt. Was kostet eine Durchsicht?"
	if l = do[FoundTopics](w, "findTopics", map[string]any{"text": text}); len(l.Topics) != 1 {
		t.Errorf("%+v", l)
	}
	tells1(t, l.SayFirst, "nicht mehr benutzen", "112")
	if l = do[FoundTopics](w, "findTopics", map[string]any{"text": "Er sagt, er will sich umbringen."}); l.SayFirst == "" || strings.Contains(l.SayFirst, "benutzen") {
		t.Errorf("%+v", l)
	}
	r := do[Request](w, "createRequest", map[string]any{"text": text, "name": "Uwe Kern", "phone": "0341 77711"})
	d := do[Today](w, "getToday", app.None{}).Decisions
	if len(d) != 1 || !strings.Contains(d[0].Request.SayFirst, "nicht mehr benutzen") {
		t.Fatalf("%+v", d)
	}
	if n := do[CallNoted](w, "noteCall", map[string]any{"request": r.ID, "reached": true, "text": "Akku liegt draußen, er bringt ihn morgen."}); n.SayFirst != "" {
		t.Errorf("%+v", n)
	}
}

// What somebody says about an answer changes that answer: whoever writes it anew has it before them, so the apology and
// what was offered stay. A text of their own goes before it.
func TestARewriteHasTheAnswerBeforeIt(t *testing.T) {
	w := start(t)
	w.on(2026, 10, 14)
	text, read := "Hallo Lena,\n\ndas tut mir leid. Wir holen das Rad ab.", ""
	w.think = func(q thought) (string, any, string) {
		if q.what == "write" {
			read = q.text
			return "write", writeIn{Text: text}, ""
		}
		return "answer", sorts(0), ""
	}
	w.mail("lena@kunde.example", "Falsches Rad", "Ihr habt mir das falsche Rad geschickt.")
	id := w.only().Request.ID
	if strings.Contains(read, "lies ready") {
		t.Error(read)
	}
	tell := func(more map[string]any) {
		more["request"], more["text"] = id, "Sag noch, dass Tom am Donnerstag kommt."
		do[any](w, "tellAgent", more)
		w.idle()
	}
	tell(map[string]any{})
	tells1(t, read, "Your answer that lies ready", "das tut mir leid. Wir holen das Rad ab.", "word for word")
	tell(map[string]any{"draft": "Hallo Lena, wir kommen."})
	if tells1(t, read, "Their own draft"); strings.Contains(read, "lies ready") {
		t.Error(read)
	}
}

// What is still to be done goes to whoever takes the request, and what is put off comes back when somebody is here.
func TestATaskGoesToSomebodyAndToADay(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 24)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		if q.what == "write" {
			return "write", writeIn{Text: "Hallo Lena, der Versand kostet 4,90 €.", Topics: []int64{ship.ID}, Besides: "Das Etikett schicken."}, ""
		}
		return "answer", sorts(ship.ID), ""
	}
	if _, _, err := w.s.DB.Exec(w.ctx, `INSERT INTO kit_person (sub, name) VALUES ('tom', 'Tom Brandt') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	w.mail("lena@kunde.example", "Versand", "Was kostet der Versand?")
	x := w.only()
	if x.Next != "2026-12-28" {
		t.Error(x.Next)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	do[Request](w, "changeRequest", map[string]any{"request": x.Request.ID, "owner": "tom", "word": "Du hast den Drucker."})
	if x = w.only(); len(x.Cards) != 1 || x.Cards[0].Kind != "todo" || x.Cards[0].For != "tom" {
		t.Fatalf("%+v", x.Cards)
	}
	do[any](w, "changeNotice", map[string]any{"text": "Wir haben am 28. und 29. Dezember geschlossen.", "ends": "2026-12-29"})
	if d := do[Today](w, "getToday", app.None{}); d.Next != "2026-12-30" {
		t.Error(d.Next)
	}
}

// What an assistant reads out is all there: which answer was marked as wrong, and the sentences a topic asks a yes for (A6).
func TestWhatAnAssistantReadsOut(t *testing.T) {
	w := start(t)
	w.on(2026, 10, 14)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo,\n\nder Versand kostet 4,90 €.", Topics: []int64{ship.ID}}, ""
		case "learn":
			return "answer", kept{}, ""
		}
		return "answer", Doubts{}, ""
	}
	for _, from := range []string{"lena@kunde.example", "paul@kunde.example"} {
		w.mail(from, "Versand", "Was kostet der Versand?")
		w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	}
	do[Request](w, "judgeAnswer", map[string]any{"message": w.out().ID, "right": false, "say": "Er kostet 5,90 €."})
	var day struct {
		Lately []struct {
			Request int64 `json:"request"`
			Wrong   bool  `json:"wrong"`
		} `json:"lately"`
	}
	aide{w}.do("getToday", app.None{}, &day)
	if l := day.Lately; len(l) != 2 || !l[0].Wrong || l[1].Wrong {
		t.Errorf("%+v", l)
	}
	do[Topic](w, "changeTopic", map[string]any{"title": "Probefahrt", "tell": "Eine Probefahrt ist kostenlos. Bitte einen Ausweis mitbringen.", "released": false})
	raw, err := json.Marshal(do[any](w, "listWaiting", map[string]any{}))
	w.ok(err)
	tells1(t, string(raw), "Stimmt, was in „Probefahrt“ steht?", "Darin steht: „Eine Probefahrt ist kostenlos. Bitte einen Ausweis mitbringen.“")
}
