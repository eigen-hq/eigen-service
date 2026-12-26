package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// Whose is it? One rule says when somebody who calls, writes or is named is a customer we know (S-125). The forms, the
// agent, assistants and what comes by itself all go by it, here and nowhere else:
//
//   - A mail address is one person's: whoever gives it is them, whatever the name.
//   - A number is not. It is theirs where the name fits, too, or where one of the two is missing.
//   - A number or an address that is not theirs says that it may be somebody else: that is asked, and until somebody
//     says yes it is a person of their own. Only where we have no number yet, one is no reason to doubt.
//   - A name alone says who it is only where nothing else was given.

// match is how sure it is that it is them.
type match int

const (
	nobody  match = iota // somebody we do not know
	perhaps              // the name fits and the number or the address does not: that is asked, never taken
	likely               // taken, and said so
	them
)

// claim is what somebody said about who it is.
type claim struct {
	name, phone, mail string
	named             bool // and which customer they mean
	firm              bool // no name counts, only their address or number: a form showed who it may be, and nobody was taken
	stranger          bool // anybody may have typed it: who has an address is known by that alone
}

// contact is what we have of a customer.
type contact struct {
	ID    int64
	Name  string
	Email string
	Phone string
	Also  string // other numbers they called from, each on a line
}

// has says whether a number is one of theirs.
func (c contact) has(phone string) bool {
	return phone != "" && slices.ContainsFunc(append(strings.Split(c.Also, "\n"), c.Phone), func(p string) bool { return p == phone || sameLine(p, phone) })
}

// fits says whether they are this one.
func (g claim) fits(c contact) match {
	unsaid, ours, address := len(nameWords(g.name)) == 0, c.has(g.phone), g.mail != "" && strings.EqualFold(g.mail, c.Email)
	same := !another(g.name, c.Name) && (g.named || !unsaid && len(nameWords(c.Name)) > 0)
	switch {
	case address:
		return them
	case another(g.name, c.Name), g.stranger && (c.Email != "" || c.Name == "" && !unsaid):
		return nobody
	case ours && g.mail == "" && (same || c.Name == "" || unsaid && !g.firm):
		if !same && c.Name != "" {
			return likely
		}
		return them
	case g.firm, g.stranger, !same, !ours && !g.named && !knownBy(g.name, c.Name):
		return nobody
	case g.phone != "" && c.Phone != "" && !ours, g.mail != "":
		return perhaps
	case g.phone != "" && !ours, !g.named && !full(g.name, c.Name):
		return likely
	}
	return them
}

// why says what it goes by, where that is not plain. For perhaps it is a sentence, else a few words.
func (g claim) why(c contact, m match) words.T {
	known := func(de, en string) words.T {
		return words.T{De: c.Name + " ist schon bekannt, aber " + de + ".", En: c.Name + " is known already, but " + en + "."}
	}
	ours, address := c.has(g.phone), g.mail != "" && strings.EqualFold(g.mail, c.Email)
	switch {
	case address && another(g.name, c.Name):
		return words.T{De: "die Mailadresse gehört zu " + c.Name, En: "the mail address belongs to " + c.Name}
	case m == perhaps && g.phone != "" && !ours && c.Phone != "":
		return known("mit einer anderen Nummer: "+c.Phone, "with another number: "+c.Phone)
	case m == perhaps && c.Email != "":
		return known("mit einer anderen Mailadresse: "+c.Email, "with another mail address: "+c.Email)
	case m == perhaps:
		return known("ohne Mailadresse", "without a mail address")
	case m != likely:
		return words.T{}
	case ours && len(nameWords(g.name)) == 0 && !g.named:
		return words.T{De: "die Nummer gehört zu " + c.Name, En: "the number belongs to " + c.Name}
	case g.phone != "" && !ours:
		return words.T{De: "die Nummer ist neu", En: "the number is new"}
	}
	return words.T{De: "sonst heißt niemand so", En: "nobody else has that name"}
}

const contacts = `SELECT id, name, email, phone, coalesce((SELECT group_concat(phone, char(10)) FROM request WHERE customer=c.id AND phone<>''),'') AS also FROM customer c`

