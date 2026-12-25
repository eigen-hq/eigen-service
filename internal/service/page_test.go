package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// open is the page of a company, and what it says about a question asked there.
func (w *world) ask(srv *httptest.Server, in map[string]any) (token string, a Asked) {
	w.Helper()
	var got map[string]string
	if st := w.web(srv, "POST", "/ask/api/new", in, &got); st != 200 || got["token"] == "" {
		w.Fatal(st, got)
	}
	w.idle()
	return got["token"], w.at(srv, got["token"])
}

func (w *world) at(srv *httptest.Server, token string) (a Asked) {
	w.Helper()
	if st := w.web(srv, "GET", "/ask/api/at/"+token, nil, &a); st != 200 {
		w.Fatal(st)
	}
	return a
}

// Once a person has it, it stays with one until their words are there, and those are signed once.
func TestAPersonHasIt(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		return "write", writeIn{Text: "Hallo Lena, ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	// Asked for a person from the start: the AI answers nothing, though it may.
	token, a := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "name": "Lena", "email": "lena@kunde.example", "person": true})
	x := w.only()
	if a.State != "people" || !a.Unsent || x.Request.State != You || x.Check.Holds[0].Code != string(gate.Person) {
		t.Fatalf("%+v %+v", a, x.Check)
	}
	// While the agent reads what they add, and while the answer can still be recalled.
	w.ok(w.s.DB.Update(w.ctx, "request", x.Request.ID, store.Set{"state": Working, "kinds": []gate.Kind{}}))
	if a = w.at(srv, token); a.State != "people" {
		t.Fatalf("it fell back to the machine: %+v", a)
	}
	w.ok(w.s.DB.Update(w.ctx, "request", x.Request.ID, store.Set{"state": You}))
	do[Sent](w, "sendAnswer", Answer{Request: x.Request.ID, Text: "Hallo Lena, ab 80 €.\n\nViele Grüße, Jana"})
	if a = w.at(srv, token); a.State != "people" || len(a.Turns) != 1 {
		t.Fatalf("on its way: %+v", a)
	}
	m := w.out()
	if m.Signature != "Radwerk Lindner\n\nDas ganze Gespräch: "+w.s.Config.URL+"/ask/"+token {
		t.Fatalf("signed: %q", m.Signature)
	}
	w.ok(w.s.deliver(w.ctx, sendJob{m.ID}))
	if a = w.at(srv, token); a.State != "answered" || a.Unsent || a.Turns[1].By != "Jana" {
		t.Fatalf("%+v", a)
	}
	// Whoever wrote a mail last gets no link: what we answer to that does not stand there.
	if _, err := w.s.DB.Insert(w.ctx, "message", store.Set{"request": x.Request.ID, "dir": "in", "author": "customer", "via": string(ByMail), "text": "Danke", "files": []int64{}, "at": store.Now()}); err != nil {
		t.Fatal(err)
	}
	do[Sent](w, "sendAnswer", Answer{Request: x.Request.ID, Text: "Gern."})
	if m = w.out(); m.Signature != "Viele Grüße\nJana Lindner\nRadwerk Lindner" {
		t.Fatalf("signed: %q", m.Signature)
	}
}

func TestSigned(t *testing.T) {
	for text, want := range map[string][3]bool{
		"Ab 80 €.":                                 {},
		"Ab 80 €.\n\nViele Grüße\nJana":            {true, true},
		"Ab 80 €.\n\nLiebe Grüße, Jana Lindner":    {true, true},
		"Ab 80 €.\nLG Jana":                        {true, true},
		"Ab 80 €.\n\nMit freundlichen Grüßen":      {true},
		"Ab 80 €.\n\nBis Samstag\nJana":            {false, true},
		"Bis dann\nDeine Jana":                     {true, true},
		"Viele Grüße\nJana\nRadwerk Lindner":       {true, true, true},
		"Ab 80 €.\n\nKind regards,\nJana":          {true, true},
		"Fragen dazu beantwortet gern Jana":        {},
		"Grüße bitte Paul. Sein Rad ist fertig.":   {},
		"Das Rad ist fertig. Viele Grüße an Paul!": {},
	} {
		if a, b, c := signed(text, "Jana Lindner", "Radwerk Lindner"); [3]bool{a, b, c} != want {
			t.Errorf("%q: greets %v, named %v, house %v", text, a, b, c)
		}
	}
}

