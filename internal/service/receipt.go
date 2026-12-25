package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// The mail that says their message is here, in the language they wrote in, and by when an answer comes, which the page
// says in it, too. Fixed words: nobody reads them before they leave, so nothing in them comes from whoever wrote but
// the name they gave themselves.

// said is these words in one language.
type said struct {
	here, mostly, soon, more string // their message is here (its number); who answers, mostly by when, or as soon as they can; how to add to it
	shut, opens              string // nobody is here today; and from which day on somebody is, where byWhen knows the language
	person, unhelped, call   string // what they press on the page, as they would say it: a person, please; that did not help; please call (their number)
	danger, sos              string // what to leave until somebody looked at it; the number for an emergency
	hour                     string // within the next hour
	today, tomorrow          [3]string
	on                       string // by a weekday and a part of it
	days                     [7]string
	parts                    [3]string // noon, afternoon, evening
	date, first              string    // by a day further away: its number and month; how the first of a month is written
	months                   [12]string
}

var sayings = map[string]said{
	"fr": {here: "Votre message est bien arrivé (demande %d).", mostly: "Une personne de notre équipe vous répond, le plus souvent %s.", soon: "Une personne de notre équipe vous répond dès que possible.", more: "Pour ajouter quelque chose, répondez simplement à ce message.",
		shut:   "Nous sommes fermés aujourd'hui.",
		person: "Je voudrais écrire avec une personne, s'il vous plaît.", unhelped: "Cela ne m'a pas aidé.", call: "Merci de m'appeler : ",
		danger: "Ce qui n'est pas sûr, merci de ne plus l'utiliser pour l'instant.", sos: "En cas de feu, de fumée ou de blessure, appelez le %s.",
		hour: "dans l'heure", today: [3]string{"d'ici ce midi", "d'ici cet après-midi", "d'ici ce soir"}, tomorrow: [3]string{"d'ici demain midi", "d'ici demain après-midi", "d'ici demain soir"},
		on: "d'ici %s %s", days: [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}, parts: [3]string{"midi", "après-midi", "soir"},
		date: "d'ici le %s %s", first: "1er", months: [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}},
	"es": {here: "Su mensaje ha llegado (solicitud %d).", mostly: "Le responde una persona de nuestro equipo, normalmente %s.", soon: "Le responde una persona de nuestro equipo en cuanto pueda.", more: "Si quiere añadir algo, responda a este correo.",
		shut:   "Hoy está cerrado.",
		person: "Quisiera escribir con una persona, por favor.", unhelped: "Eso no me ha ayudado.", call: "Por favor, llámenme: ",
		danger: "Lo que no sea seguro, por favor, no lo use de momento.", sos: "En caso de fuego, humo o heridos, llame al %s.",
		hour: "en la próxima hora", today: [3]string{"hoy a mediodía a más tardar", "hoy por la tarde a más tardar", "hoy por la noche a más tardar"}, tomorrow: [3]string{"mañana a mediodía a más tardar", "mañana por la tarde a más tardar", "mañana por la noche a más tardar"},
		on: "el %s %s a más tardar", days: [7]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}, parts: [3]string{"a mediodía", "por la tarde", "por la noche"},
		date: "el %s de %s a más tardar", months: [12]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}},
	"it": {here: "il suo messaggio è arrivato (richiesta %d).", mostly: "Risponde una persona del nostro team, di solito %s.", soon: "Risponde una persona del nostro team, appena possibile.", more: "Per aggiungere qualcosa, basta rispondere a questa mail.",
		shut:   "Oggi siamo chiusi.",
		person: "Vorrei scrivere con una persona, per favore.", unhelped: "Non mi è stato utile.", call: "Per favore, chiamatemi: ",
		danger: "Ciò che non è sicuro, per favore, per ora non va più usato.", sos: "In caso di fuoco, fumo o feriti, chiamare il %s.",
		hour: "entro un'ora", today: [3]string{"entro mezzogiorno di oggi", "entro oggi pomeriggio", "entro stasera"}, tomorrow: [3]string{"entro domani a mezzogiorno", "entro domani pomeriggio", "entro domani sera"},
		on: "entro %s %s", days: [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"}, parts: [3]string{"a mezzogiorno", "pomeriggio", "sera"},
		date: "entro il giorno %s %s", months: [12]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"}},
	"nl": {here: "Uw bericht is aangekomen (aanvraag %d).", mostly: "Iemand van ons team antwoordt, meestal %s.", soon: "Iemand van ons team antwoordt zo snel mogelijk.", more: "Wilt u iets toevoegen, beantwoord dan gewoon deze mail.",
		shut:   "Vandaag zijn we gesloten.",
		person: "Ik wil graag met een mens schrijven.", unhelped: "Dat heeft mij niet geholpen.", call: "Bel mij alstublieft: ",
		danger: "Wat niet veilig is, voorlopig niet meer gebruiken, alstublieft.", sos: "Bij brand, rook of gewonden: bel %s.",
		hour: "binnen een uur", today: [3]string{"uiterlijk vanmiddag 12 uur", "uiterlijk vanmiddag", "uiterlijk vanavond"}, tomorrow: [3]string{"uiterlijk morgen 12 uur", "uiterlijk morgenmiddag", "uiterlijk morgenavond"},
		on: "uiterlijk %s%s", days: [7]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}, parts: [3]string{" 12 uur", "middag", "avond"},
		date: "uiterlijk %s %s", months: [12]string{"januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober", "november", "december"}},
	"pl": {here: "Państwa wiadomość dotarła (zgłoszenie %d).", mostly: "Odpowie ktoś z naszego zespołu, zwykle %s.", soon: "Odpowie ktoś z naszego zespołu, najszybciej jak to możliwe.", more: "Aby coś dodać, wystarczy odpowiedzieć na tę wiadomość.",
		shut:   "Dziś mamy zamknięte.",
		person: "Chcę pisać z człowiekiem, proszę.", unhelped: "To mi nie pomogło.", call: "Proszę o telefon: ",
		danger: "Tego, co nie jest bezpieczne, prosimy na razie nie używać.", sos: "W razie ognia, dymu lub rannych prosimy dzwonić pod numer %s.",
		hour: "w ciągu godziny", today: [3]string{"najpóźniej dziś w południe", "najpóźniej dziś po południu", "najpóźniej dziś wieczorem"}, tomorrow: [3]string{"najpóźniej jutro w południe", "najpóźniej jutro po południu", "najpóźniej jutro wieczorem"},
		on: "najpóźniej %s %s", days: [7]string{"w niedzielę", "w poniedziałek", "we wtorek", "w środę", "w czwartek", "w piątek", "w sobotę"}, parts: [3]string{"w południe", "po południu", "wieczorem"},
		date: "najpóźniej %s %s", months: [12]string{"stycznia", "lutego", "marca", "kwietnia", "maja", "czerwca", "lipca", "sierpnia", "września", "października", "listopada", "grudnia"}},
	"pt": {here: "A sua mensagem chegou (pedido %d).", mostly: "Responde uma pessoa da nossa equipa, normalmente %s.", soon: "Responde uma pessoa da nossa equipa, assim que possível.", more: "Para acrescentar algo, basta responder a este e-mail.",
		shut:   "Hoje estamos fechados.",
		person: "Queria escrever com uma pessoa, por favor.", unhelped: "Isso não me ajudou.", call: "Por favor, liguem-me: ",
		danger: "O que não for seguro, por favor, não use por agora.", sos: "Em caso de fogo, fumo ou feridos, ligue para o %s.",
		hour: "na próxima hora", today: [3]string{"até hoje ao meio-dia", "até hoje à tarde", "até hoje à noite"}, tomorrow: [3]string{"até amanhã ao meio-dia", "até amanhã à tarde", "até amanhã à noite"},
		on: "até %s %s", days: [7]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}, parts: [3]string{"ao meio-dia", "à tarde", "à noite"},
		date: "até %s de %s", months: [12]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}},
	"tr": {here: "Mesajınız ulaştı (talep %d).", mostly: "Ekibimizden biri yanıtlayacak, çoğunlukla %s.", soon: "Ekibimizden biri en kısa sürede yanıtlayacak.", more: "Eklemek istediğiniz bir şey varsa bu e-postayı yanıtlamanız yeterli.",
		shut:   "Bugün kapalıyız.",
		person: "Bir insanla yazışmak istiyorum, lütfen.", unhelped: "Bu bana yardımcı olmadı.", call: "Lütfen beni arayın: ",
		danger: "Güvenli olmayan şeyi lütfen şimdilik kullanmayın.", sos: "Yangın, duman veya yaralı varsa %s numarasını arayın.",
		hour: "bir saat içinde", today: [3]string{"en geç bugün öğlen", "en geç bugün öğleden sonra", "en geç bu akşam"}, tomorrow: [3]string{"en geç yarın öğlen", "en geç yarın öğleden sonra", "en geç yarın akşam"},
		on: "en geç %s %s", days: [7]string{"pazar", "pazartesi", "salı", "çarşamba", "perşembe", "cuma", "cumartesi"}, parts: [3]string{"öğlen", "öğleden sonra", "akşam"},
		date: "en geç %s %s", months: [12]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}},
	"en": {here: "Your message is here (request %d).", mostly: "A person on our team will answer, mostly %s.", soon: "A person on our team will answer as soon as they can.", more: "If you want to add something, just reply to this mail.",
		shut: "We are closed today.", opens: "We are closed today, and somebody is here again from %s on.",
		person: "I would like to write with a person, please.", unhelped: "That did not help me.", call: "Please call me: ",
		danger: "If something is not safe, please stop using it for now.", sos: "In case of fire, smoke or someone hurt, call %s."},
	"de": {here: "die Nachricht ist da (Anfrage %d).", mostly: "Ein Mensch aus unserem Team antwortet, meist %s.", soon: "Ein Mensch aus unserem Team antwortet, sobald es geht.", more: "Wer noch etwas ergänzen möchte, antwortet einfach auf diese Mail.",
		shut: "Heute ist zu.", opens: "Heute ist zu, ab %s ist wieder jemand da.",
		person: "Ich möchte bitte mit einem Menschen schreiben.", unhelped: "Das hat mir nicht geholfen.", call: "Ich möchte bitte angerufen werden: ",
		danger: "Was nicht sicher ist, bitte erst einmal nicht weiter benutzen.", sos: "Bei Feuer, Rauch oder Verletzten gilt der Notruf %s."},
}

