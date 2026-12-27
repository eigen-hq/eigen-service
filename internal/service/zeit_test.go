package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// on lives through a day of our choice, from ten in the morning.
func (w *world) on(y int, m time.Month, d int) {
	ahead := time.Until(time.Date(y, m, d, 10, 0, 0, 0, w.s.Config.Zone))
	now = func() time.Time { return time.Now().Add(ahead) }
	w.Cleanup(func() { now = time.Now })
}

// came is a mail that comes on that day.
func (w *world) came(from, subject, text string) int64 {
	w.Helper()
	w.ok(w.s.mailCame(who.With(w.ctx, who.App(who.Rule, "de")), w.box, mail.Mail{ID: mail.NewID("x@kunde.example"), From: mail.Who{Name: "Lena Vogt", Address: from}, To: []mail.Who{{Address: w.box.Address}}, At: now(), Subject: subject, Text: text, Header: map[string][]string{}}, false))
	w.idle()
	id, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM request`)
	w.ok(err)
	return id
}

func (w *world) cards(kind string) []desk.Proposal {
	w.Helper()
	l, err := store.All[desk.Proposal](w.ctx, w.s.DB, `SELECT * FROM proposal WHERE kind=? AND state='open' ORDER BY id`, kind)
	w.ok(err)
	return l
}

func reasons(k Checked, code string) (out []string) {
	for _, h := range k.Holds {
		if h.Code == code {
			out = append(out, h.Says)
		}
	}
	return out
}

const hours = "Wir haben Dienstag bis Freitag von 9 bis 18 Uhr und Samstag von 10 bis 15 Uhr geöffnet."

// Nobody told it whether we are open on 26 December, so it does not say so by itself (S-80).
func TestAPublicHolidayNobodySpokeOf(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 22) // a Tuesday
	w.s.AI.URL = ""
	w.topic("Öffnungszeiten", hours, true)
	named := w.came("lena@kunde.example", "Offen?", "Habt ihr am 26. Dezember offen?")
	other := w.came("tom@kunde.example", "Schlauch", "Ich wollte am Samstag mein Rad flicken, was kostet ein Schlauch?")
	asks := func(request int64, text string) []string {
		return reasons(do[Checked](w, "checkAnswer", Answer{Request: request, Text: text}), "free")
	}
	const saturday = "Samstag ist der 26. Dezember, ein Feiertag. Habt ihr da offen?"
	for text, want := range map[string]string{
		"Hallo Lena, ja, am Samstag haben wir von 10 bis 15 Uhr offen.":     saturday,
		"Hallo Lena, komm gern am 26. Dezember vorbei.":                     saturday,
		"Hallo Lena, ja, von 10 bis 15 Uhr.":                                saturday, // she named the day
		"Hallo Lena, dein Rad ist bis Freitag fertig.":                      "Freitag ist der 25. Dezember, ein Feiertag. Habt ihr da offen?",
		"Hallo Lena, morgen haben wir von 9 bis 18 Uhr offen.":              "",
		"Hallo Lena, Freitag passt gut, das dauert bis zu 45 Minuten.":      "Freitag ist der 25. Dezember, ein Feiertag. Habt ihr da offen?",
		"Hallo Lena, am 26. Dezember haben wir geschlossen.":                "Samstag ist der 26. Dezember, ein Feiertag. Habt ihr da zu?",
		"Hallo Lena, wir haben Dienstag bis Freitag von 9 bis 18 Uhr offen": saturday, // the plan says nothing of it either
	} {
		if got := strings.Join(asks(named, text), " "); got != want {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
	if l := asks(other, "Hallo Tom, ein Schlauch kostet 8 €."); len(l) != 0 {
		t.Errorf("he only mentioned the day: %v", l)
	}
	k := do[Checked](w, "checkAnswer", Answer{Request: named, Text: "Hallo Lena, ja, am Samstag haben wir von 10 bis 15 Uhr offen."})
	if !slices.ContainsFunc(k.Facts, func(f proof.Fact) bool { return f.Text == "Samstag" && f.Off == proof.Free && f.Quote == saturday }) {
		t.Errorf("the day is marked: %+v", k.Facts)
	}

	// The team is asked once, before it hurts, with what most would say ready.
	w.ok(w.s.askHolidays(w.ctx))
	w.ok(w.s.askHolidays(w.ctx))
	l := w.cards("holidays")
	d := do[Today](w, "getToday", app.None{})
	at := slices.IndexFunc(d.Decisions, func(d Decision) bool { return d.Card.Kind == "holidays" })
	if len(l) != 1 || at < 0 || d.Decisions[at].Card.Title != "Weihnachten und Neujahr: Wann seid ihr da?" || d.Decisions[at].Holiday.Shut != "Am 25. und 26. Dezember und am 1. Januar haben wir geschlossen." {
		t.Fatalf("%+v %+v", l, d.Decisions)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].ID})
	ns := do[Notices](w, "listNotices", app.None{}).Notices
	if len(ns) != 1 || ns[0].Starts != "2026-12-25" || ns[0].Ends != "2027-01-01" {
		t.Fatalf("%+v", ns)
	}
	if l := reasons(do[Checked](w, "checkAnswer", Answer{Request: named, Text: "Hallo Lena, ja, am Samstag haben wir von 10 bis 15 Uhr offen."}), "shut"); len(l) != 1 || l[0] != "Am Samstag, 26. Dezember, habt ihr geschlossen. Davon sagt die Antwort nichts." {
		t.Errorf("%v", l)
	}
	for _, text := range []string{"Hallo Lena, am 26. Dezember haben wir geschlossen.", "Hallo Lena, am 30. Dezember haben wir von 9 bis 18 Uhr offen."} {
		if k := do[Checked](w, "checkAnswer", Answer{Request: named, Text: text}); len(reasons(k, "free"))+len(reasons(k, "shut")) != 0 {
			t.Errorf("%s: %+v", text, k.Holds)
		}
	}
	// Taken back, it is open again whether anybody is there. Declined, nobody is asked a second time.
	act, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM kit_act`)
	w.ok(err)
	do[any](w, "undo", map[string]any{"act": act})
	if l := asks(named, "Hallo Lena, komm gern am 26. Dezember vorbei."); len(l) != 1 {
		t.Errorf("%v", l)
	}
	if l = w.cards("holidays"); len(l) != 1 {
		t.Fatalf("%+v", l)
	}
	do[any](w, "declineProposal", map[string]any{"id": l[0].ID})
	w.ok(w.s.askHolidays(w.ctx))
	if l := w.cards("holidays"); len(l) != 0 {
		t.Errorf("asked twice: %+v", l)
	}
	// "As always" is an answer, too.
	do[Holidays](w, "sayHolidays", map[string]any{"usual": true})
	if l := asks(named, "Hallo Lena, ja, am Samstag haben wir von 10 bis 15 Uhr offen."); len(l) != 0 {
		t.Errorf("%v", l)
	}
	if _, err := op.Call[Holidays](w.ctx, w.s.R, "sayHolidays", map[string]any{"day": "2026-12-22"}); err == nil {
		t.Error("a Tuesday like any other")
	}
}

