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