// calledDu and calledSie is what German says differently to somebody it knows how to address.
var calledDu, calledSie = said{here: "deine Nachricht ist da (Anfrage %d).", more: "Fällt dir noch etwas ein, antworte einfach auf diese Mail."}, said{here: "Ihre Nachricht ist da (Anfrage %d).", more: "Fällt Ihnen noch etwas ein, antworten Sie einfach auf diese Mail."}

// Which of the two a company's own words about its tone say. "Du, nie Sie" says du; both, or none, says nothing.
var (
	saysDu  = regexp.MustCompile(`(?i)\b(du|duzen)\b`)
	saysSie = regexp.MustCompile(`\bSie\b|(?i)\b(siezen|per sie)\b`)
	notSo   = regexp.MustCompile(`(?i)\b(kein|nicht|nie|niemals|ohne|statt|never|not|no)\s+(per\s+|mit\s+|das\s+)?(du|sie|duzen|siezen)\b`)
)

func addressed(voice string) (du, sie bool) {
	voice = notSo.ReplaceAllString(voice, "")
	du, sie = saysDu.MatchString(voice), saysSie.MatchString(voice)
	return du && !sie, sie && !du
}

// byIn says a time as byWhen does, in the language of whoever waits.
func byIn(lang string, at, now time.Time) string {
	t := sayings[lang]
	if t.hour == "" {
		return byWhen(at, now).In(lang)
	}
	part := 0
	if m := minutes(at); m > 17*60+30 {
		part = 2
	} else if m > 12*60+30 {
		part = 1
	}
	switch {
	case at.Sub(now) <= time.Hour:
		return t.hour
	case day(at) == day(now):
		return t.today[part]
	case day(at) == day(now.AddDate(0, 0, 1)):
		return t.tomorrow[part]
	case at.Before(midday(now.AddDate(0, 0, 7), 0)):
		return fmt.Sprintf(t.on, t.days[at.Weekday()], t.parts[part])
	default:
		d := itoa(int64(at.Day()))
		if at.Day() == 1 && t.first != "" {
			d = t.first
		}
		return fmt.Sprintf(t.date, d, t.months[at.Month()-1])
	}
}