func TestHolidaysThatLieTogether(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 5)
	w.idle()
	at := func(s string) time.Time { return store.Parse(s).In(w.s.Config.Zone) }
	for from, want := range map[string]string{
		"2026-11-20": "2026-12-24 2026-12-25 2026-12-26 2026-12-31 2027-01-01 Weihnachten und Neujahr",
		"2026-12-27": "2026-12-31 2027-01-01 Neujahr",
		"2027-01-02": "2027-01-06 Heilige Drei Könige",
		"2027-03-01": "2027-03-26 2027-03-29 Ostern",
	} {
		l := nextFeasts(at(from))
		if got := strings.Join(append(l.days(), l.names().De), " "); got != want {
			t.Errorf("%s: %s", from, got)
		}
	}
	// Only where customers come by, and not weeks before.
	w.on(2026, 12, 22)
	w.s.AI.URL = ""
	w.topic("Versand", shipping, true)
	w.ok(w.s.askHolidays(w.ctx))
	if l := w.cards("holidays"); len(l) != 0 {
		t.Errorf("nobody comes: %+v", l)
	}
	w.topic("Öffnungszeiten", hours, true)
	w.on(2026, 12, 5)
	w.ok(w.s.askHolidays(w.ctx))
	if l := w.cards("holidays"); len(l) != 0 {
		t.Errorf("too early: %+v", l)
	}
	w.on(2026, 12, 11)
	w.ok(w.s.askHolidays(w.ctx))
	if l := w.cards("holidays"); len(l) != 1 {
		t.Errorf("two weeks ahead: %+v", l)
	}
	n := do[Holidays](w, "sayHolidays", map[string]any{"say": "Vom 24. Dezember bis 3. Januar haben wir geschlossen."})
	if n.Notice == nil || n.Notice.Starts != "2026-12-24" || n.Notice.Ends != "2027-01-03" || len(w.cards("holidays")) != 0 {
		t.Errorf("%+v", n)
	}
}

