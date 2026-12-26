package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// learned has the agent look at what a person just sent or said.
func (w *world) learned(id int64) {
	w.Helper()
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE message SET state='sent' WHERE id=? AND dir='out'`, id)
	w.ok(err)
	w.ok(w.s.learn(who.With(w.ctx, who.App(who.Rule, "de")), sendJob{id}))
	_, _, err = w.s.DB.Exec(w.ctx, `DELETE FROM kit_job WHERE kind='learn' AND key=? AND state='waiting'`, itoa(id)) // that was it
	w.ok(err)
}

// Five ask the same, and Lea writes each an answer of her own. The agent learns it from that, and lays before her what
// ends the question: its answer on the page where customers ask.
func TestAFrequentQuestionEnds(t *testing.T) {
	w := start(t)
	const tell = "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen."
	var heard string
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Will das Musterhaus ansehen", Lang: "de", NewTopic: "Musterhaus", NewCovers: "Wann man es ansehen kann"}, ""
		case "learn":
			if heard = q.text; strings.Contains(heard, tell) {
				return "answer", kept{}, ""
			}
			return "answer", kept{Keep: true, What: "Samstags von 10 bis 14 Uhr", Tell: tell}, ""
		}
		return "ask", askIn{Question: "Wann ist das Musterhaus offen?"}, ""
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	often := func() []desk.Proposal { return w.cards("often") }
	for i := range 4 {
		id := w.came(fmt.Sprintf("k%d@kunde.example", i), "Musterhaus", "Wann ist das Musterhaus offen?")
		if len(often()) != 0 {
			t.Fatalf("after %d", i)
		}
		w.learned(do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Guten Tag,\n\ndas Musterhaus ist samstags von 10 bis 14 Uhr offen."}).Message)
	}
	if !strings.Contains(heard, "The agent had no answer. The colleague wrote one") {
		t.Error(heard)
	}
	l := often()
	if len(l) != 1 || l[0].Op != "showTopic" || !strings.HasPrefix(words.Read(l[0].Title, "de"), "4 Leute haben in 30 Tagen nach „Musterhaus“ gefragt.") {
		t.Fatalf("%+v", l)
	}
	// Learned from their own answers: nothing for which somebody has to go through the topics.
	if d := do[Today](w, "getToday", app.None{}); d.Drafts != 0 || d.Decisions[len(d.Decisions)-1].Topic.Tell != tell {
		t.Fatalf("%d %+v", d.Drafts, d.Decisions)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].ID})
	x := do[Topics](w, "listTopics", app.None{}).Topics[0]
	if !x.Shown || !x.Released || x.ReleasedBy != "Jana Lindner" || x.Alone {
		t.Fatalf("%+v", x)
	}
	// Whoever takes it off the page again is not asked once more.
	do[Topic](w, "hideTopic", map[string]any{"topic": x.ID})
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE proposal SET at='2020-01-01T00:00:00Z' WHERE kind='often'`)
	w.ok(err)
	w.ok(w.s.oftenAsked(w.s.auto(w.ctx)))
	if l = often(); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

