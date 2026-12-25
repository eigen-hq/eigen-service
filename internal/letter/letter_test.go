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

func TestMeant(t *testing.T) {
	for in, want := range map[string]string{
		"lena@gmial.com": "lena@gmail.com", "lena@gmail.con": "lena@gmail.com", "lena@gmail.co": "lena@gmail.com", "lena@hotmal.de": "lena@hotmail.de", "Lena@t-onlin.de": "lena@t-online.de", "lena@webb.de": "lena@web.de?",
		"lena@gmail": "lena@gmail.com", "kowalski@web": "kowalski@web.de", "heinz@gmx.d": "heinz@gmx.de", "lena@gmail.": "lena@gmail.com", "lena@radwerk": "",
		"lena@gmail.com": "", "lena@radwerk.example": "", "lena@kunde.de": "", "lena": "",
	} {
		got, sure := Meant(in)
		if got != "" && !sure {
			got += "?"
		}
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := Addresses("Schreibt bitte an Lena@Kunde.de, nicht an lena@kunde.de. Oder mailto:a.b@x.example."); len(got) != 2 || got[0] != "lena@kunde.de" || got[1] != "a.b@x.example" {
		t.Error(got)
	}
}

func TestEndsAndPhone(t *testing.T) {
	for d, want := range map[string]bool{"gmail.com": true, "kunde.example": true, "münchen.de": true, "x.xn--p1ai": true, "gmail": false, "gmx.d": false, "a..de": false, "kunde.x1": false, "": false} {
		if Ends(d) != want {
			t.Errorf("%q ends: %v", d, !want)
		}
	}
	for in, want := range map[string]string{" 0341  12 34 56 ": "0341 12 34 56", "+49 (0)171/555-01-23": "+49 (0)171/555-01-23", "lena@kunde.de": "", "12": "", "Tom 0171 5550123": ""} {
		if got := Phone(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