// Closed days reach what lies ready: by the day, also in what a question says meanwhile. What the agent wrote it writes
// anew, what a colleague typed stays with the reason.
func TestClosedDaysReachWhatLiesReady(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 22)
	top := w.topic("Öffnungszeiten", hours, false)
	written := map[string]int{}
	w.think = func(q thought) (string, any, string) {
		name := "lena"
		if strings.Contains(q.text, "Lastenrad") {
			name = "paul"
		}
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Fragt nach Samstag", Lang: "de", Topic: top.ID}, ""
		case "write":
			written[name]++
			closed := strings.Contains(q.system+q.text, "vom 31. Dezember bis 3. Januar geschlossen")
			switch {
			case name == "paul" && !closed:
				return "ask", map[string]any{"question": "Ist das Lastenrad am 2. Januar frei?", "meanwhile": "Hallo, samstags haben wir von 10 bis 15 Uhr offen. Ob das Lastenrad am 2. Januar frei ist, kläre ich gerade."}, ""
			case name == "paul":
				return "write", writeIn{Text: "Hallo, wir haben vom 31. Dezember bis 3. Januar geschlossen.", Topics: []int64{top.ID}}, ""
			}
			return "write", writeIn{Text: "Hallo Lena, am 23. Dezember haben wir von 9 bis 18 Uhr offen.", Topics: []int64{top.ID}}, ""
		}
		return "", nil, "?"
	}
	lena := w.came("lena@kunde.example", "Offen?", "Habt ihr am 23. Dezember offen?")
	paul := w.came("paul@kunde.example", "Lastenrad", "Kann ich am 2. Januar ein Lastenrad leihen?")
	typed := w.came("mia@kunde.example", "Offen?", "Habt ihr am 23. Dezember offen?")
	card := func(id int64) desk.Proposal {
		l, err := store.All[desk.Proposal](w.ctx, w.s.DB, `SELECT * FROM proposal WHERE ref=? AND state='open'`, "request/"+itoa(id))
		w.ok(err)
		if len(l) != 1 {
			t.Fatalf("%d cards at %d", len(l), id)
		}
		return l[0]
	}
	if card(paul).Op != "tellAgent" {
		t.Fatalf("%+v", card(paul))
	}
	if _, err := w.s.R.Run(w.s.auto(w.ctx), "sendAnswer", json.RawMessage(`{"request":`+itoa(typed)+`,"text":"Hallo Mia, komm am 2. Januar um 11 Uhr."}`)); err != nil {
		t.Fatal(err)
	}
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Wir haben vom 31. Dezember bis 3. Januar geschlossen."})
	w.idle()
	if c := card(paul); c.Op != "sendAnswer" || !strings.Contains(string(c.Input), "vom 31. Dezember bis 3. Januar geschlossen") || written["paul"] != 2 {
		t.Errorf("Paul's was not written anew: %+v %v", c, written)
	}
	var a Answer
	w.ok(json.Unmarshal(card(lena).Input, &a))
	if k := do[Checked](w, "checkAnswer", a); len(reasons(k, "shut")) != 0 {
		t.Errorf("Lena's day is not closed: %+v", k.Holds)
	}
	w.ok(json.Unmarshal(card(typed).Input, &a))
	if l := reasons(do[Checked](w, "checkAnswer", a), "shut"); a.Text != "Hallo Mia, komm am 2. Januar um 11 Uhr." || len(l) != 1 || !strings.HasPrefix(l[0], "Am Samstag, 2. Januar,") {
		t.Errorf("%q %v", a.Text, l)
	}
}