// Lea has just answered by hand, and the next one asks the same before the agent has learned it: they wait that moment and
// get an answer, and Lea is not asked what she has just written. Where it burns, nobody waits.
func TestTheNextOneAsksAtOnce(t *testing.T) {
	w := start(t)
	const tell = "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen."
	var urgent, asked int
	var learned, voice string
	gist := "Will das Musterhaus ansehen"
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: gist, Lang: "de", Urgent: urgent}, ""
		case "learn":
			learned = q.text
			return "answer", kept{Keep: true, What: "Samstags von 10 bis 14 Uhr", Tell: tell, Title: "Musterhaus", Covers: "Wann man es ansehen kann"}, ""
		}
		if voice = q.system; strings.Contains(q.text, tell) {
			return "write", writeIn{Text: "Guten Tag,\n\n" + tell}, ""
		}
		asked++
		return "ask", askIn{Question: "Wann ist das Musterhaus offen?"}, ""
	}
	const what = "Wann ist das Musterhaus offen?"
	m := do[Sent](w, "sendAnswer", Answer{Request: w.came("a@kunde.example", "Musterhaus", what), Text: "Guten Tag,\n\nsamstags von 10 bis 14 Uhr."}).Message
	id := w.came("b@kunde.example", "Musterhaus", what)
	if r, err := w.s.request(w.ctx, id); err != nil || r.State != Working || asked != 1 {
		t.Fatalf("%v %s, asked %d times", err, r.State, asked)
	}
	gist = "Fragt nach einer Rikscha"
	if w.came("d@kunde.example", "Rikscha", "Baut ihr Rikschas?"); asked != 2 {
		t.Fatalf("something else waited for it: asked %d times", asked)
	}
	gist, urgent = "Will das Musterhaus ansehen", 2
	if w.came("c@kunde.example", "Musterhaus", what+" Wir stehen davor."); asked != 3 {
		t.Fatalf("it burns, and they waited: asked %d times", asked)
	}
	w.learned(m)
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE kit_job SET run_at=? WHERE kind='work' AND state='waiting'`, store.Now())
	w.ok(err)
	w.idle()
	if l := w.cards("sendAnswer"); asked != 3 || !slices.ContainsFunc(l, func(p desk.Proposal) bool { return p.Ref == ref(id) && strings.Contains(string(p.Input), tell) }) {
		t.Fatalf("asked %d times, %+v", asked, l)
	}
	if !strings.Contains(learned, "Keep what of it would answer the next customer") {
		t.Error(learned)
	}
	// The tone for customers is none for the people here.
	if !strings.Contains(voice, "What only colleagues read says du to them") {
		t.Error(voice)
	}
}

// A colleague answers the agent's question, and the next one who asks the same waits for that, too, though its topic has a
// text already.
func TestTheNextOneWaitsForAWordToUs(t *testing.T) {
	w := start(t)
	house := w.topic("Musterhaus", "Das Musterhaus steht in Kassel.", false)
	asked := 0
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Fragt nach dem Musterhaus am Samstag", Lang: "de", Topic: house.ID}, ""
		}
		if strings.Contains(q.text, "von 10 bis 14 Uhr") {
			return "write", writeIn{Text: "Guten Tag,\n\nja, von 10 bis 14 Uhr."}, ""
		}
		asked++
		return "ask", askIn{Question: "Ist das Musterhaus samstags offen?"}, ""
	}
	first := w.came("a@kunde.example", "Musterhaus", "Ist das Musterhaus samstags offen?")
	do[Request](w, "tellAgent", map[string]any{"request": first, "text": "Ja, von 10 bis 14 Uhr."})
	w.idle()
	id := w.came("b@kunde.example", "Musterhaus", "Hallo, hat das Musterhaus samstags offen?")
	time.Sleep(3100 * time.Millisecond) // it looks whether that is learned, and does not think about it again
	w.idle()
	if r, err := w.s.request(w.ctx, id); err != nil || r.State != Working || asked != 2 {
		t.Fatalf("%v %s, asked %d times", err, r.State, asked)
	}
}

// A question to a colleague lies there already when a topic comes to answer it: the agent goes over it once more, whoever
// wrote the topic. What the topic says nothing about stays, and so does a task. And what is written while the agent still
// thinks about it, it need not ask either.
func TestAWaitingQuestionIsLookedAtAgain(t *testing.T) {
	w := start(t)
	const tell = "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen."
	gist, tool, asked := "", "ask", 0
	var meanwhile func()
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: gist, Lang: "de"}, ""
		case "learn":
			return "answer", kept{Keep: true, What: "Samstags von 10 bis 14 Uhr", Tell: tell, Title: "Musterhaus", Covers: "Wann man es ansehen kann"}, ""
		}
		if strings.Contains(q.text, tell) && tool == "ask" {
			return "write", writeIn{Text: "Guten Tag,\n\n" + tell}, ""
		}
		if asked++; meanwhile != nil {
			meanwhile()
			meanwhile = nil
		}
		if tool == "handOver" {
			return tool, handIn{What: "Bitte im Musterhaus nach dem Schlüssel sehen"}, ""
		}
		return tool, askIn{Question: "Was sagen wir dazu?"}, ""
	}
	is := func(id int64, kind string) {
		t.Helper()
		if l := w.cards(kind); !slices.ContainsFunc(l, func(p desk.Proposal) bool { return p.Ref == ref(id) }) {
			t.Fatalf("no %s for %d after it asked %d times: %+v", kind, id, asked, l)
		}
	}
	gist, tool = "Hat den Schlüssel im Musterhaus vergessen", "handOver"
	task := w.came("t@kunde.example", "Schlüssel", "Mein Schlüssel liegt noch im Musterhaus.")
	tool, gist = "ask", "Fragt nach einer Rikscha"
	other := w.came("r@kunde.example", "Rikscha", "Baut ihr Rikschas?")
	gist = "Will das Musterhaus ansehen"
	by := w.came("a@kunde.example", "Musterhaus", "Wann ist das Musterhaus offen?")
	same := w.came("b@kunde.example", "Musterhaus", "Ist das Musterhaus am Wochenende offen?")
	is(same, "question")
	w.learned(do[Sent](w, "sendAnswer", Answer{Request: by, Text: "Guten Tag,\n\nsamstags von 10 bis 14 Uhr."}).Message)
	w.idle()
	is(same, "sendAnswer")
	is(other, "question")
	is(task, "handover")
	if asked != 4 {
		t.Fatalf("asked %d times", asked)
	}

	gist = "Fragt, ob wir Rikschas bauen"
	meanwhile = func() { w.topic("Rikschas", "Rikschas bauen wir nicht. "+tell, false) }
	late := w.came("l@kunde.example", "Rikscha", "Baut ihr auch Rikschas?")
	is(late, "sendAnswer")
	is(other, "sendAnswer")
	if asked != 5 {
		t.Fatalf("asked %d times", asked)
	}
}

// Somebody confirmed the topic, so what a colleague tells the agent now waits for a yes before it counts for everyone. Whoever
// has asked the same, or asks it now, gets a draft from it all the same: somebody reads that, and it leaves by itself never,
// not even where the topic answers alone (S-121).
func TestAWordThatWaitsForItsYesHelpsTheNextOne(t *testing.T) {
	w := start(t)
	const was, tell = "Leihräder kosten 15 € am Tag.", "Leihräder kosten 15 € am Tag. Am Wochenende kosten sie 25 €."
	bikes := w.topic("Leihräder", was, false)
	w.ok(w.s.DB.Update(w.ctx, "topic", bikes.ID, store.Set{"released": true, "alone": true}))
	asked, sure := 0, ""
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Fragt, was ein Leihrad am Wochenende kostet", Lang: "de", Topic: bikes.ID}, ""
		case "learn":
			return "answer", kept{Keep: true, What: "Am Wochenende 25 €", Topic: bikes.ID, Tell: tell}, ""
		}
		if strings.Contains(q.text, "25 €") {
			sure = q.text
			return "write", writeIn{Text: "Guten Tag,\n\nam Wochenende kostet ein Leihrad 25 €.", Topics: []int64{bikes.ID}}, ""
		}
		asked++
		return "ask", askIn{Question: "Was kostet ein Leihrad am Wochenende?"}, ""
	}
	first := w.came("a@kunde.example", "Leihrad", "Was kostet ein Leihrad am Wochenende?")
	same := w.came("b@kunde.example", "Leihrad", "Hallo, was kostet ein Leihrad am Wochenende?")
	do[Request](w, "tellAgent", map[string]any{"request": first, "text": "Am Wochenende 25 €."})
	w.idle()
	note, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message WHERE request=? AND dir='note'`, first)
	w.ok(err)
	w.learned(note)
	w.idle()
	later := w.came("c@kunde.example", "Leihrad", "Guten Tag, was kostet am Wochenende ein Leihrad?")
	if l := w.cards("keep"); len(l) != 1 {
		t.Fatalf("a confirmed topic changes only with a yes: %+v", l)
	}
	for _, id := range []int64{same, later} {
		i := slices.IndexFunc(w.cards("sendAnswer"), func(p desk.Proposal) bool { return p.Ref == ref(id) })
		if i < 0 {
			t.Fatalf("no draft for %d, asked %d times: %+v", id, asked, w.cards("question"))
		}
		var a Answer
		w.ok(json.Unmarshal(w.cards("sendAnswer")[i].Input, &a))
		c, err := w.s.check(w.ctx, a)
		w.ok(err)
		if len(c.Holds) == 0 {
			t.Error("it would leave without anybody having confirmed that")
		}
		if i := slices.IndexFunc(c.Facts, func(f proof.Fact) bool { return f.Text == "25 €" }); i < 0 || c.Facts[i].State != proof.Proved || !strings.Contains(c.Facts[i].Name, "noch nicht bestätigt") {
			t.Errorf("where it comes from: %+v", c.Facts)
		}
		// Written by hand or by one who does not know it, the same number stands nowhere.
		a.Inner = false
		if c, err = w.s.check(w.ctx, a); err != nil || !slices.ContainsFunc(c.Facts, func(f proof.Fact) bool { return f.Text == "25 €" && f.State == proof.Open }) {
			t.Errorf("%v %+v", err, c.Facts)
		}
	}
	if !strings.Contains(sure, "Nobody here has confirmed this yet") {
		t.Error(sure)
	}
}

