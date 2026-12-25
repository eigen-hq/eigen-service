package letter

import "testing"

func TestAttached(t *testing.T) {
	for text, want := range map[string]string{
		"Hallo Frau Krug,\n\nden Rücksendeschein finden Sie im Anhang. Danach dauert es 5 Tage.": "im Anhang",
		"Anbei die Anleitung.":                                       "Anbei",
		"Hi Tom, the form is attached. Print it, sign it.":           "is attached",
		"Bonjour, vous trouverez ci-joint le formulaire.":            "ci-joint",
		"Schicken Sie uns gern ein Foto im Anhang.":                  "",
		"Please send us a photo of it, attached to your answer.":     "",
		"Der Anhänger kostet 40 Euro. Der Schlauch hängt am Rahmen.": "",
		"We are attached to our customers.":                          "",
		"":                                                           "",
	} {
		if got := Attached(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}
