package service

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"

	"github.com/eigen-hq/eigen-service/internal/gate"
)

func TestTwoRequestsBecomeOne(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, false)
	same := int64(0)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			x := sorts(ship.ID)
			if x.Same = same; strings.Contains(q.text, "Anwalt") {
				x.Urgent, x.UrgentWhy = 1, "droht"
			}
			return "answer", x, ""
		case "write":
			if strings.Contains(q.text, "kaputt") && strings.Contains(q.text, "wie lange") {
				return "write", writeIn{Text: "Hallo Lena, zu beidem: Pakete kommen in 2 bis 4 Tagen.", Topics: []int64{ship.ID}}, ""
			}
			return "write", writeIn{Text: "Hallo Lena, der Versand kostet 4,90 €.", Topics: []int64{ship.ID}}, ""
		}
		return "", nil, "?"
	}
	srv := httptest.NewServer(w.s.Handler())
	t.Cleanup(srv.Close)
	do[any](w, "changeHouse", map[string]any{"page": true})
	refused := func(name string, in any, code string) {
		t.Helper()
		if _, err := op.Call[any](w.ctx, w.s.R, name, in); fault.Of(err).Code != code {
			t.Errorf("%s: %v instead of %s", name, err, code)
		}
	}
	list := func(q map[string]any) []Request { return do[Requests](w, "findRequests", q).Requests }

	// She asks on the page, hears nothing, and writes a mail: that it is one matter is told, not done,
	// for nobody has proved on the page whose address it is.
	var f map[string]string
	w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Mein Karton kam kaputt an", "email": "lena@kunde.example", "sure": true}, &f)
	w.idle()
	page := w.only()
	same = page.Request.ID
	w.mail("lena@kunde.example", "Karton", "wie lange dauert ein neues Paket? Sonst geht das zum Anwalt")
	l := list(nil)
	if len(l) != 2 || l[0].Maybe != page.Request.ID || l[0].MaybeGist == "" || l[1].Maybe != 0 {
		t.Fatalf("not told: %+v", l)
	}
	mail := l[0]
	if h := do[Whole](w, "getRequest", map[string]any{"request": mail.ID}).Check.Holds; h[len(h)-1].Code != "twice" && h[len(h)-2].Code != "twice" {
		t.Errorf("holds: %+v", h)
	}
	if n := len(do[Today](w, "getToday", app.None{}).Decisions); n != 2 {
		t.Fatalf("%d decisions", n)
	}

	do[Request](w, "joinRequests", map[string]any{"request": page.Request.ID, "with": mail.ID})
	w.idle()
	x := w.only()
	if x.Request.ID != mail.ID || len(x.Messages) != 2 || !strings.HasPrefix(x.Messages[0].Text, "Mein Karton") || x.Request.State != You || x.Request.WaitsSince != page.Request.WaitsSince || x.Request.Maybe != 0 || len(x.Request.Kinds) != 1 {
		t.Fatalf("joined: %+v", x)
	}
	if len(x.Cards) != 1 || !strings.Contains(string(x.Cards[0].Input), "zu beidem") || len(x.Others) != 0 {
		t.Fatalf("one answer to both: %+v", x.Cards)
	}
	// Either number leads there: for people, for assistants, and in the subject of a mail.
	if y := do[Whole](w, "getRequest", map[string]any{"request": page.Request.ID}); y.Request.ID != mail.ID {
		t.Errorf("%d leads to %d", page.Request.ID, y.Request.ID)
	}
	if l := list(map[string]any{"text": "#" + itoa(page.Request.ID)}); len(l) != 1 || l[0].ID != mail.ID {
		t.Errorf("searched: %+v", l)
	}
	w.mail("lena@kunde.example", "Re: Karton [#"+itoa(page.Request.ID)+"]", "Und wie lange noch?")
	if x = w.only(); len(x.Messages) != 3 {
		t.Errorf("%d messages", len(x.Messages))
	}

	// Whoever has the page's link reads what was said there before, and nothing of the mails.
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	x = w.only()
	w.ok(w.s.deliver(w.ctx, sendJob{x.Messages[3].ID}))
	var a Asked
	w.web(srv, "GET", "/ask/api/at/"+f["token"], nil, &a)
	if !a.Shut || a.Number != page.Request.ID || len(a.Turns) != 1 || !a.Turns[0].Mine || a.State != "answered" || !strings.HasPrefix(a.Mail, "l…@") {
		t.Errorf("their page: %+v", a)
	}
	if st := w.web(srv, "POST", "/ask/api/at/"+f["token"], map[string]any{"text": "Was steht denn da?"}, nil); st != 409 || len(w.only().Messages) != 4 {
		t.Errorf("written on there: %d", st)
	}

	// She calls about it, and a colleague notes it down: that is one matter without anybody's press.
	same = mail.ID
	call := do[Request](w, "createRequest", map[string]any{"text": "fragt noch einmal nach dem Karton", "email": "lena@kunde.example"})
	w.idle()
	if x = w.only(); len(x.Messages) != 5 || x.Messages[4].Came != call.ID || x.Request.Channel != ByMail || x.Request.State != You || len(x.Cards) != 1 {
		t.Fatalf("the call: %+v", x)
	}
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID})
	w.ok(w.s.deliver(w.ctx, sendJob{w.only().Messages[5].ID}))

	// Two from the page: both links end there, also that of the one that stays.
	same = 0
	var one, two map[string]string
	w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Passt der Korb?", "email": "tom@kunde.example", "sure": true}, &one)
	w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Passt der Korb auch hinten?", "email": "tom@kunde.example", "sure": true}, &two)
	w.idle()
	l = list(map[string]any{"email": "tom@kunde.example"})
	refused("joinRequests", map[string]any{"request": l[0].ID, "with": mail.ID}, "two-customers")
	do[Request](w, "joinRequests", map[string]any{"request": l[0].ID, "with": l[1].ID})
	w.idle()
	if l = list(map[string]any{"email": "tom@kunde.example"}); len(l) != 1 {
		t.Fatalf("%+v", l)
	}
	joined := do[Whole](w, "getRequest", map[string]any{"request": l[0].ID})
	do[any](w, "acceptProposal", map[string]any{"id": joined.Cards[0].ID})
	refused("partRequests", map[string]any{"request": joined.Messages[1].Came}, "one-leaves")
	for _, token := range []string{one["token"], two["token"]} {
		a = Asked{}
		if w.web(srv, "GET", "/ask/api/at/"+token, nil, &a); !a.Shut || len(a.Turns) != 1 {
			t.Errorf("%+v", a)
		}
	}

	// Counted, the two are one.
	if n := do[Span](w, "getNumbers", map[string]any{}); n.Went.Came != 2 || n.Went.ByUs != 3 || len(n.Topics) != 1 || n.Topics[0].Came != 2 || n.Topics[0].Title != "Versand" || n.Before.Came != 0 || n.Oldest != n.To {
		t.Errorf("numbers: %+v", n)
	}
	refused("getNumbers", map[string]any{"from": "2026-12-31", "to": "2026-12-01"}, "input")
	refused("getNumbers", map[string]any{"from": "letzten Montag"}, "input")

	// Two matters after all: each is on its own again, and gets its own answer.
	do[Request](w, "partRequests", map[string]any{"request": page.Request.ID})
	w.idle()
	for id, n := range map[int64]int{page.Request.ID: 2, mail.ID: 5} {
		x := do[Whole](w, "getRequest", map[string]any{"request": id})
		// What left while they were one is told, and the answer it writes now waits for someone.
		if n == 2 && (x.Check == nil || !slices.ContainsFunc(x.Check.Holds, func(h gate.Reason) bool { return h.Code == "undone" }) || !strings.Contains(x.Messages[1].Text, "zu beidem")) {
			t.Errorf("what left before: %+v", x)
		}
		if x.Request.ID != id || len(x.Messages) != n || n == 2 && (x.Request.State != You || len(x.Cards) != 1 || x.Request.WaitsSince != page.Request.WaitsSince) || n == 5 && x.Request.State != Waiting {
			t.Errorf("parted: %+v", x)
		}
	}
	a = Asked{}
	if w.web(srv, "GET", "/ask/api/at/"+f["token"], nil, &a); a.Shut || len(a.Turns) != 1 {
		t.Errorf("their page again: %+v", a)
	}

	// What was joined goes with the one it went into, not before it and not after.
	left := func() int {
		n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM request r JOIN customer c ON c.id=r.customer WHERE c.email='tom@kunde.example'`)
		w.ok(err)
		return n
	}
	for _, settled := range []bool{false, true} {
		old := store.Set{"last_at": "2024-01-01T00:00:00.000Z", "done_at": "2024-01-01T00:00:00.000Z"}
		if settled {
			old["state"] = Done
			w.ok(w.s.DB.Update(w.ctx, "request", l[0].ID, old))
		} else {
			w.ok(w.s.DB.Update(w.ctx, "request", joined.Messages[1].Came, old))
		}
		do[any](w, "forgetAfter", map[string]any{"months": 12})
		w.ok(w.s.forgetOld(w.ctx))
		if n := left(); n != map[bool]int{false: 2, true: 0}[settled] {
			t.Errorf("settled %v: %d left", settled, n)
		}
	}

	// Closed while it was being written, and that taken back: it is written on.
	w.mail("ida@kunde.example", "Korb", "Passt der Korb?")
	r := list(map[string]any{"email": "ida@kunde.example"})[0]
	w.ok(w.s.Desk.Drop(w.ctx, ref(r.ID), ""))
	w.ok(w.s.DB.Update(w.ctx, "request", r.ID, store.Set{"state": Working}))
	do[Request](w, "closeRequest", map[string]any{"request": r.ID})
	act, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM kit_act WHERE op='closeRequest'`)
	w.ok(err)
	_, err = w.s.DB.Undo(store.Begin(w.ctx, &store.Act{Op: "undo"}), act)
	w.ok(err)
	w.ok(w.s.catchUp(w.ctx))
	w.idle()
	if x := do[Whole](w, "getRequest", map[string]any{"request": r.ID}); x.Request.State != You || len(x.Cards) != 1 {
		t.Errorf("not written on: %+v", x)
	}
}

