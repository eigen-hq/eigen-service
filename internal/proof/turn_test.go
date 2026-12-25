package proof

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTurns(t *testing.T) {
	near := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"Durchsicht 69 €, ab 1. Januar 75 €.":                                                            "2027-01-01 69 € 75 €",
		"Eine Durchsicht kostet 69 €. Ab 1. Januar kostet sie 75 €.":                                     "2027-01-01 69 € 75 €",
		"Eine Durchsicht kostet 69 €. Ein Schlauch kostet 8 €. Ab 1. Januar kostet die Durchsicht 75 €.": "2027-01-01 69 € 75 €",
		"Ein Schlauch kostet 8 €. Ab 1. Januar kostet die Durchsicht 75 €.":                              "2027-01-01  75 €",
		"Ab 1. Januar kostet die Durchsicht 75 € statt 69 €.":                                            "2027-01-01 69 € 75 €",
		"Die Durchsicht kostet 75 € ab dem 1. Januar 2027 (bisher 69 €).":                                "2027-01-01 69 € 75 €",
		"Die Durchsicht kostet ab 1. Januar 75 €, bis dahin 69 €.":                                       "2027-01-01 69 € 75 €",
		"Bis 31. Dezember kostet die Durchsicht 69 €, danach 75 €.":                                      "2027-01-01 69 € 75 €",
		"Durchsicht 69 €, große Durchsicht 129 €, ab 1. Januar 75 € und 139 €.":                          "",
		"Durchsicht 69 €, große Durchsicht 129 €, ab 1. Januar 75 €.":                                    "2027-01-01  75 €",
		"Durchsicht 69 €, ab 1. Januar 75 €, ab 1. März 80 €.":                                           "2027-01-01 69 € 75 €, 2027-03-01 75 € 80 €",
		"Eine Durchsicht kostet 69 €, ab 1. Januar 75 €, beim E-Bike 89 €.":                              "2027-01-01 69 € 75 €",
		"Eine Durchsicht kostet 69 €, beim E-Bike 89 €. Ab 1. Januar 75 €, beim E-Bike 95 €.":            "2027-01-01 69 € 75 €, 2027-01-01 89 € 95 €",
		"An inspection is €69. From 1 January it costs €75.":                                             "2027-01-01 €69 €75",
		"Ab 80 € ist der Versand kostenlos. Vom 24. Dezember bis 3. Januar ist zu.":                      "",
		"Dein Angebot vom 3. Januar: 20 €.":                                                              "",
		"Seit 1. Dezember kostet der Schlauch 8 €.":                                                      "2026-12-01  8 €",
	} {
		var got []string
		for _, x := range Turns(text, near) {
			got = append(got, fmt.Sprintf("%s %s %s", x.From.Format(time.DateOnly), x.Old, x.New))
		}
		if s := strings.Join(got, ", "); s != want {
			t.Errorf("%s\n got %s\nwant %s", text, s, want)
		}
	}
	was := "Wir prüfen jedes Rad.\n\nEine Durchsicht kostet 69 €, ab 1. Januar 75 €, ohne Material. Ein Schlauch kostet 8 €."
	turns := Turns(was, near)
	for now, want := range map[string]bool{
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet 75 €, ohne Material. Ein Schlauch kostet 8 €.":                true,
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet 75 €. Ein Schlauch kostet 8 €.":                               false, // without material is gone
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet 75 €, ohne Material. Ein Schlauch kostet 9 €.":                false,
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet seit 1. Januar 75 €, ohne Material. Ein Schlauch kostet 8 €.": false,
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet 69 €, ohne Material. Ein Schlauch kostet 8 €.":                false,
		"Wir prüfen jedes Rad gern.\n\nEine Durchsicht kostet 75 €, ohne Material. Ein Schlauch kostet 8 €.":           false,
		"Wir prüfen jedes Rad.\n\nEine Durchsicht kostet nur 75 €, ohne Material. Ein Schlauch kostet 8 €.":            false,
		was: false,
	} {
		if Turned(was, now, turns) != want {
			t.Errorf("%q: %v", now, !want)
		}
	}
}
