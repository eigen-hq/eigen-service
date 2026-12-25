package letter

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/mail"
)

// Who asks through the form of a website, as the usual ones send it (S-100).
func TestForms(t *testing.T) {
	ours := []string{"hallo@morgenrot.example"}
	const mara = "Mara Lindholm <mara@tanzwerk.example>"
	for name, x := range map[string]struct {
		raw, who, phone string
		kind            Kind
		form, doubtful  bool
	}{
		"Contact Form 7":                    {"From: Morgenrot <wordpress@morgenrot.example>\nReply-To: mara@tanzwerk.example\nSubject: Kaffee\n\nVon: Mara Lindholm mara@tanzwerk.example\nBetreff: Kaffee\n\nNachrichtentext:\nWas kostet das?", mara, "", Request, true, false},
		"a table, nobody named to answer":   {"From: Website <web@morgenrot.example>\nSubject: Neue Nachricht\nContent-Type: text/html; charset=utf-8\n\n<table><tr><td>Vorname</td><td>Mara</td></tr><tr><td>Nachname</td><td>Lindholm</td></tr><tr><td>E-Mail</td><td><a href=\"mailto:mara@tanzwerk.example\">mara@tanzwerk.example</a></td></tr><tr><td>Nachricht</td><td>Was kostet das?</td></tr></table>", mara, "", Request, true, false},
		"a service":                         {"From: Forms <no-reply@forms.example>\nReply-To: Mara Lindholm <mara@tanzwerk.example>\nAuto-Submitted: auto-generated\nSubject: Kontaktanfrage\n\n*Name:* Mara Lindholm\n*E-Mail:* mara@tanzwerk.example\n*Telefon:* 040 1234567\n*Nachricht:* Was kostet das?", mara, "040 1234567", Request, true, false},
		"from our own address":              {"From: Morgenrot <hallo@morgenrot.example>\nSubject: Kontaktformular\n\nIhr Name:\nMara Lindholm\n\nIhre E-Mail-Adresse:\nmara@tanzwerk.example\n\nIhre Nachricht:\nWas kostet das?", mara, "", Request, true, false},
		"only a number":                     {"From: Website <www-data@morgenrot.example>\nSubject: Rückruf\n\nName: Mara Lindholm\nTelefon: 040 1234567\nNachricht: Bitte um Rückruf", "Mara Lindholm <>", "040 1234567", Request, true, false},
		"of the website itself":             {"From: WordPress <wordpress@morgenrot.example>\nSubject: Update\n\nDeine Website wurde auf WordPress 6.9 aktualisiert.", "WordPress <wordpress@morgenrot.example>", "", Request, false, true},
		"a colleague to all of us":          {"From: Ida <hallo@morgenrot.example>\nSubject: Zur Info\n\nFrage an alle: Wer hat den Schlüssel?", "Ida <hallo@morgenrot.example>", "", Own, false, false},
		"a customer who writes like a form": {"From: Lena Vogt <lena@posteo.example>\nSubject: Frage\n\nName: Mara Lindholm\nE-Mail: mara@tanzwerk.example\nNachricht: Was kostet das?", "Lena Vogt <lena@posteo.example>", "", Request, false, false},
	} {
		m, err := mail.Parse([]byte(strings.ReplaceAll("To: hallo@morgenrot.example\nMessage-ID: <1@x.example>\n"+x.raw, "\n", "\r\n")))
		if err != nil {
			t.Fatal(err)
		}
		who := Customer(m, ours)
		if got := who.Name + " <" + who.Address + ">"; got != x.who || Left(m, ours) != x.phone || Sort(m, ours, false) != x.kind || Form(m, ours) != x.form || Doubtful(m, ours) != x.doubtful {
			t.Errorf("%s: %s %q %s form %v doubtful %v", name, got, Left(m, ours), Sort(m, ours, false), Form(m, ours), Doubtful(m, ours))
		}
	}
}