// Before anything is out, whoever typed the address puts it right; afterwards the link lies in a mail.
func TestTheAddressIsPutRight(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	token, a := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "name": "Lena", "email": "lena@kunde.example"})
	at := "/ask/api/at/" + token
	if !a.Unsent || a.State != "people" {
		t.Fatalf("%+v", a)
	}
	var d Doubt
	if w.web(srv, "POST", at, map[string]any{"email": "lena@gmail"}, &d); d.Meant != "lena@gmail.com" || w.only().Customer.Email != "lena@kunde.example" {
		t.Fatalf("%+v", d)
	}
	was := w.only().Customer.ID
	if w.web(srv, "POST", at, map[string]any{"email": "lena.wolf@kunde.example"}, &a); a.Mail != "l…@kunde.example" || w.only().Customer.Email != "lena.wolf@kunde.example" || w.only().Customer.ID != was {
		t.Fatalf("%+v %+v", a, w.only().Customer)
	}
	// Someone we know has that address: the question is theirs, and nothing else of the two mixes.
	w.mail("paul@kunde.example", "Helm", "Passt der Helm?")
	w.web(srv, "POST", at, map[string]any{"email": "paul@kunde.example"}, &a)
	r, err := w.s.byToken(w.ctx, token)
	if err != nil || r.Email != "paul@kunde.example" || r.State != You {
		t.Fatalf("%+v %v", r, err)
	}
	do[Sent](w, "sendAnswer", Answer{Request: r.ID, Text: "Ab 80 €."})
	w.ok(w.s.deliver(w.ctx, sendJob{w.out().ID}))
	w.web(srv, "POST", at, map[string]any{"email": "eve@kunde.example"}, nil)
	if a = w.at(srv, token); a.Unsent {
		t.Fatalf("%+v", a)
	}
	if r, _ = w.s.byToken(w.ctx, token); r.Email != "paul@kunde.example" {
		t.Fatal("moved after the answer was out: ", r.Email)
	}
}

// Whoever leaves a number wants a call: a person hears that first, and what was said there stays here.
func TestTheyWantACall(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", sorts(ship.ID), ""
		}
		return "write", writeIn{Text: "Ab 80 € ist der Versand kostenlos.", Topics: []int64{ship.ID}}, ""
	}
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	q := map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "0341 555 01 23"}
	if st := w.web(srv, "POST", "/ask/api/new", q, nil); st != 400 {
		t.Fatal("only for a person", st)
	}
	q["person"] = true
	token, a := w.ask(srv, q)
	x := w.only()
	if a.State != "people" || a.Mail != "" || a.Phone != "… 123" || x.Request.State != You || x.Customer.Phone != "0341 555 01 23" || x.Request.Name != "0341 555 01 23" || x.Request.Gist != "Möchte angerufen werden, 0341 555 01 23: Fragt nach dem Versand" {
		t.Fatalf("%+v %+v", a, x.Request)
	}
	if got := do[Sent](w, "sendAnswer", Answer{Request: x.Request.ID, Text: "Mit ihr gesprochen, sie ist unsicher."}); !got.Told {
		t.Fatalf("%+v", got)
	}
	if a = w.at(srv, token); a.State != "people" || len(a.Turns) != 1 {
		t.Fatalf("nobody has told them yet: %+v", a)
	}
	if h := do[House](w, "changeHouse", map[string]any{"phone": " 0341  12345 "}); h.Phone != "0341 12345" {
		t.Fatal(h.Phone)
	}
	var h map[string]any
	if w.web(srv, "GET", "/ask/api/house", nil, &h); h["phone"] != "0341 12345" {
		t.Fatal(h)
	}
}

