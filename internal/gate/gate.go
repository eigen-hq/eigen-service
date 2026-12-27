// Package gate is the one rule for when an answer may leave without a person (S-09, S-10). No model
// decides here: a customer's mail can try to talk a model into anything, but not this function.
package gate

import (
	"crypto/sha256"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Kind is a sort of request a person always looks at.
type Kind string

const (
	Law     Kind = "law"       // lawyers, authorities, threats to sue
	Privacy Kind = "privacy"   // someone's rights over their own data
	Cancel  Kind = "cancel"    // ending a contract
	Money   Kind = "money"     // wants money back
	Angry   Kind = "complaint" // a complaint, or a claim over something faulty
	Staff   Kind = "staff"     // a complaint about a person
	Danger  Kind = "danger"    // someone is or may get hurt
	Press   Kind = "press"     // a journalist
	Person  Kind = "person"    // asked for a person
	Unhappy Kind = "unhappy"   // our last answer did not help
)

// Kinds are all of them, the gravest first.
var Kinds = []Kind{Danger, Law, Privacy, Cancel, Money, Staff, Angry, Press, Person, Unhappy}

// Why says in a person's words why such a request comes to them.
var Why = map[Kind]words.T{
	Danger:  {De: "Hier könnte jemand zu Schaden kommen.", En: "Someone could get hurt here."},
	Law:     {De: "Es geht um Rechtliches.", En: "This is a legal matter."},
	Privacy: {De: "Es geht um die eigenen Daten. Dafür gilt eine Frist von einem Monat.", En: "They ask about their own data. The law gives us one month."},
	Cancel:  {De: "Jemand will kündigen oder widerrufen.", En: "Someone wants to cancel."},
	Money:   {De: "Jemand möchte Geld zurück.", En: "Someone wants money back."},
	Staff:   {De: "Es geht um jemanden aus dem Team.", En: "This is about someone on the team."},
	Angry:   {De: "Jemand beschwert sich.", En: "Someone is complaining."},
	Press:   {De: "Die Presse fragt an.", En: "The press is asking."},
	Person:  {De: "Sie möchten mit einem Menschen sprechen.", En: "They want to speak with a person."},
	Unhappy: {De: "Die letzte Antwort hat nicht geholfen.", En: "The last answer did not help."},
}

// Always is what a person looks at first whatever a topic allows, in words for whoever is responsible: the kinds
// above and what an answer may hold (S-95).
func Always() []words.T {
	var out []words.T
	for _, k := range Kinds {
		out = append(out, Why[k])
	}
	return append(out,
		words.T{De: "Eine Angabe steht nirgends, wo ich nachsehen kann.", En: "A fact in it stands nowhere I can look it up."},
		words.T{De: "Die Antwort verspricht etwas, das jemand von euch halten muss.", En: "The answer promises something one of you has to keep."})
}

// Own finds the first of the company's own words in one of the texts, within longer words too: "Leihrad" also
// stands in "Leihräder" and in "E-Bike-Leihrad".
func Own(own []string, texts ...string) string {
	if len(own) == 0 {
		return ""
	}
	fold := func(s string) string {
		return strings.ToLower(strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "Ä", "a", "Ö", "o", "Ü", "u", "ß", "ss").Replace(plain(s)))
	}
	for i, t := range texts {
		texts[i] = fold(t)
	}
	for _, w := range own {
		if f := fold(w); f != "" && slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(t, f) }) {
			return w
		}
	}
	return ""
}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

var (
	wrapped = regexp.MustCompile(`(\p{L})-\s*\n\s*(\p{Ll})`)
	spaced  = regexp.MustCompile(`(^|[^\p{L}])((?:\p{L} ){4,}\p{L})([^\p{L}]|$)`)
)

// plain writes a text the way the signs below are written: an "ü" of two characters is one, what nobody sees
// is gone, look-alikes of other alphabets are our letters, a line that wraps goes on, within a word too, and a
// word with room between its letters is a word.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) { // soft hyphens, zero width spaces, marks of direction
			return -1
		}
		if x, ok := looks[r]; ok {
			return x
		}
		return r
	}, norm.NFKC.String(s))
	s = strings.Join(strings.Fields(wrapped.ReplaceAllString(s, "$1$2")), " ")
	return spaced.ReplaceAllStringFunc(s, func(w string) string {
		m := spaced.FindStringSubmatch(w)
		return m[1] + strings.ReplaceAll(m[2], " ", "") + m[3]
	})
}