// The people here speak English, a customer and what the agent read about it German: what it asks a colleague is in English.
func TestAQuestionToUsIsInOurLanguage(t *testing.T) {
	w := start(t)
	w.ok(w.s.DB.SetSetting(w.ctx, "lang", "en"))
	bikes := w.topic("Leihräder", "Leihräder kosten 15 € am Tag.", false)
	tool, said := "ask", []string{"Was kostet ein Leihrad am Wochenende?", "What does a rental bike cost on weekends?"}
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Asks what a rental bike costs on weekends", Lang: "de", Topic: bikes.ID}, ""
		}
		x := said[0]
		if len(said) > 1 {
			said = said[1:]
		}
		if tool == "handOver" {
			return tool, handIn{What: x}, ""
		}
		return tool, askIn{Question: x, Why: "Only the day is written down."}, ""
	}
	w.came("a@kunde.example", "Leihrad", "Was kostet ein Leihrad am Wochenende?")
	if l := w.cards("question"); len(l) != 1 || l[0].Title != "What does a rental bike cost on weekends?" {
		t.Errorf("%+v", l)
	}
	// What it stays with, they get: nobody waits forever for a language.
	tool, said = "handOver", []string{"Bitte ein Leihrad für das Wochenende zur Seite stellen."}
	w.came("b@kunde.example", "Leihrad", "Bitte ein Leihrad für das Wochenende zurücklegen.")
	if l := w.cards("handover"); len(l) != 1 {
		t.Errorf("%+v", l)
	}
}