// By when it comes is what people here did before, and nothing where nobody knows.
func TestItSaysByWhen(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	defer func(was func() time.Time) { now = was }(now)
	now = func() time.Time { return time.Date(2026, 11, 18, 8, 0, 0, 0, w.s.Config.Zone) } // a Wednesday
	do[House](w, "changeHouse", map[string]any{"page": true})
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	token, a := w.ask(srv, map[string]any{"text": "Ab wann ist der Versand umsonst?", "email": "lena@kunde.example"})
	if a.State != "people" || a.Usually != "" || a.Late {
		t.Fatalf("nobody knows: %+v", a)
	}
	c := w.only().Customer.ID
	for i := range 12 {
		in := time.Date(2026, 11, 2+i, 9, 0, 0, 0, w.s.Config.Zone)
		if wd := in.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		id, err := w.s.DB.Insert(w.ctx, "request", store.Set{"customer": c, "channel": ByMail, "token": secret(), "state": Done, "at": store.Time(in), "last_at": store.Time(in)})
		w.ok(err)
		for _, m := range []store.Set{{"dir": "in", "author": "customer", "at": store.Time(in)}, {"dir": "out", "author": "person", "state": "sent", "at": store.Time(in.Add(5 * time.Hour))}} {
			m["request"], m["text"], m["files"] = id, "x", []int64{}
			_, err = w.s.DB.Insert(w.ctx, "message", m)
			w.ok(err)
		}
	}
	w.ok(w.s.DB.Update(w.ctx, "request", w.token(token), store.Set{"waits_since": store.Time(now())}))
	if a = w.at(srv, token); a.Usually != "bis heute Nachmittag" || a.Late {
		t.Fatalf("%+v", a)
	}
	// Nobody is there for some days: it comes after them.
	if _, err := w.s.DB.Insert(w.ctx, "notice", store.Set{"text": "Bis Donnerstag haben wir geschlossen.", "starts": "2026-11-16", "ends": "2026-11-19", "at": store.Now()}); err != nil {
		t.Fatal(err)
	}
	if a = w.at(srv, token); a.Usually != "bis Freitagnachmittag" {
		t.Fatalf("%+v", a)
	}
	now = func() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, w.s.Config.Zone) }
	if a = w.at(srv, token); a.Usually != "" || !a.Late {
		t.Fatalf("it takes longer than it mostly does: %+v", a)
	}
}

func (w *world) token(token string) int64 {
	r, err := w.s.byToken(w.ctx, token)
	w.ok(err)
	return r.ID
}

// The page speaks for companies that say du and for those that say Sie, so it addresses nobody.
func TestThePageAddressesNobody(t *testing.T) {
	german := regexp.MustCompile("\\bt\\((\"[^\"]*\"|`[^`]*`)|fault\\.(?:Bad|New)\\((?:\\d+, *\"[a-z-]+\",)?\\s*(\"[^\"]*\")")
	says := regexp.MustCompile(`(?i)(^|[^\pL])(du|dir|dich|dein(e[mnrs]?)?|ihnen|(schick|schreib|versuch|such|klick|lade?|wähle?|antworte|häng|lass|nimm|gib) )`)
	files, err := filepath.Glob("../../web/src/ask/*.*")
	if err != nil || len(files) < 5 {
		t.Fatal(files, err)
	}
	// Nor in the languages where that is one word: vous, usted, Lei, uw, Państwo, você.
	for lang, you := range map[string]string{"fr": "vous|votre|vos|tu|ton|tes", "es": "usted|ustedes|su|sus|tu|tus", "it": "lei|suo|sua|vostr[aoei]|tuo|tua", "nl": "u|uw|je|jij|jouw", "pl": "pan|pani|państw[oau]|twój|twoje|twoja", "pt": "seu|sua|você|teu|tua"} {
		raw, err := os.ReadFile("../../web/src/ask/tongues/" + lang + ".ts")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?i)": "(?:[^"]*[^\pL"])?(?:`+you+`)(?:[^\pL"][^"]*)?",`).FindAllString(string(raw), -1) {
			t.Errorf("%s: %s", lang, m)
		}
	}
	for _, f := range append(files, "page.go", "selfhelp.go") {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range german.FindAllStringSubmatch(string(raw), -1) {
			if x := m[1] + m[2]; says.MatchString(x) {
				t.Errorf("%s: %s", filepath.Base(f), x)
			}
		}
	}
}