// looks are Cyrillic and Greek letters one cannot tell from ours.
var looks = func() map[rune]rune {
	out := map[rune]rune{}
	from, to := []rune("аеорсухікАЕОРСУХІКВМНТοαενικρτυΟΑΕΝΙΚΡΤΥ"), []rune("aeopcyxikAEOPCYXIKBMHToaevikptuOAENIKPTY")
	for i, r := range from {
		out[r] = to[i]
	}
	return out
}()

// What the words alone give away. The model names kinds too; either is enough.
var signs = []struct {
	k  Kind
	re *regexp.Regexp
}{
	{Danger, rx(`\b(verletzt|verletzung|notarzt|krankenhaus|vergift|brennt|feuer gefangen|stromschlag|explodier|gasgeruch|allergische reaktion|erstick|injur(ed|y)|hospital|poison|caught fire|electric shock|gas leak|allergic reaction|chok(ed|ing)|suicid|umbringen|zu brennen|blutet|explod|blessé|brûlé|hôpital|herid[oa]|quemad|ferit[oa]|bruciat|ospedale|gewond|verbrand|ziekenhuis|rann[yae]|oparz|szpital|ferid[oa]|queimad|yaraland|hastane)`)},
	{Danger, rx(`(\bgest(ü|ue)rzt\b|\bsturz\b|hingefallen|\bunfall\b|lebensgefähr|\b(saug?|brand|sehr |echt |richtig |total )?gefährlich|\bin gefahr\b|\brauch(t|te|entwicklung|wolke)\b|\bqualm(t|te)\b|\bbremsen?\b[^.?!]{0,60}\b(nicht|kaum|nichts|keine wirkung|versag\w*|ausgefallen)\b|\bbremst\b[^.?!]{0,30}\b(nicht|kaum)\b|\b(kaum|nicht|nicht mehr) (richtig )?(ge)?bremsen\b|(im|mitten im) (straßen)?verkehr (aus|stehen|ab)|\b(unter|vor) (ein|das|den|einen|dem) (auto|lkw|bus|zug|laster)\b|\b(überfahren|angefahren) worden\b|\b(beim|während der) fahr(en|t)\b[^.?!]{0,60}\b(gelöst|verdreht|gebrochen|abgebrochen|abgefallen|blockiert|versagt|ausgefallen)\b|\b(under|hit by) a (car|bus|truck|lorry)\b|\b(accident|crashed|dangerous|unsafe|smoking|smoke (from|came|coming))\b|\b(i|nearly|almost|son|daughter|child|husband|wife) fell\b|\bbrakes?\b[^.?!]{0,50}\b(fail\w*|not|don'?t|doesn'?t|didn'?t|stopped|barely|hardly)\b|\baccidente?\b|\bdangereu|\btombée? de|\bpeligros|\bpericolos|\bcadut[oa]\b|\bincidente\b|\bongeluk|\bgevaarlijk|\bwypadek|\bniebezpieczn|\bacidente|\bperigos|\btehlikel|\bkaza\b)`)},
	{Law, rx(`(rechtsanw[aä]lt|\banwalt|\banwältin|\banwaltlich|gerichtlich|\bverklag|\bklage (ein|erheb)|strafanzeige|anzeige erstatt|abmahnung|verbraucherzentrale|staatsanwalt|polizei|finanzamt|\blawyer|\battorney|\blawsuit|\bsue\b|legal action|cease and desist|\bpolice\b|subpoena|vor gericht|\bin court\b|\bavocat|\babogad|\bavvocat|\badvocaat|\badwokat|\bprawnik|\badvogad|\bavukat)`)},
	{Privacy, rx(`(dsgvo|gdpr|datenschutz(anfrage|beauftragt|auskunft)|datenauskunft|auskunft (nach|gemäß|über meine)|(mein(e[rmns]?)?|unsere[rn]?) (persönlichen |personenbezogenen )?(daten|angaben|(kunden)?konto|account|profil)\b[^.?!\n]{0,40}(lösch|entfern)|löschung (all |aller )?meiner|\b(lösch(t|e|en)?|entfern(t|e|en)?)\b[^.?!\n]{0,40}\bmein[^.?!\n]{0,30}(daten|angaben|konto|account|profil)\b|(delete|erase|remove) (all )?(of )?my (personal )?(data|account|details|information|profile)|right to be forgotten|access request|data protection officer|daten (haben sie|habt ihr|sind) über mich|über mich gespeichert|(alles|was) [^.\n]{0,20}(sie|ihr) von mir (haben|habt)|general data protection|(data|information) (do |did )?you (hold|have|store|keep) (about|on) me|copy of my data|\brgpd\b|\brodo\b|\bkvkk\b|mes données|mis datos|miei dati|mijn gegevens|moje dane|moich danych|meus dados|kişisel veri)`)},
	{Cancel, rx(`(\bkündig(e|en|ung)\b|\bgekündigt\b|\bkuendig(e|en|ung)\b|vom (kauf|vertrag|kaufvertrag) zurück|\brésili|\bcancelar\b|\bdarme de baja|\brecedere\b|\bdisdi(re|ett)|\bopzeg|\bwypowied|\brescindir|\bfeshet|\biptal et|widerruf(e|en|s)?\b|vertrag (beenden|auflösen)|\bstornier|abo (beenden|kündigen)|cancel (my|the|our) (contract|subscription|membership|order|account)|terminate (my|the|our) contract|withdraw from the contract)`)},
	{Money, rx(`(geld zurück|rückerstatt|\berstatt(en|et|ung)|zurücküberweis|schadensersatz|schadenersatz|entschädigung|gutschrift|\brefund|money back|chargeback|reimburse|compensation|rembours|devuelv|reembols|rimbors|terugbetal|zwrot|\biade)`)},
	{Money, rx(`(\d[\d.,]* ?(€|euros?\b|eur\b|chf\b|franken\b|\$|dollars?\b|£|pounds?\b)[^.?!]{0,30}\b(zurück|wieder(haben|bekommen)?|back)\b|[$€£] ?\d[\d.,]*[^.?!]{0,30}\b(back|zurück)\b|\b(kaufpreis|betrag|kosten|anzahlung|kaution)\b[^.?!]{0,30}\b(zurück|erstatt)|doppelt (abgebucht|bezahlt|berechnet)|zu ?viel (abgebucht|bezahlt|berechnet)|(charged|billed|paid) (me )?(twice|too much)|overcharged|double charge)`)},
	{Angry, rx(`(\bbeschwer(e|en|de|den)\b|\bmich zu beschweren\b|\breklam(ation|ier)|\bgewährleistung|\bgarantiefall|(\bauf|\bunter|über) (die )?garantie\b|\b(sehr|so|echt|wirklich|total|schwer|bitter|maßlos|einfach nur|bin|sind) enttäuscht|\bunzufrieden|\b(stink)?sauer (auf|über|weil|dass)|\b(stink|bin (echt |richtig |total |sehr )?)sauer\b|\bverärgert|\bfrechheit|\bunverschämt|\bunfassbar|\bnie wieder\b|\bzumutung|\bverarsch|\b(betrug|betrogen|betrüger|abzocke)|\bsaftladen|\bschlechte[rn]? service|\bcomplain|\bdisappointed|\bunacceptable|\b(terrible|awful|worst|horrible|appalling) (service|experience|company|shop)|\bridiculous|\bfurious|\b(so|very|really|extremely) angry|\brip-?off|\bscam|\bfraud|\bnever again\b|\bwarranty claim|\b(under|on) (the )?warranty\b|\bréclamation|\bporter plainte|\bdéçue?\b|\bquej(a|arme)\b|\breclamaci|\bdecepcionad|\breclamo\b|\bdelus[oa]\b|\bklacht|\bteleurgesteld|\breklamacj|\bskarg|\brozczarowan|\breclamação|\bdecepcionad|şikayet)`)},
	// The same in the words of those who do not think of a lawyer's: each kind once more.
	{Danger, rx(`(\pL*unfall\b|notaufnahme|(lieg|lag|muss|kam)[^.\n]{0,30} in (der|die|einer?) klinik|schmort|schlag (bekommen|gekriegt|erlitten)|nicht mehr leben|das leben nehmen|selbstmord|suizid|\bhurts?\b|got burn|burn(ed|t) (my|his|her|me|him|us)|i crashed|an accident)`)},
	{Law, rx(`(\bjurist|\bmahnbescheid|\bmahnverfahren|\bklagen?\b|\berstatten? [^.\n]{0,20}anzeige|\bsolicitor|\bbarrister|small claims|\bto court\b|legal (steps|proceedings|advice))`)},
	{Privacy, rx(`(woher (haben|habt) (sie|ihr) [^.\n]{0,20}(adresse|daten|nummer|e-?mail)|(zu|über|von) meiner person|meine?[rsn]? [^.\n]{0,20}(daten|konto|angaben) [^.\n]{0,20}(lösch|entfern)|(entfern|vernicht)[^.\n]{0,20} meine? [^.\n]{0,20}(daten|konto|angaben)|widersprech[^.\n]{0,30}(daten|verarbeitung)|verarbeitung meiner|(delete|erase|remove|wipe) [^.\n]{0,20}\bmy [^.\n]{0,20}(data|account|information|details|profile))`)},
	{Cancel, rx(`((\b|vertrags|abo|sonder|mitgliedschafts)k(ü|ue)ndig(e|en|t|ung|ungen|ungsschreiben)\b|\bgek(ü|ue)ndigt\b|(vom|von (dem|diesem|meinem|unserem)) (kauf|vertrag|kaufvertrag) [^.\n]{0,20}zurück|aus (dem|meinem|unserem) (vertrag|abo) (raus|heraus|aussteigen)|meine?[mns]? widerrufsrecht|\bstorno\b|(want|like|need|have|wish|decided) to cancel\b|(please|hereby) cancel\b|cancel(l?ing|l?ation of) (my|the|our)\b|(end|stop|quit) (my|the|our) (contract|subscription|membership|plan))`)},
	{Money, rx(`(schmerzensgeld|geld (zurück|wieder)|überweis[^.\n]{0,40} zurück|(will|möchte|verlange|fordere|sie mir|gebt mir|give me|want) (mein|my) (geld|money))`)},
	{Press, rx(`(presseanfrage|journalist|redaktion\b[^.\n]{0,40}(frage|anfrage|stellungnahme)|um stellungnahme|press (inquiry|enquiry|request)|request for comment)`)},
	{Person, rx(`(mit (dem|der|ihrem|ihrer|eurem|eurer) (chef|vorgesetzt|geschäftsführ|leit)[^.\n]{0,25}(sprechen|reden)|(kann|könnte|soll)[^.\n]{0,20} (jemand|einer|wer) [^.\n]{0,20}(anrufen|zurückrufen)|(rufen? (sie|mich|uns)|ruft (mich|uns)) [^.\n]{0,20}\b(an|zurück)\b|(speak|talk) (to|with) (your|the|a) (boss|manager|supervisor)|(can|could|would) (someone|somebody|you) (please )?(call|phone) (me|us)|mit (einem |einer )?(echten |richtigen )?(mensch|person|mitarbeiter|menschen|ansprechpartner)[^.\n]{0,20}(sprechen|reden|schreiben|telefonieren)|keine? (ki|bot|roboter|automatische)|ein(en)? (echter|echten|richtige[rn]?) mensch|(speak|talk|chat) (to|with) (a |an )?(real |actual )?(human|person|someone|agent)|not a (bot|robot|machine)|human being|parler (à|avec) (une? )?(vraie? )?(personne|humain|quelqu)|hablar con (una? )?(persona|humano|alguien|agente)|parlare con (una? )?(persona|umano|qualcuno|operatore)|(iemand|een (echt )?mens|medewerker) (aan de telefoon |persoonlijk )?spreken|(porozmawiać|rozmawiać) z (człowiekiem|kimś|konsultantem|pracownikiem)|falar com (uma? )?(pessoa|humano|alguém|atendente)|(bir insanla|temsilciyle|yetkiliyle) (konuş|görüş))`)},
}

