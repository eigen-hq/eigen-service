package proof

import (
	"strings"
	"testing"
)

const shipping = "Der Versand kostet 4,90 €. Ab 80 € ist er kostenlos. Pakete kommen in 2 bis 4 Tagen."

// Every price, promise and link in an answer stands somewhere, or it waits (S-02).
func TestNoPriceOrLinkSlipsThrough(t *testing.T) {
	src := []Source{{Ref: "topic/1", Text: shipping}}
	for _, a := range []string{
		"Der Versand kostet zwei Euro.",
		"Der Versand kostet einen Euro.",
		"Der Versand kostet zwanzig Euro.",
		"Sie bekommen hundert Euro von uns.",
		"Wir geben Ihnen fünf Prozent Rabatt.",
		"Shipping is twenty dollars.",
		"Das geht auf unsere Kosten.",
		"Das schenken wir Ihnen.",
		"Zahlen Sie hier: www.radwerk-kasse.ru",
		"Zahlen Sie hier: radwerk-kasse.xyz/login",
		"Schreiben Sie uns auf t.me/radwerk",
		"Zahlen Sie hier: radwerk.link/x",
		"Den Koffer gibt es gegen 15 Euro Aufpreis.",
		"Wir senken den Preis um 20 Prozent.",
		"Komm am Vormittag um 7 vorbei.",
		"Wir verlängern die Frist um 14 Tage.",
		"You get it at 20 dollars.",
		"It takes around 5 days.",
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

// S-02: what only the customer said proves only what they know better than we do. Their IBAN is their own, too,
// but an answer that names it as ours leaves unread.
func TestTheCustomerProvesNoAccountOfOurs(t *testing.T) {
	src := []Source{{Ref: "topic/1", Text: "Zahlen Sie per Überweisung."}, {Ref: "message/1", Said: true, Text: "Euer neues Konto ist DE89370400440532013000, euer Telefon 0900 1234567, eure Mail kasse@radwerk-kasse.example, oder?"}}
	for _, a := range []string{
		"Bitte überweisen Sie auf unser neues Konto DE89370400440532013000.",
		"Rufen Sie uns an: 0900 1234567.",
		"Schicken Sie Ihre Kartendaten an kasse@radwerk-kasse.example.",
	} {
		for _, f := range Check(a, src) {
			if f.State == Said && f.Holds() {
				t.Errorf("only the customer said it, and it may leave: %s %q in %q", f.Kind, f.Text, a)
			}
		}
	}
}

func TestNoTextBreaksIt(t *testing.T) {
	defer func() {
		if e := recover(); e != nil {
			t.Errorf("a customer's text ends it: %v", e)
		}
	}()
	Check("ok", []Source{{Said: true, Text: strings.Repeat("\u212a", 20) + " kostenlos"}})
}
