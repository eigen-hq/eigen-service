package service

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
)

// Nobody waits for a model: while it thinks, a person closes a request or answers it by hand. That stays, whether the
// model fails in the end or takes it for no request at all (S-128).
func TestAPersonIsFaster(t *testing.T) {
	for name, by := range map[string]struct {
		op   string
		in   map[string]any
		says func() (string, any, string)
		now  State
	}{
		"closed, and the model fails":         {"closeRequest", map[string]any{}, func() (string, any, string) { panic("the model hangs") }, Done},
		"answered, and it sees no request":    {"sendAnswer", map[string]any{"text": "Hallo Lena, ab 80 €."}, func() (string, any, string) { return "answer", Sorted{Gist: "Fragt nach dem Versand", Lang: "de"}, "" }, Waiting},
		"answered, and it would have written": {"sendAnswer", map[string]any{"text": "Hallo Lena, ab 80 €."}, func() (string, any, string) { return "answer", sorts(0), "" }, Waiting},
	} {
		t.Run(name, func(t *testing.T) {
			w := start(t)
			w.think = func(q thought) (string, any, string) {
				if q.what != "sort" {
					t.Errorf("no %s for what a person has answered", q.what)
					return "", nil, "?"
				}
				by.in["request"] = int64(1001)
				do[any](w, by.op, by.in)
				return by.says()
			}
			w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
			if x := w.only(); x.Request.State != by.now || len(x.Cards) != 0 {
				t.Errorf("%s, %d cards", x.Request.State, len(x.Cards))
			}
		})
	}
}

// Lea answers, and writes down in the topic what customers may know while the agent still learns from that answer. Her
// words stay as they are, and it reads them before it says what is new (S-128).
func TestItLearnsNothingOverAPerson(t *testing.T) {
	const theirs = "Das Musterhaus ist samstags von 10 bis 14 Uhr offen, im Januar ist es zu."
	w := start(t)
	var topic int64
	var heard []string
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", Sorted{Request: true, Gist: "Will das Musterhaus ansehen", Lang: "de", NewTopic: "Musterhaus", NewCovers: "Wann man es ansehen kann"}, ""
		case "learn":
			if heard = append(heard, q.text); len(heard) > 1 {
				return "answer", kept{}, ""
			}
			do[Topic](w, "changeTopic", map[string]any{"topic": topic, "tell": theirs})
			return "answer", kept{Keep: true, What: "Samstags von 10 bis 14 Uhr", Tell: "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen."}, ""
		}
		return "ask", askIn{Question: "Wann ist das Musterhaus offen?"}, ""
	}
	id := w.came("lena@kunde.example", "Musterhaus", "Wann ist das Musterhaus offen?")
	topic = w.only().Request.Topic
	w.learned(do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Guten Tag,\n\ndas Musterhaus ist samstags von 10 bis 14 Uhr offen."}).Message)
	if x, err := w.s.topic(w.ctx, topic); err != nil || x.Tell != theirs || !x.Released {
		t.Errorf("%q, confirmed: %v, %v", x.Tell, x.Released, err)
	}
	if len(heard) != 2 || !strings.Contains(heard[1], theirs) {
		t.Errorf("%d times: %q", len(heard), heard)
	}
}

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

// Told to add one thing to an answer that lies ready, the agent keeps what stood in it, also what no topic says: it is
// not refused for that, and whoever reads it sees it marked.
func TestARewriteKeepsWhatStoodThere(t *testing.T) {
	w := start(t)
	back := w.topic("Rückgabe", "Ungefahrene Räder nehmen wir 30 Tage lang zurück.", false)
	was, now := "Hallo Greta, das tut mir leid. Der richtige Schlauch kostet dich nichts, sonst sind es 7,90 €.", "Hallo Greta, das tut mir leid. Der richtige Schlauch kostet dich nichts, sonst sind es 7,90 €. Er ist bald bei dir."
	wrote := 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(back.ID), ""
		case "write":
			if wrote++; wrote == 1 {
				return "ask", askIn{Question: "Was sagen wir Greta?"}, ""
			}
			return "write", writeIn{Text: now, Topics: []int64{back.ID}}, ""
		}
		return "answer", Doubts{}, ""
	}
	w.mail("greta@kunde.example", "Falscher Schlauch", "Ihr habt mir den falschen Schlauch geschickt.")
	id := w.only().Request.ID
	do[any](w, "prepareAnswer", map[string]any{"request": id, "text": was})
	do[any](w, "tellAgent", map[string]any{"request": id, "text": "sag noch, dass er bald da ist"})
	w.idle()
	x := w.only()
	if got := laid(x).Text; wrote != 2 || got != now {
		t.Fatalf("asked %d times, and it says %q", wrote, got)
	}
	if x.Check == nil || len(reasons(*x.Check, "open-facts")) == 0 {
		t.Errorf("nobody marks what stands nowhere: %+v", x.Check)
	}
}

// A lawyer who asks for an invoice is no legal case, by mail and on the page.
func TestATitleBelowIsNoCase(t *testing.T) {
	text := "Kann ich die Rechnung noch einmal bekommen?\n\nMit freundlichen Grüßen\nDr. Miriam Falk\nRechtsanwältin"
	if l := byWords([]Message{{ID: 1, Dir: "in", Text: text}}, 0); len(l) > 0 {
		t.Errorf("%v", l)
	}
	if l := byWords([]Message{{ID: 1, Dir: "in", Text: "Sonst schreibt euch meine Rechtsanwältin."}}, 0); len(l) != 1 {
		t.Errorf("%v", l)
	}
}