// whoIs finds them among all we know. Where two could be meant it is neither: better a contact too many than one
// person's words in another's.
func (s *Service) whoIs(ctx context.Context, g claim) (contact, match, error) {
	if g.mail != "" {
		if l, err := store.All[contact](ctx, s.DB, contacts+` WHERE email=?`, strings.ToLower(g.mail)); err != nil || len(l) > 0 || g.firm {
			return append(l, contact{})[0], map[bool]match{true: them}[len(l) > 0], err
		}
	}
	all, err := store.All[contact](ctx, s.DB, contacts)
	if err != nil {
		return contact{}, nobody, err
	}
	fit, line := map[match][]contact{}, 0
	for _, c := range all {
		m := g.fits(c)
		if fit[m] = append(fit[m], c); c.has(g.phone) {
			line++
		}
	}
	one := func(l []contact) (contact, match, error) {
		if len(l) > 1 { // Frau Weber is Frau Weber, before she is Sabine Weber
			l = slices.DeleteFunc(slices.Clone(l), func(c contact) bool { return len(nameWords(c.Name)) != len(nameWords(g.name)) })
		}
		// Whoever said no name on a number several people have does not become the next one who says theirs.
		if len(l) != 1 || l[0].Name == "" && len(nameWords(g.name)) > 0 && line > 1 {
			return contact{}, nobody, nil
		}
		return l[0], g.fits(l[0]), nil
	}
	if len(fit[them]) > 0 {
		return one(fit[them])
	}
	return one(append(fit[likely], fit[perhaps]...))
}

// whose goes over whom somebody means before anything is noted under them. known is who is meant, or nobody. same: a
// person has said that it is them, whatever the number, the name or the address says. says is what whoever noted it
// should hear, where it is not plain.
func (s *Service) whose(ctx context.Context, g claim, known Customer, same bool) (_ Customer, says words.T, err error) {
	c, m := contact{ID: known.ID, Name: known.Name, Email: known.Email, Phone: known.Phone}, them
	switch meant := known != (Customer{}); {
	case meant && same:
		if known.ID != 0 && g.mail != "" && !strings.EqualFold(g.mail, known.Email) { // from then on all answers go there
			return known, says, fault.New(409, "another-address", "Die Mailadresse "+g.mail+" hat "+known.Called()+" bei uns noch nicht. | Antworten gingen sonst an die falsche. | Trag sie zuerst ein, dann geht es weiter.",
				known.Called()+" does not have the mail address "+g.mail+" here yet. | Answers would go to the wrong one. | Put it in first, then go on.").Then("changeAddress")
		}
		return known, says, nil
	case meant:
		if known.ID != 0 {
			if c, err = store.One[contact](ctx, s.DB, contacts+` WHERE id=?`, known.ID); err != nil {
				return known, says, err
			}
		}
		g.named, g.firm = true, false
		m = g.fits(c)
	default:
		if c, m, err = s.whoIs(ctx, g); err != nil || c.ID == 0 {
			return known, says, err
		}
		if known, err = s.customer(ctx, c.ID); err != nil {
			return known, says, err
		}
	}
	why := g.why(c, m)
	switch {
	case m >= likely && why.De == "":
		return known, says, nil
	case m >= likely:
		return known, words.T{De: "Steht bei " + known.Called() + ": " + why.De + ".", En: "It stands with " + known.Called() + ": " + why.En + "."}, nil
	case m == nobody:
		why = words.T{De: g.name + " und " + known.Called() + " sind zwei Menschen.", En: g.name + " and " + known.Called() + " are two people."}
	}
	if g.named { // the number or the address may still be somebody's we know
		g.name, g.named, g.firm = orElse(g.name, known.Name), false, true
		if c, m, err = s.whoIs(ctx, g); err != nil {
			return Customer{}, says, err
		} else if m == them {
			known, err = s.customer(ctx, c.ID)
			at := orElse(known.Phone, known.Email)
			return known, words.T{De: why.De + " Deshalb steht es bei " + known.Called() + ", " + at + ".", En: why.En + " So it stands with " + known.Called() + ", " + at + "."}, err
		}
	}
	return Customer{}, words.T{De: why.De + " Deshalb steht es bei einem eigenen Kontakt.", En: why.En + " So it stands with a contact of its own."}, nil
}