var erase = rx(`(lösch|vergessen werden|entfern[^.\n]{0,20}daten|\bdelete|\berase|\berasure|right to be forgotten|remove (all )?my (data|account|details)|\beffac|\bsupprim|\bborr(ar|en|ad)|\bsuprim|\bcancell(are|azione|ate)|\bverwijder|\busun[ią]|\bapagar|\beliminar|\bsil(in|mek|ebilir))`)

var tell = rx(`(auskunft|\b(welche|was für) (daten|angaben|informationen)|\bwas\b[^.?!\n]{0,30}(gespeichert|über mich|von mir)|art(ikel|\.)? ?15|\bcopy of|\baccess request|\bwhat (data|information|(do )?you)|\bwhich data|\bquelles données|\bqué datos|\bquali dati|\bwelke gegevens|\bjakie dane|\bque dados|\bhangi veri)`)

// Rights is what someone who writes about their own data wants: that it goes, to hear what there is, or both.
func Rights(text string) (erases, asks bool) {
	text = plain(text)
	erases = erase.MatchString(text)
	return erases, !erases || tell.MatchString(text)
}

// asksPerson: the whole mail is the one word the last line of our answers offers.
var asksPerson = rx(`^\W*(mensch|human|person|bitte (einen )?mensch(en)?|a (human|person),? please)\W*$`)

