package letter

import (
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-kit/mail"
)

// Most websites send what somebody writes into their form as a mail. Good ones name that person in Reply-To. The others
// write from an address of the website itself, and who asks stands only in the text: an answer to the sender would go
// to our own website, and nobody would ever read it.

// form is what somebody filled in.
type form struct {
	who   mail.Who
	phone string
}

var (
	// site is how websites call the address they send from, beside those of any machine.
	site = regexp.MustCompile(`(?i)^(typo3|joomla|drupal|contao|www(-?run)?|web(seite|master|server|form\w*)|(kontakt|contact)(form\w*)?|anfragen?|enquir\w*|inquir\w*|server|apache|cgi\w*)([-+._].*)?$`)
	// field is one of them and what stands in it, with a colon or in the row of a table.
	field  = regexp.MustCompile(`(?im)^[ \t>*•-]*(?:(?:ihre?|deine?|your)[ \t]+)?(?:(vorname|first name)|(nachname|last name|surname|(?:vollständiger |full )?name|absender|sender|von|from)|(e-?mail(?:-?adresse|[ \t]?address)?)|((?:telefon|handy|mobil|rückruf)(?:nummer)?|tel\.?|phone(?:[ \t]?number)?|mobile)|(nachricht(?:entext)?|message(?:[ \t]?body)?|mitteilung|anliegen|kommentar|comments?|frage|anfrage|question|enquiry|inquiry))(?:[ \t]*\*{0,2}:\*{0,2}|\*|[ \t]|$)[ \t]*(.*)$`)
	inText = regexp.MustCompile(`[^\s<>()\[\]",;:]+@[^\s<>()\[\]",;:]+\.[^\s<>()\[\]",;:]+`)
)

// OfSite: our own website wrote it, not a person of ours. What it tells us of itself (an update, a backup) nobody asks for.
func OfSite(m mail.Mail, ours []string) bool {
	local, domain, _ := strings.Cut(strings.ToLower(m.From.Address), "@")
	return (machine.MatchString(local) || site.MatchString(local)) && !has(providers, domain) && !has(ours, m.From.Address) &&
		ofDomain(ours, domain)
}

func ofDomain(ours []string, domain string) bool {
	for _, o := range ours {
		if _, d, _ := strings.Cut(strings.ToLower(o), "@"); d == domain {
			return true
		}
	}
	return false
}

// filled reads who filled in a form that came as a mail.
func filled(m mail.Mail, ours []string) (form, bool) {
	if speaksForSomeone(m, ours) {
		f := form{who: replyTo(m)}
		if in, _ := fields(m.Text, ours); in.who.Address == "" || strings.EqualFold(in.who.Address, f.who.Address) {
			if f.phone = in.phone; f.who.Name == "" {
				f.who.Name = in.who.Name
			}
		}
		return f, true
	}
	if !has(ours, m.From.Address) && !OfSite(m, ours) || len(m.InReplyTo) > 0 || head(m, "list-id")+head(m, "list-unsubscribe") != "" {
		return form{}, false
	}
	f, asks := fields(m.Text, ours)
	return f, asks && (f.who.Address != "" || f.phone != "")
}

// fields finds them in a text. asks: there is one for what they want to say, and something stands in it.
func fields(text string, ours []string) (f form, asks bool) {
	var first, last string
	for _, at := range field.FindAllStringSubmatchIndex(text, 40) {
		in := strings.Trim(text[at[12]:at[13]], " \t*")
		if in == "" { // below its name
			in, _, _ = strings.Cut(strings.TrimLeft(text[at[1]:], " \t\r\n"), "\n")
			in = strings.TrimSpace(in)
		}
		address := strings.ToLower(strings.TrimRight(inText.FindString(in), "."))
		if has(ours, address) {
			address = ""
		}
		is := func(n int) bool { return at[2*n] >= 0 }
		switch {
		case is(1) && first == "":
			first = in
		case is(2):
			if last == "" {
				last = strings.Trim(inText.ReplaceAllString(in, ""), " <>()[],;*")
			}
			if f.who.Address == "" {
				f.who.Address = address
			}
		case is(3) && address != "":
			f.who.Address = address
		case is(4) && f.phone == "" && strings.ContainsAny(in, "0123456789"):
			f.phone = Phone(in)
		case is(5):
			asks = asks || in != ""
		}
	}
	if f.who.Name = strings.TrimSpace(first + " " + last); len(f.who.Name) > 80 {
		f.who.Name = "" // a sentence
	}
	return f, asks
}

// Left is the telephone number somebody left in such a form.
func Left(m mail.Mail, ours []string) string { f, _ := filled(m, ours); return f.phone }
