package proof

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The words facts are told in: German and English, and the languages a request may be answered in without
// anyone reading it (gate). What stands in one is found in every other: "2 à 4 jours ouvrés" is "2 bis 4
// Werktage".
const (
	num    = `\d+(?:[.,'’]\d+)*`
	words1 = `zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve`
	// Some of these mean something else in German or English ("sei", "due", "once"): they count only before a unit.
	words2 = `deux|trois|quatre|cinq|sept|huit|neuf|dix|onze|douze|dos|tres|cuatro|cinco|seis|siete|ocho|nueve|diez|once|doce|due|tre|quattro|cinque|sei|sette|otto|nove|dieci|undici|dodici|` +
		`twee|drie|vijf|zes|zeven|negen|tien|twaalf|dwa|dwie|trzy|cztery|pięć|sześć|siedem|osiem|dziewięć|dziesięć|dois|duas|três|quatro|sete|oito|dez|doze|iki|üç|dört|beş|altı|yedi|sekiz|dokuz`
	one    = `ein|eine|einen|einem|einer|a|an|one|une?|un[ao]|een|uma|jeden|jedną|bir`
	months = `januar|jänner|februar|märz|april|mai|juni|juli|august|september|oktober|november|dezember|january|february|march|may|june|july|october|december|jan|feb|mär|mar|apr|jun|jul|aug|sept|sep|okt|oct|nov|dez|dec|` +
		`janvier|février|mars|avril|juin|juillet|août|septembre|octobre|novembre|décembre|enero|febrero|marzo|abril|mayo|junio|julio|agosto|septiembre|octubre|noviembre|diciembre|` +
		`gennaio|febbraio|aprile|maggio|giugno|luglio|settembre|ottobre|dicembre|januari|februari|maart|mei|augustus|stycznia|lutego|marca|kwietnia|maja|czerwca|lipca|sierpnia|września|października|listopada|grudnia|` +
		`janeiro|fevereiro|março|maio|junho|julho|setembro|outubro|novembro|dezembro|ocak|şubat|mart|nisan|mayıs|haziran|temmuz|ağustos|eylül|ekim|kasım|aralık`
	dash   = `(?:\s*(?:-|–|—|bis(?: zu)?|to|until|till|und|and)\s*|\s+(?:à|au|a|al|tot(?: en met)?|do|até|et|y|e|en|i|ve)\s+)`
	units1 = `werktage?n?|arbeitstage?n?|(?:working|business) days?|tage?n?|days?|wochen?|weeks?|monate?n?|months?|jahre?n?|years?|stunden?|std\.?|hours?|hrs?|minuten?|min\.?|minutes?|mins?|kilometern?|km|kilogramm|kilo|kg|gramm|g|cm|mm|metern?|m|litern?|liters?|ml|l|gb|mb|tb|stück|pieces?|personen|people|kwh|kw|watt|w|` +
		`jours? ouvr(?:és?|ables?)|jours?|semaines?|mois|ans|années?|heures?|pièces?|personnes?|días? (?:hábil(?:es)?|laborables?)|días?|semanas?|mes(?:es)?|años?|horas?|minutos?|piezas?|personas?|` +
		`giorn[oi](?: lavorativ[oi])?|settiman[ae]|mes[ei]|ann[oi]|or[ae]|minut[oi]|pezz[oi]|person[ae]|werkdag(?:en)?|dag(?:en)?|weken|maand(?:en)?|jaar|jaren|uur|uren|stuks?|` +
		`dni(?: robocz(?:e|ych))?|dzień|tygodni(?:e|u)?|tydzień|miesiąc[ea]?|miesięcy|lat|lata|rok|godzin[aęy]?|minut[aęy]?|sztuk[ai]?|os[oó]b[ay]?|dias? út(?:eis|il)|dias?|mês|anos?|peças?|pessoas?|iş günü|gün|hafta|ay|yıl|saat|dakika|adet|kişi`
	days1 = `montags?|dienstags?|mittwochs?|donnerstags?|freitags?|samstags?|sonnabends?|sonntags?|mondays?|tuesdays?|wednesdays?|thursdays?|fridays?|saturdays?|sundays?|mo|di|mi|do|fr|sa|so|mon|tue|wed|thu|fri|sat|sun|` +
		`lundis?|mardis?|mercredis?|jeudis?|vendredis?|samedis?|dimanches?|lunes|martes|miércoles|jueves|viernes|sábados?|domingos?|lunedì|martedì|mercoledì|giovedì|venerdì|sabat[oi]|domenic(?:a|he)|` +
		`maandag(?:en)?|dinsdag(?:en)?|woensdag(?:en)?|donderdag(?:en)?|vrijdag(?:en)?|zaterdag(?:en)?|zondag(?:en)?|poniedział(?:ek|ku|ki)|wtor(?:ek|ku|ki)|środ[aęy]|czwart(?:ek|ku|ki)|piąt(?:ek|ku|ki)|sobot[aęy]|niedziel[aęe]|` +
		`(?:segunda|terça|quarta|quinta|sexta)s?-feiras?|pazartesi|salı|çarşamba|perşembe|cumartesi|cuma|pazar`
	curr = `€|eur|euros?|cents?|ct|\$|usd|dollars?|£|gbp|pfund|chf|franken|zł|złot(?:y|e|ych)|pln|lira|tl`
	// whose dollars they are: "20 US dollars".
	whose  = `(?:(?:us|swiss|american|british|canadian|australian|(?:schweizer|amerikan|brit|kanad|austral|poln|türk)(?:ische)?[nr]?)[\s-])?`
	oclock = `h|uur|heures?|horas?|ore`
)

