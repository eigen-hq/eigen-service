package proof

import (
	"strings"
	"testing"
	"time"
)

func TestSpans(t *testing.T) {
	near := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) // a Friday
	for text, want := range map[string]string{
		"Wir haben vom 31. bis 3. zu.":                                                 "12-31>01-03",
		"Vom 31. Dezember bis zum 3. haben wir zu.":                                    "12-31>01-03",
		"Vom Donnerstag, 31. Dezember, bis Sonntag, 3. Januar, geschlossen.":           "12-31>01-03",
		"Vom 31. Dezember bis 3. Januar geschlossen. Ab 4. Januar sind wir wieder da.": "12-31>01-03 01-04 back",
		"Bis 3. Januar zu, ab 4. wieder da.":                                           "01-03 01-04 back",
		"We are back on 4 January.":                                                    "01-04 back",
		"Am 24., 25. und 31. Dezember geschlossen.":                                    "12-24 12-25 12-31",
		"Am 25. und 26. Dezember und am 1. Januar haben wir geschlossen.":              "12-25 12-26 01-01",
		"Closed from the 31st to the 3rd.":                                             "12-31>01-03",
		"Am 31. haben wir nur bis 12 Uhr offen.":                                       "12-31",
		"Der Laden ist im 3. Stock. 2. Tür links, die 5. Klingel.":                     "",
		"1. Akku laden\n2. Schloss öffnen":                                             "",
		"An Heiligabend bis 12 Uhr, Silvester zu.":                                     "12-24 12-31",
		"Samstag, 2. Januar passt.":                                                    "01-02",
		"Samstags haben wir offen, jeden Montag auch.":                                 "",
		"Montag bis Freitag 9 bis 18 Uhr, Samstag 10 bis 15 Uhr.":                      "12-26 listed",
		"Deine Bestellung vom 28. Dezember ist unterwegs.":                             "12-28 of",
		"Freitag nächste Woche, dem 1. Januar, haben wir zu.":                          "01-01",
		"24.12. bis 3.1. geschlossen":                                                  "12-24>01-03",
	} {
		var got []string
		for _, s := range Spans(text, near) {
			x := s.From.Format("01-02")
			if !s.To.Equal(s.From) {
				x += ">" + s.To.Format("01-02")
			}
			for k, on := range map[string]bool{" back": s.Back, " listed": s.Listed, " of": s.Of} {
				if on {
					x += k
				}
			}
			got = append(got, x)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: %q, want %q", text, s, want)
		}
	}
}

// The customer asks about "am 27. und 28.", the answer says "28. Dezember": that day is theirs, and no other one is.
func TestADayInOtherWords(t *testing.T) {
	friday := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	for _, x := range []struct{ said, answer, want string }{
		{"Habt ihr am 27. und 28. auf?", "Am 27. und 28. Dezember haben wir zu.", "28. Dezember said"},
		{"Habt ihr am 27. und 28. auf?", "Am 29. Dezember haben wir offen.", "29. Dezember open"},
		{"Geht es morgen?", "Am 26. Dezember ist zu.", "26. Dezember said"},
		{"Are you open from the 28th to the 30th?", "On 28 December we are closed.", "28 December said"},
		{"Geht es am Dienstag?", "Am 29. Dezember geht es.", "29. Dezember open"}, // worked out, not said
	} {
		src := Source{Ref: "message/1", Text: x.said, Said: true}
		got := ""
		for _, f := range Asked(Check(x.answer, []Source{src}), friday, src, friday) {
			if f.Kind == "date" {
				got = f.Text + " " + string(f.State)
			}
		}
		if got != x.want {
			t.Errorf("%s: got %q, want %q", x.answer, got, x.want)
		}
	}
}

// Whoever puts something right names what was wrong, mostly without its unit. It has to have been said by us.
func TestWhatIsPutRight(t *testing.T) {
	src := []Source{{Ref: "message/1", Text: "Pakete kommen in 2 bis 4 Werktagen an und kosten 69 €."}, {Ref: "message/2", Text: "Bei anderen sind es 7 Euro und 3 Werktage", Said: true}}
	for answer, want := range map[string]string{
		"Ein Paket braucht 5 bis 7 Werktage und nicht 2 bis 4.":      "open proved proved",
		"It takes 5 to 7 working days, not 2 to 4.":                  "open proved proved",
		"Es sind 75 € statt 69.":                                     "open proved",
		"Es sind 75 €, nicht 7.":                                     "open open",
		"Ein Paket braucht 5 bis 7 Werktage und nicht 3 bis 6.":      "open open open",
		"Es kostet 75 €. Leider kommen nicht 2.":                     "open open",
		"Wir schicken dir 2 Schläuche und nicht 4. Es bleibt dabei.": "open open",
	} {
		var got []string
		for _, f := range Check(answer, src) {
			got = append(got, string(f.State))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v, want %s", answer, got, want)
		}
	}
}

func TestNextWeek(t *testing.T) {
	for text, want := range map[string]string{
		"am liebsten Freitag nächste Woche": "2027-01-01", "Nächste Woche Montag geht": "2026-12-28", "on Friday next week": "2027-01-01", "next week on Tuesday": "2026-12-29",
		"Montag in der übernächsten Woche": "2027-01-04", "am Montag, nächste Woche ist zu spät": "2026-12-28", "Freitag passt": "2026-12-25", "Dienstag früh nächster Woche": "2026-12-29",
	} {
		if l := Spans(text, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)); len(l) != 1 || l[0].From.Format(time.DateOnly) != want {
			t.Errorf("%s: %+v, want %s", text, l, want)
		}
	}
}
