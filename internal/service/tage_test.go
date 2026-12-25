package service

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

// A notice says something else of each of its days (S-99).
func TestANoticeIsReadDayByDay(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 22)
	const eves = "Many close early or all day, and nobody has said how it is here: Thursday, 24 December"
	if x := w.s.free(w.ctx); !strings.Contains(x, eves) || strings.Contains(x, "as on any other day") {
		t.Error(x)
	}
	for text, want := range map[string]string{
		"Am 25. und 26. Dezember haben wir geschlossen, am 29. und 30. Dezember normal offen (die Werkstatt am 29. nur bis 14 Uhr) und an Silvester, 31. Dezember, von 10 bis 13 Uhr. Am 1. und 2. Januar ist zu, ab Dienstag, den 5. Januar, gelten wieder die gewohnten Zeiten.": "25 shut 26 shut 27 28 29 open 30 open 31 short 1 shut 2 shut 3 4 5",
		"Vom 24. Dezember bis 3. Januar haben wir zu, nur am 29. Dezember ist von 10 bis 14 Uhr offen.":                                                      "24 shut 25 shut 26 shut 27 shut 28 shut 29 short 30 shut 31 shut 1 shut 2 shut 3 shut 4 5",
		"Unsere Öffnungszeiten an den Feiertagen: Am 24. und 31. Dezember von 10 bis 13 Uhr, vom 25. bis 27. und am 1. Januar geschlossen, sonst wie immer.": "24 short 25 shut 26 shut 27 shut 28 29 30 31 short 1 shut 2 3 4 5",
		"Geschlossen ist am 1. Januar, am 2. haben wir wie gewohnt offen.":                                                                                   "28 29 30 31 1 shut 2 open 3 4 5",
		"We are closed on 25 and 26 December and on 1 January. On 24 and 31 December we are open from 10 am to 1 pm, on the 29th and 30th as usual.":         "24 short 25 shut 26 shut 27 28 29 open 30 open 31 short 1 shut 2 3 4 5",
		"Zwischen den Jahren ist zu. Ab 4. Januar sind wir wieder da.":                                                                                       "24 shut 25 shut 26 shut 27 shut 28 shut 29 shut 30 shut 31 shut 1 shut 2 shut 3 shut 4 5",
		"Am 24. und 31. Dezember schließen wir um 14 Uhr.":                                                                                                   "24 short 25 26 27 28 29 30 31 short 1 2 3 4 5",
		"Closed from 24 December to 1 January, back on 2 January.":                                                                                           "24 shut 25 shut 26 shut 27 shut 28 shut 29 shut 30 shut 31 shut 1 shut 2 3 4 5",
	} {
		n := do[NoticeKept](w, "changeNotice", map[string]any{"text": text}).Notice
		first := map[bool]int{true: 24, false: 28}[!strings.HasPrefix(want, "25") && !strings.HasPrefix(want, "28")]
		if strings.HasPrefix(want, "25") {
			first = 25
		}
		var got []string
		for d := store.Parse("2026-12-" + itoa(int64(first))); day(d) <= "2027-01-05"; d = d.AddDate(0, 0, 1) {
			is, _ := w.s.on(n, d)
			got = append(got, strings.TrimSpace(d.Format("2")+" "+string(is)))
		}
		if got := strings.Join(got, " "); got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
	if x := w.s.free(w.ctx); strings.Contains(x, "Many close early") {
		t.Error(x)
	}
}

