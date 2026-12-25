package letter

import "testing"

func TestAttached(t *testing.T) {
	for text, want := range map[string]string{
		"Hallo Frau Krug,\n\nden Rücksendeschein finden Sie im Anhang. Danach dauert es 5 Tage.": "im Anhang",
		"Anbei die Anleitung.": "Anbei",
		"Füll das Formular im Anhang aus und schick uns das Paket.":            "im Anhang",
		"Bitte das Formular im Anhang ausfüllen und ins Paket legen.":          "im Anhang",
		"Im Anhang findest du ein Bild, das zeigt, wo die Rahmennummer steht.": "Im Anhang",
		"Ich hänge dir das Formular an.":                                       "Ich hänge dir das Formular an",
		"Das kannst du im Anhang nachlesen.":                                   "im Anhang",
		"Ich schicke dir das Formular als Anhang.":                             "als Anhang",
		"Hi Tom, the form is attached. Print it, sign it.":                     "is attached",
		"The form is attached; please print it and send it back.":              "is attached",
		"The form is attached to this mail.":                                   "is attached",
		"Please see the attached form.":                                        "the attached",
		"Please find the return form attached.":                                "find the return form attached",
		"I’ve attached the manual.":                                            "I’ve attached",
		"Bonjour, vous trouverez ci-joint le formulaire.":                      "ci-joint",
		"Schicken Sie uns gern ein Foto im Anhang.":                            "",
		"Ein Foto kannst du einfach als Anhang mitschicken.":                   "",
		"Häng bitte ein Foto an.":                                              "",
		"Please send us a photo of it, attached to your answer.":               "",
		"Der Anhänger kostet 40 Euro. Der Schlauch hängt am Rahmen.":           "",
		"Dem Paket ist ein Rücksendeschein beigefügt.":                         "",
		"A return label is enclosed in your parcel.":                           "",
		"The basket is attached to the handlebar with two screws.":             "",
		"We are attached to our customers.":                                    "",
		"":                                                                     "",
	} {
		if got := Attached(text, false); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
	// They sent a photo: ours is still ours, and theirs is theirs.
	for text, want := range map[string]string{
		"Das Formular findest du im Anhang.":                   "im Anhang",
		"Danke für das Foto im Anhang, man sieht es gut.":      "",
		"Dein Foto im Anhang ist leider zu dunkel.":            "",
		"Ihre Rahmennummer finden Sie mit dem Bild im Anhang.": "im Anhang",
	} {
		if got := Attached(text, true); got != want {
			t.Errorf("they sent something, %q: %q, not %q", text, got, want)
		}
	}
}
