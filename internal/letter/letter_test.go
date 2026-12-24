package letter

import (
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-kit/mail"
)

func TestSort(t *testing.T) {
	ours := []string{"contact@wolle.example"}
	m := func(from, subject string, kv ...string) mail.Mail {
		x := mail.Mail{From: mail.Who{Address: from}, Subject: subject, Header: map[string][]string{}}
		for i := 0; i < len(kv); i += 2 {
			x.Header[kv[i]] = []string{kv[i+1]}
		}
		return x
	}
	for _, c := range []struct {
		name    string
		m       mail.Mail
		answers bool
		want    Kind
	}{
		{"a question", m("lena@example.com", "Wolle"), false, Request},
		{"ours", m("Contact@wolle.example", ""), false, Own},
		{"our website's form", m("contact@wolle.example", "", "reply-to", "Lena <lena@example.com>"), false, Request},
		{"a form service, marked as sent by a machine", m("no-reply@forms.example", "", "reply-to", "lena@example.com", "auto-submitted", "auto-generated", "list-unsubscribe", "<x>"), false, Request},
		{"delivery failed", m("MAILER-DAEMON@mx.example", ""), false, Bounce},
		{"delivery report", m("postmaster@mx.example", "", "content-type", `multipart/report; report-type=delivery-status; boundary="x"`), false, Bounce},
		{"away", m("lena@example.com", "", "auto-submitted", "auto-replied; owner=x"), true, AutoReply},
		{"away, Outlook", m("lena@example.com", "Automatische Antwort: Wolle", "auto-submitted", "auto-generated"), true, AutoReply},
		{"a person says no machine", m("lena@example.com", "", "auto-submitted", "no"), false, Request},
		{"a newsletter", m("news@shop.example", "", "list-unsubscribe", "<https://x>"), false, Newsletter},
		{"an answer through a list program", m("lena@example.com", "", "list-id", "<x>"), true, Request},
		{"an order by a machine is theirs to read", m("orders@shop.example", "", "auto-submitted", "auto-generated"), false, Request},
	} {
		if got := Sort(c.m, ours, c.answers); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if a := Customer(m("wordpress@wolle.example", "", "reply-to", `"Lena Wolf" <Lena@example.com>`), ours); a.Address != "lena@example.com" || a.Name != "Lena Wolf" {
		t.Errorf("the customer of a form: %v", a)
	}
	if a := Customer(m("Tom@example.com", "", "reply-to", "elsewhere@example.com"), ours); a.Address != "tom@example.com" {
		t.Errorf("a person's own mail: %v", a)
	}
}

func TestBelongs(t *testing.T) {
	if got := Answers(mail.Mail{InReplyTo: []string{"c@x"}, References: []string{"a@x", "b@x", "c@x"}}); !slices.Equal(got, []string{"c@x", "b@x", "a@x"}) {
		t.Error(got)
	}
	if got := Numbers("AW: Reißverschluss [#1042] und #7"); !slices.Equal(got, []int64{1042}) {
		t.Error(got)
	}
	for in, want := range map[string]string{
		"AW: Re: [EXTERN] WG: Wolle  zum 3. [#12]": "Wolle zum 3.",
		"Re[2]: Wolle":      "Wolle",
		"Rezept für Brot":   "Rezept für Brot",
		"Referenz: 12":      "Referenz: 12",
		"RE: ":              "",
		"Antwort auf Brief": "Antwort auf Brief",
	} {
		if got := Subject(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := WithNumber("AW: Wolle [#9]", 9); got != "Re: Wolle [#9]" {
		t.Error(got)
	}
	for in, want := range map[string]string{"Lena <Lena@X.de>": "lena@x.de", "lena@x.de": "lena@x.de", "lena": "", "": "", "a b@x": ""} {
		if got := Address(in).Address; got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestBetween(t *testing.T) {
	for quote, want := range map[string]string{
		"Am 3.12. schrieb Radwerk <a@b.example>:\n> Welche Größe hat der Rahmen?\n\n56 cm\n\n> Und wann passt es?\n\nFreitag,\nam liebsten früh.\n\n> Viele Grüße": "56 cm\n\nFreitag,\nam liebsten früh.",
		"Am 3.12. schrieb Radwerk <a@b.example>:\n> Eine lange Zeile, die das Programm\numbricht\n> und weiter geht es.":                                           "",
		"On 3 Dec, Shop wrote:\n> Hello\n>\n> Regards\n\nSent from my phone\nSome Company Ltd":                                                                     "",
		"Von: Radwerk\nGesendet: Montag\nAn: Mia\n\nHallo Mia,\n\nwelche Größe hat der Rahmen?":                                                                    "",
		"> > ältere Frage\n>\n> On 1 Dec, Mia wrote:\n\nAm 2.12. schrieb Mia:\n\n> noch eine\n\nJa, gern.":                                                         "Ja, gern.",
	} {
		if got := Between(quote); got != want {
			t.Errorf("%q:\n got %q\nwant %q", quote, got, want)
		}
	}
}
