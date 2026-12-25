package service

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

// Whoever wants their data gone is told on the page that our mail waits for a word from them (S-101), and what stood
// there before stays.
func TestTheMailThatWaitsIsAnnounced(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Mein Reifen ist immer platt.", "email": "mia@schule.example", "person": true})
	id := w.token(token)
	send := func(text string) {
		do[Sent](w, "sendAnswer", Answer{Request: id, Text: text})
		w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	}
	send("Bring es einfach vorbei.")
	w.adds(srv, token, map[string]any{"text": "Bitte löscht alle meine Daten."})
	w.idle()
	if a := w.at(srv, token); len(a.Turns) != 3 || a.Turns[1].Text != "Bring es einfach vorbei." {
		t.Fatalf("what was said before is gone: %+v", a)
	}
	send("Antworte dafür bitte einmal auf diese Mail, dann löschen wir alles.")
	a := w.at(srv, token)
	if l := a.Turns[len(a.Turns)-1]; !a.Reply || !l.Mailed || l.Text != "" || l.Mine || a.Mail != "m…@schule.example" {
		t.Fatalf("nobody tells them: %+v", a)
	}
	a = w.adds(srv, token, map[string]any{"text": "ist das jetzt gelöscht"})
	if !a.Reply || len(a.Turns) != 5 || !a.Turns[3].Mailed || a.State != "people" {
		t.Fatalf("%+v", a)
	}
}

// A number that cannot be one is asked about, on the first page and on theirs; what was agreed on the phone comes in
// writing where they asked, if somebody wants that, and nobody is told that we call when we did (S-102).
func TestTheNumberAndWhatWasAgreed(t *testing.T) {
	w := start(t)
	srv := w.asks()
	for _, n := range []string{"0171 2233", "0171 99", "+49 151 2345"} {
		var f struct{ Code string }
		if st := w.web(srv, "POST", "/ask/api/new", map[string]any{"text": "Ruft mich sofort an.", "email": n, "person": true}, &f); st != 400 || f.Code != "short-number" {
			t.Errorf("%s: %d %+v", n, st, f)
		}
	}
	token, _ := w.ask(srv, map[string]any{"text": "Der Lenker hat sich beim Fahren verdreht.", "email": "0171 2233444", "person": true})
	id := w.token(token)
	if a := w.at(srv, token); a.Grave != "unsafe" || a.SOS != "112" {
		t.Fatalf("no word of the danger: %+v", a)
	}
	if st := w.web(srv, "POST", "/ask/api/at/"+token, map[string]any{"email": "0171 22"}, nil); st != 400 {
		t.Error("taken: ", st)
	}
	w.idle()
	w.adds(srv, token, map[string]any{"email": "0171 2233445"})
	for _, p := range do[Whole](w, "getRequest", map[string]any{"request": id}).Cards {
		if strings.Contains(p.Title+p.Why, "2233444") {
			t.Errorf("the old number is on the card: %s %s", p.Title, p.Why)
		}
	}
	do[CallNoted](w, "noteCall", CallIn{Request: id})
	if a := w.at(srv, token); a.Missed == "" || a.Again == "" || store.Parse(a.Again).Before(time.Now()) {
		t.Fatalf("when do we try again? %+v", a)
	}
	x := do[CallNoted](w, "noteCall", CallIn{Request: id, Reached: true, Write: true, Text: "Tom holt es Montag um 10."})
	if !x.Writes || x.Call {
		t.Fatalf("%+v", x.Request)
	}
	w.idle()
	do[Sent](w, "sendAnswer", Answer{Request: id, Text: "Abgemacht: Tom holt das Rad am Montag um 10 Uhr."})
	a := w.at(srv, token)
	if l := a.Turns[len(a.Turns)-1]; a.State != "answered" || l.Call || !strings.HasPrefix(l.Text, "Abgemacht") {
		t.Fatalf("%+v", a)
	}
}

// Nobody is here today: that is said, with the day somebody is again, before and after they ask (S-101).
func TestClosedTodayIsSaid(t *testing.T) {
	w := start(t)
	srv := w.asks()
	token, _ := w.ask(srv, map[string]any{"text": "Passt der Schlauch?", "email": "0171 2233444", "person": true})
	var h struct {
		Closed bool
		Opens  string
	}
	at := time.Date(2027, 3, 9, 11, 0, 0, 0, w.s.Config.Zone) // a Tuesday, no holiday near
	was := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = was })
	w.web(srv, "GET", "/ask/api/house", nil, &h)
	if a := w.at(srv, token); h.Closed || a.Closed {
		t.Fatalf("closed on an ordinary day: %+v %+v", h, a)
	}
	for i := range 12 { // people answer on weekdays in the morning
		if d := at.AddDate(0, 0, -7-i); d.Weekday() != time.Sunday && d.Weekday() != time.Saturday {
			in := store.Time(d.Add(-2 * time.Hour))
			r, err := w.s.DB.Insert(w.ctx, "request", store.Set{"customer": 1, "channel": "mail", "state": "done", "at": in, "last_at": in, "token": secret()})
			w.ok(err)
			for _, m := range [][2]string{{"in", in}, {"out", store.Time(d)}} { // first asked, then answered
				_, err := w.s.DB.Insert(w.ctx, "message", store.Set{"request": r, "dir": m[0], "author": "person", "state": "sent", "text": "x", "at": m[1], "files": []int64{}})
				w.ok(err)
			}
		}
	}
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Am 9. und 10. März haben wir geschlossen."})
	w.web(srv, "GET", "/ask/api/house", nil, &h)
	if a := w.at(srv, token); !h.Closed || h.Opens != "2027-03-11" || !a.Closed || a.Opens != h.Opens {
		t.Fatalf("%+v %+v", h, a)
	}
}

