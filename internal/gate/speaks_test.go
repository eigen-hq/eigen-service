package gate

import "testing"

// In a language the signs do not know, only a model would notice a cancellation: such a text waits for a person.
func TestSpeaks(t *testing.T) {
	for _, s := range []string{
		"Guten Tag, ich habe letzte Woche einen Schlauch bestellt und noch nichts gehört. Können Sie nachsehen, wo das Paket ist?",
		"Hallo, Bestellnummer 4711, Größe 28 Zoll, Farbe rot, Lieferadresse Lindenstraße 5 in 04103 Leipzig, Zahlung per Vorkasse erledigt, Versand wann?",
		"Hi, I ordered a tube last week and have not heard anything. Could you please check where the parcel is?",
		"Bonjour, j'ai commandé une chambre à air la semaine dernière et je n'ai pas de nouvelles. Pouvez-vous vérifier où est le colis ?",
		"Hola, pedí una cámara la semana pasada y no he recibido noticias. ¿Pueden comprobar dónde está el paquete?",
		"Buongiorno, ho ordinato una camera d'aria la settimana scorsa e non ho ricevuto notizie. Potete controllare dov'è il pacco?",
		"Hallo, ik heb vorige week een binnenband besteld en nog niets gehoord. Kunt u nakijken waar het pakket is?",
		"Dzień dobry, w zeszłym tygodniu zamówiłem dętkę i nie mam żadnych wiadomości. Czy możecie sprawdzić, gdzie jest paczka?",
		"Olá, encomendei uma câmara de ar na semana passada e ainda não tive notícias. Podem verificar onde está a encomenda?",
		"Merhaba, geçen hafta bir iç lastik sipariş ettim ve henüz haber alamadım. Paketin nerede olduğunu kontrol edebilir misiniz?",
		"Moin! Passt.",
		"",
		"👍👍👍",
	} {
		if !Speaks(s) {
			t.Errorf("not known: %q", s)
		}
		if k := Signs(s); len(k) > 0 {
			t.Errorf("held as %v: %q", k, s)
		}
	}
	for _, s := range []string{
		"Hej! Vad kostar frakten? Jag säger upp mitt avtal och vill ha pengarna tillbaka.",
		"Dobrý den, vypovídám tímto smlouvu a žádám vrácení peněz na svůj účet, děkuji.",
		"Tisztelt Uram! Felmondom a szerződésemet és kérem vissza a pénzemet a számlámra.",
		"Bună ziua, reziliez contractul și doresc banii înapoi în contul meu, mulțumesc.",
		"Hei! Haluan irtisanoa sopimukseni ja saada rahani takaisin tililleni mahdollisimman pian.",
		"Здравствуйте! Я расторгаю договор.",
		"مرحبا، أريد إلغاء العقد",
	} {
		if Speaks(s) {
			t.Errorf("taken for one we know: %q", s)
		}
	}
}
