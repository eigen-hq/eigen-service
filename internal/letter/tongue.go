package letter

import (
	"regexp"
	"slices"
	"strings"
)

// The small words no sentence does without, per language.
var small = map[string][]string{
	"de": strings.Fields("der die das den dem des ein eine einen einem einer und oder aber nicht kein keine ist sind war wird werden kann können du dir dich sie ihnen ihr ihre dein deine wir uns unser unsere ich mir mich es er auf für mit von bei zu zum zur im am aus nach über wenn dass ob wie wo wann noch auch nur schon sehr gern bitte danke hallo heute morgen"),
	"en": strings.Fields("the a an and or but not no is are was were be been will would can could you your we us our i me my it its he she they them this that these those of for with from by at to on in as if when where how there here have has had do does did let please thanks thank hello yes just only also what which so up out about today tomorrow"),
	"fr": strings.Fields("le la les un une des du de et ou mais ne pas est sont était sera peut vous votre vos nous notre nos je me mon ma il elle ils ce cette ces pour avec par sur dans en au aux si que qui quand où comment très aussi merci bonjour oui non"),
	"es": strings.Fields("el la los las un una de del y o pero no es son está están fue será puede usted su sus nosotros nuestro nuestra yo me mi lo se este esta estos para con por en al si que cuando donde cómo muy también gracias hola sí"),
	"it": strings.Fields("il lo la gli le un una di del della e o ma non è sono era sarà può lei suo sua noi nostro nostra io mi mio ci si questo questa per con da in al alla se che quando dove come molto anche grazie ciao sì"),
	"nl": strings.Fields("de het een en of maar niet geen is zijn was wordt kan u uw jij je jouw wij we ons onze ik mij me hij zij dit dat deze voor met van bij op aan te in uit naar over als wanneer waar hoe ook nog alleen heel graag bedankt hallo ja nee"),
	"pt": strings.Fields("o a os as um uma de do da dos das e ou mas não é são foi será pode você seu sua nós nosso nossa eu me meu ele ela este esta para com por em no na se que quando onde como muito também obrigado obrigada olá sim"),
	"pl": strings.Fields("i lub ale nie jest są był będzie może pan pani państwo my nasz nasza ja mnie on ona to ten ta te dla z od do na w po przy jeśli że kiedy gdzie jak bardzo też tylko proszę dziękuję dzień dobry tak"),
	"tr": strings.Fields("ve veya ama değil bir bu şu o biz bizim ben siz sizin sen için ile gibi kadar daha çok da de mi mı var yok olarak evet hayır lütfen teşekkür teşekkürler merhaba eğer nasıl nerede"),
}

// more are words that show a language where a short question has none of the small ones, or shares them with another
// ("Was kostet der Versand?" has "was", which is English, too).
var more = map[string][]string{
	"de": strings.Fields("was wer wen wem welche welcher welches welchen in an bin bis beim ins da dann doch mal so man habe hast hat haben hatte hätte gibt gab geht möchte würde könnte könnten könnt habt seid sein kostet kosten viel lange preis versand lieferung lieferzeit bestellung bestellt rechnung termin öffnungszeiten geöffnet guten tag liebe grüße mfg herr frau"),
	"en": strings.Fields("much many any if would should may am been get got need want than more hi dear regards price cost costs shipping delivery order ordered invoice appointment opening hours open refund return"),
	"fr": strings.Fields("quel quelle quels quelles combien prix livraison commande facture votre bien cordialement madame monsieur je j ai suis avez avons peux pouvez voudrais"),
	"es": strings.Fields("cuánto cuanto cuesta precio envío pedido factura buenos días saludos quiero quisiera tienen tengo hay puedo"),
	"it": strings.Fields("quanto costa prezzo spedizione ordine fattura buongiorno saluti vorrei avete ho posso i"),
	"nl": strings.Fields("die der wat wie hoeveel kost prijs verzending levering bestelling factuur goedemorgen groeten heb heeft hebben kunt kunnen zou"),
	"pt": strings.Fields("quanto custa preço envio encomenda pedido fatura bom dia cumprimentos quero gostaria têm tenho posso"),
	"pl": strings.Fields("ile kosztuje cena wysyłka dostawa zamówienie faktura pozdrawiam chcę mogę mam czy są"),
	"tr": strings.Fields("ne kaç fiyat kargo sipariş fatura günler saygılarımla istiyorum misiniz musunuz mu"),
}

var (
	sentence = regexp.MustCompile(`[^.!?:\n]+`)
	aside    = regexp.MustCompile(`„[^“”\n]*[“”]|“[^”\n]*”|"[^"\n]*"|«[^»\n]*»|»[^«\n]*«|https?://\S+|\S+@\S+`)
	word     = regexp.MustCompile(`\p{L}+`)
)

// Strange finds a sentence that is not in the language the text should be in, "" when there is none. It
// says so only where nothing in the sentence speaks for that language: a name or a quote is no other
// language.
func Strange(text, lang string) string {
	mine := small[lang]
	if mine == nil {
		return ""
	}
	for _, s := range sentence.FindAllString(aside.ReplaceAllString(text, " "), -1) {
		words := word.FindAllString(strings.ToLower(s), -1)
		for l, theirs := range small {
			if l == lang {
				continue
			}
			here, there := 0, 0
			for _, w := range words {
				a, b := slices.Contains(theirs, w), slices.Contains(mine, w)
				switch {
				case a && !b:
					there++
				case b && !a:
					here++
				}
			}
			if here == 0 && there >= 3 {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// Known are the languages whose words we know.
func Known(lang string) bool { return small[lang] != nil }

// shows counts how much in a text speaks for each language. A word that several have speaks a little for each of them.
func shows(text string) map[string]float64 {
	out := map[string]float64{}
	for _, w := range word.FindAllString(strings.ToLower(aside.ReplaceAllString(text, " ")), -1) {
		var have []string
		for l := range small {
			if slices.Contains(small[l], w) || slices.Contains(more[l], w) {
				have = append(have, l)
			}
		}
		if len(have) == 0 && strings.ContainsAny(w, "äß") { // of these nine only German has them
			have = []string{"de"}
		}
		for _, l := range have {
			out[l] += 1 / float64(len(have))
		}
	}
	return out
}

// Tongue is the language a text is in, "" where its words do not plainly show it.
func Tongue(text string) string {
	first, second, lang := 0.0, 0.0, ""
	for l, n := range shows(text) {
		switch {
		case n > first:
			first, second, lang = n, first, l
		case n > second:
			second = n
		}
	}
	if first < 1.5 || first < 2*second {
		return ""
	}
	return lang
}

// Shows says whether anything in a text speaks for a language.
func Shows(text, lang string) bool { return shows(text)[lang] > 0 }
