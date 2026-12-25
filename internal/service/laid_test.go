package service

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
)

// Somebody says what is wrong with an answer, and the model gives up. The answer from before is there again, but says
// what is missing in it, warns as it did before, and nothing that was said gets lost (S-104).
func TestWhatWasSaidIsNotLost(t *testing.T) {
	w := start(t)
	a := aide{w}
	open := w.topic("Öffnungszeiten", hours, false)
	off := time.Now().In(w.s.Config.Zone).AddDate(0, 0, 8)
	for off.Weekday() != time.Saturday || festive(off) {
		off = off.AddDate(0, 0, 1)
	}
	day := dated(day(off)).De
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Am " + day + " haben wir geschlossen."})
	text, gone := "Hallo Lena, Samstag, "+day+", passt gut, komm gern vorbei.", false
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", sorts(open.ID), ""
		case q.what == "write" && gone:
			panic("the model hangs")
		case q.what == "write":
			return "write", writeIn{Text: text, Topics: []int64{open.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("lena@kunde.example", "Probefahrt", "Kann ich am "+day+" kommen?")
	shut := "Am Samstag, " + day + ", habt ihr geschlossen. Davon sagt die Antwort nichts."
	x := w.only()
	if x.Check == nil || strings.Join(reasons(*x.Check, "shut"), "") != shut || x.Check.Missing != nil {
		t.Fatalf("%+v", x.Check)
	}

	said := "Am " + day + " haben wir zu, frag ob der Dienstag danach passt."
	gone = true
	do[Request](w, "tellAgent", map[string]any{"request": x.Request.ID, "text": said})
	w.idle()
	y := w.only()
	if len(y.Cards) != 1 || y.Cards[0].ID != x.Cards[0].ID || y.Check.Missing == nil || y.Check.Missing.Said != said || y.Check.Missing.Writing {
		t.Fatalf("%+v %+v", y.Cards, y.Check)
	}
	if strings.Join(reasons(*y.Check, "shut"), "") != shut { // that a colleague named the day proves nothing in a text from before
		t.Errorf("%+v", y.Check.Holds)
	}
	d := do[Today](w, "getToday", app.None{}).Decisions
	if len(d) == 0 || d[0].Check == nil || d[0].Check.Missing == nil {
		t.Fatalf("%+v", d)
	}
	// An assistant hears the same, before a yes and in the question for it.
	var l struct{ Proposals []lineCard }
	a.do("listProposals", app.None{}, &l)
	tells1(t, l.Proposals[0].Yes, "fehlt darin", "genau diesen Text")
	tells1(t, a.asks("sendAnswer", map[string]any{"request": x.Request.ID, "text": text}).Text, "Das ist noch nicht drin: „"+said)

	// The model is back: it is caught up with by itself, and once more by hand, without saying it again.
	gone, text = false, "Hallo Lena, am "+day+" haben wir zu. Passt der Dienstag danach?"
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE kit_job SET state='failed', run_at=? WHERE kind='work'`, store.Time(time.Now().Add(-time.Hour)))
	w.ok(err)
	w.ok(w.s.catchUp(w.ctx))
	w.idle()
	z := w.only()
	if len(z.Cards) != 1 || z.Cards[0].ID == x.Cards[0].ID || z.Check.Missing != nil || len(reasons(*z.Check, "shut")) != 0 {
		t.Fatalf("%+v %+v", z.Cards, z.Check)
	}
	if _, err := w.s.tellAgent(w.ctx, TellIn{Request: x.Request.ID}); err == nil {
		t.Error("nothing is missing, and nothing was said")
	}
	gone = true
	do[Request](w, "tellAgent", map[string]any{"request": x.Request.ID, "text": "Schreib ihr auch die Uhrzeit."})
	w.idle()
	gone, text = false, "Hallo Lena, am "+day+" haben wir zu. Passt der Dienstag danach, ab 9 Uhr?"
	do[Request](w, "tellAgent", map[string]any{"request": x.Request.ID, "text": ""})
	w.idle()
	if z = w.only(); len(z.Cards) != 1 || !strings.Contains(string(z.Cards[0].Input), "ab 9 Uhr") || z.Check.Missing != nil {
		t.Fatalf("%+v %+v", z.Cards, z.Check)
	}
	n := 0
	for _, m := range z.Messages {
		if m.Dir == "note" && strings.Contains(m.Text, "Uhrzeit") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("said once, kept %d times", n)
	}
}
