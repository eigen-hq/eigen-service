package service

import (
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
