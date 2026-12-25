package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
)

// It names what would end the questions, hands over the words for it, and comes back to see whether it did.
func TestItStaysUntilFewerAsk(t *testing.T) {
	w := start(t)
	parts := w.topic("Ersatzteile", "Welches Teil passt, finden wir über die Rahmennummer heraus. Eine Kette kostet ab 24,90 €.", false)
	who, err := w.s.DB.Insert(w.ctx, "customer", store.Set{"name": "Lena Vogt", "email": "lena@kunde.example", "at": store.Now()})
	w.ok(err)
	asked := func(n int, ago time.Duration) {
		t.Helper()
		for i := range n {
			at := store.Time(time.Now().Add(-ago - time.Duration(i)*3*time.Hour))
			id, err := w.s.DB.Insert(w.ctx, "request", store.Set{"customer": who, "topic": parts.ID, "subject": "Kette", "gist": "Welche Kette passt?", "channel": "mail", "state": "done", "token": fmt.Sprint(ago, i, time.Now().UnixNano()), "at": at, "last_at": at})
			w.ok(err)
			_, err = w.s.DB.Insert(w.ctx, "message", store.Set{"request": id, "dir": "in", "author": "customer", "state": "got", "text": "Welche Kette passt an mein Rad?", "at": at})
			w.ok(err)
		}
	}
	const day = 24 * time.Hour
	asked(1, 40*day)
	asked(1, 20*day)
	asked(9, day)
	says, heard := "Schick uns deine Rahmennummer, dann suchen wir dir die Kette ab 24,90 € heraus.", ""
	w.think = func(q thought) (string, any, string) {
		if q.what != "cause" {
			t.Error("asked for ", q.what)
		}
		heard = q.text
		return "answer", Cause{Cause: "Im Shop steht nicht, welche Kette passt.", End: "Es auf die Seite mit den Ketten schreiben.", Words: says}, ""
	}
	laid := func() []Decision {
		t.Helper()
		w.ok(w.s.waves(w.s.rule(w.ctx)))
		return do[Today](w, "getToday", app.None{}).Decisions
	}
	// What nobody has confirmed goes on no website.
	do[Topic](w, "changeTopic", map[string]any{"topic": parts.ID, "released": false})
	if ready(says, do[TopicWhole](w, "getTopic", map[string]any{"topic": parts.ID}).Topic) != "" {
		t.Error("words for the website that nobody here has confirmed")
	}
	do[Topic](w, "changeTopic", map[string]any{"topic": parts.ID, "released": true})
	l := laid()
	var in EndIn
	if len(l) != 1 || l[0].Card.Kind != "growing" || l[0].Card.Op != "endCause" || json.Unmarshal(l[0].Card.Input, &in) != nil || in.Words != says || in.What != "Es auf die Seite mit den Ketten schreiben." {
		t.Fatalf("%+v", l)
	}

	// The yes means: it is done. Nothing more is said about it until one can see whether it helped.
	do[any](w, "acceptProposal", map[string]any{"id": l[0].Card.ID})
	x := do[TopicWhole](w, "getTopic", map[string]any{"topic": parts.ID})
	if x.EndedN != 9 || x.EndedAt == "" || !strings.HasSuffix(x.Ended, says) || len(laid()) != 0 {
		t.Fatalf("%+v", x.Topic)
	}
	later := func(d time.Duration) {
		t.Helper()
		for _, q := range []string{`UPDATE request SET at=strftime('%Y-%m-%dT%H:%M:%SZ', at, ?)`, `UPDATE topic SET ended_at=strftime('%Y-%m-%dT%H:%M:%SZ', ended_at, ?) WHERE ended_at<>''`} {
			_, _, err := w.s.DB.Exec(w.ctx, q, fmt.Sprintf("-%d seconds", int(d.Seconds())))
			w.ok(err)
		}
	}

	// It did not: as many ask. It thinks again, and knows what was tried.
	later(15 * day)
	asked(8, day)
	says = "Eine Kette kostet nur 19,90 €." // stands nowhere
	l = laid()
	if len(l) != 1 || !strings.Contains(l[0].Card.Title, "immer noch viele: 8 in dieser Woche, vorher 9") || !strings.Contains(heard, "it did not help: Es auf die Seite mit den Ketten schreiben.") {
		t.Fatalf("%+v\n%s", l, heard)
	}
	if in = (EndIn{}); json.Unmarshal(l[0].Card.Input, &in) != nil || in.Words != "" {
		t.Errorf("words for the website with a price from nowhere: %q", in.Words)
	}

	// Said in the talk or on the topic's page, it settles the card too. Now it helps, and it says so.
	do[Topic](w, "endCause", map[string]any{"topic": parts.ID, "what": "Ein Video auf der Seite mit den Ketten"})
	if n := len(laid()); n != 0 {
		t.Fatal(n, " still to decide")
	}
	later(15 * day)
	asked(1, day)
	d := do[Today](w, "getToday", app.None{})
	if len(d.Lessons) != 0 {
		t.Fatalf("%+v", d.Lessons)
	}
	if l = laid(); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	d = do[Today](w, "getToday", app.None{})
	x = do[TopicWhole](w, "getTopic", map[string]any{"topic": parts.ID})
	if len(d.Lessons) != 1 || d.Lessons[0].What != "Das hat geholfen: Nach „Ersatzteile“ hat in dieser Woche nur noch einer gefragt, vorher waren es 8." || x.EndedAt != "" || x.Cause != "" {
		t.Fatalf("%+v %+v", d.Lessons, x.Topic)
	}

	// With few of them one cannot tell yet, and it says that, too.
	do[Topic](w, "endCause", map[string]any{"topic": parts.ID, "what": "Eine Liste"})
	later(15 * day)
	asked(2, day)
	if l = laid(); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	if d = do[Today](w, "getToday", app.None{}); len(d.Lessons) != 2 || d.Lessons[0].What != "Ob es geholfen hat, sieht man noch nicht: Nach „Ersatzteile“ haben in dieser Woche 2 gefragt, vorher waren es 1." {
		t.Fatalf("%+v", d.Lessons)
	}

	// A model that cannot say why keeps nobody from hearing that something broke.
	do[Topic](w, "endCause", map[string]any{"topic": parts.ID, "what": "Eine Liste"})
	later(15 * day)
	asked(7, day)
	pay, calls := w.topic("Bezahlen", "Mit Karte, Lastschrift oder auf Rechnung.", false), 0
	at := parts.ID
	parts.ID = pay.ID
	for range 6 {
		asked(1, time.Minute)
	}
	parts.ID = at
	w.think = func(q thought) (string, any, string) {
		calls++
		return "", nil, "Das weiß ich nicht."
	}
	l = laid()
	if len(l) != 2 || l[0].Card.Kind != "sudden" || l[1].Card.Kind != "growing" || l[1].Card.Op != "endCause" {
		t.Fatalf("%+v", l)
	}
	was := calls
	if laid(); calls != was {
		t.Fatal("it asks the model again and again")
	}
}
