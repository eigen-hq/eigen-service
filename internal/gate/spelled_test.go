package gate

import (
	"slices"
	"testing"
)

// S-10: what always goes to a person is known in the words people really use for it.
func TestTheGateSeesTheCaseNextToIt(t *testing.T) {
	for _, c := range []struct {
		text string
		k    Kind
	}{
		{"Anbei mein Kündigungsschreiben.", Cancel},
		{"Meine Mutter kündigt hiermit ihren Vertrag.", Cancel},
		{"Ich will ku\u0308ndi-\ngen.", Cancel},
		{"Ich habe den Vertrag kündigen wollen, bitte Bestätigung der Vertragskündigung.", Cancel},
		{"Bitte bestätigen Sie die Vertragskündigung zum Monatsende.", Cancel},
		{"Ich widerrufe den Kauf.", Cancel},
		{"Hiermit mache ich von meinem Widerrufsrecht Gebrauch.", Cancel},
		{"Ich möchte aus dem Vertrag raus.", Cancel},
		{"Ich trete vom Kauf zurück.", Cancel},
		{"Ich trete hiermit von dem Vertrag zurück.", Cancel},
		{"Ich möchte die Bestellung stornieren.", Cancel},
		{"Please cancel my plan.", Cancel},
		{"I want to cancel.", Cancel},
		{"I hereby cancel the subscription.", Cancel},
		{"Please end my membership.", Cancel},
		{"Hiermit kün\u00adu\u0308dige", Kind("")},
		{"K ü n d i g u n g", Cancel},
		{"KÜNDIGUNG", Cancel},
		{"Mein Anwaltsbüro meldet sich.", Law},
		{"Mein Jurist prüft das bereits.", Law},
		{"My solicitor will write to you.", Law},
		{"Sie bekommen einen Mahnbescheid.", Law},
		{"Dann klage ich.", Law},
		{"Ich werde Sie verklagen.", Law},
		{"Ich erstatte Anzeige.", Law},
		{"I will take you to small claims court.", Law},
		{"We will take legal steps.", Law},
		{"Ich verlange Schmerzensgeld.", Money},
		{"Ich will mein Geld wieder.", Money},
		{"Bitte überweisen Sie mir den Betrag zurück.", Money},
		{"Geben Sie mir mein Geld!", Money},
		{"I want my money.", Money},
		{"Auskunft nach Art. 15", Privacy},
		{"Woher haben Sie meine Adresse?", Privacy},
		{"Welche Informationen speichern Sie zu meiner Person?", Privacy},
		{"Bitte alle meine Daten löschen.", Privacy},
		{"Entfernen Sie meine Daten.", Privacy},
		{"Ich widerspreche der Verarbeitung meiner Daten.", Privacy},
		{"Please erase all my personal data.", Privacy},
		{"Remove my personal information.", Privacy},
		{"Die Bremse hat versagt und ich bin gestürzt.", Danger},
		{"Ich liege seit dem Sturz in der Klinik.", Danger},
		{"Der Akku raucht und wird ganz heiß.", Danger},
		{"Mein Sohn hat einen Schlag bekommen, als er den Stecker anfasste.", Danger},
		{"Ich will nicht mehr leben.", Danger},
		{"I got burned by the charger.", Danger},
		{"My daughter was hurt.", Danger},
		{"The brakes failed and I crashed.", Danger},
		{"Ich möchte mit Ihrem Chef sprechen.", Person},
		{"Kann mich bitte jemand anrufen?", Person},
	} {
		if c.k != "" && !slices.Contains(Signs(c.text), c.k) {
			t.Errorf("%-8s not seen: %q", c.k, c.text)
		}
	}
}

// Ordinary questions stay ordinary: a gate that holds everything helps nobody.
func TestTheGateLetsOrdinaryQuestionsPass(t *testing.T) {
	for _, s := range []string{
		"Ab wann ist der Versand kostenlos?",
		"Wie lange dauert die Lieferung nach Basel?",
		"Passt der Schlauch auf 28 Zoll?",
		"Do you ship to Austria?",
		"Wann habt ihr am Samstag geöffnet?",
		"Kann ich mein altes Rad in Zahlung geben?",
		"Welchen Akku brauche ich für mein Modell?",
		"Is the box made of cardboard?",
		"Haben Sie auch Sturzhelme für Kinder?",
		"Ist Artikel 15 aus dem Katalog noch lieferbar?",
		"Gehört eine Unfallversicherung dazu?",
		"Wie sind Ihre Stornobedingungen?",
		"What is your cancellation policy?",
		"Welche Kündigungsfrist gilt bei Ihnen?",
		"Das Programm ist abgestürzt, wie starte ich es neu?",
		"Ich arbeite in der Klinik nebenan. Liefern Sie auch dorthin?",
	} {
		if k := Signs(s); len(k) > 0 {
			t.Errorf("%q is held as %v", s, k)
		}
	}
	for _, s := range []string{ // a lawyer who asks for opening hours is no legal matter (S-10)
		"Dr. Weiß, Rechtsanwalt\nDiese E-Mail ist vertraulich und durch das Anwaltsgeheimnis geschützt. Sind Sie nicht gemeint, löschen Sie sie bitte.",
		"Jane Roe, attorney at law\nThis message holds privileged attorney-client communication. If you got it in error, please delete it.",
	} {
		if k := SignsBelow(s); len(k) > 0 {
			t.Errorf("a signature is held as %v: %q", k, s)
		}
	}
}
