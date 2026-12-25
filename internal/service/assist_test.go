package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/google/jsonschema-go/jsonschema"
)

// What a person gets who never opens the app: their own assistant reads, asks and acts for them (S-91 to S-93).

// aide is a person's own assistant.
type aide struct{ *world }

func (a aide) run(ctx context.Context, name string, in, out any) error {
	a.Helper()
	raw, err := json.Marshal(in)
	a.ok(err)
	_, text, err := a.s.R.Tell(ctx, name, raw)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(text, out)
}

func (a aide) as() context.Context { return who.As(a.ctx, who.Assistant) }

// do is a call that needs nobody's yes, or lays a card.
func (a aide) do(name string, in, out any) {
	a.Helper()
	a.ok(a.run(a.as(), name, in, out))
}

// asks is the question a call puts to the person in the assistant itself.
func (a aide) asks(name string, in any) (q op.Question) {
	a.Helper()
	if err := a.run(op.Asking(a.as(), "", false), name, in, nil); !errors.As(err, &q) {
		a.Fatalf("%s asks nothing: %v", name, err)
	}
	return q
}

// yes says it to that question.
func (a aide) yes(q op.Question, name string, in, out any) {
	a.Helper()
	a.ok(a.run(op.Asking(a.as(), q.State(), false), name, in, out))
}

func (a aide) refuses(code, name string, in any) *fault.Fault {
	a.Helper()
	err := a.run(op.Asking(a.as(), "", false), name, in, nil)
	if fault.Of(err).Code != code {
		a.Fatalf("%s: %v", name, err)
	}
	return fault.Of(err)
}

func tells1(t *testing.T, what string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(what, w) {
			t.Errorf("%q\ndoes not say %q", what, w)
		}
	}
}

// A yes to a fact is one to the very words that are new. It is no leave to answer alone.
func TestAFactIsConfirmedWhereItIsSaid(t *testing.T) {
	w := start(t)
	a := aide{w}
	check := w.topic("Durchsicht", "Die Durchsicht kostet 69 €. Sie dauert zwei Tage.", false)
	now := func() TopicWhole { return do[TopicWhole](w, "getTopic", map[string]any{"topic": check.ID}) }
	from := map[string]any{"topic": "Durchsichten", "replace": "Die Durchsicht kostet 69 €.", "add": "Die Durchsicht kostet ab 1. Januar 75 €.", "released": true}
	q := a.asks("changeTopic", from)
	if q.Title != "Stimmt das zu „Durchsicht“? Die Durchsicht kostet ab 1. Januar 75 €." {
		t.Fatal(q.Title)
	}
	tells1(t, q.Text, "Das fällt weg: Die Durchsicht kostet 69 €.")
	if x := now(); strings.Contains(x.Tell, "75") {
		t.Fatalf("before the yes: %+v", x.Topic)
	}
	a.yes(q, "changeTopic", from, nil)
	if x := now(); x.Tell != "Die Durchsicht kostet ab 1. Januar 75 €. Sie dauert zwei Tage." || !x.Released || x.Alone {
		t.Fatalf("%+v", x.Topic)
	}
	// Where nobody can be asked there and then it is a card with the same words, and the old ones hold until the yes.
	var l Laid
	a.do("changeTopic", map[string]any{"topic": check.ID, "tell": "Sie dauert drei Tage.", "released": true}, &l)
	p := do[desk.Proposal](w, "getProposal", map[string]any{"id": l.Proposal})
	if !l.Waits || p.Title != "Stimmt das zu „Durchsicht“? Sie dauert drei Tage." || len(l.Lost) != 2 || !strings.Contains(l.Lost[0], "75 €") || !strings.Contains(now().Tell, "75 €") {
		t.Fatalf("%+v %+v", l, p)
	}
	do[any](w, "acceptProposal", map[string]any{"id": p.ID})
	if x := now(); x.Tell != "Sie dauert drei Tage." || !x.Released {
		t.Fatalf("%+v", x.Topic)
	}
	// Half an input is kept, and what it wiped out is said at once.
	var got Topic
	if a.do("changeTopic", map[string]any{"topic": check.ID, "tell": "Bringt das Rad bis 9 Uhr."}, &got); len(got.Lost) != 1 || got.Released {
		t.Fatalf("%+v", got)
	}
	got = Topic{}
	a.do("changeTopic", map[string]any{"topic": check.ID, "add": "Kosten: 80 €."}, &got)
	if len(got.Lost) != 0 || !strings.HasSuffix(got.Tell, "bis 9 Uhr. Kosten: 80 €.") {
		t.Fatalf("%+v", got)
	}
	a.do("changeTopic", map[string]any{"topic": check.ID, "tell": "Bringt das Rad morgens."}, &got)
	if len(got.Lost) != 2 {
		t.Fatalf("%+v", got)
	}
	// The title alone means the topic there is: no second one of that name, and what it knew stays.
	got = Topic{}
	a.do("changeTopic", map[string]any{"title": "durchsicht", "tell": "Auch samstags."}, &got)
	if got.ID != check.ID || got.Tell != "Bringt das Rad morgens. Auch samstags." || len(got.Lost) != 0 {
		t.Fatalf("%+v", got)
	}
	a.do("askFirst", map[string]any{"title": "Durchsicht"}, nil)
	a.refuses("not-there", "changeTopic", map[string]any{"topic": check.ID, "replace": "Kosten: 80 €.", "add": "Kosten: 90 €."})
	a.refuses("nothing-to-tell", "changeTopic", map[string]any{"title": "Garantie", "released": true})
}