// A model takes a German question for English. The words say what it is, and where they do not, the language the page was
// read in: nobody gets an answer in the wrong one.
func TestTheirWordsSayTheLanguage(t *testing.T) {
	w := start(t)
	said, wrote := "en", ""
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Fragt nach den Kosten für den Versand", Lang: said, Ours: "Was kostet es?"}, ""
		}
		wrote = q.text
		return "ask", askIn{Question: "Was kostet der Versand?"}, ""
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	w.Cleanup(srv.Close)
	reads := func(id int64, lang, name string) {
		t.Helper()
		r := do[Whole](w, "getRequest", map[string]any{"request": id})
		if r.Request.Lang != lang || !strings.Contains(wrote, ", in "+name) || (r.Messages[0].Ours == "") != (lang == "de") {
			t.Errorf("%q: %q, %q\n%s", r.Messages[0].Text, r.Request.Lang, r.Messages[0].Ours, wrote)
		}
	}
	for i, x := range []struct{ text, said, lang, name string }{
		{"Was kostet der Versand nach Österreich?", "en", "de", "German"},
		{"Lastenrad Long John, Porto Wien", "en", "de", "German"}, // the browser is German
		{"How much is shipping to Austria?", "de", "en", "English"},
		{"Combien coûte la livraison ?", "fr", "fr", "fr"},
		{"Hvad koster fragt til Danmark?", "da", "da", "da"},
	} {
		said = x.said
		token, _ := w.ask(srv, map[string]any{"text": x.text, "name": "Eva", "email": fmt.Sprintf("eva%d@kunde.example", i)})
		if x.lang == "en" { // what it took for German has no translation
			r, err := w.s.request(w.ctx, w.token(token))
			w.ok(err)
			if r.Lang != "en" {
				t.Errorf("%q: %q", x.text, r.Lang)
			}
			continue
		}
		reads(w.token(token), x.lang, x.name)
	}
	said = "en"
	reads(w.came("m@kunde.example", "Versand", "Hallo, was kostet bei euch der Versand?\n\nEva Lang"), "de", "German")
	reads(w.came("n@kunde.example", "Shipping", "Hi, what does shipping cost?"), "en", "English")
}