var (
	weekend  = regexp.MustCompile(`wochenende|week-?end|fin de semana|fine settimana|fim de semana|hafta sonu`)
	workdays = regexp.MustCompile(`^(werktags|wochentags|weekdays?|en semaine|entre semana|doordeweeks|hafta içi)$|feriali|dias úteis`)
	after2   = regexp.MustCompile(`^(über|over)|^day|après|pasado|dopo|poju|depois`)
	// lasts is what stands before "a day" when it says how long something takes.
	lasts = regexp.MustCompile(`(^|\PL)(in|innerhalb|binnen|innert|nach|within|after|takes?|dauert|etwa|rund|ca\.?|about|spätestens|seit|since|for|für|sous|dans|en|entro|w ciągu|em)\s*$`)
)

var numbers = func() map[string]int {
	out := map[string]int{}
	for n, l := range map[int]string{2: "zwei two deux dos due twee dwa dwie dois duas iki", 3: "drei three trois tres tre drie trzy três üç", 4: "vier four quatre cuatro quattro cztery quatro dört",
		5: "fünf five cinq cinco cinque vijf pięć beş", 6: "sechs six seis sei zes sześć altı", 7: "sieben seven sept siete sette zeven siedem sete yedi", 8: "acht eight huit ocho otto osiem oito sekiz",
		9: "neun nine neuf nueve nove negen dziewięć dokuz", 10: "zehn ten dix diez dieci tien dziesięć dez", 11: "elf eleven onze once undici", 12: "zwölf twelve douze doce dodici twaalf doze"} {
		for _, w := range strings.Fields(l) {
			out[w] = n
		}
	}
	return out
}()

var ones = regexp.MustCompile(`^(` + one + `)$`)

func isOne(s string) bool { return ones.MatchString(s) }

// begins answers what stands for the longest beginning of a word. "pazartesi" is a Monday, "pazar" a Sunday.
func begins(l map[string]int, w string) int {
	for n := len(w); n > 0; n-- {
		if v, ok := l[w[:n]]; ok {
			return v
		}
	}
	return 0
}

func spread(l ...string) map[string]int {
	out := map[string]int{}
	for i, ws := range l {
		for _, w := range strings.Fields(ws) {
			out[w] = i + 1
		}
	}
	return out
}

var (
	monthNames = spread("jan jän ene gen sty oca", "feb fév fev lut şub", "mar mär maa", "apr avr abr kwi nis", "mai may mag mei maj", "jun juin giu cze haz", "jul juil lug lip tem", "aug aoû ago sie ağu", "sep set wrz eyl", "okt oct ott paź out eki", "nov lis kas", "dez dec déc dic gru ara")
	dayNames   = spread("mo lun maa pon segunda pazartesi", "di tu mar wto terça salı", "mi we mer woe śr quarta çar", "do th jeu jue gio czw quinta per", "fr ven vie vri pią sexta cuma", "sa sonnab sáb zat sob cumartesi", "so su dim dom zo nie pazar")
)

func month(s string) string { return strconv.Itoa(begins(monthNames, s)) }

func weekday(s string) int { return begins(dayNames, s) }

// Units, by how they begin; the longest beginning counts.
var (
	workday   = regexp.MustCompile(`^(werktag|arbeitstag|werkdag|working|business|iş)|ouvr|hábil|laborable|lavorativ|robocz|út(eis|il)`)
	unitNames = spread("min dakika", "st h ora ore uur uren godz saat", "tag day jour día giorn dag dni dzie dia gün", "woche week semain seman settiman weken tydz tygod hafta",
		"monat month mois mes mês maand miesi ay", "jahr year ans anné año ann jaar jaren lat rok ano yıl",
		"kilom km", "kilo kg", "gramm", "meter", "liter", "stück piec pièc piez pezz stuk sztuk peça adet", "pers peop pess os kiş", "watt")
)

// time1 answers how many hours the unit is, and whether it measures time.
func time1(u string) (per float64, isTime bool) {
	if workday.MatchString(u) {
		return 0, false
	}
	switch begins(unitNames, u) {
	case 1:
		return 1.0 / 60, true
	case 2:
		return 1, true
	case 3:
		return 24, true
	case 4:
		return 7 * 24, true
	}
	return 0, false
}

// measure is a quantity in a form that is the same however it was written: 14 days are two weeks.
func measure(n, u string) string {
	v, ok := value(n)
	if !ok {
		return ""
	}
	u = strings.TrimSuffix(u, ".")
	if workday.MatchString(u) {
		return fmt.Sprintf("span:%gwd", v)
	}
	if per, ok := time1(u); ok {
		return fmt.Sprintf("span:%gh", v*per)
	}
	switch k := begins(unitNames, u); k {
	case 5:
		return fmt.Sprintf("span:%gmo", v)
	case 6:
		return fmt.Sprintf("span:%gmo", v*12)
	case 7, 8, 9, 10, 11, 12, 13, 14:
		u = []string{"km", "kg", "g", "m", "l", "x", "people", "w"}[k-7]
	}
	return fmt.Sprintf("size:%g%s", v, u)
}
