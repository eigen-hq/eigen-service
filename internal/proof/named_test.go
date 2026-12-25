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
