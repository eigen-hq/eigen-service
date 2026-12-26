package letter

import "testing"

func TestStrange(t *testing.T) {
	for _, c := range []struct{ lang, text, want string }{
		{"de", "Let me check that for you.\n\nHallo Lena,\n\nder Versand kostet 4,90 €.", "Let me check that for you"},
		{"de", "Hallo Lena,\n\nder Versand kostet 4,90 €. Ab 80 € ist er umsonst.", ""},
		{"de", "Hallo Lena,\n\nauf dem Display steht „Please wait for the next update“. Das ist normal.", ""},
		{"de", "Hallo Tim,\n\ndas Cargo Bike Long John Pro 2 gibt es in Rot. Mehr dazu: https://shop.example/what-is-the-price", ""},
		{"de", "Danke!\n\nMountain Bike All Terrain, 29 Zoll", ""},
		{"en", "Hello Tim,\n\nshipping is 4.90 €. Das geht leider nicht bis morgen.", "Das geht leider nicht bis morgen"},
		{"en", "Hello Mr Müller,\n\nwe open on Monday at ten.", ""},
		{"fr", "Bonjour,\n\nnous avons bien reçu votre demande. We will get back to you.", "We will get back to you"},
		{"xx", "Let me check that for you.", ""},
	} {
		if got := Strange(c.text, c.lang); got != c.want {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

func TestTongue(t *testing.T) {
	for text, want := range map[string]string{
		"Was kostet der Versand nach Österreich?":                             "de",
		"Wann ist das Musterhaus offen?":                                      "de",
		"Habt ihr samstags geöffnet?":                                         "de",
		"Wie lange ist die Lieferzeit für das Cargo Bike Long John?":          "de",
		"Guten Tag,\n\nin was für Farben gibt es den Helm?":                   "de",
		"Repariert ihr E-Bikes, die im Shop „The Bike and You“ gekauft sind?": "de",
		"What does shipping to Austria cost?":                                 "en",
		"Do you ship to Austria?":                                             "en",
		"Hi, was my order sent?":                                              "en",
		"Dear Mr Müller, when is the show house open?":                        "en",
		"Combien coûte la livraison en Autriche ?":                            "fr",
		"¿Cuánto cuesta el envío a Austria?":                                  "es",
		"Quanto costa la spedizione in Austria?":                              "it",
		"Wat kost de verzending naar Oostenrijk?":                             "nl",
		"Ile kosztuje wysyłka do Austrii?":                                    "pl",
		"Cargo Bike 29 Zoll":                                                  "",
		"4711":                                                                "",
		"":                                                                    "",
	} {
		if got := Tongue(text); got != want {
			t.Errorf("%q: %q, want %q (%v)", text, got, want, shows(text))
		}
	}
	if Shows("Cargo Bike 29 Zoll", "en") || !Shows("Shipping Austria?", "en") {
		t.Error("what speaks for English")
	}
}