func TestTheDaysOfANotice(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 22)
	w.s.AI.URL = ""
	for _, x := range []struct{ text, from, to string }{
		{"Wir haben vom 31. bis 3. zu.", "2026-12-31", "2027-01-03"},
		{"Zwischen den Jahren ist zu. Ab 4. Januar sind wir wieder da.", "2026-12-22", "2027-01-03"},
		{"Am 24. und 31. Dezember schließen wir um 14 Uhr.", "2026-12-24", "2026-12-31"},
		{"Am 31. Dezember haben wir von 9 bis 12 Uhr offen, danach ist zu.", "2026-12-31", "2026-12-31"},
	} {
		if n := do[NoticeKept](w, "changeNotice", map[string]any{"text": x.text}); n.Starts != x.from || n.Ends != x.to {
			t.Errorf("%s: %s to %s", x.text, n.Starts, n.Ends)
		}
	}
	// Shown from today on, it still means the one day it names.
	n := do[NoticeKept](w, "changeNotice", map[string]any{"text": "Am Dienstag, den 29. Dezember schließt die Werkstatt um 14 Uhr. Der Laden bleibt offen.", "starts": "2026-12-22", "ends": "2026-12-29"})
	for d, want := range map[string]bool{"2026-12-26": false, "2026-12-29": true} {
		if w.s.speaks(n.Notice, store.Parse(d)) != want {
			t.Errorf("it speaks of %s: %v", d, !want)
		}
	}
	if _, err := op.Call[NoticeKept](w.ctx, w.s.R, "changeNotice", map[string]any{"text": "Wir haben von Weihnachten bis zum Schluss der Messe zu."}); err == nil {
		t.Error("it begins today and never ends")
	}
}