// The mail that a message is here sounds like the company, says by when, names whoever gave a name, and says what to
// leave where something may be dangerous; that one leaves at once, at night too. The card says how many get one.
func TestTheReceiptSoundsLikeUs(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	at := func(hour int) { w.s.Config.Zone = time.FixedZone("", (hour-time.Now().UTC().Hour())*3600) }
	at(12)
	set := func(id int64, ago time.Duration, more store.Set) {
		more["waits_since"], more["heard_at"] = store.Time(time.Now().Add(-ago)), ""
		w.ok(w.s.DB.Update(w.ctx, "request", id, more))
	}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	set(id, 25*time.Hour, store.Set{"lang": "de"})
	w.mail("ole@kunde.example", "Kette", "Die Kette springt.")
	two, _ := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM request`)
	why := func() (out string) {
		w.ok(w.s.stillOn(w.s.rule(w.ctx)))
		out, err := store.One[string](w.ctx, w.s.DB, `SELECT why FROM proposal WHERE op='tellWhoWaits'`)
		w.ok(err)
		return out
	}
	set(two, time.Hour, store.Set{"lang": "de"})
	if x := why(); !strings.Contains(x, "Einer Person") {
		t.Fatal(x)
	}
	set(two, 5*time.Hour, store.Set{"lang": "de"})
	if x := why(); !strings.Contains(x, "2 Menschen") {
		t.Fatal(x)
	}
	r := func(lang string) string {
		w.ok(w.s.DB.Update(w.ctx, "request", id, store.Set{"lang": lang}))
		x, err := w.s.request(w.ctx, id)
		w.ok(err)
		text, err := w.s.receipt(w.s.rule(w.ctx), x)
		w.ok(err)
		return text
	}
	for voice, want := range map[string]string{
		"Freundlich, wir duzen.":     "deine Nachricht ist da (Anfrage " + itoa(id) + ").",
		"Wir sagen Sie, nie du.":     "Ihre Nachricht ist da",
		"Kurz und freundlich.":       "die Nachricht ist da",
		"Du bei Kindern, sonst Sie.": "die Nachricht ist da",
	} {
		do[any](w, "changeHouse", map[string]any{"voice": voice})
		if x := r("de"); !strings.Contains(x, want) {
			t.Errorf("%s: %s", voice, x)
		}
	}
	for lang := range sayings {
		x := r(lang)
		if strings.Contains(x, "%!") || !strings.Contains(x, itoa(id)) || !strings.HasPrefix(x, hello[lang]) {
			t.Errorf("%s: %s", lang, x)
		}
		for d := range 10 {
			from := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
			if x := byIn(lang, from.AddDate(0, 0, d).Add(5*time.Hour), from); x == "" || strings.Contains(x, "%!") {
				t.Errorf("%s: %q", lang, x)
			}
		}
	}
	do[any](w, "tellWhoWaits", map[string]any{"hours": 4})
	at(2)
	w.mail("mia@kunde.example", "Akku", "Der Akku raucht und wird heiß.")
	w.ok(w.s.stillOn(w.s.rule(w.ctx)))
	l, err := store.All[string](w.ctx, w.s.DB, `SELECT text FROM message WHERE author='rule' AND dir='between'`)
	if err != nil || len(l) != 1 || !strings.Contains(l[0], "nicht weiter benutzen. Bei Feuer") {
		t.Fatalf("%q %v", l, err)
	}
}

// What the page can say that did not work is there in every language it is read in (S-103): the tables hold the same
// words, or the page does not build, so one of them stands for all.
func TestThePagesFaultsAreTranslated(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/ask/tongues/fr.ts")
	if err != nil {
		t.Fatal(err)
	}
	var said func(e ast.Expr) string
	said = func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, _ := strconv.Unquote(x.Value)
			return strings.ReplaceAll(s, "%d", "{}")
		case *ast.BinaryExpr:
			return said(x.X) + said(x.Y)
		case *ast.CallExpr: // fmt.Sprintf
			return said(x.Args[0])
		}
		return "{}"
	}
	n := 0
	for file, only := range map[string]string{"page.go": "", "selfhelp.go": "takeFile claim", "requests.go": "badAddress", "back.go": "elsewhere"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || only != "" && !slices.Contains(strings.Fields(only), fn.Name.Name) {
				continue
			}
			ast.Inspect(fn, func(x ast.Node) bool {
				c, ok := x.(*ast.CallExpr)
				if !ok {
					return true
				}
				s, ok := c.Fun.(*ast.SelectorExpr)
				if !ok || s.Sel.Name != "New" && s.Sel.Name != "Bad" {
					return true
				}
				if p, ok := s.X.(*ast.Ident); !ok || p.Name != "fault" {
					return true
				}
				for _, l := range strings.Split(said(c.Args[len(c.Args)-1]), "|") {
					if l = strings.TrimSpace(l); l != "" && !strings.Contains(string(raw), "\n  "+strconv.Quote(l)+": ") {
						t.Errorf("%s, %s: %q", file, fn.Name.Name, l)
					}
					n++
				}
				return true
			})
		}
	}
	if n < 30 {
		t.Fatal("nothing read:", n)
	}
}