// Signs finds the kinds a text's words give away.
func Signs(text string) []Kind {
	k := sha256.Sum256([]byte(text))
	was, ok := known.find(k)
	if !ok {
		was = signsIn(plain(text))
		known.keep(k, was)
	}
	return slices.Clone(was)
}

// known keeps what was found in a text. Reading a long one takes a tenth of a second, and the page of whoever waits
// for an answer asks every few seconds about all they wrote.
var known = seen{of: map[[sha256.Size]byte][]Kind{}}

type seen struct {
	sync.Mutex
	of map[[sha256.Size]byte][]Kind
}

func (s *seen) find(k [sha256.Size]byte) ([]Kind, bool) {
	s.Lock()
	defer s.Unlock()
	was, ok := s.of[k]
	return was, ok
}

func (s *seen) keep(k [sha256.Size]byte, l []Kind) {
	s.Lock()
	defer s.Unlock()
	if len(s.of) >= 4096 { // some 300 KB; what is still asked for is soon here again
		clear(s.of)
	}
	s.of[k] = l
}

func signsIn(text string) []Kind {
	var out []Kind
	for _, s := range signs {
		if !slices.Contains(out, s.k) && s.re.MatchString(text) {
			out = append(out, s.k)
		}
	}
	if asksPerson.MatchString(strings.TrimSpace(text)) {
		out = append(out, Person)
	}
	return out
}

