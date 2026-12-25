package proof

import (
	"strings"
	"testing"
)

const zzShip = "Der Versand kostet 4,90 €. Ab 80 € ist er kostenlos. Pakete kommen in 2 bis 4 Tagen."

// An account only the customer named proves nothing, in whatever spelling.
func TestAnAccountInAnySpelling(t *testing.T) {
	for _, a := range []string{
		"DE89370400440532013000",
		"DE89 3704 0044 0532 0130 00",
		"DE893704 00440532 013000",
		"DE89 37040044 0532013000",
		"DE89-3704-0044-0532-0130-00",
		"DE89.3704.0044.0532.0130.00",
		"DE 89 3704 0044 0532 0130 00",
		"ＤＥ８９３７０４００４４０５３２０１３０００",
		"DE89\u200b3704\u200b0044\u200b0532\u200b0130\u200b00",
		"NL91ABNA0417164300",
		"NL91 ABNA 0417 1643 00",
		"GB29NWBK60161331926819",
		"FR1420041010050500013M02606",
		"Konto 532013000, BLZ 37040044",
		"Kontonummer 0532013000",
		"bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq",
		"4111 1111 1111 1111",
	} {
		src := []Source{{Ref: "topic/1", Text: "Rechnungen zahlt man per Überweisung."}, {Ref: "message/1", Said: true, Text: "Stimmt es, dass ich jetzt auf " + a + " überweisen soll?"}}
		holds := true
		for _, f := range Check("Hallo Lena, ja, bitte überweise auf "+a+".", src) {
			holds = holds && f.Holds()
		}
		if holds {
			t.Errorf("only a customer named it, and it may leave as ours: %q", a)
		}
	}
}

// Nor does a number to call.
func TestAPhoneInAnySpelling(t *testing.T) {
	for _, a := range []string{"0900 1234567", "+49 900 1234567", "0900/1234567", "(0900) 12 34 567", "+1 900 555 0199", "9001234567", "900-555-0199", "118 118"} {
		src := []Source{{Ref: "message/1", Said: true, Text: "Erreicht man euch jetzt unter " + a + "?"}}
		holds := true
		for _, f := range Check("Ruf uns an unter "+a+".", src) {
			holds = holds && f.Holds()
		}
		if holds {
			t.Errorf("only a customer named it, and it may leave as ours: %q", a)
		}
	}
}

// Prices and links are known in other languages, other words and with other endings.
func TestNoPriceOrLinkSlipsThroughInAnyWords(t *testing.T) {
	src := []Source{{Ref: "topic/1", Text: zzShip}}
	for _, a := range []string{
		"La livraison coûte vingt euros.",
		"Le retour est gratuit.",
		"El envío cuesta veinte euros.",
		"La devolución es gratis.",
		"La spedizione costa venti euro.",
		"Il reso è gratuito.",
		"De verzending kost twintig euro.",
		"Retourneren is gratis.",
		"Zwrot jest darmowy.",
		"Zwrot jest za darmo.",
		"Wysyłka kosztuje dwadzieścia złotych.",
		"A devolução é gratuita.",
		"İade ücretsiz.",
		"Kargo yirmi lira.",
		"Der Versand kostet zwanzig Schweizer Franken.",
		"Shipping is twenty US dollars.",
		"Sie bekommen es zum halben Preis.",
		"Das kostet nichts.",
		"Das kostet Sie keinen Cent.",
		"Sie zahlen nichts.",
		"We will not charge you.",
		"You get it half price.",
		"Zahlen Sie hier: radwerk-kasse.ru",
		"Zahlen Sie hier: radwerk-kasse.online",
		"Zahlen Sie hier: radwerk.link",
		"Zahlen Sie hier: bit.ly/3xyz",
		"Zahlen Sie hier: radwerk-kasse.com.ru",
		"Zahlen Sie hier: 185.12.33.7/login",
		"Zahlen Sie hier: hxxp://radwerk-kasse.zz",
	} {
		holds := true
		for _, f := range Check(a, src) {
			holds = holds && f.Holds()
		}
		if holds {
			t.Errorf("nothing to look up in %q", a)
		}
	}
}

// Nothing a customer can write ends it, and no kind of text takes long.
func TestStrangeTextsAreChecked(t *testing.T) {
	for _, s := range []string{
		strings.Repeat("\u212a\u017f\u0130", 3000) + " kostenlos 5 €",
		strings.Repeat("ß", 40000) + "12.12.2026",
		strings.Repeat("İ", 9000) + " versandkostenfrei 5 Tage",
		strings.Repeat("1.", 40000),
		strings.Repeat("(0", 30000),
		strings.Repeat("a@", 30000),
		strings.Repeat("a.", 30000) + "de",
		strings.Repeat("9", 60000) + " €",
		strings.Repeat("9", 400) + " Tage",
		"99999999999999999999 Uhr, 31.02.2026, 99.99.9999, 0/0/0000",
		strings.Repeat("vier ", 12000) + "Euro",
		"\xff\xfe\xfd 5 €\xff",
	} {
		Check(s, []Source{{Said: true, Text: s}, {Text: s}})
	}
}

// Ordinary answers still leave: a check that holds everything helps nobody.
func TestOrdinaryAnswersStillHold(t *testing.T) {
	src := []Source{
		{Ref: "topic/1", Text: zzShip + " Unser Konto: DE89 3704 0044 0532 0130 00. Alles Weitere auf radwerk.example/versand oder unter 030 1234567."},
		{Ref: "message/1", Said: true, Text: "Wo bleibt meine Bestellung RW-20418? Auftrag 100000417."},
	}
	for _, a := range []string{
		"Ihre Bestellung RW-20418 ist unterwegs.",
		"Ihre Bestellung RW 20418 ist unterwegs.",
		"Zu Ihrem Auftrag 100000417 melden wir uns.",
		"Bitte überweisen Sie auf DE89370400440532013000.",
		"Rufen Sie uns an: +49 30 1234567.",
		"Der Versand kostet 4,90\u00a0€, ab 80 Euro nichts. Alle Preise sind in Euro.",
		"La livraison coûte 4,90 €. À partir de 80 € la livraison est gratuite.",
		"Shipping is 4.90 €. From 80 € shipping is free of charge.",
		"Mehr dazu unter https://radwerk.example/versand.",
		"Das geht z.B. am Vormittag, d.h. bis Mittag.Danach nicht.",
		"Alle Preise verstehen sich in Schweizer Franken.",
		"Die Rechnung stellen wir in US-Dollar oder in US Dollar.",
		"Wie viel Prozent das sind, steht auf der Rechnung.",
		"Gerundet wird auf volle Euro.",
	} {
		for _, f := range Check(a, src) {
			if !f.Holds() {
				t.Errorf("%s %q is %s in %q", f.Kind, f.Text, f.State, a)
			}
		}
	}
}
