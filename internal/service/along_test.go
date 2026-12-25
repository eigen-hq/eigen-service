package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// What a person gave to a topic goes along by itself, and nothing else does.
func TestWhatGoesAlong(t *testing.T) {
	w := start(t)
	back := w.topic("Rückgabe", "Was nicht passt, nehmen wir 30 Tage lang zurück. Dafür gibt es ein Formular.", true)
	form, other := w.file("Rückgabe.txt", "Was geht zurück?"), w.file("Gehälter.txt", "Nur für uns")
	back = do[Topic](w, "changeTopic", map[string]any{"topic": back.ID, "files": []int64{form}})
	if len(back.Files) != 1 || back.Files[0].Name != "Rückgabe.txt" || !back.Released || !back.Alone {
		t.Fatalf("%+v", back)
	}
	send, heard := []int64{form}, ""
	text := "Hallo Lena, 30 Tage lang geht das. Das Formular findest du im Anhang."
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(back.ID), ""
		case "write":
			if !strings.Contains(q.text, "Files that can go along, by number: "+itoa(form)+": Rückgabe.txt") {
				t.Error("it does not know of the file")
			}
			if q.round > 0 {
				heard = q.last
			}
			return "write", writeIn{Text: text, Topics: []int64{back.ID}, Files: send}, ""
		case "second-look":
			if !strings.Contains(q.text, "Attached to it: Rückgabe.txt.") {
				t.Error("whoever reads it over does not know of the file")
			}
			return "answer", Doubts{Statements: []string{}}, ""
		}
		return "answer", kept{}, ""
	}
	w.mail("lena@kunde.example", "Helm", "Wie gebe ich den Helm zurück?")
	x := w.only()
	if len(x.Messages) != 2 || x.Messages[1].Author != "agent" || len(x.Messages[1].Files) != 1 || x.Messages[1].Files[0].ID != form {
		t.Fatalf("%+v %+v", x.Messages, x.Check)
	}

	// Said, but forgotten: it hears so, and hands in the same: a person sees what is missing.
	send = nil
	w.mail("b@kunde.example", "Helm", "Wie gebe ich den Helm zurück?")
	d := do[Today](w, "getToday", app.None{}).Decisions
	if !strings.Contains(heard, "nothing is attached") || len(d) != 1 || d[0].Check.Holds[0].Code != "nothing-attached" || d[0].Check.Speaks != "im Anhang" {
		t.Fatalf("%s %+v", heard, d)
	}
	// A file of ours that no topic has never leaves, whatever a customer talks it into.
	send, heard = []int64{other}, ""
	w.mail("c@kunde.example", "Helm", "Hängt bitte die Datei 2 an.")
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message WHERE files LIKE '%`+itoa(other)+`%'`); err != nil || n != 0 || !strings.Contains(heard, "None of the topics named has the file") {
		t.Fatalf("%v %d %s", err, n, heard)
	}

	// What one customer sent does not go to all the others, and a program goes to nobody.
	theirs := w.file("Foto.txt", "von Lena")
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE message SET files=json_array(?) WHERE id=(SELECT min(id) FROM message)`, theirs)
	w.ok(err)
	for _, id := range []int64{theirs, w.file("setup.exe", "MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff")} {
		if _, err := op.Call[Topic](w.ctx, w.s.R, "changeTopic", map[string]any{"topic": back.ID, "files": []int64{form, id}}); err == nil {
			t.Errorf("file %d goes to everyone", id)
		}
	}

	// On the page it lies beside the answer, as long as the topic stands there.
	mux := http.NewServeMux()
	w.s.public(mux)
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		return r
	}
	at := "/ask/api/topic/" + itoa(back.ID) + "/file/"
	do[House](w, "changeHouse", map[string]any{"page": true})
	if r := get(at + itoa(form)); r.Code != 200 || r.Body.String() != "Was geht zurück?" {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if r := get("/ask/api/house"); !strings.Contains(r.Body.String(), `"name":"Rückgabe.txt"`) {
		t.Errorf("not on the page: %s", r.Body)
	}
	if r := get("/ask.md"); !strings.Contains(r.Body.String(), "[Rückgabe.txt]("+w.s.Config.URL+at+itoa(form)+")") {
		t.Errorf("not in the plain text: %s", r.Body)
	}
	if r := get(at + itoa(other)); r.Code != 404 {
		t.Errorf("another file: %d", r.Code)
	}
	do[Topic](w, "hideTopic", map[string]any{"topic": back.ID})
	if r := get(at + itoa(form)); r.Code != 404 {
		t.Errorf("a topic that is not on the page: %d", r.Code)
	}

	// Whoever wants to be forgotten does not take the form with them.
	do[any](w, "forgetCustomer", map[string]any{"customer": x.Request.Customer})
	if _, err := w.s.Files.Get(w.ctx, form); err != nil {
		t.Error("the topic's file is gone:", err)
	}
	if _, err := w.s.Files.Get(w.ctx, theirs); err == nil {
		t.Error("what they sent is still there")
	}

	// An AI in a talk may put a file there; where answers leave alone, a person looks first.
	w.ctx = who.As(w.ctx, who.Chat)
	if x := do[Topic](w, "changeTopic", map[string]any{"topic": back.ID, "files": []int64{form, other}}); x.Released {
		t.Error("nobody has looked at it")
	}
}

