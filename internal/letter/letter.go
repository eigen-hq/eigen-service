// Package letter reads a mail the way someone at the front desk does: is it a request at all, who
// wants the answer, and which request does it belong to. Rules only, no model. What they set aside
// can be brought back, and in doubt a mail is a request: a lost customer is worse than a newsletter
// someone looks at.
package letter

import (
	"mime"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/mail"
)

// Kind is what a mail is.
type Kind string

const (
	Request    Kind = "request"
	Own        Kind = "own"        // one of our own addresses wrote it
	Bounce     Kind = "bounce"     // our answer did not arrive
	AutoReply  Kind = "autoreply"  // out of office and the like
	Newsletter Kind = "newsletter" // sent to many
)

// Sort says what a mail is. ours are the addresses customers write to; answers says whether it
// answers something we wrote (a newsletter never does).
func Sort(m mail.Mail, ours []string, answers bool) Kind {
	from := strings.ToLower(m.From.Address)
	local, _, _ := strings.Cut(from, "@")
	auto, _, _ := strings.Cut(strings.ToLower(head(m, "auto-submitted")), ";")
	auto = strings.TrimSpace(auto)
	kind := strings.ToLower(head(m, "content-type"))
	switch {
	case strings.HasPrefix(kind, "multipart/report") && strings.Contains(kind, "delivery-status"), local == "mailer-daemon":
		return Bounce
	case has(ours, from) && !speaksForSomeone(m, ours):
		return Own
	case auto == "auto-replied", head(m, "x-autoreply") != "", head(m, "x-autorespond") != "", head(m, "x-autoresponder") != "",
		strings.EqualFold(head(m, "precedence"), "auto_reply"),
		auto != "" && auto != "no" && away.MatchString(m.Subject), // Outlook marks its own as "auto-generated"
		head(m, "x-auto-response-suppress") != "" && away.MatchString(m.Subject):
		return AutoReply
	case answers:
		return Request
	// A website's form is sent by a machine for a person: who wants the answer stands in Reply-To.
	case speaksForSomeone(m, ours):
		return Request
	case head(m, "list-unsubscribe") != "", head(m, "list-id") != "", bulk.MatchString(head(m, "precedence")):
		return Newsletter
	}
	return Request
}

var (
	bulk    = regexp.MustCompile(`(?i)^\s*(bulk|list|junk)\s*$`)
	away    = regexp.MustCompile(`(?i)^\s*(auto(matic|matische)?[ -]?(reply|antwort)|automatische antwort|abwesenheit|abwesend|out of (the )?office|nicht im büro|réponse automatique|respuesta automática)`)
	machine = regexp.MustCompile(`(?i)^(no-?reply|do-?not-?reply|wordpress|form(s|ular|submission)?|kontaktformular|contact-?form|www-data|website|web|mailer|notifications?)([-+._].*)?$`)
)

// Customer is who wants the answer.
func Customer(m mail.Mail, ours []string) mail.Who {
	if speaksForSomeone(m, ours) {
		return replyTo(m)
	}
	return mail.Who{Name: m.From.Name, Address: strings.ToLower(m.From.Address)}
}

// speaksForSomeone: a machine or one of our own addresses sent it, and Reply-To names a person.
func speaksForSomeone(m mail.Mail, ours []string) bool {
	reply, from := replyTo(m).Address, strings.ToLower(m.From.Address)
	if reply == "" || reply == from || has(ours, reply) {
		return false
	}
	local, _, _ := strings.Cut(from, "@")
	return has(ours, from) || machine.MatchString(local)
}

// Doubtful: a machine wrote it for nobody, so an answer would go to a machine (RFC 3834), or our own mail
// server says that the sender is not who it says. A person looks before anything leaves for that address.
func Doubtful(m mail.Mail, ours []string) bool {
	auto, _, _ := strings.Cut(strings.ToLower(head(m, "auto-submitted")), ";")
	if auto = strings.TrimSpace(auto); (auto != "" && auto != "no" || head(m, "return-path") == "<>") && !speaksForSomeone(m, ours) {
		return true
	}
	return forged.MatchString(head(m, "authentication-results")) // the first one: our server's, what stands below anyone can write
}

var forged = regexp.MustCompile(`(?i)\bdmarc\s*=\s*(fail|permerror)\b`)

func replyTo(m mail.Mail) mail.Who {
	h := head(m, "reply-to")
	if d, err := new(mime.WordDecoder).DecodeHeader(h); err == nil {
		h = d
	}
	return Address(h)
}

var angled = regexp.MustCompile(`^\s*"?([^"<]*?)"?\s*<([^<>\s]+@[^<>\s]+)>`)

// Address reads "Lena Wolf <lena@example.com>"; empty when there is none.
func Address(s string) mail.Who {
	if m := angled.FindStringSubmatch(s); m != nil {
		return mail.Who{Name: strings.TrimSpace(m[1]), Address: strings.ToLower(m[2])}
	}
	s, _, _ = strings.Cut(strings.TrimSpace(s), ",")
	if i := strings.IndexByte(s, '@'); i < 1 || i == len(s)-1 || strings.ContainsAny(s, " <>\t\n") {
		return mail.Who{}
	}
	return mail.Who{Address: strings.ToLower(s)}
}

func head(m mail.Mail, name string) string {
	if v := m.Header[name]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

// Answers are the mails this one refers to, the nearest first.
func Answers(m mail.Mail) []string {
	var out []string
	for _, l := range [][]string{m.InReplyTo, m.References} {
		for i := len(l) - 1; i >= 0; i-- {
			if !has(out, l[i]) {
				out = append(out, l[i])
			}
		}
	}
	return out
}

// Numbers are the requests a subject names, as our answers write them: "[#1042]".
func Numbers(subject string) []int64 {
	var out []int64
	for _, m := range number.FindAllStringSubmatch(subject, -1) {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}

var number = regexp.MustCompile(`\[#(\d{1,9})\]`)

// WithNumber is the subject of an answer: "Re: The zip is broken [#1042]".
func WithNumber(subject string, n int64) string {
	mark := "[#" + strconv.FormatInt(n, 10) + "]"
	if s := Subject(subject); s != "" {
		return "Re: " + s + " " + mark
	}
	return mark
}

// Begins is the subject of a mail nobody asked for.
func Begins(subject string, n int64) string {
	return strings.TrimPrefix(WithNumber(subject, n), "Re: ")
}

// Subject is a subject without what mail programs and we put around it.
func Subject(s string) string {
	s = number.ReplaceAllString(s, "")
	for {
		t := prefix.ReplaceAllString(strings.TrimSpace(s), "")
		if t == s {
			return strings.Join(strings.Fields(t), " ")
		}
		s = t
	}
}

var prefix = regexp.MustCompile(`(?i)^\s*((re|aw|antw|antwort|wg|fwd?|fw|tr|sv|vs|rif|ref|odp)(\s*\[\d+\]|\s*\(\d+\))?\s*:|\[(extern|external|ext)\])\s*`)

func has(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}