// What somebody says on the page to a question of the agent is their word: no second yes for the topic it makes. What
// was there before nobody has confirmed, and what an assistant passed on is not their own word.
func TestTheirWordConfirmsIt(t *testing.T) {
	w := start(t)
	w.think = func(q thought) (string, any, string) {
		if q.what == "learn" {
			return "answer", kept{Keep: true, What: "Dächer decken wir nicht", Tell: "Dächer decken wir nicht.", Title: "Dächer", Covers: "Dächer"}, ""
		}
		return "ask", askIn{Question: "Decken wir Dächer?"}, ""
	}
	say := func(id int64) Topic {
		do[Request](w, "tellAgent", map[string]any{"request": id, "text": "Nein, Dächer decken wir nicht."})
		m, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message WHERE dir='note' AND author='person'`)
		w.ok(err)
		w.learned(m)
		r, err := w.s.request(w.ctx, id)
		w.ok(err)
		x, err := w.s.topic(w.ctx, r.Topic)
		w.ok(err)
		return x
	}
	if x := say(w.came("a@kunde.example", "Dach", "Decken Sie Dächer?")); !x.Released || x.ReleasedBy != "Jana Lindner" || x.Alone || x.Shown {
		t.Fatalf("%+v", x)
	}
	w.ctx = who.As(w.ctx, who.Assistant)
	if x := say(w.came("b@kunde.example", "Dach", "Decken Sie auch ein Garagendach?")); x.Released {
		t.Fatalf("an assistant confirmed it: %+v", x)
	}
	w.ctx = who.As(w.ctx, who.Page)
	read := do[Topic](w, "changeTopic", map[string]any{"title": "Dach", "tell": "Wir machen alles.", "released": false})
	id := w.came("c@kunde.example", "Dach", "Und ein Flachdach?")
	w.ok(w.s.DB.Update(w.ctx, "request", id, store.Set{"topic": read.ID}))
	if x := say(id); x.Released {
		t.Fatalf("one sentence confirmed what was read elsewhere: %+v", x)
	}
}

// A price stands in more than one topic. Whoever changes it sees the other places, and one press changes them all.
func TestTheOldPriceIsNowhereAnyMore(t *testing.T) {
	w := start(t)
	w.think = func(q thought) (string, any, string) {
		return "answer", kept{Keep: true, What: "Eine Stunde kostet 90 €", Tell: "Eine Stunde Maurerarbeit kostet 90 €. Die Anfahrt ist frei."}, ""
	}
	hour := w.topic("Preise", "Eine Stunde Maurerarbeit kostet 78 €. Die Anfahrt ist frei.", false)
	small := w.topic("Kleine Reparaturen", "Wir kommen auch wegen Kleinigkeiten. Wir rechnen mindestens eine Stunde ab, das sind 78 €.", false)
	sack := w.topic("Zement", "Ein Sack Zement kostet 78,00 Euro.", false)
	const now = "Eine Stunde Maurerarbeit kostet 84 €. Die Anfahrt ist frei."
	l := do[OldPrices](w, "oldPrices", map[string]any{"topic": hour.ID, "tell": now}).Still
	if len(l) != 2 || l[0].Topic != small.ID || !l[0].Same || l[0].Would != "Wir rechnen mindestens eine Stunde ab, das sind 84 €." || l[1].Same || l[1].Would != "Ein Sack Zement kostet 84 Euro." {
		t.Fatalf("%+v", l)
	}
	x := do[Topic](w, "changeTopic", map[string]any{"topic": hour.ID, "tell": now, "released": true, "also": []int64{small.ID}})
	tells := func(id int64) string {
		o, err := w.s.topic(w.ctx, id)
		w.ok(err)
		if !o.Released {
			t.Errorf("%s waits for a yes", o.Title)
		}
		return o.Tell
	}
	if len(x.Still) != 1 || x.Still[0].Topic != sack.ID || tells(small.ID) != "Wir kommen auch wegen Kleinigkeiten. Wir rechnen mindestens eine Stunde ab, das sind 84 €." || tells(sack.ID) != sack.Tell {
		t.Fatalf("%+v", x)
	}
	// One step back for both.
	act, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM kit_act WHERE op='changeTopic'`)
	w.ok(err)
	if _, err := w.s.DB.Undo(store.Begin(w.ctx, &store.Act{Op: "undo"}), act); err != nil || tells(hour.ID) != hour.Tell || tells(small.ID) != small.Tell {
		t.Fatal(err, tells(hour.ID), tells(small.ID))
	}
	// Said in passing about a request, it comes as one card that names both.
	id := w.came("a@kunde.example", "Preis", "Was kostet die Stunde?")
	w.ok(w.s.DB.Update(w.ctx, "request", id, store.Set{"topic": hour.ID}))
	do[Request](w, "tellAgent", map[string]any{"request": id, "text": "Eine Stunde kostet jetzt 90 €."})
	m, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message WHERE dir='note' AND author='person'`)
	w.ok(err)
	w.learned(m)
	cards := w.cards("keep")
	var in TopicChange
	if len(cards) != 1 || json.Unmarshal(cards[0].Input, &in) != nil || !slices.Equal(in.Also, []int64{small.ID}) || !strings.Contains(w.s.confirmed(w.ctx, in), "Auch in „Kleine Reparaturen“: Wir rechnen mindestens eine Stunde ab, das sind 90 €.") {
		t.Fatalf("%+v", cards)
	}
	do[any](w, "acceptProposal", map[string]any{"id": cards[0].ID})
	if !strings.Contains(tells(hour.ID), "90 €") || !strings.Contains(tells(small.ID), "90 €") {
		t.Fatal(tells(hour.ID), tells(small.ID))
	}
	// Where answers leave alone, an assistant asks first, also when only the other topic does so.
	do[Topic](w, "trustTopic", map[string]any{"topic": small.ID})
	yes, tell := true, "Eine Stunde Maurerarbeit kostet 95 €."
	if !w.s.confirms(who.As(w.ctx, who.Chat), TopicChange{Topic: hour.ID, Tell: &tell, Released: &yes, Also: []int64{small.ID}}) {
		t.Error("it left without a yes")
	}
}

// An answer lies ready with the old price. Whoever puts in the new one from there has it in the answer, too, at once and
// without a model; where a figure alone would not do, it is written anew.
func TestAnAnswerThatWaitsHasTheNewPrice(t *testing.T) {
	w := start(t)
	hour := w.topic("Preise", "Eine Stunde Maurerarbeit kostet 78 €. Ein Kübel Mörtel kostet 78 €. Die Anfahrt ist frei.", false)
	small := w.topic("Kleine Reparaturen", "Wir rechnen mindestens eine Stunde ab, das sind 78 €.", false)
	text, written := "", 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(hour.ID), ""
		case "write":
			written++
			return "write", writeIn{Text: text, Topics: []int64{hour.ID, small.ID}}, ""
		case "second-look":
			return "answer", Doubts{Statements: []string{}}, ""
		}
		return "answer", kept{}, ""
	}
	ready := func(id int64) (a Answer) {
		l := do[Whole](w, "getRequest", map[string]any{"request": id}).Cards
		if len(l) != 1 || json.Unmarshal(l[0].Input, &a) != nil {
			t.Fatalf("%+v", l)
		}
		return a
	}
	text = "Guten Tag Lena, eine Stunde Maurerarbeit kostet 78 €."
	one := w.came("a@kunde.example", "Gartenmauer", "Was kostet die Stunde?")
	text = "Guten Tag Lena, zwei Stunden kosten 156 €, eine 78 €."
	two := w.came("b@kunde.example", "Zwei Stunden", "Was kosten zwei Stunden?")
	text = "Guten Tag Lena, ja, die Stunde kostet 78 €."
	said := w.came("c@kunde.example", "Stimmt das?", "Kostet die Stunde wirklich 78 €?")

	// The same price stands in the topic for something else: only what is meant changes.
	x := do[OldPrices](w, "oldPrices", map[string]any{"topic": hour.ID, "old": "78 €", "new": "84", "says": "Eine Stunde Maurerarbeit kostet 78 €."})
	if x.Here == nil || !x.Here.Stays || !x.Here.Released || x.Here.Tell != "Eine Stunde Maurerarbeit kostet 84 €. Ein Kübel Mörtel kostet 78 €. Die Anfahrt ist frei." {
		t.Fatalf("%+v", x.Here)
	}
	do[Topic](w, "changeTopic", map[string]any{"topic": hour.ID, "tell": "Eine Stunde Maurerarbeit kostet 78 €. Die Anfahrt ist frei."})
	w.idle()
	x = do[OldPrices](w, "oldPrices", map[string]any{"topic": hour.ID, "old": "78,00 Euro", "new": "84 €"})
	if x.Here.Stays || x.Here.Says != "Eine Stunde Maurerarbeit kostet 78 €." || x.Here.Would != "Eine Stunde Maurerarbeit kostet 84 €." || len(x.Still) != 1 || !x.Still[0].Same {
		t.Fatalf("%+v %+v", x.Here, x.Still)
	}
	written, text = 0, "Guten Tag Lena, neu geschrieben: eine Stunde kostet 84 €."
	do[Topic](w, "changeTopic", map[string]any{"topic": hour.ID, "tell": x.Here.Tell, "also": []int64{small.ID}})
	if a := ready(one); a.Text != "Guten Tag Lena, eine Stunde Maurerarbeit kostet 84 €." || a.Draft != a.Text {
		t.Fatalf("%+v", a)
	}
	w.idle()
	if a, b := ready(two), ready(said); written != 2 || a.Text != text || b.Text != text {
		t.Fatal(written, a.Text, b.Text)
	}
	// One step back, and the answer says what the topic says.
	act, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM kit_act WHERE op='changeTopic'`)
	w.ok(err)
	_, err = w.s.DB.Undo(store.Begin(w.ctx, &store.Act{Op: "undo"}), act)
	w.ok(err)
	if a := ready(one); a.Text != "Guten Tag Lena, eine Stunde Maurerarbeit kostet 78 €." {
		t.Fatal(a.Text)
	}
	if _, err := op.Call[OldPrices](w.ctx, w.s.R, "oldPrices", map[string]any{"topic": hour.ID, "old": "12 €", "new": "14"}); err == nil {
		t.Error("a price that is not there")
	}
}