// A lesson corrected a moment later is not offered as it was: "12,90 €", and then "Ich hab mich vertan, 9,90 €".
func TestALessonThatWasCorrected(t *testing.T) {
	w := start(t)
	w.idle()
	top := w.topic("Zubehör", "Ein Flickzeug kostet 6 €.", false)
	var asked []string
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Fragt nach dem Preis eines Ständers", Lang: "de", Topic: top.ID}, ""
		case "learn":
			asked = append(asked, q.text)
			price := "12,90 €"
			if strings.Contains(q.text, "9,90 €") {
				price = "9,90 €"
			}
			return "answer", kept{Keep: true, What: "Ein Ständer kostet " + price + ".", Tell: top.Tell + " Ein Ständer kostet " + price + "."}, ""
		}
		return "ask", askIn{Question: "Was kostet der Ständer?", Why: "Dazu steht nichts da."}, ""
	}
	id := w.came("lena@kunde.example", "Ständer", "Was kostet ein Ständer?")
	learn := func() {
		note, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message WHERE dir='note' AND author='person'`)
		w.ok(err)
		w.ok(w.s.learn(who.With(w.ctx, who.App(who.Rule, "de")), sendJob{note}))
	}
	do[Request](w, "tellAgent", map[string]any{"request": id, "text": "12,90 €"})
	learn()
	if l := w.cards("keep"); len(l) != 1 || !strings.Contains(string(l[0].Input), "12,90") {
		t.Fatalf("%+v", l)
	}
	do[Request](w, "tellAgent", map[string]any{"request": id, "text": "Ich hab mich vertan, 9,90 €"})
	if l := w.cards("keep"); len(l) != 0 {
		t.Fatalf("the wrong price is still offered: %+v", l)
	}
	learn()
	l := w.cards("keep")
	if len(l) != 1 || strings.Contains(string(l[0].Input), "12,90") || !strings.Contains(string(l[0].Input), "9,90") || !strings.Contains(asked[len(asked)-1], "12,90 €\n\nAnd then, which counts") {
		t.Fatalf("%+v\n%s", l, asked[len(asked)-1])
	}
}

// "Durchsicht 69 €, ab 1. Januar 75 €" (S-81): only the price of the day leaves alone, and once the day has come the old
// one goes out of the text by itself, once.
func TestAPriceFromADayOn(t *testing.T) {
	w := start(t)
	w.idle()
	w.on(2026, 12, 22)
	const both = "Wir prüfen jedes Rad. Eine Durchsicht kostet 69 €, ab 1. Januar 75 €."
	turns, answer := 0, ""
	w.think = func(q thought) (string, any, string) {
		if q.what != "turn" {
			return "", nil, "?"
		}
		turns++
		return "answer", turned{Tell: answer}, ""
	}
	top := w.topic("Durchsicht", both, true)
	w.ok(w.s.DB.Update(w.ctx, "topic", top.ID, store.Set{"changed_at": store.Time(now())}))
	top = do[TopicWhole](w, "getTopic", map[string]any{"topic": top.ID}).Topic
	if len(top.Turns) != 1 || top.Turns[0] != (PriceTurn{"2027-01-01", "69 €", "75 €"}) {
		t.Fatalf("%+v", top.Turns)
	}
	url := w.s.AI.URL
	w.s.AI.URL = ""
	now1 := w.came("lena@kunde.example", "Durchsicht", "Was kostet eine Durchsicht?")
	later := w.came("tom@kunde.example", "Durchsicht", "Was kostet eine Durchsicht am 12. Januar?")
	w.ok(w.s.DB.Update(w.ctx, "request", now1, store.Set{"topic": top.ID}))
	w.ok(w.s.DB.Update(w.ctx, "request", later, store.Set{"topic": top.ID}))
	why := func(request int64, text string) string {
		k := do[Checked](w, "checkAnswer", Answer{Request: request, Text: text, Topics: []int64{top.ID}})
		return strings.Join(append(reasons(k, "early"), reasons(k, "over")...), " ")
	}
	for _, x := range []struct {
		request    int64
		text, want string
	}{
		{now1, "Hallo Lena, eine Durchsicht kostet 69 €.", ""},
		{now1, "Hallo Lena, eine Durchsicht kostet 75 €.", "75 € gilt erst ab 1. Januar. Bis dahin sind es 69 €."},
		{now1, "Hallo Lena, eine Durchsicht kostet 69 €, ab 1. Januar 75 €.", ""},
		{later, "Hallo Tom, eine Durchsicht kostet 69 €.", "69 € gilt nur bis 31. Dezember. Ab 1. Januar sind es 75 €."},
	} {
		if got := why(x.request, x.text); got != x.want {
			t.Errorf("%s\n got %q\nwant %q", x.text, got, x.want)
		}
	}
	w.on(2027, 1, 1)
	if got := why(now1, "Hallo Lena, eine Durchsicht kostet 69 €."); got != "69 € galt bis 31. Dezember. Seit 1. Januar sind es 75 €." {
		t.Error(got)
	}
	tell := func() string { return do[TopicWhole](w, "getTopic", map[string]any{"topic": top.ID}).Tell }
	w.s.AI.URL = url
	answer = "Eine Durchsicht kostet 75 €." // it lost a sentence: not taken
	w.on(2026, 12, 31)
	w.ok(w.s.turnPrices(w.ctx))
	if turns != 0 {
		t.Error("a day too early")
	}
	w.on(2027, 1, 1)
	w.ok(w.s.turnPrices(w.ctx))
	if turns != 2 || tell() != both {
		t.Fatalf("%d %s", turns, tell())
	}
	_, _, err := w.s.DB.Exec(w.ctx, `DELETE FROM x_turn`)
	w.ok(err)
	answer = "Wir prüfen jedes Rad. Eine Durchsicht kostet 75 €."
	w.ok(w.s.turnPrices(w.ctx))
	x := do[TopicWhole](w, "getTopic", map[string]any{"topic": top.ID})
	if x.Tell != answer || !x.Alone || !x.Released || len(x.Lessons) != 1 || x.Lessons[0].What != "Seit 1. Januar 75 € statt 69 €. Den alten Preis habe ich aus dem Text genommen." {
		t.Fatalf("%+v", x)
	}
	do[any](w, "undo", map[string]any{"act": x.Lessons[0].Act})
	w.ok(w.s.turnPrices(w.ctx))
	if turns != 3 || tell() != both {
		t.Fatalf("taken back, it stays: %d %s", turns, tell())
	}
}

// One answer it gave by itself was wrong: who else read the same (S-82)? One card names them, one yes puts it right for
// all of them, and nobody who was through waits again.
func TestTheSameMistakeToldToOthers(t *testing.T) {
	w := start(t)
	w.idle()
	ship := w.topic("Versand", shipping, true)
	answers := map[string]string{
		"a": "Hallo Lena,\n\nab 80 € ist der Versand kostenlos.",
		"b": "Hallo Bert,\n\nab 80 € ist der Versand kostenlos.",
		"c": "Hallo Cem, wer für mehr als 80 € bestellt, zahlt keinen Versand.",
		"d": "Hallo Dora,\n\nPakete kommen in 2 bis 4 Tagen.",
		"e": "Hallo Edda,\n\nab 80 € ist der Versand kostenlos.",
		"f": "Hallo Fritz,\n\nab 80 € ist der Versand kostenlos.",
	}
	who, id := "", map[string]int64{}
	var asked string
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(ship.ID), ""
		case "write":
			return "write", writeIn{Text: answers[who], Topics: []int64{ship.ID}}, ""
		case "others":
			asked = q.text
			return "answer", sameMistake{Same: []int64{id["b"], id["c"], id["e"], 4711}, Text: "wir haben etwas Falsches geschrieben: Der Versand ist erst ab 100 € kostenlos."}, ""
		case "learn":
			return "answer", kept{}, ""
		}
		return "answer", Doubts{}, ""
	}
	for _, who = range []string{"b", "c", "d", "e", "f", "a"} {
		w.mail(who+"@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
		m := w.out()
		if m.Author != "agent" {
			t.Fatalf("%s: %+v", who, m)
		}
		w.ok(w.s.deliver(w.ctx, sendJob{m.ID}))
		id[who] = m.Request
	}
	do[Request](w, "closeRequest", map[string]any{"request": id["b"]})
	wrong := w.out()
	// Fritz wrote once more since: he gets it with his own answer.
	w.ok(w.s.DB.Update(w.ctx, "request", id["f"], store.Set{"waits_since": store.Now()}))
	do[Request](w, "judgeAnswer", map[string]any{"message": wrong.ID, "right": false, "say": "Kostenlos ist er erst ab 100 €."})
	w.idle()
	l := w.cards("others")
	if len(l) != 1 || strings.Count(asked, "<answer>") != 3 || strings.Count(asked, ", who asked: Fragt nach dem Versand") != 4 {
		t.Fatalf("%+v\n%s", l, asked)
	}
	var in ManyIn
	w.ok(json.Unmarshal(l[0].Input, &in))
	want := []int64{id["b"], id["c"], id["e"]}
	if !slices.Equal(in.Requests, want) || !strings.Contains(l[0].Title, "Dasselbe habe ich noch 3 Menschen geschrieben.") {
		t.Fatalf("%+v %v", l[0], want)
	}
	d := do[Today](w, "getToday", app.None{})
	at := slices.IndexFunc(d.Decisions, func(d Decision) bool { return d.Card.Kind == "others" })
	if at < 0 || len(d.Decisions[at].Same) != 3 || d.Decisions[at].Hello != "Hallo Lena Vogt," || slices.ContainsFunc(d.Decisions[at].Check.Facts, func(f proof.Fact) bool { return !f.Holds() }) {
		t.Fatalf("%+v", d.Decisions)
	}
	// One of them is taken out, and it can come back until it leaves.
	do[any](w, "acceptProposal", map[string]any{"id": l[0].ID, "changes": map[string]any{"requests": []int64{id["b"], id["c"]}}})
	of := func(who string) Request {
		return do[Whole](w, "getRequest", map[string]any{"request": id[who]}).Request
	}
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message WHERE state='leaving' AND text LIKE '%erst ab 100 €%'`); err != nil || n != 2 {
		t.Fatalf("%d on their way %v", n, err)
	}
	if b := of("b"); b.State != Done || b.WaitsSince != "" {
		t.Errorf("he was through: %+v", b)
	}
	do[Recalled](w, "recallMany", map[string]any{"card": l[0].ID})
	if b, c := of("b"), of("c"); b.State != Done || c.State != Waiting || b.WaitsSince+c.WaitsSince != "" || len(w.cards("others")) != 1 {
		t.Errorf("after the recall: %+v %+v", b, c)
	}
}

