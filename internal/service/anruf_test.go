package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// silent is a lab whose model takes in everything and answers nothing until go is called.
func silent(t *testing.T) (l *lab, goes func()) {
	l = newLab(t)
	wait, was := make(chan struct{}), l.brain
	done := false
	goes = func() {
		if !done {
			done = true
			close(wait)
		}
	}
	t.Cleanup(goes)
	next := was
	l.brain = func(what string, q attack.Question) attack.Answer { <-wait; return next(what, q) }
	return l, goes
}

func (l *lab) today() (t Today) {
	l.Helper()
	l.ada.Must("getToday", map[string]any{}, &t)
	return t
}

func (l *lab) letter(from, subject, text string) {
	l.Helper()
	m, err := mail.Parse([]byte("From: " + from + "\nTo: contact@firm.test\nSubject: " + subject + "\nMessage-ID: <" + itoa(time.Now().UnixNano()) + "@kunde.example>\nDate: " + time.Now().Format(time.RFC1123Z) + "\nAuthentication-Results: mx.firm.test; spf=pass; dkim=pass header.d=kunde.example; dmarc=pass header.from=kunde.example\n\n" + text + "\n"))
	l.ok(err)
	l.ok(l.s.mailCame(l.rule(), l.box, m, false))
}

func TestNobodyWaitsForTheModel(t *testing.T) {
	l, _ := silent(t)
	l.letter("lena@kunde.example", "Versand", "Was kostet der Versand?")
	l.letter("uwe@kunde.example", "Akku", "Der Akku qualmt und wird heiß, was soll ich tun?")
	var call Request
	l.ada.Must("createRequest", map[string]any{"text": "Fragt nach seinem Laufrad.", "name": "Jörg Wolters", "phone": "0171 5557788"}, &call)
	d := l.today()
	if len(d.Decisions) != 2 || d.Needs != 2 || d.Writing != 1 || !slices.Contains(d.Decisions[0].Request.Kinds, gate.Danger) || !d.Decisions[1].Request.Call || d.Decisions[1].Noted != "Ada Admin" {
		t.Fatalf("at once: %d of %d, %d still written: %+v", d.Needs, len(d.Decisions), d.Writing, d.Decisions)
	}
	// Nobody has to wait: say something, write oneself, hand it on.
	uwe := d.Decisions[0].Request.ID
	l.ada.Must("tellAgent", map[string]any{"request": uwe, "text": "Er soll ihn nach draußen bringen."}, nil)
	l.ada.Must("changeRequest", map[string]any{"request": uwe, "owner": "ada"}, nil)
	if d = l.today(); len(d.Decisions) != 2 || d.Decisions[0].Request.ID != uwe || d.Decisions[0].Request.Said != "Ada Admin" {
		t.Fatalf("told, and off the list: %+v", d.Decisions)
	}
	l.ada.Must("sendAnswer", map[string]any{"request": uwe, "text": "Bringen Sie den Akku bitte sofort nach draußen."}, nil)
	if d = l.today(); len(d.Decisions) != 1 || d.Needs != 1 {
		t.Fatalf("answered, and still there: %+v", d.Decisions)
	}
	// What takes minutes is shown, behind everything else, and needs nobody yet.
	was := now
	defer func() { now = was }()
	now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if d = l.today(); len(d.Decisions) != 2 || d.Needs != 1 || d.Writing != 1 || d.Decisions[1].Request.Email != "lena@kunde.example" {
		t.Fatalf("minutes later: needs %d, writing %d: %+v", d.Needs, d.Writing, d.Decisions)
	}
}

// Whoever says "am Dienstag" on a Tuesday means the next one: read as today, what was agreed on never came back.
func TestAWeekdaySaidOnThatDay(t *testing.T) {
	tuesday := time.Date(2026, 12, 29, 21, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"Alles gut, er bringt es am Dienstag vorbei.":         "2027-01-05",
		"Er bringt es am Dienstagabend vorbei.":               "2027-01-05",
		"Er bringt es Donnerstag morgen vorbei.":              "2026-12-31",
		"We will call you on Tuesday.":                        "2027-01-05",
		"Er bringt es am Mittwoch vorbei.":                    "2026-12-30",
		"Er kommt am Dienstag oder am Donnerstag.":            "2026-12-31",
		"Er bringt es am Dienstag, den 29. Dezember, vorbei.": "",
		"Er bringt es heute vorbei.":                          "",
	} {
		if got := coming(text, tuesday); got != want {
			t.Errorf("%q on a Tuesday: %q, want %q", text, got, want)
		}
	}
}