// What may leave alone is taken back at once, without a yes, and the question about it is gone with it.
func TestFreedomIsTakenBackAtOnce(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	a := aide{w}
	ship := w.topic("Versand", shipping, false)
	in := map[string]any{"topic": "Versand"}
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	id := w.only().Request.ID
	do[any](w, "closeRequest", map[string]any{"request": id})
	for _, text := range []string{"Ab 80 €.", "Ab 80 €.", "Ab 80 € umsonst."} {
		_, err := w.s.DB.Insert(w.ctx, "message", store.Set{"request": id, "dir": "out", "author": "person", "draft": "Ab 80 €.", "text": text, "topic": ship.ID, "at": store.Now(), "state": "sent"})
		w.ok(err)
	}
	q := a.asks("trustTopic", in)
	tells1(t, q.Title, "Darf ich „Versand“ allein beantworten?")
	tells1(t, q.Text, "2 Antworten dazu unverändert raus, 1 habt ihr vorher geändert")
	var got struct {
		Topic
		Undo int64 `json:"undo"`
	}
	a.yes(q, "trustTopic", in, &got)
	if !got.Alone || got.Undo != 0 {
		t.Fatalf("%+v", got)
	}
	var log struct {
		Acts []store.Entry
	}
	a.do("listLog", app.None{}, &log)
	if f := a.refuses("lasting", "undo", map[string]any{"act": log.Acts[0].ID}); f.Op != "askFirst" {
		t.Fatalf("%+v", f)
	}
	// After a wrong answer it asks first again, says so, and does not beg for it back at once: the topic counts anew.
	w.ok(w.s.askAgain(w.ctx, ship.ID, 0, words.T{De: "Die letzte stimmte nicht.", En: "The last one was not right."}))
	d := do[Today](w, "getToday", app.None{})
	if x := do[TopicWhole](w, "getTopic", in); len(d.Decisions) != 0 || x.Alone || x.InARow != 0 || x.Needed != gate.Longer {
		t.Fatalf("%+v %+v", d.Decisions, x.TopicLife)
	}
	tells1(t, d.Lessons[0].What, "Bei „Versand“ zeige ich dir wieder jede Antwort vorher. Die letzte stimmte nicht.")
	a.do("askFirst", in, &got)
	if l := do[Today](w, "getToday", app.None{}).Decisions; got.Alone || len(l) != 0 {
		t.Fatalf("%+v %+v", got, l)
	}
	var card Laid
	a.do("trustTopic", in, &card)
	tells1(t, card.Hint, "1 habt ihr vorher geändert")
}

