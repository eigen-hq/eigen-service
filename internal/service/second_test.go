package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// S-123: a draft is read once more, too, not only what leaves by itself. "Both are the same bike, and we had repaired
// the brake" was in one, and nobody had said it.
func TestNobodySaidThat(t *testing.T) {
	w := start(t)
	w.looks = true
	brakes := w.topic("Bremsen", "Eine Bremse einstellen kostet 19 €.", false)
	do[Topic](w, "changeTopic", map[string]any{"topic": brakes.ID, "how": "Schleift sie nach einer Woche wieder, ist der Belag schuld."})
	const claim = "Beide gehören zum selben Rad, und die Bremse hatten wir repariert."
	stubborn, vows, looked, heard, writes := false, []string(nil), "", "", 0
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(brakes.ID), ""
		case "write":
			writes++
			if heard = q.last; heard != "" && !stubborn {
				return "write", writeIn{Text: "Hallo Frau Weber, einstellen kostet 19 €.", Topics: []int64{brakes.ID}}, ""
			}
			return "write", writeIn{Text: "Hallo Frau Weber, " + claim + " Einstellen kostet 19 €.", Topics: []int64{brakes.ID}, Vows: vows}, ""
		case "second-look":
			looked = q.system + q.text
			if _, answer, _ := strings.Cut(q.text, "<The answer>"); strings.Contains(answer, claim) {
				return "answer", Doubts{Statements: []string{strings.TrimSuffix(claim, ".")}, Unasked: []string{"x"}}, ""
			}
			return "answer", Doubts{Statements: []string{}, Unasked: []string{}}, ""
		}
		return "", nil, "?"
	}
	lies := func(from string) (a Answer, c *Checked) {
		t.Helper()
		for _, d := range do[Today](w, "getToday", app.None{}).Decisions {
			if d.Request.Email == from && json.Unmarshal(d.Card.Input, &a) == nil && d.Check != nil {
				return a, d.Check
			}
		}
		t.Fatal("no draft for", from)
		return a, c
	}

	// It hears that once and takes it out: whoever reads the draft finds nothing to doubt.
	w.mail("weber@kunde.example", "Bremse", "Meine Bremse schleift schon wieder. Was kostet das?")
	a, c := lies("weber@kunde.example")
	if strings.Contains(a.Text, "repariert") || len(c.Doubts) != 0 || writes != 2 || !strings.Contains(heard, "nobody-said") {
		t.Fatalf("%d drafts, heard %q: %s %+v", writes, heard, a.Text, c)
	}
	// It knew what whoever wrote it knew: how we go about it is no invention.
	for _, x := range []string{"ist der Belag schuld", "schleift schon wieder", "Einstellen kostet 19 €", "A colleague glances over it"} {
		if !strings.Contains(strings.ToLower(looked), strings.ToLower(x)) {
			t.Errorf("the second look did not read %q", x)
		}
	}

	// It stays with it: the sentence is marked, as it stands there, and nothing else is held against it.
	stubborn = true
	w.mail("weber2@kunde.example", "Bremse", "Und mein Licht flackert. Was kostet das?")
	if _, c = lies("weber2@kunde.example"); !slices.Equal(c.Doubts, []string{strings.TrimSuffix(claim, ".")}) || c.Holds[0].Code != "unfounded" || slices.ContainsFunc(c.Holds, func(h gate.Reason) bool { return h.Code == "unasked" }) {
		t.Fatalf("%+v", c)
	}
	// What a person has to say yes to anyway has a mark of its own.
	vows = []string{"die Bremse hatten wir repariert", claim}
	w.mail("weber3@kunde.example", "Bremse", "Was kostet das?")
	if _, c = lies("weber3@kunde.example"); len(c.Doubts) != 0 || len(c.Vows) == 0 {
		t.Fatalf("%+v", c)
	}

	// Where it answers alone, what it took out keeps the answer here: somebody looks at that.
	stubborn, vows = false, nil
	do[Topic](w, "trustTopic", map[string]any{"topic": brakes.ID})
	w.mail("weber4@kunde.example", "Bremse", "Was kostet das?")
	if _, c = lies("weber4@kunde.example"); len(c.Holds) != 1 || c.Holds[0].Code != "struck" || !strings.Contains(c.Holds[0].Says, "selben Rad") || len(c.Doubts) != 0 {
		t.Fatalf("%+v", c)
	}
}

