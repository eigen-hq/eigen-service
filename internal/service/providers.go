package service

import (
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Where the servers of a mailbox are not found by themselves, people know who they pay for it, and nobody knows
// what IMAP is (S-97). So this asks for the provider, and here is what each one says its servers are called. The
// names are display data; the one thing that follows from them is where to knock.

// Provider is somebody small companies have their mail with.
type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Asks string `json:"asks,omitempty" jsonschema:"what else it takes there: connectBox takes it as account"`
	Hint string `json:"hint,omitempty" jsonschema:"what has to be done there first"`
}

type provider struct {
	id, name  string
	imap, out string // {} is what asks asks for
	asks      words.T
	hint      words.T
}

// providers in the order they are offered. All encrypt from the first byte, 993 to read and 465 to send, and sign
// in with the address. Read there on 2026-12-25:
//
//	IONOS        ionos.de/hilfe/e-mail/allgemeine-themen/serverinformationen-fuer-imap-pop3-und-smtp
//	STRATO       strato.de/faq/mail/e-mailserver-adressen-ports-ssl-tls
//	ALL-INKL     all-inkl.com/en/support/tutorials/kas/email (How to create an email account)
//	Hetzner      docs.hetzner.com/de/konsoleh/account-management/email/setting-up-an-email-account
//	Host Europe  hosteurope.de/faq/e-mail/mailprogramme/neues-outlook
//	mittwald     mittwald.de/faq/e-mail/webmailer/verschluesselten-mail-server-verwenden
//	Telekom      homepagecenter.telekom.de/hilfe/uebersicht-der-server
//	GMX, WEB.DE  hilfe.gmx.net/pop-imap/einschalten.html, hilfe.web.de/email/einstellungen/pop3-imap-einschalten.html
//	the servers of GMX, WEB.DE, mailbox.org and Google: teltarif.de/email-adresse
var providers = []provider{
	{id: "ionos", name: "IONOS", imap: "imap.ionos.de", out: "smtp.ionos.de"},
	{id: "strato", name: "STRATO", imap: "imap.strato.de", out: "smtp.strato.de"},
	{id: "all-inkl", name: "ALL-INKL", imap: "{}.kasserver.com", out: "{}.kasserver.com",
		asks: words.T{De: "Euer Login dort, zum Beispiel w0123456", En: "Your login there, such as w0123456"}},
	{id: "hetzner", name: "Hetzner", imap: "mail.your-server.de", out: "mail.your-server.de"},
	{id: "host-europe", name: "Host Europe", imap: "wp{}.mail.server-he.de", out: "wp{}.mailout.server-he.de",
		asks: words.T{De: "Eure Vertragsnummer dort, zum Beispiel 1234567", En: "Your contract number there, such as 1234567"}},
	{id: "mittwald", name: "mittwald", imap: "mail.agenturserver.de", out: "mail.agenturserver.de"},
	{id: "telekom", name: "Telekom", imap: "secureimap.t-online.de", out: "securesmtp.t-online.de",
		hint: words.T{De: "Die Telekom hat dafür ein eigenes Passwort, das „Passwort für E-Mail-Programme“. Du legst es dort im Kundencenter an.", En: "Telekom has a password of its own for this, called \"Passwort für E-Mail-Programme\". You make it in their customer center."}},
	{id: "gmx", name: "GMX", imap: "imap.gmx.net", out: "mail.gmx.net", hint: letIn("GMX")},
	{id: "web-de", name: "WEB.DE", imap: "imap.web.de", out: "smtp.web.de", hint: letIn("WEB.DE")},
	{id: "mailbox-org", name: "mailbox.org", imap: "imap.mailbox.org", out: "smtp.mailbox.org"},
	{id: "google", name: "Google", imap: "imap.gmail.com", out: "smtp.gmail.com",
		hint: words.T{De: "Google will dafür ein App-Passwort. Du legst es dort im Google-Konto unter Sicherheit an.", En: "Google wants an app password for this. You make it in the Google account under Security."}},
	{id: "microsoft", name: "Microsoft 365",
		hint: words.T{De: "Mit Adresse und Passwort komme ich dort nicht hinein, das lässt Microsoft nicht mehr zu. Eure Zelle kann die Postfächer zu sich holen, mit allen Mails: in der Console unter „Bring deine Firma hierher“. Danach verbindest du sie hier mit einem Klick.",
			En: "An address and its password do not get me in there, Microsoft no longer allows it. Your cell can bring the mailboxes over, with all their mail: in the console under \"Bring your company here\". After that you connect them here with one click."}},
}

func letIn(name string) words.T {
	return words.T{De: name + " lässt mich erst hinein, wenn du es dort erlaubst: E-Mail-Einstellungen, dann POP3/IMAP, dann den Regler einschalten.",
		En: name + " lets me in only once you allow it there: mail settings (E-Mail-Einstellungen), then POP3/IMAP, then turn on the switch."}
}

func (s *Service) providerOps() {
	op.Add(s.R, op.Op{Name: "listProviders", Kind: op.Read, Rare: true, Title: words.T{De: "Mailanbieter angesehen", En: "Looked at the mail providers"},
		About: "Mail providers whose servers are known here, for when connecting a mailbox does not find them by itself: connectBox takes one as provider. Any other one works with its servers."},
		func(ctx context.Context, _ app.None) (out struct {
			Providers []Provider `json:"providers"`
		}, _ error) {
			lang := who.From(ctx).Lang
			for _, p := range providers {
				out.Providers = append(out.Providers, Provider{p.id, p.name, p.asks.In(lang), p.hint.In(lang)})
			}
			return out, nil
		})
}

// serversOf is where the mailboxes of a provider are.
func serversOf(id, account string) (in, out mail.Server, err error) {
	i := slices.IndexFunc(providers, func(p provider) bool { return p.id == id })
	if i < 0 {
		return in, out, fault.Bad("Diesen Anbieter kenne ich nicht. | | Nimm einen aus der Liste, oder gib die Server an.", "I do not know this provider. | | Take one from the list, or give me the servers.").Then("listProviders")
	}
	p := providers[i]
	if p.imap == "" {
		return in, out, fault.New(409, "mailbox-no-passwords",
			"In Postfächer bei Microsoft komme ich mit einem Passwort nicht hinein. | Microsoft lässt andere Programme mit Passwort nicht mehr zu, auch nicht mit einem App-Passwort. | Hol die Postfächer zuerst in eure Zelle, in der Console unter „Bring deine Firma hierher“.",
			"A password does not get me into mailboxes at Microsoft. | Microsoft no longer lets other programs in with a password, an app password included. | Bring the mailboxes into your cell first, in the console under \"Bring your company here\".")
	}
	if p.asks.De != "" {
		account = strings.ToLower(strings.TrimSpace(account))
		if p.id == "host-europe" {
			account = strings.TrimPrefix(account, "wp")
		}
		if account == "" || strings.Trim(account, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return in, out, fault.Bad("Eine Angabe zu "+p.name+" fehlt noch. | Jeder Kunde hat dort einen eigenen Server, und ohne sie weiß ich nicht, welcher eurer ist. | "+p.asks.De+". Es steht im Kundenbereich dort.",
				"One thing about "+p.name+" is still missing. | Every customer has a server of their own there, and without it I do not know which one is yours. | "+p.asks.En+". It stands in the customer area there.")
		}
	}
	at := func(host string, port int) mail.Server {
		return mail.Server{Host: strings.Replace(host, "{}", account, 1), Port: port, TLS: "tls"}
	}
	return at(p.imap, 993), at(p.out, 465), nil
}
