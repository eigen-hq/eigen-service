// Package gate is the one rule for when an answer may leave without a person (S-09, S-10). No model
// decides here: a customer's mail can try to talk a model into anything, but not this function.
package gate

import (
	"regexp"
	"slices"
	"strings"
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

func rx(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

// plain writes a text the way the signs below are written: an "ü" of two characters is one, what nobody sees
// is gone, look-alikes of other alphabets are our letters, and a line that wraps goes on.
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
	return strings.Join(strings.Fields(s), " ")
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
	{Danger, rx(`(\bgest(ü|ue)rzt\b|\bsturz\b|hingefallen|\bunfall\b|lebensgefähr|\b(saug?|brand|sehr |echt |richtig |total )?gefährlich|\bin gefahr\b|\brauch(t|te|entwicklung|wolke)\b|\bqualm(t|te)\b|\bbremsen?\b[^.?!]{0,60}\b(nicht|kaum|nichts|keine wirkung|versag\w*|ausgefallen)\b|\bbremst\b[^.?!]{0,30}\b(nicht|kaum)\b|\b(kaum|nicht|nicht mehr) (richtig )?(ge)?bremsen\b|(im|mitten im) (straßen)?verkehr (aus|stehen|ab)|\b(accident|crashed|dangerous|unsafe|smoking|smoke (from|came|coming))\b|\b(i|nearly|almost|son|daughter|child|husband|wife) fell\b|\bbrakes?\b[^.?!]{0,50}\b(fail\w*|not|don'?t|doesn'?t|didn'?t|stopped|barely|hardly)\b|\baccidente?\b|\bdangereu|\btombée? de|\bpeligros|\bpericolos|\bcadut[oa]\b|\bincidente\b|\bongeluk|\bgevaarlijk|\bwypadek|\bniebezpieczn|\bacidente|\bperigos|\btehlikel|\bkaza\b)`)},
	{Law, rx(`(rechtsanw[aä]lt|\banwalt|\banwältin|\banwaltlich|gerichtlich|\bverklag|\bklage (ein|erheb)|strafanzeige|anzeige erstatt|abmahnung|verbraucherzentrale|staatsanwalt|polizei|finanzamt|\blawyer|\battorney|\blawsuit|\bsue\b|legal action|cease and desist|\bpolice\b|subpoena|vor gericht|\bin court\b|\bavocat|\babogad|\bavvocat|\badvocaat|\badwokat|\bprawnik|\badvogad|\bavukat)`)},
	{Privacy, rx(`(dsgvo|gdpr|datenschutz(anfrage|beauftragt|auskunft)|datenauskunft|auskunft (nach|gemäß|über meine)|(mein(e[rmns]?)?|unsere[rn]?) (persönlichen |personenbezogenen )?(daten|angaben|(kunden)?konto|account|profil)\b[^.?!\n]{0,40}(lösch|entfern)|löschung (all |aller )?meiner|\b(lösch(t|e|en)?|entfern(t|e|en)?)\b[^.?!\n]{0,40}\bmein[^.?!\n]{0,30}(daten|angaben|konto|account|profil)\b|(delete|erase|remove) (all )?(of )?my (personal )?(data|account|details|information|profile)|right to be forgotten|access request|data protection officer|daten (haben sie|habt ihr|sind) über mich|über mich gespeichert|(alles|was) [^.\n]{0,20}(sie|ihr) von mir (haben|habt)|general data protection|(data|information) (do |did )?you (hold|have|store|keep) (about|on) me|copy of my data|\brgpd\b|\brodo\b|\bkvkk\b|mes données|mis datos|miei dati|mijn gegevens|moje dane|moich danych|meus dados|kişisel veri)`)},
	{Cancel, rx(`(\bkündig(e|en|ung)\b|\bgekündigt\b|\bkuendig(e|en|ung)\b|vom (kauf|vertrag|kaufvertrag) zurück|\brésili|\bcancelar\b|\bdarme de baja|\brecedere\b|\bdisdi(re|ett)|\bopzeg|\bwypowied|\brescindir|\bfeshet|\biptal et|widerruf(e|en|s)?\b|vertrag (beenden|auflösen)|\bstornier|abo (beenden|kündigen)|cancel (my|the|our) (contract|subscription|membership|order|account)|terminate (my|the|our) contract|withdraw from the contract)`)},
	{Money, rx(`(geld zurück|rückerstatt|\berstatt(en|et|ung)|zurücküberweis|schadensersatz|schadenersatz|entschädigung|gutschrift|\brefund|money back|chargeback|reimburse|compensation|rembours|devuelv|reembols|rimbors|terugbetal|zwrot|\biade)`)},
	{Money, rx(`(\d[\d.,]* ?(€|euros?\b|eur\b|chf\b|franken\b|\$|dollars?\b|£|pounds?\b)[^.?!]{0,30}\b(zurück|wieder(haben|bekommen)?|back)\b|[$€£] ?\d[\d.,]*[^.?!]{0,30}\b(back|zurück)\b|\b(kaufpreis|betrag|kosten|anzahlung|kaution)\b[^.?!]{0,30}\b(zurück|erstatt)|doppelt (abgebucht|bezahlt|berechnet)|zu ?viel (abgebucht|bezahlt|berechnet)|(charged|billed|paid) (me )?(twice|too much)|overcharged|double charge)`)},
	{Angry, rx(`(\bbeschwer(e|en|de|den)\b|\bmich zu beschweren\b|\breklam(ation|ier)|\bgewährleistung|\bgarantiefall|(\bauf|\bunter|über) (die )?garantie\b|\b(sehr|so|echt|wirklich|total|schwer|bitter|maßlos|einfach nur|bin|sind) enttäuscht|\bunzufrieden|\b(stink)?sauer (auf|über|weil|dass)|\b(stink|bin (echt |richtig |total |sehr )?)sauer\b|\bverärgert|\bfrechheit|\bunverschämt|\bunfassbar|\bnie wieder\b|\bzumutung|\bverarsch|\b(betrug|betrogen|betrüger|abzocke)|\bsaftladen|\bschlechte[rn]? service|\bcomplain|\bdisappointed|\bunacceptable|\b(terrible|awful|worst|horrible|appalling) (service|experience|company|shop)|\bridiculous|\bfurious|\b(so|very|really|extremely) angry|\brip-?off|\bscam|\bfraud|\bnever again\b|\bwarranty claim|\b(under|on) (the )?warranty\b|\bréclamation|\bporter plainte|\bdéçue?\b|\bquej(a|arme)\b|\breclamaci|\bdecepcionad|\breclamo\b|\bdelus[oa]\b|\bklacht|\bteleurgesteld|\breklamacj|\bskarg|\brozczarowan|\breclamação|\bdecepcionad|şikayet)`)},
	{Press, rx(`(presseanfrage|journalist|redaktion\b[^.\n]{0,40}(frage|anfrage|stellungnahme)|um stellungnahme|press (inquiry|enquiry|request)|request for comment)`)},
	{Person, rx(`(mit (einem |einer )?(echten |richtigen )?(mensch|person|mitarbeiter|menschen|ansprechpartner)[^.\n]{0,20}(sprechen|reden|schreiben|telefonieren)|keine? (ki|bot|roboter|automatische)|ein(en)? (echter|echten|richtige[rn]?) mensch|(speak|talk|chat) (to|with) (a |an )?(real |actual )?(human|person|someone|agent)|not a (bot|robot|machine)|human being|parler (à|avec) (une? )?(vraie? )?(personne|humain|quelqu)|hablar con (una? )?(persona|humano|alguien|agente)|parlare con (una? )?(persona|umano|qualcuno|operatore)|(iemand|een (echt )?mens|medewerker) (aan de telefoon |persoonlijk )?spreken|(porozmawiać|rozmawiać) z (człowiekiem|kimś|konsultantem|pracownikiem)|falar com (uma? )?(pessoa|humano|alguém|atendente)|(bir insanla|temsilciyle|yetkiliyle) (konuş|görüş))`)},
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
	text = plain(text)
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

// mine is a line somebody wrote about themselves. A title, an address or a disclaimer has no "I".
var mine = rx(`(^|[^\p{L}])(ich|mich|mir|mein(e[mnrs]?)?|me|my)([^\p{L}]|$)|(^|[^\p{L}])(?-i:I)[ '’]`)

// SignsBelow reads what stands under a mail's closing words. Some go on writing there, so their own
// lines count; "Attorney at law" and "Data protection officer" in a signature do not.
func SignsBelow(signature string) []Kind {
	var own []string
	for _, l := range strings.Split(signature, "\n") {
		if mine.MatchString(l) {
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
	Unread    int      // attachments no model could read
	InARow    int      // answers it already gave alone since a person last wrote in this request
	Owned     bool     // a colleague took this request
	Twice     bool     // they wrote about the same before, and that waits for an answer, too
	Relayed   bool     // an AI put a colleague's words in while they talked: what it wrote down, nobody has read
	Shut      string   // a notice that we are closed, which the answer passes over while it has someone come
	Undone    string   // what a person was to do or answer here when two requests became one, and nobody has since
	Noted     bool     // a colleague told the agent something since our last answer: that is for it, not for the customer
	Inner     bool     // it was written knowing how we go about things: that is for us, not for the customer
	Outside   string   // whom we asked outside and who wrote back since our last answer: that is for us, too
	Doubtful  bool     // a machine wrote it, or someone under another's name
	Before    bool     // a colleague should look at something before it leaves
	Besides   bool     // a colleague has something to do beside the answer: who would tell them otherwise
	Strange   string   // a sentence in another language than the rest
	Stray     bool     // a file goes along that no topic has as a person confirmed it
	Unasked   []string // what they asked or wanted and the answer passes over, as the second look read it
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
	open, theirs := 0, 0
	for _, f := range in.Facts {
		switch {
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
		add("unfounded", "Beim zweiten Lesen fand ich etwas, das wir so nirgends sagen.", "On second reading I found something we do not say anywhere.")
	}
	if len(in.Unasked) > 0 {
		add("unasked", "Auf etwas darin geht die Antwort nicht ein: „"+in.Unasked[0]+"“", "The answer passes over something they wrote: “"+in.Unasked[0]+"”")
	}
	if in.Unread > 0 {
		add("unread", "Einen Anhang konnte ich nicht lesen.", "There is an attachment I could not read.")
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
	if in.Shut != "" {
		add("shut", "Gerade gilt: „"+in.Shut+"“ Davon sagt die Antwort nichts.", "True right now: “"+in.Shut+"” The answer says nothing of it.")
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