// What lies with a person outlives joining and parting, and nothing about it leaves alone.
func TestJoiningSettlesNothing(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		switch {
		case q.what == "sort":
			return "answer", sorts(ship.ID), ""
		case q.what != "write":
			return "answer", Doubts{}, ""
		case strings.Contains(q.text, "umbuchen") && !strings.Contains(q.text, "Still open"):
			return "handOver", handIn{What: "Die Lieferung umbuchen", Found: "Sie will Freitag."}, ""
		}
		return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	w.mail("lena@kunde.example", "Lieferung", "Bitte umbuchen auf Freitag")
	first := w.only()
	if len(first.Cards) != 1 || first.Request.State != You {
		t.Fatalf("no task: %+v", first)
	}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	var second Request
	for _, r := range do[Requests](w, "findRequests", map[string]any{}).Requests {
		if r.ID != first.Request.ID {
			second = r
		}
	}
	do[Topic](w, "trustTopic", map[string]any{"topic": ship.ID})
	if left := do[Whole](w, "getRequest", map[string]any{"request": second.ID}).Messages; len(left) == 2 {
		w.ok(w.s.deliver(w.ctx, sendJob{left[1].ID}))
	} else {
		t.Fatalf("not answered alone: %+v", left)
	}
	do[Request](w, "joinRequests", map[string]any{"request": second.ID, "with": first.Request.ID})
	w.idle()
	x := w.only()
	if x.Request.State != You || len(x.Cards) != 1 || x.Check == nil || !slices.ContainsFunc(x.Check.Holds, func(h gate.Reason) bool { return h.Code == "undone" && strings.Contains(h.Says, "umbuchen") }) {
		t.Fatalf("the task is gone: %+v", x)
	}
	do[Request](w, "partRequests", map[string]any{"request": second.ID})
	w.idle()
	x = do[Whole](w, "getRequest", map[string]any{"request": first.Request.ID})
	if x.Request.State != You || len(x.Cards) != 1 || !strings.Contains(x.Cards[0].Why+x.Cards[0].Title, "umbuchen") {
		t.Fatalf("the task is gone after parting: %+v", x)
	}
}
