package service

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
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
			return "answer", Doubts{[]string{}}, ""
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
	for i, from := range []string{"a@kunde.example", "b@kunde.example", "c@kunde.example"} {
		if n := len(offers()); n != max(0, i-1) {
			t.Fatalf("%d offers after %d", n, i)
		}
		w.mail(from, "Helm", "Kann ich den Helm zurückgeben?")
		card, err := store.One[int64](w.ctx, w.s.DB, `SELECT id FROM proposal WHERE state='open' AND op='sendAnswer'`)
		w.ok(err)
		f := w.file("Formular.txt", "Was geht zurück?") // from the computer each time: another number, the same paper
		do[any](w, "acceptProposal", map[string]any{"id": card, "changes": map[string]any{"files": []int64{f}}})
		m, err := store.One[int64](w.ctx, w.s.DB, `SELECT max(id) FROM message`)
		w.ok(err)
		_, _, err = w.s.DB.Exec(w.ctx, `UPDATE message SET state='sent' WHERE id=?`, m)
		w.ok(err)
		w.ok(w.s.offerAlong(who.With(w.ctx, who.App(who.Rule, "de")), sendJob{m}))
	}
	l := offers()
	if len(l) != 1 || len(l[0].Files) != 1 || l[0].Files[0].Name != "Formular.txt" || !strings.Contains(l[0].Card.Title, "Formular.txt") {
		t.Fatalf("%+v", l)
	}
	do[any](w, "acceptProposal", map[string]any{"id": l[0].Card.ID})
	if x := do[TopicWhole](w, "getTopic", map[string]any{"topic": back.ID}); len(x.Files) != 1 || !x.Released || len(offers()) != 0 {
		t.Fatalf("%+v", x)
	}
}