// The answer that lies ready is there again when no new one comes, and says that it is from before.
func TestTheReadyAnswerStaysAtHand(t *testing.T) {
	w, x := unread(t)
	a := aide{w}
	id := x.Request.ID
	think, hang := w.think, make(chan struct{})
	w.think = func(q thought) (string, any, string) { <-hang; return think(q) }
	var now struct {
		State State
		Says  string
	}
	a.do("tellAgent", map[string]any{"request": "Lena Vogt", "text": "Sag ihr, wir bringen es vorbei."}, &now)
	if now.State != Working || !strings.Contains(now.Says, "getRequest") {
		t.Fatalf("%+v", now)
	}
	if y := do[Whole](w, "getRequest", map[string]any{"request": id}); len(y.Cards) != 0 || y.Request.Later != "" {
		t.Fatalf("while it writes: %+v", y)
	}
	_, _, err := w.s.DB.Exec(w.ctx, `UPDATE proposal SET until=? WHERE state='later'`, store.Now())
	w.ok(err)
	w.ok(w.s.Desk.Wake(w.ctx))
	y := do[Whole](w, "getRequest", map[string]any{"request": id})
	if len(y.Cards) != 1 || y.Check.Holds[0].Code != "older" || !strings.Contains(y.Check.Holds[0].Says, "wir bringen es vorbei") {
		t.Fatalf("%+v %+v", y.Cards, y.Check)
	}
	close(hang)
	w.idle()
	if y = w.only(); len(y.Cards) != 1 || y.Cards[0].ID == x.Cards[0].ID || y.Check.Holds[0].Code == "older" || y.Request.State != You {
		t.Fatalf("%+v %+v", y.Cards, y.Check)
	}
	// With no model at all it does not even go.
	w.s.AI.URL = ""
	a.do("tellAgent", map[string]any{"request": id, "text": "Doch nicht, sie holt es ab."}, &now)
	tells1(t, now.Says, "sendAnswer")
	w.idle()
	if z := w.only(); len(z.Cards) != 1 || z.Cards[0].State != "open" || z.Request.State != You {
		t.Fatalf("%+v %+v", z.Request, z.Cards)
	}
}

// Before somebody is deleted for good stands what is still owed to them, and what cannot work is said before the yes.
func TestNobodyIsDeletedOverADebt(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	a := aide{w}
	w.mail("lena@kunde.example", "Retoure", "Ich will mein Geld zurück für die Jacke.")
	x := w.only()
	w.ok(w.s.DB.Update(w.ctx, "request", x.Request.ID, store.Set{"gist": "Will Geld zurück für die Jacke", "kinds": `["money"]`, "due_at": "2027-01-08", "due_why": "Geld überweisen"}))
	_, err := w.s.Desk.Propose(w.ctx, desk.Proposal{Op: "tellAgent", Kind: "handover", Ref: ref(x.Request.ID), Input: json.RawMessage(`{"request":1001}`), Title: "Paul das Etikett schicken"})
	w.ok(err)
	owed := []string{"„Will Geld zurück für die Jacke“", "Ist es gezahlt?", "Versprochen bis 8. Januar: Geld überweisen", "Noch zu tun: Paul das Etikett schicken."}
	for _, at := range []string{"Lena Vogt", "lena@kunde.example", customerRef(x.Customer.ID), "person/" + itoa(x.Customer.ID), itoa(x.Customer.ID)} {
		var look app.Forgetting
		a.do("lookAtForgetting", map[string]any{"ref": at}, &look)
		tells1(t, look.First[0], owed[0])
		tells1(t, strings.Join(look.First, " "), owed...)
	}
	q := a.asks("forgetPerson", map[string]any{"ref": "Lena Vogt"})
	tells1(t, q.Title, "Lena Vogt")
	tells1(t, q.Text, owed...)
	post := w.s.Cell.Post
	w.s.Cell.Post = nil
	a.refuses("no-way-to-tell", "forgetPerson", map[string]any{"ref": "Lena Vogt", "tell": true})
	w.s.Cell.Post = post
	var c desk.Waiting
	a.do("forgetPerson", map[string]any{"ref": "Lena Vogt"}, &c)
	tells1(t, do[desk.Proposal](w, "getProposal", map[string]any{"id": c.Proposal}).Why, owed...)
	a.refuses("no-such-customer", "lookAtForgetting", map[string]any{"ref": "Max"})
	a.yes(q, "forgetPerson", map[string]any{"ref": "Lena Vogt"}, nil)
	if l := do[Requests](w, "findRequests", map[string]any{}); l.Total != 0 {
		t.Fatalf("%+v", l)
	}
}