// F80: to greet somebody by their name says nothing anyone would have to look up. By another's it does.
func TestAGreetingIsNoClaim(t *testing.T) {
	w := start(t)
	w.looks = true
	brakes := w.topic("Bremsen", "Eine Bremse einstellen kostet 19 €.", false)
	hello, looked := "Guten Tag Frau Weber", ""
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(brakes.ID), ""
		case "write":
			return "write", writeIn{Text: hello + ",\n\neinstellen kostet 19 €.", Topics: []int64{brakes.ID}}, ""
		case "second-look":
			looked = q.text
			return "answer", Doubts{Statements: []string{hello}}, ""
		}
		return "", nil, "?"
	}
	for i, x := range []struct {
		hello, name, text string
		doubted           bool
	}{
		{"Guten Tag Frau Weber", "Frau Weber", "Ihre Bremse quietscht.", false},
		{"Liebe Frau Weber", "Sabine Weber", "Ihre Bremse quietscht.", false},
		{"Hallo", "Uwe Kolb", "Seine Bremse quietscht.", false},
		{"Guten Tag Herr Brandt", "", "Herr Brandt sagt, seine Bremse quietscht.", false},
		{"Guten Tag Frau Krüger", "Frau Wolters", "Ihre Bremse quietscht.", true},
		{"Guten Tag Herr Lang", "Frau Lang", "Die Bremse quietscht.", true},
		{"Hallo Frau Kunz, die Bremse ist repariert", "Frau Kunz", "Ihre Bremse quietscht.", true},
		{"Guten Tag Frau Vogt, ist repariert", "Frau Vogt", "Ist ihre Bremse repariert?", true},
		{"Hallo, die Bremse ist repariert", "Lena Vogt", "Stimmt es, die Bremse ist repariert?", true},
	} {
		hello = x.hello
		r := do[Request](w, "createRequest", map[string]any{"text": x.text, "name": x.name, "phone": "0171 555123" + itoa(int64(i)), "read": true})
		w.idle()
		c := do[Whole](w, "getRequest", map[string]any{"request": r.ID}).Check
		if c == nil || (len(c.Doubts) > 0) != x.doubted {
			t.Errorf("%q to %q: %+v", x.hello, x.name, c)
		}
		if x.name != "" && !strings.Contains(looked, "<Who it goes to>\n"+x.name) {
			t.Errorf("the second look does not know whom %q goes to", x.hello)
		}
	}
}

// Where nobody reads along, only the name the customer gave themselves is a greeting: not whom they greeted, and not
// whom they wrote about.
func TestAWrongGreetingStaysHere(t *testing.T) {
	w := start(t)
	w.looks = true
	top := w.topic("Inspektion", "Die Inspektion dauert zwei Tage.", true)
	hello := ""
	w.think = func(q thought) (string, any, string) {
		switch q.what {
		case "sort":
			return "answer", sorts(top.ID), ""
		case "write":
			return "write", writeIn{Text: hello + ",\n\ndie Inspektion dauert zwei Tage.", Topics: []int64{top.ID}}, ""
		case "second-look":
			return "answer", Doubts{Statements: []string{hello}}, ""
		}
		return "", nil, "?"
	}
	for i, x := range []struct {
		hello, text string
		leaves      bool
	}{
		{"Hallo Lena Vogt", "Wie lange dauert die Inspektion?", true},
		{"Hallo Lena", "Wie lange dauert die Inspektion?", true},
		{"Hallo Tom", "Hallo Tom, wie lange dauert die Inspektion?", false},
		{"Lieber Thomas", "Mein Mann Thomas hat das Rad gebracht. Wie lange dauert die Inspektion?", false},
		{"Hallo, das Rad ist fertig", "Stimmt es, das Rad ist fertig? Wie lange dauert die Inspektion?", false},
	} {
		hello = x.hello
		from := "lena" + itoa(int64(i)) + "@kunde.example"
		w.mail(from, "Inspektion", x.text)
		r := do[Requests](w, "findRequests", map[string]any{"text": from}).Requests
		if len(r) != 1 {
			t.Fatalf("%d requests from %s", len(r), from)
		}
		l := do[Whole](w, "getRequest", map[string]any{"request": r[0].ID}).Messages
		if left := l[len(l)-1].Dir == "out"; left != x.leaves {
			t.Errorf("%q to %q: left alone %t", x.hello, x.text, left)
		}
	}
}
