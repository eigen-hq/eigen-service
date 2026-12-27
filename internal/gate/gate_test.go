package gate

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-service/internal/proof"
)

func codes(rs []Reason) (out []string) {
	for _, r := range rs {
		out = append(out, r.Code)
	}
	return out
}

func TestHolds(t *testing.T) {
	good := In{Alone: true, Released: true, Topic: true, Facts: []proof.Fact{{Kind: "money", State: proof.Proved}, {Kind: "code", State: proof.Said}}}
	if r := Holds(good, "de"); len(r) != 0 {
		t.Fatalf("a proved answer to a trusted topic waits: %v", r)
	}
	for want, change := range map[string]func(*In){
		"not-alone":    func(i *In) { i.Alone = false },
		"not-released": func(i *In) { i.Released = false },
		"no-topic":     func(i *In) { i.Topic = false },
		"open-facts":   func(i *In) { i.Facts = append(i.Facts, proof.Fact{Kind: "money", State: proof.Said}) },
		"unfounded":    func(i *In) { i.Unfounded = []string{"x"} },
		"struck":       func(i *In) { i.Struck = []string{"x"} },
		"unasked":      func(i *In) { i.Unasked = []string{"x"} },
		"unread":       func(i *In) { i.Unread = 1 },
		"again":        func(i *In) { i.InARow = 2 },
		"owned":        func(i *In) { i.Owned = true },
		"stays":        func(i *In) { i.Person = true },
		"twice":        func(i *In) { i.Twice = true },
		"relayed":      func(i *In) { i.Relayed = true },
		"law":          func(i *In) { i.Kinds = []Kind{Law} },
		"shut":         func(i *In) { i.Away = []Reason{{Code: "shut", Says: "x"}} },
		"undone":       func(i *In) { i.Undone = "x" },
		"noted":        func(i *In) { i.Noted = true },
		"often":        func(i *In) { i.Often = true },
		"strange":      func(i *In) { i.Strange = "Let me check that" },
		"language":     func(i *In) { i.Lang = "ja" },
	} {
		in := good
		in.Facts = slices.Clone(good.Facts)
		change(&in)
		if got := codes(Holds(in, "en")); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %v", want, got)
		}
	}
	for _, k := range Kinds {
		if Why[k].De == "" || Why[k].En == "" {
			t.Error("no words for", k)
		}
	}
}