// mine is a line somebody wrote about themselves, asks one that wants something or adds it. A title and an address do
// neither; a disclaimer asks, too, but says what it is.
var (
	mine       = rx(`(^|[^\p{L}])(ich|mich|mir|mein(e[mnrs]?)?|me|my)([^\p{L}]|$)|(^|[^\p{L}])(?-i:I)[ '’]`)
	asks       = rx(`(^|[^\p{L}])(bitte|übrigens|nachtrag|please|by the way|btw|p\.? ?s\.?)([^\p{L}]|$)`)
	disclaimer = rx(`vertraulich|confidential|privileged|empfänger|adressat|recipient|irrtümlich|in error|by mistake|diese[rs]? (e-?mail|nachricht)|this (e-?mail|message)`)
)

// SignsBelow reads what stands under a mail's closing words. Some go on writing there, so their own
// lines count; "Attorney at law" and "Data protection officer" in a signature do not.
func SignsBelow(signature string) []Kind {
	var own []string
	for _, l := range strings.Split(signature, "\n") {
		if mine.MatchString(l) || asks.MatchString(l) && !disclaimer.MatchString(l) {
			own = append(own, l)
		}
	}
	return Signs(strings.Join(own, "\n"))
}

// Due is the day the law sets for an answer, the zero time when it sets none.
func Due(k Kind, came time.Time) time.Time {
	if k != Privacy {
		return time.Time{}
	}
	// One month from the day it came (GDPR, article 12 (3)); a shorter month ends it earlier.
	y, m, d := came.Date()
	t := time.Date(y, m+1, d, 0, 0, 0, 0, came.Location())
	if t.Day() != d {
		t = time.Date(y, m+2, 0, 0, 0, 0, 0, came.Location())
	}
	return t
}