// The page reads in both languages. A translation that says something else than we do does not show.
func TestThePageInTheOtherLanguage(t *testing.T) {
	w := start(t)
	w.idle() // its clock has had its first look
	w.speaks = true
	ship := w.topic("Versand", shipping, false)
	do[any](w, "showTopic", map[string]any{"topic": ship.ID})
	do[House](w, "changeHouse", map[string]any{"page": true, "hello": "Was gibt es?"})
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Heute ist geschlossen."})
	asked, price := 0, "€3.90"
	w.think = func(q thought) (string, any, string) {
		if q.what != "tongue" {
			t.Error(q.what)
		}
		switch asked++; {
		case strings.Contains(q.system, "Was gibt es?") || strings.Contains(q.text, "Was gibt es?"):
			return "answer", Tongue{Title: "What is it?"}, ""
		case strings.Contains(q.text, "geschlossen"):
			return "answer", Tongue{Translation: "We are closed today."}, ""
		}
		return "answer", Tongue{"Shipping", "Shipping costs " + price + ". From €80 it is free. Parcels arrive in 2 to 4 days."}, ""
	}
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	type house struct {
		Hello, Lang string
		Often       []Shown
		Notices     []struct {
			Text, Lang string
			Today      bool
		}
	}
	see := func(lang string) (h house) {
		r, _ := http.NewRequest("GET", srv.URL+"/ask/api/house", nil)
		r.Header.Set("Accept-Language", lang)
		res, err := http.DefaultClient.Do(r)
		w.ok(err)
		defer res.Body.Close()
		w.ok(json.NewDecoder(res.Body).Decode(&h))
		return h
	}
	if h := see("en"); h.Hello != "Was gibt es?" || h.Lang != "de" || h.Often[0].Lang != "de" || !h.Notices[0].Today {
		t.Fatalf("before it is there: %+v", h)
	}
	// A price that is not ours: the original stays, and it is not asked for again and again.
	w.ok(w.s.tongues(w.ctx))
	w.ok(w.s.tongues(w.ctx))
	if h := see("en"); asked != 4 || h.Hello != "What is it?" || h.Lang != "en" || h.Often[0].Text != shipping || h.Often[0].Lang != "de" || h.Notices[0].Text != "We are closed today." {
		t.Fatalf("%d %+v", asked, h)
	}
	price = "€4.90"
	do[Topic](w, "changeTopic", map[string]any{"topic": ship.ID, "title": "Lieferung"})
	w.ok(w.s.tongues(w.ctx))
	if h := see("en"); asked != 5 || h.Often[0].Title != "Shipping" || h.Often[0].Lang != "en" {
		t.Fatalf("%d %+v", asked, h)
	}
	if h := see("de"); h.Hello != "Was gibt es?" || h.Often[0].Title != "Lieferung" {
		t.Fatalf("%+v", h)
	}
	// They find it in the words they type.
	if l, err := w.s.fittingIn(w.ctx, "en", "How much is shipping?", 3); err != nil || len(l) != 1 || l[0].Lang != "en" {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestTheExampleInEnglish(t *testing.T) {
	for _, x := range demoTopics {
		if !x.released || x.title == "Bezahlen im Shop" {
			continue
		}
		if off := unlike(Tongue{x.title, x.tell}, demoEnglish[x.title]); len(off) > 0 {
			t.Errorf("%s: %q", x.title, off)
		}
	}
	n := "Am " + demoDay(now().AddDate(0, 0, 4)) + " schließt die Werkstatt schon um 14 Uhr, wir machen Inventur. Der Laden bleibt offen."
	if off := unlike(Tongue{Translation: n}, demoTongue("Title: \n\n"+n)); len(off) > 0 {
		t.Error(n, off)
	}
}