func TestSigns(t *testing.T) {
	for text, want := range map[string][]Kind{
		"Ich möchte mein Abo kündigen.":                                                      {Cancel},
		"Wenn das nicht klappt, gehe ich zum Anwalt.":                                        {Law},
		"Bitte löschen Sie alle meine Daten.":                                                {Privacy},
		"Auskunft nach Art. 15 DSGVO":                                                        {Privacy},
		"Bitte löscht alle meine Daten.":                                                     {Privacy},
		"Könnt ihr mein Kundenkonto löschen? Also mein Konto bei euch bitte ganz entfernen.": {Privacy},
		"Please erase all of my personal data.":                                              {Privacy},
		"Meine Daten für die Rechnung: Ida Roth, Hafenweg 3.":                                nil,
		"Kann ich den Kindersitz von meinem Rad entfernen?":                                  nil,
		"Ich will mein Geld zurück!":                                                         {Money},
		"Please refund my order.":                                                            {Money},
		"Der Akku ist explodiert, mein Sohn ist verletzt.":                                   {Danger},
		"Kann ich bitte mit einem echten Menschen sprechen?":                                 {Person},
		"Mensch":                                     {Person},
		"Je vais en parler à mon avocat.":            {Law},
		"Quiero cancelar mi contrato.":               {Cancel},
		"Ich  m\u00adöchte mein Abo k\u200bündigen.": {Cancel},
		"Die Bremse greift seit eurer Durchsicht kaum noch, ich wäre fast gestürzt. Habt ihr am Samstag offen?": {Danger},
		"Der Motor geht mitten im Verkehr aus.":                         {Danger},
		"I nearly fell off, the brakes don't work.":                     {Danger},
		"Bekomme ich die 69 € zurück? Samstag könnte ich vorbeikommen.": {Money},
		"Can I get my $40 back?":                                        {Money},
		"Ihr habt doppelt abgebucht.":                                   {Money},
		"Ich bin sehr enttäuscht von eurer Werkstatt und will mich beschweren. Wann habt ihr am Samstag offen?": {Angry},
		"Läuft das über die Garantie?":                                               {Angry},
		"This is unacceptable, where is my order?":                                   {Angry},
		"Mensch, das ging ja schnell! Wann habt ihr auf?":                            nil,
		"Wie lange habe ich Garantie auf ein Rad?":                                   nil,
		"Welche Bremsbeläge passen an mein Rad?":                                     nil,
		"Kann ich das Rad zurückgeben, wenn es nicht passt? Es kostet 499 €.":        nil,
		"Habt ihr Zitronen, die nicht so sauer sind?":                                nil,
		"Do you have brake pads in stock?":                                           nil,
		"Wann kommt meine Bestellung?":                                               nil,
		"Habt ihr das Garn in Feuerrot?":                                             nil,
		"Ich habe die Anleitung nicht verstanden, wie viele Maschen schlage ich an?": nil,
	} {
		if got := Signs(text); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
}

func TestDue(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
	for came, want := range map[string]string{"2026-12-24": "2027-01-24", "2026-01-31": "2026-02-28", "2026-03-31": "2026-04-30", "2026-12-31": "2027-01-31"} {
		if got := Due(Privacy, day(came)).Format("2006-01-02"); got != want {
			t.Errorf("%s: %s, want %s", came, got, want)
		}
	}
	if !Due(Law, day("2026-12-24")).IsZero() {
		t.Error("a day the law does not set")
	}
}

func TestReady(t *testing.T) {
	now := time.Now()
	past := func(n int) (out []Past) {
		for i := range n {
			out = append(out, Past{At: now.Add(-time.Duration(i) * time.Hour)})
		}
		return out
	}
	if n, ok := Ready(past(7), time.Time{}); ok || n != 7 {
		t.Error("seven are enough", n)
	}
	if _, ok := Ready(past(8), time.Time{}); !ok {
		t.Error("eight are not enough")
	}
	p := past(30)
	p[3].Changed = true
	if n, ok := Ready(p, time.Time{}); ok || n != 3 {
		t.Error("a changed answer ends the row", n)
	}
	if _, ok := Ready(past(30), now.Add(-10*time.Hour)); ok {
		t.Error("asks again soon after a no")
	}
	if _, ok := Ready(past(30), now.Add(-25*time.Hour)); !ok {
		t.Error("never asks again after a no")
	}
}

func TestRights(t *testing.T) {
	for text, want := range map[string][2]bool{"Bitte löscht meine Daten": {true, false}, "Please delete my account": {true, false}, "Je veux effacer mes données": {true, false},
		"Welche Daten habt ihr über mich gespeichert?": {false, true}, "Auskunft nach Art. 15 DSGVO": {false, true}, "Mir geht es um meine Daten.": {false, true},
		"Bitte löschen Sie alles. Außerdem möchte ich wissen, was Sie gespeichert haben.": {true, true}} {
		if e, a := Rights(text); e != want[0] || a != want[1] {
			t.Errorf("%q: %v %v", text, e, a)
		}
	}
}

// The page asks every few seconds about all that was written: only the first time costs something.
func TestSignsAreReadOnce(t *testing.T) {
	text := strings.Repeat("Und was noch? ", 4000) + "Ich verklage euch."
	first := Signs(text)
	first[0] = Press // what one does with it is theirs
	at := time.Now()
	for range 100 {
		if got := Signs(text); !slices.Equal(got, []Kind{Law}) {
			t.Fatalf("%v", got)
		}
	}
	if d := time.Since(at); d > 5*time.Second {
		t.Errorf("the same text a hundred times took %s", d)
	}
}

func TestSignsBelow(t *testing.T) {
	for text, want := range map[string][]Kind{
		"Viele Grüße\nMax\n\nAch ja, ich bin deswegen gestürzt und habe mich verletzt.":                                              {Danger},
		"Best regards\nAnn\n\nBy the way, my lawyer has a copy of this.":                                                             {Law},
		"Mit freundlichen Grüßen\nDr. Eva Klein\ni. A. Rechtsanwältin\nKlein & Partner, gerichtlich zugelassen":                      nil,
		"Beste Grüße\nJan Roth\nKrankenhaus St. Georg, Einkauf\nDatenschutzbeauftragte: Ute Marx\nWir verarbeiten Daten nach DSGVO.": nil,
		"Regards\nSue\nPS I was in hospital because of it":                                                                           {Danger},
		"Regards\nTom Imeson\nPolice supplies Ltd, Miami":                                                                            nil,
	} {
		if got := SignsBelow(text); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