// gives fills in what a customer was named by, where that was their number or their address, and says the name they
// were called by, where it was one.
func (w Whom) gives(known Customer, phone, mail *string) (name string) {
	at := strings.TrimSpace(string(w))
	if *phone == "" && sameLine(at, known.Phone) {
		*phone = known.Phone
	} else if *mail == "" && at != "" && strings.EqualFold(at, known.Email) {
		*mail = known.Email
	} else if within(nameWords(at), nameWords(known.Name)) {
		return at
	}
	return ""
}

// Recognized is whom somebody may be.
type Recognized struct {
	Is       string `json:"is" jsonschema:"them, likely, perhaps, or nobody"`
	Why      string `json:"why,omitempty" jsonschema:"what that goes by, where it is not plain"`
	Customer *Known `json:"customer,omitempty"`
}

func (s *Service) recognize(ctx context.Context, in struct {
	Name  string `json:"name,omitempty"`
	Phone string `json:"phone,omitempty"`
	Email string `json:"email,omitempty"`
}) (Recognized, error) {
	g := claim{name: strings.TrimSpace(in.Name), phone: strings.TrimSpace(in.Phone), mail: letter.Address(in.Email).Address}
	c, m, err := s.whoIs(ctx, g)
	if err != nil || m == nobody {
		return Recognized{Is: "nobody"}, err
	}
	x, err := store.One[Known](ctx, s.DB, knownAs+` WHERE c.id=?`, c.ID)
	return Recognized{map[match]string{perhaps: "perhaps", likely: "likely", them: "them"}[m], g.why(c, m).In(who.From(ctx).Lang), &x}, err
}

// another says whether two names are two people's. Frau Weber may be Sabine Weber; Herr Weber is not Frau Weber.
// Where one is missing, nobody can tell.
func another(a, b string) bool {
	x, y := nameWords(a), nameWords(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	if !within(x, y) {
		return true
	}
	h, f := isHerr.MatchString(a), isFrau.MatchString(a)
	return h && isFrau.MatchString(b) || f && isHerr.MatchString(b)
}

// knownBy says whether a name is enough to know somebody by: a first name alone is anybody's.
func knownBy(a, b string) bool {
	x, y := nameWords(a), nameWords(b)
	enough := func(s string, ws []string) bool { return len(ws) > 1 || len(ws) == 1 && byTitle.MatchString(s) }
	return enough(a, x) && enough(b, y) && (x[len(x)-1] == y[len(y)-1] || len(x) == len(y))
}

// full: the whole name, as we have it.
func full(a, b string) bool { return knownBy(a, b) && len(nameWords(a)) == len(nameWords(b)) }

// nameWords are the words of a name, however people write them, without Herr, Frau and Dr.
func nameWords(s string) []string {
	ws := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' })
	for i := range ws {
		ws[i] = table.Fold(ws[i])
	}
	return slices.DeleteFunc(ws, func(w string) bool {
		return w == "" || polite[w] || w == "hr" || w == "fr" || w == "mr" || w == "ms" || w == "dr" || w == "prof"
	})
}

var (
	isHerr = regexp.MustCompile(`^\s*(?i:herrn?|hr|mr)\.?\s`)
	isFrau = regexp.MustCompile(`^\s*(?i:frau|fr|mrs|ms|miss)\.?\s`)
)

// sameLine: two ways to write one number, with or without the country.
func sameLine(a, b string) bool {
	bare := func(s string) string {
		d := strings.TrimLeft(strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, s), "0")
		if s = strings.TrimSpace(s); strings.HasPrefix(s, "+") || strings.HasPrefix(s, "00") {
			d = strings.TrimLeft(strings.TrimPrefix(d, "49"), "0")
		}
		return d
	}
	x := bare(a)
	return len(x) > 5 && x == bare(b)
}