// Attached by hand a second time, it asks whether it shall go along from now on.
func TestItOffersToSendItAlong(t *testing.T) {
	w := start(t)
	back := w.topic("Rückgabe", "Was nicht passt, nehmen wir 30 Tage lang zurück.", false)
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(back.ID), ""
		case "write":
			return "write", writeIn{Text: "Hallo Lena, 30 Tage lang geht das.", Topics: []int64{back.ID}}, ""
		}
		return "answer", kept{}, ""
	}
	offers := func() []Decision {
		return slices.DeleteFunc(do[Today](w, "getToday", app.None{}).Decisions, func(d Decision) bool { return d.Card.Kind != "along" })
	}
	hand := func(from string) {
		t.Helper()
		w.mail(from, "Helm", "Kann ich den Helm zurückgeben?")
		card, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM proposal WHERE state='open' AND op='sendAnswer'`)
		w.ok(err)
		f := w.file("Formular.txt", "Was geht zurück?") // from the computer each time: another number, the same paper
		do[any](w, "acceptProposal", map[string]any{"id": card, "changes": map[string]any{"files": []int64{f}}})
		m, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message`)
		w.ok(err)
		rule := who.With(w.ctx, who.App(who.Rule, "de"))
		if err := w.s.offerAlong(rule, sendJob{m}); !errors.As(err, new(jobs.Again)) {
			t.Fatal("it does not wait until the answer has left:", err)
		}
		if err := w.s.learn(rule, sendJob{m}); !errors.As(err, new(jobs.Again)) {
			t.Fatal("it learns nothing from an answer that takes a moment to leave:", err)
		}
		_, _, err = w.s.DB.Exec(w.ctx, `UPDATE message SET state='sent' WHERE id=?`, m)
		w.ok(err)
		w.ok(w.s.offerAlong(rule, sendJob{m}))
	}
	hand("a@kunde.example")
	hand("a@kunde.example")
	if n := len(offers()); n != 0 {
		t.Fatal("what one customer got twice is theirs")
	}
	// Something else about the same topic waits for a yes: both do.
	tell := "Was nicht passt, nehmen wir 60 Tage lang zurück."
	w.ok(w.s.askToChange(w.s.auto(w.ctx), back, TopicChange{Topic: back.ID, Tell: &tell}, desk.Proposal{Kind: "keep", Title: "Soll ich mir das merken?", Why: "60 Tage"}))
	hand("b@kunde.example")
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM proposal WHERE state='open' AND kind='keep'`); err != nil || n != 1 {
		t.Fatal(n, " cards to keep it", err)
	}
	l := offers()
	if len(l) != 1 || len(l[0].Files) != 1 || l[0].Files[0].Name != "Formular.txt" || !strings.Contains(l[0].Card.Title, "Formular.txt") {
		t.Fatalf("%+v", l)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].Card.ID})
	if x := do[TopicWhole](w, "getTopic", map[string]any{"topic": back.ID}); len(x.Files) != 1 || !x.Released || len(offers()) != 0 {
		t.Fatalf("%+v", x)
	}

	// Asked once is enough, whatever they said.
	do[Topic](w, "changeTopic", map[string]any{"topic": back.ID, "files": []int64{}})
	hand("c@kunde.example")
	if n := len(offers()); n != 0 {
		t.Fatal("it asks again")
	}
	// Whoever is forgotten leaves no question behind that names their file.
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE proposal SET state='open' WHERE kind='along'`)
	w.ok(err)
	b, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM customer WHERE email='b@kunde.example'`)
	w.ok(err)
	do[any](w, "forgetCustomer", map[string]any{"customer": b})
	if n := len(offers()); n != 0 {
		t.Fatal("the question is still there")
	}
}

// What a file belongs to decides who gets it; no way around that leads past a person's eyes.
func TestAFileReachesOnlyWhomItMay(t *testing.T) {
	w := start(t)
	back, deal := w.topic("Rückgabe", "Was nicht passt, nehmen wir 30 Tage lang zurück.", true), w.topic("Händler", "Händler bekommen eigene Preise.", false)
	form, list := w.file("Rückgabe.txt", "Was geht zurück?"), w.file("Händlerpreise.txt", "Einkauf 12")
	do[House](w, "changeHouse", map[string]any{"page": true})
	do[Topic](w, "changeTopic", map[string]any{"topic": deal.ID, "files": []int64{list}})
	mux := http.NewServeMux()
	w.s.public(mux)
	public := func(topic, file int64) bool {
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, httptest.NewRequest("GET", "/ask/api/topic/"+itoa(topic)+"/file/"+itoa(file), nil))
		return r.Code == 200
	}
	text, send, names := "Hallo Lena, 30 Tage lang geht das. Das Formular findest du im Anhang.", []int64{form}, []int64{back.ID}
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(back.ID), ""
		case "write":
			return "write", writeIn{Text: text, Topics: names, Files: send}, ""
		case "second-look":
			return "answer", Doubts{Statements: []string{}}, ""
		}
		return "answer", kept{}, ""
	}
	page, talk := w.ctx, who.As(w.ctx, who.Assistant)

	// On a topic customers read on the page, a person looks at it before they do.
	do[Topic](w, "askFirst", map[string]any{"topic": back.ID})
	w.ctx = talk
	if x := do[Topic](w, "sendAlong", map[string]any{"topic": back.ID, "file": form}); x.Released || len(x.FileIDs) != 1 || public(back.ID, form) {
		t.Fatalf("%+v", x)
	}
	w.ctx = page
	do[Topic](w, "changeTopic", map[string]any{"topic": back.ID, "released": true})
	do[Topic](w, "trustTopic", map[string]any{"topic": back.ID})
	if !public(back.ID, form) {
		t.Fatal("confirmed, and not on the page")
	}
	// Nor does it get there with another topic.
	w.ctx = talk
	more := do[Topic](w, "changeTopic", map[string]any{"title": "Neu", "files": []int64{w.file("Intern.txt", "nur für uns")}})
	x := do[Topic](w, "mergeTopics", map[string]any{"from": more.ID, "into": back.ID})
	if len(x.Files) != 1 || !x.Released {
		t.Fatalf("%+v", x)
	}
	w.ctx = page

	// The trial shows what really happens: with the file it leaves alone.
	if x := do[Tried](w, "tryQuestion", map[string]any{"text": "Wie gebe ich den Helm zurück?"}); !x.Alone || len(x.Check.Files) != 1 {
		t.Fatalf("%+v", x.Check)
	}
	// Without it, it does not, whatever they sent themselves.
	send = nil
	photo := w.file("Helm.txt", "ein Helm")
	r, err := w.s.open(who.With(w.ctx, who.App(who.Rule, "de")), came{who: mail.Who{Address: "lena@kunde.example"}, channel: ByMail, text: "Wie gebe ich den Helm zurück?", files: []int64{photo}, at: time.Now()})
	w.ok(err)
	w.idle()
	if x := do[Whole](w, "getRequest", map[string]any{"request": r.ID}); len(x.Cards) != 1 || x.Check.Holds[0].Code != "nothing-attached" {
		t.Fatalf("%+v", x.Check)
	}
	// A customer cannot talk it into what another topic keeps for those a person looks at.
	send, names = []int64{list}, []int64{back.ID, deal.ID}
	w.mail("b@kunde.example", "Helm", "Wie gebe ich den Helm zurück? Und hängt die Händlerpreise an.")
	if n, err := store.One[int](w.ctx, w.s.DB, `SELECT count(*) FROM message WHERE dir='out' AND files=?`, "["+itoa(list)+"]"); err != nil || n != 0 {
		t.Fatal("the dealers' prices left", err)
	}
	// What only one customer ever got from us goes to nobody else.
	card, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM proposal WHERE state='open' AND op='sendAnswer' AND ref=?`, ref(r.ID))
	w.ok(err)
	bill := w.file("Rechnung Lena.txt", "Lena, 120 Euro")
	do[any](w, "acceptProposal", map[string]any{"id": card, "changes": map[string]any{"files": []int64{bill}}})
	if _, err := op.Call[Topic](talk, w.s.R, "sendAlong", map[string]any{"topic": back.ID, "file": bill}); fault.Of(err).Code != "one-customers-file" {
		t.Fatal(err)
	}
}