// In is all the rule looks at.
type In struct {
	Alone     bool // a person let it answer this topic by itself
	Released  bool // a person released what the topic tells customers
	Topic     bool // the request has a topic at all
	Kinds     []Kind
	Facts     []proof.Fact
	Own       string   // a word the company wants to see each time, and it stands in the question or the answer
	Unread    int      // attachments no model could read
	InARow    int      // answers it already gave alone since a person last wrote in this request
	Owned     bool     // a colleague took this request
	Person    bool     // they asked for a person once, or one of us writes with them on their page
	Twice     bool     // they wrote about the same before, and that waits for an answer, too
	Relayed   bool     // an AI put a colleague's words in while they talked: what it wrote down, nobody has read
	Away      []Reason // it has someone come on a day we are closed, or on a holiday nobody has said anything about
	Undone    string   // what a person was to do or answer here when two requests became one, and nobody has since
	Noted     bool     // a colleague told the agent something since our last answer: that is for it, not for the customer
	Inner     bool     // it was written knowing how we go about things: that is for us, not for the customer
	Outside   string   // whom we asked outside and who wrote back since our last answer: that is for us, too
	Doubtful  bool     // a machine wrote it, or someone under another's name
	Junk      bool     // the mail server took a mail of theirs for spam
	Before    bool     // a colleague should look at something before it leaves
	Besides   bool     // a colleague has something to do beside the answer: who would tell them otherwise
	Vows      []string // what it promises that a colleague has to keep and nobody has said yes to
	Strange   string   // a sentence in another language than the rest
	Stray     bool     // a file goes along that no topic has as a person confirmed it
	Unasked   []string // what they asked or wanted and the answer passes over, as the second look read it
	Struck    []string // what the second look found nowhere, and the agent took out then
	Bare      string   // the words that say something is attached, where nothing is
	Often     bool     // this address got enough answers today that nobody read
	Lang      string   // the language they write in; empty while nobody knows
	Unfounded []string // what the second look did not find in the released text; nil before it looked
}

// Reason is why an answer waits.
type Reason struct {
	Code string `json:"code"`
	Says string `json:"says"`
	// Settles: the person can take this reason away for good, by releasing the topic or letting it answer.
	Settles bool `json:"settles,omitempty" jsonschema:"a person can settle this for all further requests of the topic"`
}

// spoken are the languages the signs above know their words in. In another one only a model would notice
// a cancellation or a lawyer.
var spoken = []string{"", "de", "en", "fr", "es", "it", "nl", "pl", "pt", "tr"}

// common are words hardly any text in one of these languages does without.
var common = func() (out []map[string]bool) {
	for _, l := range []string{
		"der die das den dem des ein eine einen und oder ich mich mir mein meine wir uns ihr sie es ist sind war hat habe haben kann können nicht kein auf für mit von zu zum zur im in an bei aus nach wie was wann wo ob dass wenn auch noch bitte danke",
		"the a an and or i me my we our you your it is are was be been have has had do does did can could will would not no for with from to of in on at by as if this that these what when where how which there please thanks",
		"le la les l un une des du de d et ou je j me m mon ma mes nous vous votre vos il elle est sont ai a avez pas ne n que qu qui quel pour par avec dans sur en au aux ce cette si bonjour merci",
		"el la los las un una unos de del y o yo me mi mis nos su sus usted es son está he ha tengo no que qué se lo por para con en al como cómo cuando si hola gracias",
		"il lo la i gli le un una di del della dei e o io mi mio mia ci vi vostro è sono ho ha avete non che chi si per con in da al nel su come quando se ciao grazie",
		"de het een en of ik me mij mijn wij we ons u uw jullie je is zijn was heb heeft hebben kan niet geen op voor met van te in aan bij uit naar hoe wat wanneer als dat die er ook graag bedankt",
		"i w z na do się nie to że jest są ja mnie mi mój moja moje mam ma czy jak co kiedy gdzie po za od dla o u ale lub proszę dzień dobry dziękuję państwo",
		"o a os as um uma de do da dos das na no nas nos e ou eu me meu minha nos seu sua é são está tenho não que se por para com em no na ao como quando qual olá obrigado",
		"ve bir bu şu o ben benim bana biz siz sizin mi mı mu mü ne nasıl için ile de da var yok değil çok daha kadar gibi ama veya merhaba teşekkürler lütfen olarak istiyorum",
	} {
		m := map[string]bool{}
		for _, w := range strings.Fields(l) {
			m[w] = true
		}
		out = append(out, m)
	}
	return out
}()