// Which day an answer means, and what it is told of it (S-99): never the whole notice, never "closed" of a day we are there.
func TestAnAnswerHearsOfItsOwnDay(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 25) // a Friday
	w.s.AI.URL = ""
	w.topic("Öffnungszeiten", hours, true)
	do[NoticeKept](w, "changeNotice", map[string]any{"text": "Am 25. und 26. Dezember haben wir geschlossen, am 29. und 30. Dezember normal offen (die Werkstatt am 29. nur bis 14 Uhr) und an Silvester, 31. Dezember, von 10 bis 13 Uhr. Am 1. und 2. Januar ist zu, ab Dienstag, den 5. Januar, gelten wieder die gewohnten Zeiten."})
	claudia := w.came("claudia@kunde.example", "Durchsicht", "Kann ich am 1. Januar zur Durchsicht kommen?")
	lena := w.came("lena@kunde.example", "Offen?", "Wann habt ihr offen?")
	today := w.came("tom@kunde.example", "Offen?", "Habt ihr heute offen?")
	const nothing = " Davon sagt die Antwort nichts."
	for _, x := range []struct {
		request    int64
		text, want string
	}{
		{lena, "Hallo Lena, komm am Dienstag, 29. Dezember, vorbei.", ""},
		{lena, "Hallo Lena, am 31. Dezember kannst du vorbeikommen.", "Am Donnerstag, 31. Dezember, gilt: „von 10 bis 13 Uhr“" + nothing},
		{lena, "Hallo Lena, am 31. Dezember sind wir von 10 bis 13 Uhr da.", ""},
		{claudia, "Hallo Claudia, Freitag passt gut.", "Am Freitag, 1. Januar, habt ihr geschlossen." + nothing},
		{lena, "Hallo Lena, Freitag passt gut.", "Am Freitag, 1. Januar, habt ihr geschlossen." + nothing},
		{today, "Hallo Tom, Freitag haben wir von 9 bis 18 Uhr offen.", "Heute habt ihr geschlossen." + nothing},
		{lena, "Hallo Lena, " + hours, "Am 25. und 26. Dezember und am 1. und 2. Januar habt ihr zu, am 31. Dezember andere Zeiten." + nothing},
	} {
		if got := strings.Join(reasons(do[Checked](w, "checkAnswer", Answer{Request: x.request, Text: x.text}), "shut"), " "); got != x.want {
			t.Errorf("%s\n got %s\nwant %s", x.text, got, x.want)
		}
	}
	for _, x := range []struct{ days, want string }{
		{"2027-01-02 2027-01-03 2027-01-04 2027-01-05 2027-01-06", "vom 2. bis 6. Januar | from 2 to 6 January"},
		{"2026-12-24 2026-12-31 2027-01-01 2027-01-02", "am 24. Dezember und vom 31. Dezember bis 2. Januar | on 24 December and from 31 December to 2 January"},
		{"2026-12-24 2026-12-26 2026-12-28", "am 24., 26. und 28. Dezember | on 24, 26 and 28 December"},
	} {
		var l []time.Time
		for _, d := range strings.Fields(x.days) {
			l = append(l, store.Parse(d))
		}
		if got := listed(l); got.De+" | "+got.En != x.want {
			t.Errorf("%s: %s | %s", x.days, got.De, got.En)
		}
	}
}

// A day they asked about is theirs, however they wrote it, and it leaves with nobody's eyes as little as before (S-100).
func TestADayTheyAskedAbout(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 25)
	w.s.AI.URL = ""
	w.topic("Öffnungszeiten", hours, true)
	mia := w.came("mia@kunde.example", "Offen?", "habt ihr am 27. und 28. auf?")
	k := do[Checked](w, "checkAnswer", Answer{Request: mia, Text: "Hallo Mia, am 27. und 28. Dezember haben wir zu."})
	for _, f := range k.Facts {
		if f.State != "said" {
			t.Errorf("%+v", f)
		}
	}
	if len(reasons(k, "open-facts")) != 1 {
		t.Errorf("%+v", k.Holds)
	}
}

// A price from 1 January on reaches whoever comes on that day, also when they say "Freitag nächste Woche", and what lies
// ready with the old one is written anew (S-100). Who comes before keeps their answer.
func TestTheNewPriceReachesWhomItIsFor(t *testing.T) {
	w := start(t)
	w.on(2026, 12, 25) // a Friday
	top := w.topic("Werkstatt", "Eine Durchsicht kostet 69 €, beim E-Bike 89 €. Bring dein Rad einfach vorbei.", false)
	written := map[string]int{}
	w.think = func(q thought) (string, any, string) {
		name := map[bool]string{true: "lena", false: "claudia"}[strings.Contains(q.text, "am 30. Dezember")]
		switch q.what {
		case "sort":
			return "answer", sorts(top.ID), ""
		case "write":
			written[name]++
			says := "Hallo, die Durchsicht kostet beim E-Bike 89 €."
			if name == "claudia" && strings.Contains(q.system+q.text, "95 €") {
				says = "Hallo Claudia, die Durchsicht kostet beim E-Bike ab 1. Januar 95 €."
			}
			return "write", writeIn{Text: says, Topics: []int64{top.ID}}, ""
		}
		return "", nil, "?"
	}
	claudia := w.came("claudia@kunde.example", "Termin", "Ich brauche einen Termin für mein E-Bike, am liebsten Freitag nächste Woche. Was kostet es?")
	lena := w.came("lena@kunde.example", "Termin", "Was kostet die Durchsicht beim E-Bike am 30. Dezember?")
	do[Topic](w, "changeTopic", map[string]any{"topic": top.ID, "tell": "Eine Durchsicht kostet bis 31. Dezember 69 €, beim E-Bike 89 €. Ab 1. Januar kostet sie 75 €, beim E-Bike 95 €. Bring dein Rad einfach vorbei."})
	why := func(request int64) string {
		k := do[Checked](w, "checkAnswer", Answer{Request: request, Text: "Hallo, die Durchsicht kostet beim E-Bike 89 €.", Topics: []int64{top.ID}})
		return strings.Join(reasons(k, "over"), " ")
	}
	if got := why(claudia); got != "89 € gilt nur bis 31. Dezember. Ab 1. Januar sind es 95 €." {
		t.Error(got)
	}
	if got := why(lena); got != "" {
		t.Error(got)
	}
	w.idle()
	if written["claudia"] != 2 || written["lena"] != 1 {
		t.Errorf("%v", written)
	}
}