// receipt says that their message is here, who answers and by when, as short as somebody would who knows them.
func (s *Service) receipt(ctx context.Context, r Request) (string, error) {
	lang := r.Lang
	if sayings[lang].here == "" {
		if lang = "en"; r.Lang == "" {
			lang = s.Lang()
		}
	}
	h, err := s.house(ctx)
	if err != nil {
		return "", err
	}
	t := sayings[lang]
	if du, sie := addressed(h.Voice); lang == "de" && du {
		t.here, t.more = calledDu.here, calledDu.more
	} else if lang == "de" && sie {
		t.here, t.more = calledSie.here, calledSie.more
	}
	closed, opens, err := s.closedNow(ctx)
	if err != nil {
		return "", err
	}
	at, _, err := s.mostly(ctx, store.Parse(r.WaitsSince))
	if err != nil {
		return "", err
	}
	local := now().In(s.Config.Zone)
	l := []string{fmt.Sprintf(t.here, r.ID)}
	answers := t.soon
	if !at.IsZero() {
		answers = fmt.Sprintf(t.mostly, byIn(lang, at, local))
	}
	switch {
	case closed && at.IsZero() && opens != "" && t.opens != "":
		on := dated(opens)
		if d := store.Parse(opens); d.Before(local.AddDate(0, 0, 6)) {
			on = weekdays[d.Weekday()]
		}
		l = append(l, fmt.Sprintf(t.opens, on.In(lang)))
	case closed:
		l = append(l, t.shut)
	}
	l = append(l, answers)
	text := s.greets(ctx, Request{ID: r.ID, Name: r.Name, Lang: lang}) + "\n\n" + strings.Join(l, " ")
	if slices.Contains(r.Kinds, gate.Danger) {
		text += "\n\n" + t.danger
		if n := s.sos(); n != "" {
			text += " " + fmt.Sprintf(t.sos, n)
		}
	}
	return text + "\n\n" + t.more, nil
}