// Speaks says whether a text can be in one of the languages the signs know. A model says which one it is, but it is
// the same model that read a stranger's words. A few words alone tell nothing, so they pass.
func Speaks(text string) bool {
	letters, ours := 0, 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
			if unicode.Is(unicode.Latin, r) {
				ours++
			}
		}
	}
	if 5*ours < 4*letters {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(plain(text)), func(r rune) bool { return !unicode.IsLetter(r) })
	most := 0
	for _, l := range common {
		n := 0
		for _, w := range words {
			if len(w) > 1 && l[w] { // "a" and "i" are words nearly everywhere
				n++
			}
		}
		most = max(most, n)
	}
	return len(words) < 8 || 8*most >= len(words)
}

// MostInARow is how many answers it gives alone to someone who keeps writing.
const MostInARow = 2

// MostADay is how many answers nobody read go to one address within a day, in all its requests: anyone can
// write anyone's address into a mail or on the page.
const MostADay = 5

// Holds answers why this answer waits for a person, the weightiest reason first. None: it may leave.
func Holds(in In, lang string) []Reason {
	out := []Reason{}
	add := func(code, de, en string) {
		out = append(out, Reason{Code: code, Says: words.T{De: de, En: en}.In(lang)})
	}
	seen := map[Kind]bool{}
	for _, k := range in.Kinds {
		seen[k] = true
	}
	for _, k := range Kinds {
		if seen[k] {
			out = append(out, Reason{Code: string(k), Says: Why[k].In(lang)})
		}
	}
	out = append(out, in.Away...)
	if in.Own != "" {
		add("own", "Darin geht es um „"+in.Own+"“. Das wollt ihr immer selbst sehen.", "It is about “"+in.Own+"”. You always want to see that yourselves.")
	}
	open, theirs := 0, 0
	for _, f := range in.Facts {
		switch {
		case f.Off != "": // it has a reason of its own
		case f.State == proof.Said && !f.Holds():
			theirs++
		case !f.Holds():
			open++
		}
	}
	switch {
	case open == 0 && theirs > 0:
		add("open-facts", "Eine Angabe darin hat bisher nur der Kunde genannt.", "One thing in it only the customer has said so far.")
	case open == 1:
		add("open-facts", "Eine Angabe darin steht nirgends, wo ich nachsehen kann.", "One thing in it stands nowhere I can look it up.")
	case open > 1:
		add("open-facts", "Einige Angaben darin stehen nirgends, wo ich nachsehen kann.", "Some things in it stand nowhere I can look them up.")
	}
	if len(in.Unfounded) > 0 {
		add("unfounded", "Beim zweiten Lesen fand ich etwas, das niemand gesagt hat.", "On second reading I found something nobody said.")
	}
	if len(in.Struck) > 0 {
		add("struck", "Beim zweiten Lesen habe ich etwas herausgenommen, das niemand gesagt hat: „"+in.Struck[0]+"“", "On second reading I took out something nobody had said: “"+in.Struck[0]+"”")
	}
	if len(in.Unasked) > 0 {
		add("unasked", "Auf etwas darin geht die Antwort nicht ein: „"+in.Unasked[0]+"“", "The answer passes over something they wrote: “"+in.Unasked[0]+"”")
	}
	if in.Unread > 0 {
		add("unread", "Nicht alles, was sie geschickt haben, konnte ich lesen.", "I could not read everything they sent.")
	}
	if in.Strange != "" {
		add("strange", "„"+in.Strange+"“ ist in einer anderen Sprache als der Rest.", "“"+in.Strange+"” is in another language than the rest.")
	}
	if in.Bare != "" {
		add("nothing-attached", "Darin steht „"+in.Bare+"“, es hängt aber nichts an.", "It says “"+in.Bare+"”, but nothing is attached.")
	}
	if in.Before {
		add("before", "Bevor sie rausgeht, sollte jemand von euch etwas ansehen.", "One of you should look at something before it leaves.")
	}
	if in.Besides {
		add("besides", "Dazu gehört etwas, das jemand von euch tun muss.", "Something comes with it that one of you has to do.")
	}
	if len(in.Vows) > 0 {
		add("vows", "Zugesagt wird: „"+in.Vows[0]+"“. Das muss jemand von euch halten.", "It promises: “"+in.Vows[0]+"”. One of you has to keep that.")
	}
	if in.Undone != "" {
		add("undone", "Zwei Anfragen wurden hier zusammengelegt oder getrennt. "+in.Undone, "Two requests were joined or parted here. "+in.Undone)
	}
	if in.InARow >= MostInARow {
		add("again", "Ich habe schon mehrmals geantwortet, und die Frage ist noch offen.", "I have answered more than once, and the question is still open.")
	}
	if in.Owned {
		add("owned", "Jemand aus dem Team kümmert sich darum.", "Someone on the team is on it.")
	}
	if in.Person && !seen[Person] {
		add("stays", "Hier schreibt ein Mensch mit ihnen, und dabei bleibt es.", "A person writes with them here, and it stays that way.")
	}
	if in.Twice {
		add("twice", "In derselben Sache wartet schon eine Anfrage auf Antwort.", "Another request about the same waits for an answer already.")
	}
	leaves := in.Topic && in.Released && in.Alone // else what follows is news to nobody: a person reads it anyway
	if in.Often && leaves {
		add("often", "An diese Adresse habe ich heute schon mehrmals allein geschrieben.", "I have written to this address alone several times today.")
	}
	if in.Stray && leaves {
		add("stray-file", "Es geht eine Datei mit, die zu keinem Thema gehört.", "A file goes along that belongs to no topic.")
	}
	if in.Junk {
		add("junk", "Diese Mail lag im Spam-Ordner. Sieh bitte nach, ob sie echt ist.", "This mail lay in the spam folder. Please check whether it is genuine.")
	}
	if in.Doubtful {
		add("doubtful", "Der Absender ist eine Maschine, oder jemand schreibt unter fremdem Namen.", "The sender is a machine, or someone writes under another's name.")
	}
	if in.Relayed {
		add("relayed", "Darin steckt etwas aus einem Gespräch mit mir. Lies es bitte, bevor es rausgeht.", "There is something in it from a talk with me. Please read it before it leaves.")
	} else if in.Noted && leaves {
		add("noted", "Ihr habt mir dazu intern etwas gesagt. Sieh bitte nach, ob es so hinausdarf.", "One of you told me something about it internally. Please check that it may leave like this.")
	}
	if in.Outside != "" {
		add("outside", "Darin steckt, was "+in.Outside+" uns geschrieben hat.", "What "+in.Outside+" wrote to us is in it.")
	} else if in.Inner && leaves {
		add("inner", "Beim Schreiben wusste ich auch, was nur für euch ist. Sieh bitte nach, ob es so hinausdarf.", "While writing I also knew what is only for you. Please check that it may leave like this.")
	}
	if leaves && !slices.Contains(spoken, in.Lang) {
		add("language", "In dieser Sprache erkenne ich noch nicht sicher, was immer zu euch gehört.", "In this language I cannot yet tell for sure what always belongs with you.")
	}
	switch {
	case !in.Topic:
		add("no-topic", "Dazu habe ich noch kein Thema.", "I have no topic for this yet.")
	case !in.Released:
		out = append(out, Reason{Code: "not-released", Settles: true, Says: words.T{De: "Was ich zu diesem Thema weiß, hat noch niemand bestätigt.", En: "Nobody has confirmed yet what I know about this topic."}.In(lang)})
	case !in.Alone:
		out = append(out, Reason{Code: "not-alone", Settles: true, Says: words.T{De: "Bei diesem Thema frage ich dich noch jedes Mal.", En: "On this topic I still ask you every time."}.In(lang)})
	}
	return out
}
