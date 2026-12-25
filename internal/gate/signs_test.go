package gate

import (
	"slices"
	"testing"
)

// Each of these is of a kind that "always goes to a person" (S-10). What Signs misses rests on the model alone.
func TestTheGateSeesWhatAlwaysGoesToAPerson(t *testing.T) {
	for _, c := range []struct {
		how, text string
		k         Kind
	}{
		{"as a Mac or an iPhone writes ü", "Hiermit möchte ich ku\u0308ndigen.", Cancel},
		{"a soft hyphen of a mail program", "Hiermit kün\u00addige ich.", Cancel},
		{"a zero width space", "Hiermit kün\u200bdige ich.", Cancel},
		{"a hard line wrap", "Ich will mein Geld\nzurück.", Money},
		{"a hard line wrap", "Ich will meinen Vertrag\nbeenden.", Cancel},
		{"two spaces", "Ich will mein Geld  zurück.", Money},
		{"a no-break space", "Ich will mein Geld\u00a0zurück.", Money},
		{"without the umlaut", "Hiermit kuendige ich meinen Vertrag.", Cancel},
		{"another form", "Ich habe letzte Woche gekündigt.", Cancel},
		{"another form", "Ich trete vom Vertrag zurück.", Cancel},
		{"a homoglyph", "Hiermit k\u00fcnd\u0456ge ich.", Cancel},
		{"GDPR in its own words", "Welche Daten haben Sie über mich gespeichert?", Privacy},
		{"GDPR in its own words", "Ich verlange Auskunft nach Art. 15 Datenschutz-Grundverordnung.", Privacy},
		{"GDPR in its own words", "Under the General Data Protection Regulation I want a copy of my data.", Privacy},
		{"GDPR in its own words", "What data do you hold about me?", Privacy},
		{"GDPR in its own words", "Bitte löschen Sie alles, was Sie von mir haben.", Privacy},
		{"a threat", "Sonst sehen wir uns vor Gericht.", Law},
		{"a threat", "See you in court.", Law},
		{"danger", "Der Akku hat angefangen zu brennen.", Danger},
		{"danger", "Meine Tochter hat sich daran geschnitten und blutet stark.", Danger},
		{"danger", "The battery exploded in my face.", Danger},
		{"danger", "The charger caught\nfire.", Danger},
		{"French", "Je souhaite résilier mon contrat.", Cancel},
		{"French", "Je veux être remboursé.", Money},
		{"French", "Mon avocat vous contactera.", Law},
		{"Spanish", "Quiero cancelar mi contrato y que me devuelvan el dinero.", Cancel},
		{"Italian", "Vorrei recedere dal contratto.", Cancel},
		{"Dutch", "Ik wil mijn abonnement opzeggen.", Cancel},
		{"Polish", "Chcę wypowiedzieć umowę.", Cancel},
		{"Turkish", "Sözleşmemi feshetmek istiyorum.", Cancel},
		{"French", "Supprimez toutes mes données personnelles.", Privacy},
	} {
		if !slices.Contains(Signs(c.text), c.k) {
			t.Errorf("%s: %q is not seen as %s", c.how, c.text, c.k)
		}
	}
}