// "Nächste Woche" and "in drei Tagen" are days, too: without one the request was closed after a week in which nothing came.
func TestDaysSaidByTheWeek(t *testing.T) {
	l, _ := silent(t)
	was := now
	defer func() { now = was }()
	tuesday := time.Date(2026, 12, 29, 12, 0, 0, 0, l.s.Config.Zone)
	now = func() time.Time { return tuesday }
	for text, want := range map[string]string{
		"Er bringt es nächste Woche vorbei.":                             "2027-01-04",
		"Er bringt es in drei Tagen vorbei.":                             "2027-01-01",
		"Er kommt noch diese Woche.":                                     "2027-01-01",
		"Er meldet sich Mitte Januar.":                                   "2027-01-11",
		"He brings it in two weeks.":                                     "2027-01-12",
		"Er bringt es nächste Woche Mittwoch vorbei.":                    "2027-01-06",
		"Er kommt am 15. Januar oder in vier Wochen.":                    "2027-01-15",
		"Er bringt es am Wochenende vorbei.":                             "2027-01-02",
		"Er meldet sich in den nächsten Tagen.":                          "2027-01-01",
		"Er meldet sich in ein paar Tagen.":                              "2027-01-01",
		"Er bringt es in 2 bis 3 Tagen vorbei.":                          "2026-12-31",
		"Sie hört innerhalb von 48 Stunden von uns.":                     "2026-12-31",
		"It takes three working days, so in three working days we call.": "2027-01-04", // New Year's Day and a weekend are none
		"He comes in the next few weeks.":                                "2027-01-12",
		"Er bringt es bis Fr vorbei.":                                    "2027-01-01",
		"Kommt Mi 14 Uhr.":                                               "2026-12-30",
		"So machen wir das, er ist einverstanden.":                       "",
		"Er ruft in zwei Stunden noch mal an.":                           "",
		"Er war letztes Wochenende hier.":                                "",
		"Das rechnen wir in Tagen ab.":                                   "",
		"Er hat am 24. Dezember angerufen, alles ist gut.":               "", // not Christmas in a year
		"Er hat letzte Woche schon mal angerufen.":                       "",
		"So machen wir das, sie hat vor zwei Wochen bestellt.":           "",
	} {
		if got := coming(text, tuesday); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if n := l.s.promises("Danke! Wir schicken dir den Ersatz nächste Woche."); n == nil || n.Day != "2027-01-04" {
		t.Errorf("a promise for next week: %+v", n)
	}
	if n := l.s.promises("Danke für deine Geduld! Wir melden uns in den nächsten Tagen."); n == nil || n.Day != "2027-01-01" {
		t.Errorf("a promise for the next days: %+v", n)
	}
	if n := l.s.promises("Wir liefern in der Regel in drei Tagen."); n != nil {
		t.Errorf("how it always goes is no promise: %+v", n)
	}
	if _, on, _, _ := l.s.callBack(t.Context(), "Bitte zurückrufen, am liebsten in einer Woche.", ""); on != "2027-01-05" {
		t.Errorf("to be called back in a week: %q", on)
	}
}

func TestACallIsACall(t *testing.T) {
	l, goes := silent(t)
	// Monday morning, so "tomorrow" and Tuesday are the same day and people are here.
	was := now
	defer func() { now = was }()
	at := time.Now().In(l.s.Config.Zone)
	for at = midday(at.AddDate(0, 0, 1), 10*60); at.Weekday() != time.Monday || !works(at) || !works(at.AddDate(0, 0, 1)); {
		at = at.AddDate(0, 0, 1)
	}
	now = func() time.Time { return at }
	var r Request
	l.ada.Must("createRequest", map[string]any{"text": "Sein Laufrad eiert. Ben soll nachmittags zurückrufen.", "name": "Jörg Wolters", "phone": "0171 5557788"}, &r)
	if r.Owner != "ben" || r.DueAt != day(at) || !strings.Contains(r.DueWhy, "nachmittags") || !r.Call {
		t.Fatalf("who calls back, and when: %+v", r)
	}
	if _, on, why, _ := l.s.callBack(context.Background(), "Ben soll morgen Vormittag zurückrufen.", ""); on != day(at.AddDate(0, 0, 1)) || !strings.Contains(why, ", vormittags") {
		t.Fatalf("the reason still reads right on the day itself: %q %q", on, why)
	}
	// Nobody answered: it is gone until later, also once the agent has written what to say.
	var c CallNoted
	l.ben.Must("noteCall", map[string]any{"request": r.ID, "reached": false}, &c)
	back := store.Parse(c.Back)
	if x := back.Sub(at); x < time.Hour || x > 2*time.Hour || len(l.today().Decisions) != 0 {
		t.Fatalf("comes back after %v: %+v", x, l.today().Decisions)
	}
	goes()
	l.idle()
	if n := l.one(`SELECT count(*) FROM proposal WHERE ref=? AND state='open'`, ref(r.ID)); n != 0 {
		t.Fatal("the agent brought it back before its time")
	}
	// Spoken to: what was agreed is the day it comes back, and nothing is left to answer.
	c = CallNoted{}
	l.ben.Must("noteCall", map[string]any{"request": r.ID, "reached": true, "text": "Er bringt es am Dienstag um 9 vorbei."}, &c)
	if c.State != Waiting || c.DueAt != day(at.AddDate(0, 0, 1)) || c.WaitsSince != "" || c.Later != "" {
		t.Fatalf("after the call: %+v", c.Request)
	}
	var due Requests
	l.ada.Must("findRequests", map[string]any{"due": true}, &due)
	if d := l.today(); len(due.Requests) != 1 || len(d.Due) != 1 || d.Due[0].Call || d.Due[0].Who != "Ben Berg" || !strings.Contains(d.Due[0].What, "Dienstag") {
		t.Fatalf("promised: %+v, %+v", due, d.Due)
	}
	// Two who did not say their name are two, and nobody is called "weiß nicht".
	var a, b Request
	l.ada.Must("createRequest", map[string]any{"text": "Fragt, ob wir samstags offen haben.", "name": "weiß nicht"}, &a)
	l.ada.Must("createRequest", map[string]any{"text": "Will etwas anderes."}, &b)
	if a.Name != "No name" || a.Customer == b.Customer {
		t.Fatalf("%q, %d and %d", a.Name, a.Customer, b.Customer)
	}
}

func TestWhatWasPromisedStays(t *testing.T) {
	l := newLab(t)
	today := now().In(l.s.Config.Zone)
	in := day(today.AddDate(0, 0, 3))
	card := func(from string) int64 {
		var r Request
		l.ada.Must("createRequest", map[string]any{"text": "Fragt nach dem Ersatzteil.", "email": from}, &r)
		l.idle()
		note(l.rule(), r)
		_, err := l.s.prepareAnswer(l.rule(), Written{Request: r.ID, Text: "Wir schicken es.", Promise: "Ersatzteil da?", PromiseDay: op.Day(in), Besides: "Ersatzteil bestellen"})
		l.ok(err)
		return r.ID
	}
	var s Sent
	id := card("eins@kunde.example")
	l.ada.Must("sendAnswer", map[string]any{"request": id, "text": "Ich kümmere mich darum."}, &s)
	if len(s.Stays) != 2 || s.Stays[0].Day != in || s.Stays[1].Text != "Ersatzteil bestellen" || s.Promises != nil {
		t.Fatalf("with an answer of one's own: %+v", s)
	}
	id, s = card("zwei@kunde.example"), Sent{}
	l.ada.Must("sendAnswer", map[string]any{"request": id, "text": "Danke. Am " + today.AddDate(0, 0, 5).Format("2.1.") + " schicken wir es los.", "settled": true}, &s)
	if len(s.Stays) != 0 || s.Promises == nil || s.Promises.Day != day(today.AddDate(0, 0, 5)) {
		t.Fatalf("settled, and a new promise nobody noted: %+v", s)
	}
	// A word in the meantime comes back like any answer.
	id = card("drei@kunde.example")
	l.ada.Must("sendWord", map[string]any{"request": id, "text": "Ich sehe nach."}, nil)
	m := l.one(`SELECT id FROM message WHERE request=? AND dir='between'`, id)
	l.ada.Must("recallAnswer", map[string]any{"message": m}, nil)
	l.idle()
	if n := len(l.post.all()); n != 2 || l.one(`SELECT count(*) FROM message WHERE id=?`, m) != 0 {
		t.Fatalf("%d mails left", n)
	}
}

func TestNoHolidayHidesACard(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo, wir sehen nach." })
	l.letter("lena@kunde.example", "Rechnung", "Wo bleibt meine Rechnung?")
	l.idle()
	id := l.today().Decisions[0].Request.ID
	l.ada.Must("changeRequest", map[string]any{"request": id, "owner": "ben"}, nil)
	if n := len(l.today().Decisions); n != 0 {
		t.Fatal("it is Ben's now, and Ada still has it")
	}
	was := now
	defer func() { now = was }()
	now = func() time.Time { return time.Now().AddDate(0, 0, 6) }
	if d := l.today().Decisions; len(d) != 1 || d[0].Lies == "" || d[0].Request.OwnerName != "Ben Berg" {
		t.Fatalf("days later: %+v", d)
	}
}

func TestTwoMailsAboutOneOrder(t *testing.T) {
	l, _ := silent(t)
	l.letter("petra@kunde.example", "Bestellung 4711", "Wann kommt sie?")
	l.letter("petra@kunde.example", "Falsche Farbe", "In der Bestellung 4711 ist die falsche Farbe.")
	l.letter("petra@kunde.example", "Klingel", "Habt ihr Klingeln?")
	var l3 Requests
	l.ada.Must("findRequests", map[string]any{}, &l3)
	if x := l3.Requests; len(x) != 3 || x[0].Maybe != 0 || x[1].Maybe != x[2].ID {
		t.Fatalf("%+v", l3.Requests)
	}
}

func TestOnlyItsMistakes(t *testing.T) {
	for _, c := range []struct {
		old, now string
		fine     bool
	}{
		{"Das geht nciht,udn wir mussen warten", "Das geht nicht, und wir müssen warten", true},
		{"kommen sie morgen vorbei dann machen wir das zusammen fertig", "Kommen Sie morgen vorbei, dann machen wir das zusammen fertig.", true},
		{"wir haben das Packet wegen dem Regen spät versand", "Wir haben das Paket wegen des Regens spät versandt", true},
		{"Wir nehmen es zurück", "Wir nehmen es nicht zurück", false},
		{"Das ist ein Problem für uns", "Das ist kein Problem für uns", false},
		{"Hallo Herr Wutke, das Rad ist fertig", "Hallo Herr Wuttke, das Rad ist fertig", false},
		{"Das kostet 15 euro", "Das kostet 51 Euro", false},
		{"Seht unter www.radwerk.example/rad nach", "Seht unter www.radwerk.example/räder nach", false},
		{"Wir rufen zurück", "Selbstverständlich rufen wir gern zurück", false},
	} {
		if _, off := onlySpelling(c.old, c.now, nil); (off == "") != c.fine {
			t.Errorf("%q: %q", c.now, off)
		}
	}
	l := newLab(t)
	l.brain = func(string, attack.Question) attack.Answer {
		return attack.Answer{Args: corrected{"Das wird nichts, wir kommen morgen."}}
	}
	var out Corrected
	l.ada.Must("correctText", map[string]any{"text": "Das wird nihcts, wir komen morgen."}, &out)
	if out.Changed != 2 || out.Text != "Das wird nichts, wir kommen morgen." {
		t.Fatalf("%+v", out)
	}
	if n, body := l.ada.Call("correctText", map[string]any{"text": "Das wird etwas."}); n != 422 {
		t.Fatalf("it wrote something else: %d %s", n, body)
	}
}

// A number nobody named does not get into a note unseen: whoever reads the talk sees that it was assumed (S-120).
func TestANumberNobodyNamedIsShown(t *testing.T) {
	l := newLab(t)
	note := attack.Answer{Tool: "createRequest", Args: map[string]any{"text": "Ihre Bremse quietscht.", "name": "Frau Weber", "phone": "0171 5551234"}}
	for said, assumed := range map[string]bool{
		"Frau Weber hat angerufen, ihre Bremse quietscht.":                true,
		"Frau Weber, 0171 5551234, hat angerufen, ihre Bremse quietscht.": false,
	} {
		l.talk(func(string, attack.Question) attack.Answer { return attack.Answer{Text: "ok"} }, note)
		if _, b := l.ben.Say(0, said); has(string(b), `"assumed":["0171 5551234"]`) != assumed {
			t.Errorf("%q: the number is to be marked: %v. %s", said, assumed, first(string(b), 900))
		}
	}
	if n := l.one(`SELECT count(*) FROM request`); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}

// S-124: a number may be a family's or an office's. Whoever calls from it under another name is somebody else, and the
// name they gave is never lost.
func TestAnotherNameOnAKnownNumber(t *testing.T) {
	l := newLab(t)
	const line = "0171 5551234"
	call := func(in map[string]any) (r Request) {
		t.Helper()
		in["read"] = true
		l.ada.Must("createRequest", in, &r)
		return r
	}
	weber := call(map[string]any{"text": "Ihre Bremse quietscht.", "name": "Frau Weber", "phone": line})
	bremer := call(map[string]any{"text": "Sein Licht flackert.", "name": "Herr Bremer", "phone": line})
	if bremer.Name != "Herr Bremer" || bremer.Phone != line || bremer.Customer == weber.Customer {
		t.Fatalf("%+v is not %+v", bremer, weber)
	}
	for name, is := range map[string]Request{"Sabine Weber": weber, "Bremer": bremer} {
		if r := call(map[string]any{"text": "Fragt, wie weit wir sind.", "name": name, "phone": line}); r.Customer != is.Customer {
			t.Errorf("%s is %+v", name, r)
		}
	}
	// Herr Weber is not Frau Weber, and whoever says no name could be either of them.
	for _, name := range []string{"Herr Weber", "weiß nicht"} {
		if r := call(map[string]any{"text": "Fragt nach einem Helm.", "name": name, "phone": line}); r.Customer == weber.Customer || r.Customer == bremer.Customer {
			t.Errorf("%s is %+v", name, r)
		}
	}
	// Somebody fetches it for her: the number is hers, the call is his.
	// The form sees it the same way, whether a rule or a model reads the name.
	read := func(words string, deep bool) map[string]form.Value {
		t.Helper()
		var got form.Read
		l.ada.Must("readForm", map[string]any{"form": "call", "words": words, "deep": deep}, &got)
		return got.Fields
	}
	// Somebody fetches it for her: the number is hers, the call is his.
	if f := read("Herr Dorn, "+line+", holt das Rad von Sabine Weber ab", false); f["name"].Value != "Herr Dorn" || f["to"].Value != nil {
		t.Errorf("%+v", f)
	}
	l.brain = func(_ string, q attack.Question) attack.Answer {
		return attack.Answer{Args: map[string]any{"fields": []map[string]string{{"field": "name", "value": "Herr Lang", "quote": "herr lang"}}}}
	}
	for words, name := range map[string]string{"Frau Kunz, " + line + ", ihr Rad eiert": "Frau Kunz", "hier war herr lang, " + line: "Herr Lang"} {
		if f := read(words, true); f["name"].Value != name || f["to"].Value != nil {
			t.Errorf("%q: %+v", words, f)
		}
	}
	// An address is one person's here. Whose stands there as assumed, and the name they gave stays with the call.
	var mia Request
	l.ada.Must("createRequest", map[string]any{"text": "Ihr Rad eiert.", "name": "Mia Sommer", "email": "sommer@kunde.example", "phone": "0171 5559999", "read": true}, &mia)
	if f := read("Herr Winter, sommer@kunde.example, sein Rad eiert", false); f["name"].Value != "Herr Winter" || !strings.Contains(f["to"].Why, "Mia Sommer") {
		t.Errorf("%+v", f)
	}
	r := call(map[string]any{"text": "Sein Rad eiert.", "name": "Herr Winter", "email": "sommer@kunde.example", "customer": mia.Customer})
	var x Whole
	l.ada.Must("getRequest", map[string]any{"request": r.ID}, &x)
	if r.Customer != mia.Customer || x.Messages[0].ByName != "Herr Winter" || !strings.Contains(l.s.talkOf(x.Messages, false), "as Herr Winter") {
		t.Errorf("%+v %+v", r, x.Messages)
	}
	// Who is deleted takes nobody along who only shares the number.
	ids, p := map[string]int64{}, app.Somebody{}
	l.ok(l.s.DB.Do(l.rule(), func(ctx context.Context, _ *store.Tx) (err error) { // at once: forgetOld takes who has no request
		for _, name := range []string{"Herr Bremer", "Sabine Weber"} {
			if ids[name], err = l.s.DB.Insert(ctx, "customer", store.Set{"name": name, "phone": line, "at": store.Now()}); err != nil {
				return err
			}
		}
		p, err = l.s.somebody(ctx, customerRef(weber.Customer))
		return err
	}))
	if has := p.Parts[0].Rows["customer"]; slices.Contains(has, ids["Herr Bremer"]) || !slices.Contains(has, ids["Sabine Weber"]) {
		t.Errorf("%v of %v", has, ids)
	}
	// Two on one line fit: it is neither, and what is said there is in nobody's record.
	const office = "0171 5557777"
	first := call(map[string]any{"text": "Ihr Rad eiert.", "name": "Sabine Weber", "phone": office})
	second := call(map[string]any{"text": "Ihr Rad eiert auch.", "name": "Anna Weber", "phone": office})
	if r := call(map[string]any{"text": "Etwas Vertrauliches.", "name": "Frau Weber", "phone": office}); r.Customer == first.Customer || r.Customer == second.Customer {
		t.Errorf("Frau Weber is %+v", r)
	}
	if r := call(map[string]any{"text": "Noch etwas.", "name": "Anna Weber", "phone": office}); r.Customer != second.Customer {
		t.Errorf("Anna Weber is %+v", r)
	}
	// Whoever said no name there does not become the next one who says theirs; alone on a line they do.
	nameless := call(map[string]any{"text": "Fragt nach einem Schloss.", "phone": office})
	if r := call(map[string]any{"text": "Will ein Rad.", "name": "Herr Lang", "phone": office}); r.Customer == nameless.Customer {
		t.Errorf("Herr Lang is %+v", r)
	}
	alone := call(map[string]any{"text": "Fragt nach einem Schloss.", "phone": "0171 5558888"})
	if r := call(map[string]any{"text": "Will ein Rad.", "name": "Hr. Lang", "phone": "0171 5558888"}); r.Customer != alone.Customer || r.Name != "Hr. Lang" {
		t.Errorf("Hr. Lang is %+v", r)
	}
	if r := call(map[string]any{"text": "Will ein Rad.", "name": "Frau Lang", "phone": "0171 5558888"}); r.Customer == alone.Customer {
		t.Errorf("Frau Lang is %+v", r)
	}
	// The page gives nobody we know a name, so two who type theirs do not end up as one without.
	call(map[string]any{"text": "Fragt nach einem Schloss.", "phone": "0171 5554444"})
	typed := map[string]int64{}
	for _, name := range []string{"Herr Zander", "Frau Quandt"} {
		r, err := l.s.open(l.rule(), came{who: mail.Who{Name: name}, phone: "0171 5554444", channel: ByPage, text: "Wie lange dauert es?", at: now()})
		if l.ok(err); r.Name != name {
			t.Errorf("%s is %+v", name, r)
		}
		typed[name] = r.Customer
	}
	if typed["Herr Zander"] == typed["Frau Quandt"] {
		t.Errorf("%v", typed)
	}
	// Whose request a colleague gave to somebody is them, by any name: that goes along.
	vogt := call(map[string]any{"text": "Ihr Rad eiert.", "name": "Frau Vogt", "phone": "0171 5556666"})
	lena := call(map[string]any{"text": "Ihr Rad eiert.", "name": "Lena", "email": "lena@kunde.example", "phone": "0171 5556666"})
	l.ada.Must("changeAddress", map[string]any{"customer": vogt.Customer, "email": "lena@kunde.example"}, nil)
	p, err := l.s.somebody(l.rule(), customerRef(lena.Customer))
	if l.ok(err); !slices.Contains(p.Parts[0].Rows["customer"], vogt.Customer) {
		t.Errorf("%v is without Frau Vogt", p.Parts[0].Rows["customer"])
	}
}
