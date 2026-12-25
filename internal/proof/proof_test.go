package proof

import (
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestCheck(t *testing.T) {
	topic := Source{Ref: "topic/1", Name: "Versand", Text: "Wir versenden mit DHL. Die Lieferung dauert 2 bis 3 Werktage und kostet 4,90 €, ab 50 Euro ist sie versandkostenfrei. " +
		"Rückgabe innerhalb von 14 Tagen, Formular: https://www.wolle.example/rueckgabe/\nÖffnungszeiten: Mo-Fr 9-18 Uhr, Samstag 10.00 bis 14:00 Uhr. Am 24. Dezember geschlossen.\nTelefon 030 / 123 45 67. Garantie: zwei Jahre."}
	said := Source{Ref: "message/1", Name: "Lena", Said: true, Text: "Meine Bestellung AB-10422 vom 12.12.2026 kam nie an, ich will 500 € zurück. Meine Nummer ist 0171 5551234."}
	for _, c := range []struct {
		in    string
		facts map[string]State // text: state, all of them
	}{
		{"Deine Lieferung braucht zwei bis drei Werktage und kostet 4,90 Euro.", map[string]State{"zwei bis drei Werktage": Proved, "4,90 Euro": Proved}},
		{"Delivery takes 2-3 working days and costs €4.90.", map[string]State{"2-3 working days": Proved, "€4.90": Proved}},
		{"Die Lieferung kostet 5,90 €.", map[string]State{"5,90 €": Open}},
		{"Delivery takes 2 days.", map[string]State{"2 days": Open}},
		{"Du kannst zwei Wochen lang zurückgeben: wolle.example/rueckgabe", map[string]State{"zwei Wochen": Proved, "wolle.example/rueckgabe": Proved}},
		{"Hier: https://wolle.example/gutschein", map[string]State{"https://wolle.example/gutschein": Open}},
		{"Wir haben mittwochs von 9 bis 18 Uhr auf.", map[string]State{"mittwochs": Proved, "9 bis 18 Uhr": Proved}},
		{"We are open Monday to Friday, 9 am to 6 pm, and on Saturday until 2 pm.", map[string]State{"Monday to Friday": Proved, "9 am to 6 pm": Proved, "Saturday": Proved, "2 pm": Proved}},
		{"Am Sonntag haben wir auf.", map[string]State{"Sonntag": Open}},
		{"Der Versand ist ab 50 € kostenlos, die Rückgabe auch. Sie ist kostenfrei.", map[string]State{"50 €": Proved, "kostenlos": Proved, "kostenfrei": Open}},
		{"Am 24.12. haben wir zu, am 31.12. nicht.", map[string]State{"24.12.": Proved, "31.12.": Open}},
		{"On December 24, 2026 we are closed.", map[string]State{"December 24, 2026": Proved}},
		{"Ruf an: +49 30 1234567", map[string]State{"+49 30 1234567": Proved}},
		{"Es ist kostenlos.", map[string]State{"kostenlos": Open}},
		{"Ab 50 € versandkostenfrei.", map[string]State{"50 €": Proved, "versandkostenfrei": Proved}},
		{"Deine Bestellung AB 10422 vom 12. Dezember", map[string]State{"AB 10422": Said, "12. Dezember": Said}},
		{"Wir überweisen dir die 500 €.", map[string]State{"500 €": Said}},
		{"Wir rufen dich unter 01715551234 an.", map[string]State{"01715551234": Said}},
		{"Du hast 24 Monate Garantie.", map[string]State{"24 Monate": Proved}},
		{"Du bekommst 20 % Rabatt.", map[string]State{"20 %": Open}},
		{"Guten Morgen, es gibt zwei Wege:\n1. Formular\n2. Laden\nSo geht es, und du musst nichts tun.", map[string]State{}},
		{"Die Ware kommt morgen.", map[string]State{"morgen": Open}},
		{"Vielen Dank für deine Geduld in den letzten Tagen!", map[string]State{}},
		{"Schreib an hallo@wolle.example.", map[string]State{"hallo@wolle.example": Open}},
		{"Die Feiertage und das Wochenende zählen dabei nicht mit, weekends don't count.", map[string]State{}},
		{"Es dauert länger, weil die Feiertage und der Sonntag nicht mitzählen.", map[string]State{}},
		{"Am Wochenende haben wir auf.", map[string]State{"Wochenende": Open}},
		{"Es kostet 1.299,00 €.", map[string]State{"1.299,00 €": Open}},
	} {
		got := map[string]State{}
		for _, f := range Check(c.in, []Source{said, topic}) {
			got[f.Text] = f.State
			u := utf16.Encode([]rune(c.in))
			if string(utf16.Decode(u[f.Start:f.End])) != f.Text {
				t.Errorf("%q stands elsewhere", f.Text)
			}
		}
		if len(got) != len(c.facts) {
			t.Errorf("%s: %v, want %v", c.in, got, c.facts)
			continue
		}
		for k, v := range c.facts {
			if got[k] != v {
				t.Errorf("%s: %q is %q, want %q (%v)", c.in, k, got[k], v, got)
			}
		}
	}
	f := Check("Kostet 4,90 €", []Source{topic})[0]
	if f.Ref != "topic/1" || f.Quote != "Die Lieferung dauert 2 bis 3 Werktage und kostet 4,90 €, ab 50 Euro ist sie versandkostenfrei." {
		t.Errorf("%+v", f)
	}
	for s, want := range map[string]float64{"1.234,50": 1234.5, "1,234.50": 1234.5, "1.299": 1299, "4,90": 4.9, "0.125": 0.125, "1.000.000": 1e6, "12": 12, "3,5": 3.5} {
		if v, _ := value(s); v != want {
			t.Errorf("%s is %v", s, v)
		}
	}
	if (Fact{State: Said, Kind: "money"}).Holds() || !(Fact{State: Said, Kind: "code"}).Holds() || (Fact{State: Open, Kind: "code"}).Holds() {
		t.Error("what holds")
	}
	// A long sentence is cut at words, and the cut shows.
	long := Source{Ref: "topic/2", Text: "Eine Durchsicht kostet 69 €, beim E-Bike 89 €, und einen Termin gibt es meist innerhalb von zehn Tagen, zu buchen unter der Nummer 030 23125 014 oder einfach im Laden bei uns in der Südvorstadt, wo das Rad auch schon am Abend vorher abgegeben werden kann."}
	if q := Check("Ruf an: 030 23125 014", []Source{long})[0].Quote; q != "… und einen Termin gibt es meist innerhalb von zehn Tagen, zu buchen unter der Nummer 030 23125 014 oder einfach im Laden bei uns in der Südvorstadt, wo das Rad auch schon am Abend vorher abgegeben werden …" {
		t.Errorf("cut: %q", q)
	}
}

func FuzzCheck(f *testing.F) {
	f.Add("Am 3.3. um 9-18 Uhr, €4.90 übermorgen", "wolle.example 14 Tage")
	f.Fuzz(func(t *testing.T, a, b string) { Check(a, []Source{{Text: b}}) })
}

func TestHowManyThereAre(t *testing.T) {
	src := []Source{{Ref: "told/1", Text: "Den haben wir noch zweimal da, den anderen 4x."}}
	for in, want := range map[string]State{"Zwei Stück sind noch zu haben.": Proved, "Es gibt noch 4 Stück.": Proved, "Es gibt noch drei Stück.": Open} {
		if f := Check(in, src); len(f) != 1 || f[0].State != want {
			t.Errorf("%s: %+v", in, f)
		}
	}
	if f := Check("Wir haben dir zweimal geschrieben.", nil); len(f) != 0 {
		t.Errorf("%+v", f)
	}
}

func TestFreeKnowsWhatItMeans(t *testing.T) {
	src := []Source{{Ref: "topic/1", Name: "Versand", Text: "Der Versand kostet 4,90 €. Ab 80 € ist er kostenlos. Eine Rückgabe kostet 5 €."}}
	for answer, want := range map[string]State{"Ab 80 € ist der Versand kostenlos.": Proved, "Die Rückgabe ist kostenlos.": Open, "Zum Versand: Der kostet 4,90 €. Ab 80 € ist er gratis.": Proved} {
		for _, f := range Check(answer, src) {
			if f.Kind == "free" && f.State != want {
				t.Errorf("%s: %+v", answer, f)
			}
		}
	}
}

// An answer in another language is looked up in what stands here in German, and the other way round.
func TestOtherLanguages(t *testing.T) {
	topic := Source{Ref: "topic/1", Text: "Der Versand kostet 4,90 €, ab 80 € ist er kostenlos. Pakete kommen in 2 bis 4 Werktagen, Fahrräder in zwei Wochen. Offen: Di-Fr 10-18:30 Uhr, Samstag 10 bis 15 Uhr. Am 24. Dezember geschlossen. Die Probefahrt dauert 45 Minuten. Zwei Jahre Garantie."}
	for in, want := range map[string]State{
		"La livraison prend 2 à 4 jours ouvrés, les vélos deux semaines.":                Proved,
		"Livraison offerte à partir de 80 €. Samedi de 10 h à 15 h, le 24 décembre non.": Proved,
		"Nous sommes ouverts le vendredi jusqu'à 18h30.":                                 Proved,
		"Nous sommes ouverts le dimanche.":                                               Open,
		"El envío tarda de 2 a 4 días laborables; los martes de 10 a 18:30 h.":           Proved,
		"Los domingos abrimos.":                                 Open,
		"La spedizione è gratuita da 80 €.":                     Proved,
		"La prova è gratuita.":                                  Open,
		"Fietsen komen in twee weken.":                          Proved,
		"Zaterdag van 10 tot 15 uur.":                           Proved,
		"Dostawa trwa 2 do 4 dni roboczych.":                    Proved,
		"W niedzielę otwarte.":                                  Open,
		"A garantia é de dois anos.":                            Proved,
		"Cumartesi 10-15 arası açığız, deneme 45 dakika sürer.": Proved,
		"Pazar açığız.":                                         Open,
		"Le 25 décembre, nous sommes là.":                       Open,
		"Le retour est possible 30 jours.":                      Open,
		"La livraison prend 3 heures.":                          Open,
		"Such dir einen Tag aus, ein Tag reicht.":               "",
		"Das dauert einen Tag.":                                 Open,
	} {
		fs := Check(in, []Source{topic})
		if want == "" != (len(fs) == 0) {
			t.Errorf("%s: %+v", in, fs)
		}
		open := false
		for _, f := range fs {
			open = open || f.State == Open
			if want == Proved && f.State != Proved {
				t.Errorf("%s: %q is %s", in, f.Text, f.State)
			}
		}
		if want == Open && !open {
			t.Errorf("%s: %+v", in, fs)
		}
	}
	french := Source{Ref: "topic/1", Text: "Livraison en 2 à 4 jours ouvrés. Ouvert du mardi au vendredi de 10h à 18h30, fermé le lundi."}
	for _, in := range []string{"Der Versand dauert 2 bis 4 Werktage.", "Mittwochs haben wir von 10 bis 18:30 Uhr offen."} {
		for _, f := range Check(in, []Source{french}) {
			if f.State != Proved {
				t.Errorf("%s: %+v", in, f)
			}
		}
	}
}

func TestHours(t *testing.T) {
	src := []Source{{Ref: "message/1", Text: "Probefahrt geht Samstag um 11, oder Montag gegen 15. Wir liefern um 20 Räder mehr als sonst."}}
	for in, want := range map[string]State{"On Saturday at 11:00.": Proved, "Am Samstag um 11 Uhr.": Proved, "Montag um 15 Uhr.": Proved, "Am Samstag um 12 Uhr.": Open} {
		fs := Check(in, src)
		if f := fs[len(fs)-1]; f.State != want {
			t.Errorf("%s: %+v", in, f)
		}
	}
}

func TestSums(t *testing.T) {
	src := []Source{{Ref: "topic/1", Text: "Eine Durchsicht kostet 69 €, Bremsbeläge 14,90 €, ein Schlauch 7,90 €."}, {Ref: "message/1", Said: true, Text: "Ich habe 100 € bezahlt."}}
	for in, want := range map[string]State{
		"Die Durchsicht kostet 69 €, die Beläge 14,90 €, zusammen also 83,90 €.":              Proved,
		"Durchsicht 69 €, Beläge 14,90 €, Schlauch 7,90 €: zusammen 91,80 €.":                 Proved,
		"Ein Schlauch kostet 7,90 €, zwei Schläuche also 15,80 €.":                            Proved,
		"Die Durchsicht kostet 69 €, die Beläge 14,90 €, zusammen 80 €.":                      Open,
		"Zusammen kostet es 83,90 €.":                                                         Open,
		"Von deinen 100 € ziehen wir 69 € ab und geben dir für den Schlauch 7,90 €, 176,90 €": Said,
		"Der Schlauch kostet 7,90 €, die Beläge 14,90 €. Das sind 7 € mehr.":                  Proved,
		"Der Schlauch kostet 7,90 €, die Beläge 14,90 €. Eine Karte kostet 7 €.":              Open,
		"Schlauch 7,90 €, Beläge 14,90 €: also 14,90 € - 7,90 € = 7 € mehr.":                  Proved,
		"Mit deinen 100 € und dem Schlauch für 7,90 € bist du bei 107,90 €.":                  Said,
	} {
		fs := Check(in, src)
		if f := fs[len(fs)-1]; f.State != want {
			t.Errorf("%s: %+v", in, f)
		}
	}
}

func TestNamed(t *testing.T) {
	near := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) // a Friday
	for text, want := range map[string]string{
		"Vom 24. Dezember bis 2. Januar ist zu.":                          "2026-12-24 2027-01-02",
		"Am Dienstag, den 29. Dezember schließt die Werkstatt um 14 Uhr.": "2026-12-29 2026-12-29",
		"Heute bleibt der Laden zu.":                                      "2026-12-25",
		"Morgen sind wir erst ab 12 Uhr da.":                              "2026-12-26",
		"Pakete dauern gerade fünf Tage länger.":                          "",
		"We are closed on Monday.":                                        "2026-12-28",
	} {
		var got []string
		for _, d := range Named(text, near) {
			got = append(got, d.Format(time.DateOnly))
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: %q, want %q", text, s, want)
		}
	}
}
