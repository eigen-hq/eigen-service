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