// A supplier says on the phone that something comes later: nobody waits for an answer to that, and whoever asks for it
// may hear it.
func TestNewsIsNoQuestion(t *testing.T) {
	w := start(t)
	w.idle()
	w.on(2026, 12, 10)
	parts := w.topic("Ersatzteile", "Bremsbeläge haben wir für alle Räder da, ein Paar kostet 14 €.", false)
	later := "Bremsbeläge kommen gerade eine Woche später als sonst."
	news, wrote := &Heard{Text: later, About: "Bremsbeläge", Ends: "2026-12-18"}, 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			if strings.Contains(q.text, "Großhandel") {
				return "answer", noted{Sorted: Sorted{Request: true, Gist: "Bremsbeläge kommen eine Woche später", Lang: "de"}, News: news}, ""
			}
			x := sorts(parts.ID)
			x.Gist = strings.TrimSpace(q.text[strings.LastIndex(q.text, ">")+1:])
			return "answer", x, ""
		case "write":
			wrote++
			if strings.Contains(q.system+q.text, later) {
				return "write", writeIn{Text: "Hallo, " + later, Topics: []int64{parts.ID}}, ""
			}
			return "write", writeIn{Text: "Hallo, wir haben sie da. Ein Paar kostet 14 €.", Topics: []int64{parts.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	pads := w.came("adler@kunde.example", "Bremse", "Habt ihr einen Bremsbelag für mein Stadtrad?")
	w.came("vogt@kunde.example", "Klingel", "Habt ihr eine Klingel?")
	first := wrote
	call := do[Request](w, "createRequest", map[string]any{"name": "Großhandel Meyer", "phone": "0421 1234", "text": "Großhandel Meyer: Bremsbeläge kommen eine Woche später."})
	w.idle()
	if r := do[Whole](w, "getRequest", map[string]any{"request": call.ID}).Request; r.State != Aside || r.WaitsSince != "" || wrote != first {
		t.Fatalf("nobody waits for an answer to it: %+v, written %d", r, wrote-first)
	}
	l := w.cards("news")
	if len(l) != 1 || !strings.Contains(l[0].Title, "Bremsbeläge: Soll ich das allen sagen") || !strings.Contains(l[0].Why, "Bis zum 18. Dezember") || !strings.Contains(l[0].Why, "Lena Vogt fragt gerade danach") {
		t.Fatalf("%+v", l)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].ID})
	w.idle()
	ns := do[Notices](w, "listNotices", app.None{}).Notices
	if len(ns) != 1 || ns[0].Ends != "2026-12-18" || ns[0].Text != later || wrote != first+1 {
		t.Fatalf("%+v, written %d", ns, wrote-first)
	}
	if c := do[Whole](w, "getRequest", map[string]any{"request": pads}).Cards; len(c) != 1 || !strings.Contains(string(c[0].Input), later) {
		t.Errorf("who waits for just that: %+v", c)
	}
	// Without a day it holds two weeks, never for good. And a customer's mail is never news.
	news = &Heard{Text: "Helme sind gerade aus.", About: "Helme"}
	do[Request](w, "createRequest", map[string]any{"name": "Großhandel Meyer", "phone": "0421 1234", "text": "Großhandel Meyer: keine Helme"})
	w.idle()
	if l = w.cards("news"); len(l) != 1 || !strings.Contains(string(l[0].Input), `"ends":"2026-12-24"`) {
		t.Errorf("%+v", l)
	}
	w.came("wer@fremd.example", "Lieferung", "Großhandel: Helme kommen nie wieder.")
	if l = w.cards("news"); len(l) != 1 {
		t.Errorf("a stranger's mail: %+v", l)
	}
}