// However somebody writes a price, it is found, and 78 € is not 178 €.
func TestAPriceIsFound(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	hour := w.topic("Preise", "Eine Stunde Maurerarbeit kostet 78 €.", false)
	w.topic("Kran", "Der Kran kostet 178 Euro am Tag.", false)
	id := w.came("a@kunde.example", "Rechnung", "Warum stehen da € 78,00 drauf?")
	w.came("b@kunde.example", "Rechnung", "Warum 178 Euro?")
	for _, text := range []string{"78 €", "78 Euro", "78€", "€ 78", "78,00 EUR"} {
		if l := do[FoundTopics](w, "findTopics", map[string]any{"text": text}).Topics; len(l) != 1 || l[0].Topic != hour.ID {
			t.Errorf("topics, %s: %+v", text, l)
		}
		if l := do[Requests](w, "findRequests", map[string]any{"q": text}).Requests; len(l) != 1 || l[0].ID != id {
			t.Errorf("requests, %s: %+v", text, l)
		}
	}
}

// Some letters of real people lie with the spam, where nobody looks. The agent does, and takes in only those.
func TestWhatLiesWithTheSpam(t *testing.T) {
	w := start(t)
	var read string
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "junk":
			read = q.text
			return "answer", Meant{Real: []int{2, 9}}, ""
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Kündigt", Lang: "de"}, ""
		}
		return "write", writeIn{Text: "Hallo Eva, das tut uns leid."}, ""
	}
	letter := func(from, id, subject, more, text string) string {
		return "From: " + from + "\nTo: hallo@radwerk.example\nSubject: " + subject + "\nMessage-ID: <" + id + "@x.example>\n" + more + "\n" + text + "\n"
	}
	box := inboxWith(t, w.s, w.box, map[string][]string{"INBOX": nil, "Junk Mail": {
		letter("Bank <a@bank.example>", "1", "Ihr Konto", "", "Bestätigen Sie Ihr Passwort."),
		letter("Eva <eva@kunde.example>", "2", "Beschwerde", "", "Mein Rad ist schon wieder kaputt, ich kündige den Wartungsvertrag."),
		letter("Deals <d@deals.example>", "3", "Angebote", "List-Unsubscribe: <mailto:x@deals.example>\n", "Nur heute."),
	}})
	rule := who.With(w.ctx, who.App(who.Rule, "de"))
	w.ok(w.s.junk(rule, box))
	w.idle()
	if strings.Contains(read, "Nur heute") || !strings.Contains(read, "Passwort") {
		t.Errorf("read: %s", read)
	}
	x := w.only()
	if x.Customer.Email != "eva@kunde.example" || x.Request.State != You || x.Messages[0].Via != junked || !x.Messages[0].claimed() || x.Check == nil {
		t.Fatalf("%+v", x)
	}
	if !slices.ContainsFunc(x.Check.Holds, func(r gate.Reason) bool { return r.Code == "junk" }) {
		t.Fatalf("nobody is told: %+v", x.Check.Holds)
	}
	read = ""
	w.ok(w.s.junk(rule, box)) // once is enough
	if w.idle(); read != "" || len(do[Requests](w, "findRequests", map[string]any{}).Requests) != 1 {
		t.Fatal("read again", read)
	}
	// Where a model answers nothing one can use, whoever is known here comes in all the same.
	think := w.think
	w.think = func(q thought) (string, any, string) {
		if q.what == "junk" {
			return "", nil, "Hm."
		}
		return think(q)
	}
	box = inboxWith(t, w.s, box, map[string][]string{"INBOX": nil, "Spam": {
		letter("Ole <ole@kunde.example>", "6", "Frage", "", "Habt ihr offen?"),
		letter("Eva <eva@kunde.example>", "7", "Klingel", "", "Die Klingel klemmt."),
	}})
	if err := w.s.junk(rule, box); err == nil {
		t.Fatal("nobody read Ole's")
	}
	w.idle()
	if l := do[Requests](w, "findRequests", map[string]any{}).Requests; len(l) != 2 || slices.ContainsFunc(l, func(r Request) bool { return r.Email == "ole@kunde.example" }) {
		t.Fatalf("%+v", l)
	}
	// With no model at all it is the same; the others wait until there is one.
	w.s.AI.URL = ""
	box = inboxWith(t, w.s, box, map[string][]string{"INBOX": nil, "Junk": {
		letter("Eva <eva@kunde.example>", "4", "Noch etwas", "", "Und das Licht geht auch nicht."),
		letter("Ole <ole@kunde.example>", "5", "Frage", "", "Habt ihr offen?"),
	}})
	w.ok(w.s.junk(rule, box))
	w.idle()
	if l := do[Requests](w, "findRequests", map[string]any{}).Requests; len(l) != 3 || slices.ContainsFunc(l, func(r Request) bool { return r.Email == "ole@kunde.example" }) {
		t.Fatalf("%+v", l)
	}
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM x_place WHERE folder='Junk'`); err != nil || n != 0 {
		t.Fatal("nobody would read them", n, err)
	}
}

// Why a card is there is read in one language, whoever reads it.
func TestOneLanguageAtATime(t *testing.T) {
	w := start(t)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Fragt", Lang: "de"}, ""
		}
		return "write", writeIn{Text: "Hallo Lena, ja."}, ""
	}
	id := w.came("lena@kunde.exampel", "Frage", "Habt ihr offen?")
	m := do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Hallo Lena, ja."}).Message
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE message SET state='sent' WHERE id=?`, m)
	w.ok(err)
	w.report(w.out(), "lena@kunde.exampel", "gone")
	w.idle()
	x, err := op.Call[Whole](w.ctx, w.s.R, "getRequest", map[string]any{"request": id})
	w.ok(err)
	raw, err := json.Marshal(x)
	w.ok(err)
	for lang, not := range map[string]string{"de": "There is no address", "en": "kam nicht an"} {
		if got := words.ReadJSON(raw, lang); bytes.Contains(got, []byte(not)) {
			t.Errorf("%s: %s", lang, got)
		}
	}
}

func TestADayOffIsNoWorkingDay(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	same := func(l ...string) (out []wait) {
		for _, x := range l {
			out = append(out, wait{at(x), at(x)})
		}
		return out
	}
	// Three answers in one night of a Saturday, each at once.
	h, ok := habitOf(same("2026-12-17 10:00", "2026-12-18 11:00", "2026-12-21 12:00", "2026-12-19 23:00", "2026-12-19 23:10", "2026-12-19 23:20"))
	if !ok || h.days[time.Saturday] || !h.days[time.Friday] || h.takes != habitTakes {
		t.Fatalf("%v %+v", ok, h)
	}
	if h, _ = habitOf(same("2026-12-17 10:00", "2026-12-18 11:00", "2026-12-12 12:00", "2026-12-19 12:00", "2026-12-21 12:00")); !h.days[time.Saturday] {
		t.Error("open on Saturdays")
	}
}