// People say numbers, short words and names as they heard them.
func TestItFindsWhatIsSaid(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	a := aide{w}
	w.mail("lena@kunde.example", "Akku", "Habt ihr am 27. auf? Der Rahmen hat 61 cm, die Anzeige meldet E3.")
	id := w.only().Request.ID
	w.mail("b@kunde.example", "Kette", "Passt die 1027 auch mit 161 Gliedern? Sie kostet 3,50 €.")
	w.ok(w.s.DB.Update(w.ctx, "customer", 2, store.Set{"name": "Paul Hartmann"}))
	w.topic("Rückgabe", "30 Tage.", false)
	for text, want := range map[string]int64{"27.": id, "27": id, "61 cm": id, "E3": id, "fragt nach dem 27.": id, "3,50": id + 1, "1027": id + 1} {
		var l Requests
		if a.do("findRequests", map[string]any{"q": text}, &l); l.Total != 1 || l.Requests[0].ID != want {
			t.Errorf("%s: %+v", text, l)
		}
	}
	for said, want := range map[string]string{"Hartwig": "Paul Hartmann", "Lehna": "Lena Vogt", "Vokt": "Lena Vogt"} {
		var l Requests
		if a.do("findRequests", map[string]any{"text": said}, &l); l.Total != 0 || len(l.Near) != 1 || l.Near[0].Name != want {
			t.Errorf("%s: %+v", said, l)
		}
		var c struct{ Near []Close }
		if a.do("findCustomers", map[string]any{"text": said}, &c); len(c.Near) != 1 || c.Near[0].Name != want {
			t.Errorf("%s: %+v", said, c)
		}
	}
	tells1(t, a.refuses("no-such-customer", "forgetPerson", map[string]any{"ref": "Hartwig"}).Say("de").Detail, "Paul Hartmann b@kunde.example (2)")
	tells1(t, a.refuses("nothing-open", "tellAgent", map[string]any{"request": "Kuhn", "text": "Ja."}).Say("de").Error, "Kuhn")
	var x TopicWhole
	if a.do("getTopic", map[string]any{"topic": "Rückgaben"}, &x); x.Title != "Rückgabe" {
		t.Errorf("%+v", x)
	}
	if n := far("hartwig", "krause"); n != -1 {
		t.Error(n)
	}
}

