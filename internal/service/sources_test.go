package service

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/who"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == scan.Command { // a PDF is read in a process of its own
		if err := scan.Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func (w *world) file(name, content string) int64 {
	w.Helper()
	f, err := w.s.Files.Put(w.ctx, name, strings.NewReader(content))
	w.ok(err)
	return f.ID
}

// A price list becomes topics: new ones to confirm, and what was confirmed changes only with a yes.
func TestReadsADocument(t *testing.T) {
	w := start(t)
	ship := w.topic("Versand", shipping, true)
	hours := w.topic("Öffnungszeiten", "Wir haben Montag bis Freitag von 9 bis 18 Uhr auf.", false)
	var asked thought
	w.think = func(q thought) (string, any, string) {
		if q.what != "gather" {
			return "", nil, "nichts"
		}
		asked = q
		return "answer", found{Topics: []foundTopic{
			{Title: "Gutscheine", Covers: "Gutscheine kaufen und einlösen", Tell: "Gutscheine gibt es ab 10 €.", How: "Ab 200 € fragt Tom."},
			{Topic: ship.ID, Title: "Versand", Tell: strings.Replace(shipping, "4,90", "5,90", 1), New: "Der Versand kostet jetzt 5,90 €."},
			{Topic: hours.ID, Title: "Öffnungszeiten", Tell: hours.Tell + "\n"},
		}}, ""
	}
	x := do[Source](w, "readDocument", map[string]any{"file": w.file("Preisliste 2027.txt", "Versand 5,90 €\n\nGutscheine ab 10 €")})
	if x.State != "reading" || x.Name != "Preisliste 2027.txt" {
		t.Fatalf("%+v", x)
	}
	w.idle()
	l := do[Sources](w, "listSources", nil).Sources
	if len(l) != 1 || l[0].State != "done" || len(l[0].Fresh) != 1 || len(l[0].Asks) != 1 || l[0].Unread != 1 || l[0].Card == 0 {
		t.Fatalf("%+v", l)
	}
	if !strings.Contains(asked.text, "Gutscheine ab 10 €") || !strings.Contains(asked.text, "4,90 €") {
		t.Fatal("it reads the document beside the topics:", asked.text)
	}
	ts := do[Topics](w, "listTopics", nil).Topics
	i := slices.IndexFunc(ts, func(x TopicLife) bool { return x.Title == "Gutscheine" })
	if len(ts) != 3 || i < 0 || ts[i].Released || ts[i].Origin != "document" {
		t.Fatalf("a new topic, to be confirmed: %+v", ts)
	}
	if g := do[TopicWhole](w, "getTopic", map[string]any{"topic": ts[i].ID}); len(g.Lessons) != 1 || g.Lessons[0].File != x.File {
		t.Fatalf("where it comes from: %+v", g.Lessons)
	}
	if now := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); now.Tell != shipping || !now.Alone {
		t.Fatalf("changed without a yes: %+v", now)
	}
	ps, err := w.s.Desk.Open(w.ctx, "")
	w.ok(err)
	if len(ps) != 1 || !strings.Contains(ps[0].Why, "5,90 €") || !strings.Contains(ps[0].Why, "Preisliste 2027.txt") {
		t.Fatalf("%+v", ps)
	}

	// Another document builds on what already waits for a yes.
	w.think = func(q thought) (string, any, string) { asked = q; return "answer", found{Topics: []foundTopic{}}, "" }
	y := do[Source](w, "readDocument", map[string]any{"name": "AGB", "text": "Nichts Neues."})
	w.idle()
	if !strings.Contains(asked.text, "5,90 €") || strings.Contains(asked.text, "4,90 €") {
		t.Fatal(asked.text)
	}
	if y = do[Sources](w, "listSources", nil).Sources[0]; y.Name != "AGB" || y.State != "done" || len(y.Fresh)+len(y.Asks) != 0 {
		t.Fatalf("%+v", y)
	}

	// And what a third one adds goes into the same card, nothing of the first is lost.
	w.think = func(q thought) (string, any, string) {
		return "answer", found{Topics: []foundTopic{{Topic: ship.ID, How: "Sperrgut geht mit der Spedition.", New: "Sperrgut geht mit der Spedition."}}}, ""
	}
	do[Source](w, "readDocument", map[string]any{"name": "Ablauf", "text": "Sperrgut geht mit der Spedition."})
	w.idle()
	ps, err = w.s.Desk.Open(w.ctx, "")
	w.ok(err)
	if len(ps) != 1 || !strings.Contains(ps[0].Why, "5,90 €") || !strings.Contains(ps[0].Why, "Ablauf") {
		t.Fatalf("%+v", ps)
	}
	do[desk.Accepted](w, "acceptProposal", map[string]any{"id": ps[0].ID})
	if now := do[TopicWhole](w, "getTopic", map[string]any{"topic": ship.ID}); !strings.Contains(now.Tell, "5,90 €") || !strings.Contains(now.How, "Spedition") || !now.Released || !now.Alone || len(now.Lessons) != 2 {
		t.Fatalf("%+v", now)
	}
	do[Source](w, "forgetSource", map[string]any{"source": x.ID})
	if _, err := w.s.Files.Get(w.ctx, x.File); err == nil {
		t.Fatal("the file is still there")
	}
	if l := do[Sources](w, "listSources", nil).Sources; len(l) != 2 {
		t.Fatalf("%+v", l)
	}
}

// What cannot be read is said at once, not after a minute.
func TestDocumentsItCannotRead(t *testing.T) {
	w := start(t)
	for name, content := range map[string]string{"alt.doc": "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1\x00\x00", "kaputt.pdf": "%PDF-1.4\nnichts", "kaputt.docx": "PK\x03\x04\x14\x00\x00\x00\xff\x00nichts"} {
		_, err := op.Call[Source](w.ctx, w.s.R, "readDocument", map[string]any{"file": w.file(name, content)})
		if f := fault.Of(err); err == nil || f.Status >= 500 {
			t.Errorf("%s: %v", name, err)
		}
	}
	other := who.With(w.ctx, who.Person{Sub: "someone-else", Name: "Tom", Via: who.Page, Lang: "de"})
	if _, err := op.Call[Source](other, w.s.R, "readDocument", map[string]any{}); err == nil {
		t.Error("the last file of somebody else")
	}
}

func TestParted(t *testing.T) {
	s := strings.Repeat("Ein Satz über Räder.\n\n", 40)
	l := parted(s, 200)
	if len(l) < 4 || strings.Join(strings.Fields(strings.Join(l, " ")), " ") != strings.Join(strings.Fields(s), " ") {
		t.Fatal(l)
	}
	for _, p := range append(l, parted(strings.Repeat("ü", 300), 101)...) {
		if len(p) > 200 || !strings.HasPrefix(p, "Ein") && strings.Trim(p, "ü") != "" {
			t.Fatalf("%q", p)
		}
	}
}