// Days named by their number alone are the next ones, and what customers read already about them is said first.
func TestClosedDaysAsOneSaysThem(t *testing.T) {
	w := start(t)
	a := aide{w}
	q := a.asks("changeNotice", map[string]any{"text": "Wir haben vom 31. bis 3. zu."})
	near := func(d int) (time.Time, bool) {
		for i := range 70 {
			if x := now().In(w.s.Config.Zone).AddDate(0, 0, i); x.Day() == d {
				return x, true
			}
		}
		return time.Time{}, false
	}
	from, _ := near(31)
	tells1(t, q.Title, dated(day(from)).De, dated(day(from.AddDate(0, 0, 3))).De)
	a.yes(q, "changeNotice", map[string]any{"text": "Wir haben vom 31. bis 3. zu."}, nil)
	tells1(t, a.asks("changeNotice", map[string]any{"text": "Am 31. ist geschlossen."}).Text, "„Wir haben vom 31. bis 3. zu.“")
	for text, want := range map[string]string{"vom 27. bis 5. Januar": "-12-27 -01-05", "from the 27th to the 5th of January": "-12-27 -01-05", "Am 31. Dezember zu": "-12-31 -12-31", "Um 9.30 Uhr": " ", "Seit dem 3. Mal": " "} {
		from, to := w.s.daysIn(text)
		if got := strings.TrimPrefix(from, from[:min(4, len(from))]) + " " + strings.TrimPrefix(to, to[:min(4, len(to))]); got != want {
			t.Errorf("%s: %s %s", text, from, to)
		}
	}
}

// What an answer promises is asked for once, by the day it names.
func TestAPromiseIsHeard(t *testing.T) {
	w, x := unread(t)
	a := aide{w}
	soon := dated(day(now().In(w.s.Config.Zone).AddDate(0, 0, 3))).De
	in := map[string]any{"request": x.Request.ID, "text": "Hallo Lena,\n\nden Ersatz schicken wir dir am " + soon + " raus."}
	var l Laid
	a.do("sendAnswer", in, &l)
	tells1(t, l.Hint, "promiseDay", soon)
	l = Laid{}
	a.do("sendAnswer", map[string]any{"request": x.Request.ID, "text": "Jana holt das Rad morgen um neun bei dir ab."}, &l)
	tells1(t, l.Hint, "promiseDay")
	in["promise"], in["promiseDay"] = "Ersatz schicken", day(now().In(w.s.Config.Zone).AddDate(0, 0, 3))
	l = Laid{}
	if a.do("sendAnswer", in, &l); l.Hint != "" {
		t.Fatal(l.Hint)
	}
	in = map[string]any{"request": x.Request.ID, "text": "Wir haben am " + soon + " zu."}
	if a.do("sendAnswer", in, &l); l.Hint != "" {
		t.Fatal(l.Hint)
	}
}

// Every way out a message names, and every operation a description speaks of, is there.
func TestSignpostsLead(t *testing.T) {
	w := start(t)
	files, err := filepath.Glob("*.go")
	w.ok(err)
	then := regexp.MustCompile(`\.Then\("([^"]*)"\)`)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		w.ok(err)
		for _, m := range then.FindAllStringSubmatch(string(raw), -1) {
			if w.s.R.Get(m[1]) == nil {
				t.Errorf("%s leads to %q, which is no operation", f, m[1])
			}
		}
	}
	known := map[string]bool{"iPhone": true}
	var read func(s *jsonschema.Schema, each func(name, about string))
	read = func(s *jsonschema.Schema, each func(name, about string)) {
		if s == nil {
			return
		}
		for name, p := range s.Properties {
			each(name, p.Description)
			read(p, each)
		}
		read(s.Items, each)
	}
	for _, o := range w.s.R.All() {
		known[o.Name] = true
		for _, x := range []*jsonschema.Schema{o.In, o.Out} {
			read(x, func(name, _ string) { known[name] = true })
		}
	}
	named := regexp.MustCompile(`\b[a-z]+[A-Z][A-Za-z]*\b`)
	for _, o := range w.s.R.All() {
		check := func(_, about string) {
			for _, n := range named.FindAllString(about, -1) {
				if !known[n] {
					t.Errorf("%s speaks of %s, which is not there", o.Name, n)
				}
			}
		}
		check("", o.About)
		read(o.In, check)
		read(o.Out, check)
	}
}
