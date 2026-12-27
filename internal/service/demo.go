package service

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

//go:embed demofiles/bremse.jpg
var demoPhoto []byte

//go:embed demofiles/rahmennummer.pdf
var demoPaper []byte

// The example is a bicycle shop with a workshop and an online shop. Everything in it is made up.

var demoPeople = []who.Person{
	{Sub: "jana", Name: "Jana Lindner", Username: "jana", Email: "jana@radwerk.example", Admin: true},
	{Sub: "tom", Name: "Tom Brandt", Username: "tom", Email: "tom@radwerk.example"},
}

type demoTopic struct {
	title, covers, tell, how string
	alone, released          bool
	perWeek                  int
	key                      string // words that lead here
	asks                     []string
	answer                   string
}

var demoTopics = []demoTopic{
	{"Versand", "Was der Versand kostet, wie lange er dauert, wohin wir liefern, wo ein Paket ist",
		"Der Versand kostet 4,90 €, ab 80 € Bestellwert ist er innerhalb Deutschlands kostenlos. Pakete kommen in 2 bis 4 Werktagen, Fahrräder in 5 bis 8 Werktagen mit der Spedition. Wir liefern nach Deutschland und Österreich, nach Österreich kostet der Versand immer 9,90 €. Wo ein Paket gerade ist, zeigt der Link in der Versandmail.",
		"Ist ein Paket nach 6 Werktagen nicht da, stellt Tom eine Nachforschung bei der Post.", true, true, 14, "versand|liefer|paket|sendung|päckchen|österreich|schweiz",
		[]string{"Ab welchem Betrag ist der Versand kostenlos?", "Liefert ihr auch nach Österreich, und was kostet das?", "Wie lange dauert es, bis ein Paket da ist?", "Wie lange braucht ein Fahrrad, wenn ich es liefern lasse?", "Wo sehe ich, wo mein Paket gerade ist?"},
		"ab 80 € Bestellwert ist der Versand innerhalb Deutschlands kostenlos, darunter kostet er 4,90 €. Ein Paket ist in 2 bis 4 Werktagen da, ein Fahrrad in 5 bis 8. Wo es gerade ist, siehst du über den Link in der Versandmail."},
	{"Öffnungszeiten", "Wann der Laden und die Werkstatt offen haben, wo wir sind, wo man parkt",
		"Der Laden in der Kanalstraße 12 in Leipzig hat Dienstag bis Freitag von 10 bis 18:30 Uhr offen, Samstag von 10 bis 15 Uhr. Sonntag und Montag ist zu. Parken kann man im Hof hinter dem Haus.",
		"", true, true, 11, "geöffnet|offen|öffnungszeit|samstag|sonntag|montag|adresse|parken|wo seid",
		[]string{"Habt ihr samstags offen?", "Wann habt ihr unter der Woche auf?", "Kann man bei euch parken?", "Habt ihr am Montag geöffnet?"},
		"Dienstag bis Freitag sind wir von 10 bis 18:30 Uhr da, Samstag von 10 bis 15 Uhr. Du findest uns in der Kanalstraße 12, parken kannst du im Hof hinter dem Haus."},
	{"Werkstatt", "Durchsicht, Reparatur, Termine und was sie kosten",
		"Eine Durchsicht kostet 69 €, beim E-Bike 89 €. Einen Termin gibt es meist innerhalb von 10 Tagen, zu buchen unter radwerk.example/werkstatt oder am Telefon unter 030 23125 014. Das Rad kann am Abend vorher gebracht werden. Reparaturen unter 50 € machen wir ohne Rückfrage, sonst rufen wir vorher an.",
		"Freitags keine E-Bikes annehmen, Tom hat dann frei.", false, true, 6, "werkstatt|durchsicht|inspektion|reparatur|reparier|wartung|termin",
		[]string{"Was kostet bei euch eine Durchsicht für ein E-Bike?", "Wie schnell bekomme ich einen Termin in der Werkstatt?", "Kann ich mein Rad schon am Abend vorher bringen?", "Was kostet eine Inspektion?"},
		"eine Durchsicht kostet 69 €, beim E-Bike 89 €. Termine gibt es meist innerhalb von 10 Tagen, du buchst sie unter radwerk.example/werkstatt. Dein Rad kannst du gern am Abend vorher bringen."},
	{"Rückgabe", "Zurückgeben, umtauschen, Geld zurück",
		"Was nicht gefahren wurde, nehmen wir 30 Tage lang zurück. Das Etikett für die Rücksendung schicken wir per Mail, sie ist kostenlos. Das Geld ist spätestens 14 Tage nach dem Eingang wieder da.",
		"Gefahrene Räder nur nach Absprache mit Jana.", false, true, 4, "zurückgeb|rückgabe|umtausch|rücksend|zurückschick|retoure|passt nicht",
		[]string{"Der Helm passt mir nicht, kann ich ihn umtauschen?", "Wie lange kann ich etwas zurückgeben?", "Wie schicke ich die Schuhe zurück?"},
		"klar, was nicht gefahren wurde, nehmen wir 30 Tage lang zurück. Das Etikett für die Rücksendung bekommst du gleich per Mail, und dein Geld ist spätestens 14 Tage nach dem Eingang wieder da."},
	{"Ersatzteile", "Welches Teil passt, ob es da ist, was es kostet",
		"Welches Teil passt, finden wir über die Rahmennummer heraus. Sie steht unter dem Tretlager. An unsere Stadträder (die Nummer beginnt mit WR-2) passen die Beläge für Felgenbremsen. Bremsbeläge kosten 14,90 € pro Paar, ein Schlauch 7,90 €, eine Kette ab 24,90 €. Was nicht da ist, bestellen wir in 3 bis 5 Werktagen.",
		"Bestand im Lagerbuch nachsehen, die Website hängt einen Tag hinterher. Was wir nicht führen, fragen wir beim Großhandel an: teile@berg-grosshandel.example.", false, true, 5, "ersatzteil|bremsbel|schlauch|kette|rahmennummer|ladegerät|passt das|sattel",
		[]string{"Welche Bremsbeläge brauche ich für mein Stadtrad?", "Habt ihr Schläuche für 28 Zoll da?", "Was kostet eine neue Kette?", "Wo finde ich die Rahmennummer?"},
		"schick mir gern deine Rahmennummer, sie steht unter dem Tretlager, dann suche ich das passende Teil heraus. Bremsbeläge kosten 14,90 € pro Paar, eine Kette ab 24,90 €."},
	{"Probefahrt", "Räder vor dem Kauf fahren, Termine, was man mitbringt",
		"Eine Probefahrt ist kostenlos und dauert bis zu 45 Minuten. Bitte einen Ausweis mitbringen. Für E-Bikes am besten einen Termin ausmachen, dann steht das Rad geladen bereit.",
		"", false, false, 3, "probefahr|probe fahr|testen|ausprobier",
		[]string{"Kann ich das Lastenrad einmal Probe fahren?", "Brauche ich für eine Probefahrt einen Termin?"},
		"eine Probefahrt ist kostenlos und dauert bis zu 45 Minuten. Bring bitte einen Ausweis mit. Sag mir gern, wann es dir passt, dann steht das Rad geladen bereit."},
	{"Dienstrad", "Leasing über den Arbeitgeber, welche Anbieter, wie es abläuft",
		"Diensträder gibt es bei uns über alle großen Anbieter. Der Arbeitgeber muss einen Rahmenvertrag haben. Das Angebot stellen wir an einem Tag aus.",
		"Angebote schreibt Jana.", false, false, 2, "dienstrad|leasing|arbeitgeber",
		[]string{"Kann ich bei euch ein Dienstrad leasen?", "Was braucht mein Arbeitgeber für ein Dienstrad?"},
		"ja, das geht bei uns über alle großen Anbieter. Dein Arbeitgeber braucht dafür einen Rahmenvertrag. Such dir einfach ein Rad aus, das Angebot stellen wir an einem Tag aus."},
	{"Bezahlen im Shop", "Womit man online bezahlt und wenn es hakt",
		"Im Shop kann man mit Karte, per Lastschrift und auf Rechnung bezahlen.",
		"", false, true, 1, "bezahl|zahlung|kreditkarte|lastschrift|kasse|bestellung abschließen",
		[]string{"Kann ich auch auf Rechnung bezahlen?"},
		"ja, im Shop kannst du mit Karte, per Lastschrift und auf Rechnung bezahlen."},
}

var demoNames = strings.Split("Lena Vogt,Mehmet Aydın,Sabine Krüger,Paul Hartmann,Aylin Kaya,Jonas Weiß,Marta Nowak,Felix Baum,Greta Sommer,Omar Haddad,Ines Pohl,Karl Lorenz,Nora Feld,Tim Seidel,Elif Arslan,Hannah Busch,David Roth,Clara Engel,Moritz Lang,Sofia Rossi,Bernd Otto,Julia Frank,Emil Kraft,Anna Winter,Rolf Pabst,Mira Stein,Leon Graf,Ida Berger,Viktor Hahn,Selin Yıldız", ",")

func demoMail(name string) string {
	r := strings.NewReplacer(" ", ".", "ü", "ue", "ö", "oe", "ä", "ae", "ß", "ss", "ı", "i", "ğ", "g", "ş", "s")
	return r.Replace(strings.ToLower(strings.ReplaceAll(name, "İ", "I"))) + "@mail.example"
}

func (s *Service) demo(ctx context.Context) error {
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request`); err != nil || n > 0 {
		return err // it is there from last time
	}
	d := &demoWorld{s: s, topics: map[string]int64{}, r: rand.New(rand.NewPCG(7, 11))}
	jana := demoPeople[0]
	jana.Via, jana.Lang = who.Page, "de"
	d.jana = who.With(ctx, jana)
	d.agent = who.With(ctx, who.App(who.Auto, "de"))
	return s.DB.Do(store.Begin(d.jana, &store.Act{Op: "demo", Title: words.T{De: "Beispiel angelegt", En: "Set up the example"}}), func(ctx context.Context, _ *store.Tx) error {
		d.jana, d.agent = ctx, who.With(ctx, who.App(who.Auto, "de"))
		if err := s.DB.SetSetting(ctx, "company", "Radwerk Lindner"); err != nil {
			return err
		}
		if err := s.DB.Update(ctx, "house", 1, store.Set{"about": "Radwerk Lindner ist ein Fahrradladen mit Werkstatt und Onlineshop in Leipzig, seit 1998.", "voice": "Wir sagen du, schreiben kurz und freundlich und beginnen mit „Hallo“ und dem Vornamen. Kein Fachwort ohne Erklärung.", "website": "https://radwerk.example", "privacy": "https://radwerk.example/datenschutz", "imprint": "https://radwerk.example/impressum", "phone": "030 23125 014", "page": true}); err != nil {
			return err
		}
		if _, err := s.keepLogo(ctx, "site/https://radwerk.example", "image/svg+xml", []byte(demoLogo)); err != nil {
			return err
		}
		if _, err := s.DB.Insert(ctx, "box", store.Set{"address": "hallo@radwerk.example", "name": "Radwerk Lindner", "place": "cell", "at": stamp()}); err != nil {
			return err
		}
		if _, _, err := s.DB.Exec(ctx, `INSERT INTO x_box (box,read_at,learned) VALUES (1,?,?)`, stamp(), `{"state":"done","read":196,"of":196,"topics":8,"at":"`+stamp()+`"}`); err != nil {
			return err
		}
		for _, f := range []func() error{d.found, d.past, d.now} {
			if err := f(); err != nil {
				return err
			}
		}
		return nil
	})
}

type demoWorld struct {
	s           *Service
	jana, agent context.Context
	topics      map[string]int64
	r           *rand.Rand
	n           int
	but         string // the Saturday the shop is closed on, for whoever asks about Saturdays
}

func (d *demoWorld) found() error {
	for _, t := range demoTopics {
		set := store.Set{"title": t.title, "covers": t.covers, "tell": t.tell, "how": t.how, "released": t.released, "alone": t.alone, "shown": t.released && t.title != "Bezahlen im Shop", "origin": "mail", "at": ago(70 * 24 * time.Hour), "changed_at": ago(time.Duration(d.r.IntN(30*24)) * time.Hour)}
		if t.title == "Ersatzteile" {
			f, err := d.s.Files.Put(d.jana, "So findest du die Rahmennummer.pdf", bytes.NewReader(demoPaper))
			if err != nil {
				return err
			}
			set["files"] = []int64{f.ID}
		}
		if t.released {
			set["released_by"] = "Jana Lindner"
		}
		if t.alone {
			set["alone_at"] = ago(41 * 24 * time.Hour)
		}
		id, err := d.s.DB.Insert(d.jana, "topic", set)
		if err != nil {
			return err
		}
		d.topics[t.title] = id
		if err := d.s.index(d.jana, "topic", id, t.title, t.covers, t.tell); err != nil {
			return err
		}
	}
	// What holds only this week, and how many found their answer on the page before they asked.
	at := now().In(d.s.Config.Zone).AddDate(0, 0, 4)
	for demoShut(at) {
		at = at.AddDate(0, 0, 1)
	}
	if _, err := d.s.DB.Insert(d.jana, "notice", store.Set{"text": "Am " + demoDay(at) + " schließt die Werkstatt schon um 14 Uhr, wir machen Inventur. Der Laden bleibt offen.", "starts": d.s.today0(), "ends": day(at), "by_name": "Jana Lindner", "at": ago(20 * time.Hour)}); err != nil {
		return err
	}
	if err := d.holidays(); err != nil {
		return err
	}
	for i := range 14 {
		for _, t := range []string{"Versand", "Öffnungszeiten", "Rückgabe"} {
			if _, _, err := d.s.DB.Exec(d.jana, `INSERT INTO x_served (topic,day,n) VALUES (?,?,?)`, d.topics[t], d.s.dayOf(now().AddDate(0, 0, -i)), d.r.IntN(4)); err != nil {
				return err
			}
		}
	}
	for _, l := range []struct{ topic, what, by string }{{"Ersatzteile", "Ein Schlauch kostet jetzt 7,90 €.", "Tom Brandt"}, {"Werkstatt", "Das Rad kann schon am Abend vorher gebracht werden.", "Jana Lindner"}} {
		d.n++
		if _, err := d.s.DB.Insert(d.jana, "lesson", store.Set{"topic": d.topics[l.topic], "what": l.what, "by_name": l.by, "at": ago(time.Duration(d.n*26) * time.Hour)}); err != nil {
			return err
		}
	}
	return nil
}

func demoDay(t time.Time) string {
	return []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}[t.Weekday()] + fmt.Sprintf(", den %d. ", t.Day()) +
		[]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}[t.Month()-1]
}

// holidays: the shop is closed on public holidays, as most are, and has told its customers so when some are near.
// HOLIDAYS=ask shows how the team is asked instead, HOLIDAYS=usual is the same on every day of the year.
func (d *demoWorld) holidays() error {
	how, today := os.Getenv("HOLIDAYS"), now().In(d.s.Config.Zone)
	if how == "ask" {
		return nil
	}
	var near feasts
	if how != "usual" {
		near = demoFeasts(today)
	}
	for _, t := range near {
		if t.Weekday() == time.Saturday {
			d.but = ", nur nicht am " + demoDay(t)
		}
	}
	if len(near) > 0 {
		if _, err := d.s.DB.Insert(d.jana, "notice", store.Set{"text": near.shut().De, "starts": day(near[0]), "ends": day(near[len(near)-1]), "by_name": "Jana Lindner", "at": ago(30 * time.Hour)}); err != nil {
			return err
		}
	}
	for i := range 60 {
		x := today.AddDate(0, 0, i)
		if f, ok := feasted(x); ok && (how == "usual" || !f.eve) {
			if _, err := d.s.DB.Insert(d.jana, "holiday", store.Set{"day": f.key(x), "by_name": "Jana Lindner", "at": ago(0)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// demoFeasts are the holidays the example's shop has told its customers about: those of the next two weeks.
func demoFeasts(today time.Time) feasts {
	l := slices.DeleteFunc(nextFeasts(today), func(t time.Time) bool { return !festive(t) })
	if len(l) == 0 || day(l[0]) > day(today.AddDate(0, 0, askAhead)) {
		return nil
	}
	return l
}

// demoShut: the example's shop is closed that day, so nothing prepared here invites anyone to it.
func demoShut(t time.Time) bool { return t.Weekday() < time.Tuesday || festive(t) }

// demoNext is the next such day the shop is open; beyond a week it goes by its date, too.
func demoNext(t time.Time, on time.Weekday) (de, en string) {
	at := t.AddDate(0, 0, 1)
	for at.Weekday() != on || demoShut(at) {
		at = at.AddDate(0, 0, 1)
	}
	if at.Before(t.AddDate(0, 0, 7)) {
		return weekdays[on].De, weekdays[on].En
	}
	return demoDay(at), weekdays[on].En + ", " + at.Format("2 January")
}

// demoCome is when somebody can come by: today while there is time, else the next day the shop is open.
func demoCome(t time.Time) (day, till string) {
	shuts := 18
	if t.Weekday() == time.Saturday {
		shuts = 15
	}
	if !demoShut(t) && t.Hour() < shuts-1 {
		return "heute", map[int]string{15: "heute bis 15 Uhr", 18: "heute bis 18:30 Uhr"}[shuts]
	}
	at := t.AddDate(0, 0, 1)
	for demoShut(at) {
		at = at.AddDate(0, 0, 1)
	}
	return "am " + weekdays[at.Weekday()].De, "ab " + weekdays[at.Weekday()].De + " um 10 Uhr"
}

func ago(d time.Duration) string { return store.Time(now().Add(-d)) }

func (d *demoWorld) customer(name, lang string) (int64, error) {
	if id, err := store.One[int64](d.jana, d.s.DB, `SELECT id FROM customer WHERE name=?`, name); err == nil {
		return id, nil
	}
	return d.s.DB.Insert(d.jana, "customer", store.Set{"name": name, "email": demoMail(name), "lang": orElse(lang, "de"), "at": ago(60 * 24 * time.Hour)})
}

type demoRequest struct {
	name, topic, subject, text, gist string
	ago                              time.Duration
	channel                          Channel
	urgent                           int
	why                              string
	lang                             string
	kinds                            []gate.Kind
	ours, answerOurs                 string // the same in German, of a request in another language
	cc                               []mail.Who
	besides                          string
	vows                             []string
	photo                            bool
}

func (d *demoWorld) request(q demoRequest, state State) (Request, error) {
	ctx, s := d.jana, d.s
	c, err := d.customer(q.name, q.lang)
	if err != nil {
		return Request{}, err
	}
	if q.channel == "" {
		q.channel = ByMail
	}
	if q.lang == "" {
		q.lang = "de"
	}
	at := ago(q.ago)
	set := store.Set{"customer": c, "channel": q.channel, "subject": letter.Subject(q.subject), "gist": q.gist, "state": state, "lang": q.lang, "urgent": q.urgent, "urgent_why": q.why, "kinds": kindsOf(gate.Signs(q.text), q.kinds), "token": secret(), "at": at, "last_at": at}
	if t := d.topics[q.topic]; t != 0 {
		set["topic"] = t
	}
	if q.channel == ByMail {
		set["box"] = 1
	}
	if state == You || state == Working {
		set["waits_since"] = at
	}
	id, err := s.DB.Insert(ctx, "request", set)
	if err != nil {
		return Request{}, err
	}
	said := store.Set{}
	if q.photo {
		f, err := s.Files.Put(ctx, "Bremse.jpg", bytes.NewReader(demoPhoto))
		if err != nil {
			return Request{}, err
		}
		said["files"] = []int64{f.ID}
	}
	if q.cc != nil {
		said["cc"] = q.cc
	}
	maps.Copy(said, store.Set{"request": id, "dir": "in", "author": "customer", "by_name": q.name, "via": q.channel, "text": q.text, "ours": q.ours, "subject": q.subject, "mail_id": secret() + "@mail.example", "at": at})
	m, err := s.DB.Insert(ctx, "message", said)
	if err != nil {
		return Request{}, err
	}
	if err := s.DB.Update(ctx, "request", id, store.Set{"read_to": m}); err != nil {
		return Request{}, err
	}
	if err := s.reindex(ctx, id); err != nil {
		return Request{}, err
	}
	return s.request(ctx, id)
}

// answered adds an answer after some time; by "" it was the agent.
func (d *demoWorld) answered(r Request, text, draft, by string, after time.Duration) (int64, error) {
	at := store.Time(store.Parse(r.At).Add(after))
	set := store.Set{"request": r.ID, "dir": "out", "author": "agent", "via": "mail", "text": text, "draft": draft, "topic": r.Topic, "state": "sent", "at": at, "signature": d.s.ending(d.jana, r, who.Person{Name: by}, by == "", text)}
	if by != "" {
		set["author"], set["by_name"] = "person", by
	}
	id, err := d.s.DB.Insert(d.jana, "message", set)
	if err != nil {
		return 0, err
	}
	return id, d.s.DB.Update(d.jana, "request", r.ID, store.Set{"answered_at": at, "last_at": at, "waits_since": ""})
}

func call(name string) string {
	if strings.HasPrefix(name, "Herr ") || strings.HasPrefix(name, "Frau ") {
		return name
	}
	return strings.Split(name, " ")[0]
}

// past is ten weeks of ordinary days.
func (d *demoWorld) past() error {
	type at struct {
		t   demoTopic
		ago time.Duration
	}
	var all []at
	for week := 9; week >= 0; week-- {
		for _, t := range demoTopics {
			// A bike shop gets busier or quieter with the weeks.
			n := t.perWeek*[]int{8, 10, 9, 13, 11, 9, 12, 8, 7, 6}[week]/10 + d.r.IntN(3) - 1
			switch {
			case t.title == "Ersatzteile" && week > 0:
				n = 2 // what grows this week
			case t.title == "Ersatzteile":
				n = 9
			case t.title == "Bezahlen im Shop":
				n = week % 2
			}
			for range n {
				all = append(all, at{t, time.Duration(week*7*24)*time.Hour + time.Duration(4*60+d.r.IntN(7*24*60-5*60))*time.Minute})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b at) int { return int((b.ago - a.ago) / time.Second) })
	for i, x := range all {
		name, ask := demoNames[(i*7)%len(demoNames)], x.t.asks[i%len(x.t.asks)]
		// People write in the daytime.
		if h := now().Add(-x.ago).In(d.s.Config.Zone).Hour(); h < 7 {
			x.ago -= 7 * time.Hour
			if x.ago < 3*time.Hour {
				x.ago = 3 * time.Hour
			}
		}
		r, err := d.request(demoRequest{name: name, topic: x.t.title, subject: first(ask, 40), text: "Hallo,\n\n" + ask + "\n\nDanke und viele Grüße\n" + name, gist: strings.TrimSuffix(ask, "?"), ago: x.ago}, Done)
		if err != nil {
			return err
		}
		text := "Hallo " + call(name) + ",\n\n" + x.t.answer
		by, draft, after := "", text, time.Duration(3+d.r.IntN(4))*time.Minute
		if !x.t.alone || x.ago > 41*24*time.Hour {
			by, after = []string{"Jana Lindner", "Tom Brandt"}[i%2], time.Duration(18+d.r.IntN(260))*time.Minute
			if x.t.title != "Werkstatt" && i%6 == 0 {
				draft = strings.Replace(text, x.t.answer, "danke für deine Nachricht. Das kläre ich gern für dich und melde mich, sobald ich mehr weiß.", 1)
			}
		}
		// People answer while the shop is open, and only what is over by now.
		if at := store.Parse(r.At); by != "" {
			if on := demoOpen(at.Add(after), d.s.Config.Zone); on.Before(now().Add(-time.Hour)) {
				after = on.Sub(at)
			}
		}
		if _, err := d.answered(r, text, draft, by, after); err != nil {
			return err
		}
		set := store.Set{"done_at": store.Time(store.Parse(r.At).Add(after + 20*time.Hour))}
		if i%3 == 0 {
			set["happy"] = 1
		}
		if err := d.s.DB.Update(d.jana, "request", r.ID, set); err != nil {
			return err
		}
	}
	return nil
}

// now is what lies on the desk this morning: one of each thing a person decides.
func (d *demoWorld) now() error {
	s, at := d.s, now().In(d.s.Config.Zone)
	come, till := demoCome(at)
	sat, saturday := demoNext(at, time.Saturday)
	fri, _ := demoNext(at, time.Friday)
	ready := func(q demoRequest, text string, topics ...string) error {
		r, err := d.request(q, Working)
		if err != nil {
			return err
		}
		w := Written{Request: r.ID, Text: text, Ours: q.answerOurs, Besides: q.besides, Vows: q.vows}
		for _, t := range append([]string{q.topic}, topics...) {
			w.Topics = append(w.Topics, d.topics[t])
		}
		if strings.Contains(text, "bis Donnerstag") {
			w.Promise, w.PromiseDay = "Ein neues Paket schicken, falls es nicht auftaucht", op.Day(day(now().AddDate(0, 0, 3)))
		}
		_, err = s.prepareAnswer(d.agent, w)
		return err
	}
	if err := ready(demoRequest{name: "Sabine Krüger", topic: "Werkstatt", subject: "Bremse", ago: 26 * time.Minute, urgent: 2, photo: true, why: "Sie fährt heute noch damit", gist: "Die Vorderbremse griff nach unserer Durchsicht nicht mehr, sie ist gestürzt und leicht verletzt",
		vows: []string{"wir holen es ab", "Wir sehen uns die Bremse sofort an", "du bekommst so lange ein Leihrad"},
		text: "Guten Tag,\n\nmein Rad war letzte Woche bei euch zur Durchsicht. Heute früh hat die Vorderbremse plötzlich nicht mehr gegriffen, und ich bin an der Ampel gestürzt. Zum Glück habe ich mich nur leicht verletzt. Ein Foto hängt dran. Ich brauche das Rad heute Nachmittag wieder. Was soll ich jetzt tun?\n\nSabine Krüger"},
		"Hallo Sabine,\n\ndas tut mir leid, und gut, dass dir nicht mehr passiert ist. Bitte fahr mit dem Rad nicht mehr.\n\nBring es "+come+" vorbei. Wenn das nicht geht, ruf an unter 030 23125 014, und wir holen es ab. Wir sehen uns die Bremse sofort an, und du bekommst so lange ein Leihrad.", "Öffnungszeiten"); err != nil {
		return err
	}
	if err := ready(demoRequest{name: "Paul Hartmann", topic: "Rückgabe", subject: "Kinderrad zurückgeben", ago: 74 * time.Minute, gist: "Möchte ein ungefahrenes Kinderrad zurückgeben und sein Geld zurück",
		besides: "Paul das Etikett für die Rücksendung von Bestellung 48213 schicken.",
		text:    "Hallo,\n\nwir haben vor zwei Wochen das Kinderrad in 16 Zoll bestellt (Bestellung 48213). Leider ist es zu groß, gefahren wurde es nicht. Kann ich es zurückschicken und bekomme ich mein Geld zurück?\n\nViele Grüße\nPaul Hartmann"},
		"Hallo Paul,\n\nklar, das Kinderrad aus Bestellung 48213 kannst du zurückschicken. Was nicht gefahren wurde, nehmen wir 30 Tage lang zurück, und die Rücksendung ist kostenlos. Das Etikett bekommst du von uns per Mail.\n\nDein Geld ist spätestens 14 Tage nach dem Eingang wieder da. Wenn du magst, tauschen wir es auch gegen die kleinere Größe."); err != nil {
		return err
	}
	if err := ready(demoRequest{name: "Mehmet Aydın", topic: "Ersatzteile", subject: "Bremsbeläge", ago: 2*time.Hour + 5*time.Minute, gist: "Fragt, welche Bremsbeläge an sein Stadtrad passen und ob sie da sind",
		text: "Hallo Radwerk-Team,\n\nich brauche neue Bremsbeläge für mein Stadtrad von euch, Rahmennummer WR-20417. Habt ihr die da, und was kosten sie?\n\nDanke, Mehmet"},
		"Hallo Mehmet,\n\nzu deiner Rahmennummer WR-20417 passen die Beläge für Felgenbremsen. Ein Paar kostet 14,90 €. Wir haben gerade noch 6 Paar da, du kannst sie "+till+" abholen.", "Öffnungszeiten"); err != nil {
		return err
	}
	if err := ready(demoRequest{name: "Emily Carter", topic: "Probefahrt", lang: "en", subject: "Cargo bike test ride", ago: 3 * time.Hour, gist: "Möchte am " + sat + " mit ihrem Sohn ein Lastenrad Probe fahren",
		cc:         []mail.Who{{Name: "Ben Carter", Address: "ben.carter@mail.example"}},
		ours:       "Hallo,\n\nwir würden am " + sat + " gern mit unserem Sohn das Lastenrad ausprobieren. Brauchen wir einen Termin, und kostet das etwas?\n\nDanke\nEmily",
		answerOurs: "Hallo Emily,\n\neine Probefahrt ist kostenlos und dauert bis zu 45 Minuten. " + sat + " passt gut: Wir haben von 10 bis 15 Uhr offen. Sag mir, wann es euch passt, dann steht das Lastenrad geladen bereit.\n\nBringt bitte einen Ausweis mit.",
		text:       "Hi there,\n\nwe'd love to try the cargo bike on " + saturday + " with our son. Do we need an appointment, and does it cost anything?\n\nThanks,\nEmily"},
		"Hi Emily,\n\na test ride is free and takes up to 45 minutes. "+saturday+" works well: we are open from 10 to 15. Tell me what time suits you, and the cargo bike will be charged and ready.\n\nPlease bring an ID.", "Öffnungszeiten"); err != nil {
		return err
	}
	var lost int64
	lay := func(q demoRequest, kind, title, why, meanwhile string) error {
		r, err := d.request(q, Working)
		if err != nil {
			return err
		}
		lost = r.ID
		return s.lay(d.agent, r, kind, title, why, Word{Meanwhile: meanwhile})
	}
	if err := lay(demoRequest{name: "Greta Sommer", topic: "Versand", subject: "Lieferung in die Schweiz", ago: 48 * time.Minute, gist: "Fragt, ob wir ein Stadtrad nach Basel liefern",
		text: "Hallo,\n\nliefert ihr auch in die Schweiz? Ich hätte gern das Stadtrad in Grün, nach Basel.\n\nLiebe Grüße\nGreta"},
		"question", "Liefern wir Fahrräder in die Schweiz, und was kostet das?", "Greta möchte ein Stadtrad nach Basel. Zum Versand steht nur etwas über Deutschland und Österreich.", ""); err != nil {
		return err
	}
	if err := lay(demoRequest{name: "Rolf Pabst", topic: "Versand", subject: "Paket fehlt", ago: 5*time.Hour + 20*time.Minute, urgent: 1, why: "Es ist ein Geburtstagsgeschenk", gist: "Sein Paket mit einem Helm ist seit acht Tagen unterwegs",
		text: "Guten Tag,\n\nmein Paket (Bestellung 48077) ist seit acht Tagen unterwegs, in der Sendungsverfolgung tut sich nichts mehr. Der Helm ist ein Geschenk für Samstag.\n\nMit freundlichen Grüßen\nRolf Pabst"},
		"handover", "Bei der Post eine Nachforschung zu Bestellung 48077 stellen", "Das Paket hängt seit acht Tagen fest, und der Helm ist ein Geschenk für Samstag. Vielleicht legst du gleich einen zweiten zurück.",
		"Hallo Rolf,\n\nacht Tage sind zu lang, gerade bei einem Geschenk. Wir fragen bei der Post nach, wo dein Paket steckt, und melden uns, sobald wir es wissen."); err != nil {
		return err
	}
	// Nobody here knows it, and someone outside does.
	r, err := d.request(demoRequest{name: "Henrik Thoma", topic: "Ersatzteile", subject: "Kettenschutz", ago: 58 * time.Minute, gist: "Sucht einen Kettenschutz für sein altes Stadtrad",
		text: "Hallo,\n\nan meinem alten Stadtrad ist der Kettenschutz gebrochen, vorn hat es 38 Zähne. Bekommt man so einen noch, und was kostet er?\n\nViele Grüße\nHenrik Thoma"}, Working)
	if err != nil {
		return err
	}
	if err = s.putOutside(d.agent, r, outsideIn{To: "teile@berg-grosshandel.example", Name: "Berg Großhandel", Subject: "Kettenschutz für 38 Zähne",
		Why:       "Zum Kettenschutz steht bei uns nichts. Der Großhandel weiß, ob es ihn noch gibt und was er kostet.",
		Text:      "Guten Tag,\n\nwir suchen einen Kettenschutz für ein älteres Stadtrad mit 38 Zähnen vorn. Haben Sie so einen noch da?\n\nWenn ja: Was kostet er im Verkauf, und wann könnte er bei uns sein?",
		Meanwhile: "Hallo Henrik,\n\nwir fragen gerade bei unserem Lieferanten, ob es so einen Kettenschutz noch gibt. Sobald wir es wissen, schreiben wir dir."}); err != nil {
		return err
	}
	// He hears nothing and asks again, on the page this time.
	again, err := d.request(demoRequest{name: "Rolf Pabst", topic: "Versand", channel: ByPage, ago: 34 * time.Minute, gist: "Fragt noch einmal, wo sein Geschenk bleibt", text: "Wo bleibt denn nun mein Paket? Samstag ist der Geburtstag."}, Working)
	if err != nil {
		return err
	}
	if err = s.DB.Update(d.jana, "request", again.ID, store.Set{"maybe": lost}); err != nil {
		return err
	}
	if _, err = s.prepareAnswer(d.agent, Written{Request: again.ID, Text: "Hallo Rolf,\n\ndass du so kurz vor dem Geburtstag noch wartest, tut mir leid. Wo das Paket gerade ist, zeigt dir der Link in der Versandmail. Steht dort seit Tagen nichts Neues, sag es uns bitte, dann fragen wir bei der Post nach.", Topics: []int64{d.topics["Versand"]}}); err != nil {
		return err
	}

	// Answered, but the address on the page had a typo: the mail came back.
	r, err = d.request(demoRequest{name: "Lina Paulsen", topic: "Probefahrt", channel: ByPage, ago: 95 * time.Minute, gist: "Möchte das Tourenrad E3 am " + fri + " Probe fahren", text: "Kann ich das Tourenrad E3 am " + fri + " Probe fahren, und muss ich etwas mitbringen?"}, Waiting)
	if err != nil {
		return err
	}
	if err = s.DB.Update(d.jana, "customer", r.Customer, store.Set{"email": "lina.paulsen@gmial.com"}); err != nil {
		return err
	}
	id, err := d.answered(r, "Hallo Lina,\n\n"+fri+" passt gut, eine Probefahrt ist kostenlos und dauert bis zu 45 Minuten. Bring bitte einen Ausweis mit, das E3 steht geladen bereit.", "", "Jana Lindner", 31*time.Minute)
	if err != nil {
		return err
	}
	m, err := store.One[Message](d.agent, s.DB, `SELECT * FROM message WHERE id=?`, id)
	if err != nil {
		return err
	}
	if err = s.cameBack(d.agent, m, Back{Why: "gone", To: "lina.paulsen@gmial.com", Raw: "550 5.1.1 The email account that you tried to reach does not exist"}); err != nil {
		return err
	}

	// On its way out, by itself.
	r, err = d.request(demoRequest{name: "Ines Pohl", topic: "Versand", subject: "Versandkosten", ago: 3 * time.Minute, gist: "Fragt, ab wann der Versand kostenlos ist", text: "Hallo, ab welchem Betrag ist der Versand bei euch kostenlos? LG Ines"}, Working)
	if err != nil {
		return err
	}
	if _, err = s.send(d.agent, Answer{Request: r.ID, Text: "Hallo Ines,\n\nab 80 € Bestellwert ist der Versand kostenlos, darunter kostet er 4,90 €. Dein Paket ist dann in 2 bis 4 Werktagen da.", Topics: []int64{d.topics["Versand"]}}, true); err != nil {
		return err
	}
	// Answered, with a promise.
	if r, err = d.request(demoRequest{name: "Karl Lorenz", topic: "Ersatzteile", subject: "Ladegerät", ago: 26 * time.Hour, gist: "Braucht ein neues Ladegerät für sein E-Bike", text: "Hallo, mein Ladegerät ist kaputt. Habt ihr das für das Tourenrad E3 da?\nKarl Lorenz"}, Waiting); err != nil {
		return err
	}
	if _, err = d.answered(r, "Hallo Karl,\n\ndas Ladegerät für dein E3 ist bestellt. Ich melde mich, sobald es da ist, spätestens in zwei Tagen.", "", "Tom Brandt", 2*time.Hour); err != nil {
		return err
	}
	if err = s.DB.Update(d.jana, "request", r.ID, store.Set{"due_at": day(now().AddDate(0, 0, 1)), "due_why": "Ladegerät für das E3 ist da", "owner": "tom"}); err != nil {
		return err
	}
	for i, n := range []string{"Nora Feld", "Viktor Hahn"} {
		if r, err = d.request(demoRequest{name: n, topic: "Öffnungszeiten", subject: "Samstag", ago: time.Duration(3+4*i) * time.Hour, gist: "Fragt, ob samstags offen ist", text: "Hallo, habt ihr samstags offen? " + n}, Waiting); err != nil {
			return err
		}
		text := "Hallo " + call(n) + ",\n\nja, samstags sind wir von 10 bis 15 Uhr da" + d.but + ". Du findest uns in der Kanalstraße 12, parken kannst du im Hof."
		if _, err = d.answered(r, text, text, "", 3*time.Minute); err != nil {
			return err
		}
	}
	for _, a := range []struct{ name, what, text string }{{"Vertrieb Medienkraft", "Werbung", "Sehr geehrte Damen und Herren, mit unserem Paket Premium steigern Sie Ihre Reichweite um 300 Prozent."}, {"Paketdienst", "Automatische Nachricht", "Ihre Abholung für morgen ist bestätigt."}} {
		if r, err = d.request(demoRequest{name: a.name, subject: a.what, ago: 4 * time.Hour, gist: first(a.text, 90), text: a.text}, Aside); err != nil {
			return err
		}
		if err = s.DB.Update(d.jana, "request", r.ID, store.Set{"why": a.what, "done_at": r.At}); err != nil {
			return err
		}
	}

	// Not everybody was happy this week, and Today says so.
	if r, err = d.request(demoRequest{name: "Bernd Otto", topic: "Versand", subject: "Schloss kam zu spät", ago: 5*24*time.Hour + 3*time.Hour, gist: "Ärgert sich, dass sein Fahrradschloss erst nach neun Tagen kam", kinds: []gate.Kind{gate.Angry},
		text: "Hallo,\n\nmein Schloss kam erst nach neun Tagen, auf eurer Seite stehen 2 bis 4. In der Zeit stand mein Rad im Keller. Das finde ich nicht in Ordnung.\n\nBernd Otto"}, Done); err != nil {
		return err
	}
	if _, err = d.answered(r, "Hallo Bernd,\n\ndas tut mir leid, neun Tage sind zu lang. Das Paket lag bei der Post fest, und wir hätten dir das sagen müssen. Danke, dass du es uns geschrieben hast.", "", "Tom Brandt", demoOpen(store.Parse(r.At).Add(2*time.Hour), s.Config.Zone).Sub(store.Parse(r.At))); err != nil {
		return err
	}
	if err = s.DB.Update(d.jana, "request", r.ID, store.Set{"done_at": ago(24 * time.Hour)}); err != nil {
		return err
	}

	// Something broke this morning.
	for i, n := range []string{"Clara Engel", "Moritz Lang", "Sofia Rossi", "Emil Kraft", "Mira Stein", "Leon Graf", "Selin Yıldız"} {
		text := []string{"Hallo, ich komme im Shop nicht durch die Kasse. Nach der Kreditkarte bleibt die Seite weiß.", "Beim Bezahlen mit Karte passiert bei mir nichts, die Seite lädt ewig.", "Kann es sein, dass die Kreditkartenzahlung gerade nicht geht?"}[i%3]
		if r, err = d.request(demoRequest{name: n, topic: "Bezahlen im Shop", subject: "Bezahlen klappt nicht", ago: time.Duration(20+i*17) * time.Minute, gist: "Kann im Shop nicht mit Karte bezahlen", urgent: 1, text: text + "\n\n" + n}, You); err != nil {
			return err
		}
	}
	pay := d.topics["Bezahlen im Shop"]
	why := "Seit heute Vormittag bleibt die Seite nach der Eingabe der Kreditkarte weiß. Lastschrift und Rechnung nennt niemand, vermutlich hängt nur der Kartenanbieter."
	end := "Beim Kartenanbieter nachsehen und so lange im Shop auf Lastschrift und Rechnung hinweisen."
	if err = s.DB.Update(d.jana, "topic", pay, store.Set{"cause": why + " " + end}); err != nil {
		return err
	}
	many, _ := json.Marshal(ManyIn{Topic: pay, Since: op.When(ago(3 * time.Hour)), Text: "danke für deine Nachricht. Die Zahlung mit Karte klemmt gerade, wir sind dran.\n\nBis es wieder geht, kannst du im Shop per Lastschrift oder auf Rechnung bezahlen."})
	if _, err = s.Desk.Propose(d.agent, desk.Proposal{Op: "answerMany", Input: many, Kind: "sudden", Ref: topicRef(pay), Rank: 60, Title: "7 Menschen schreiben: danke für deine Nachricht. Die Zahlung mit Karte klemmt gerade, wir sind dran. Bis es wieder geht, kannst du im Shop per Lastschrift oder auf …", Why: "7 Menschen können seit heute Vormittag nicht mit Karte bezahlen\n\n" + why + "\n\n" + end}); err != nil {
		return err
	}
	parts := d.topics["Ersatzteile"]
	why, end = "Die meisten möchten wissen, welches Teil passt. Im Shop steht nicht, dass wir das über die Rahmennummer herausfinden.", "Auf die Seiten mit Ersatzteilen schreiben, dass wir das passende Teil über die Rahmennummer finden."
	if err = s.DB.Update(d.jana, "topic", parts, store.Set{"cause": why + " " + end}); err != nil {
		return err
	}
	ended, _ := json.Marshal(EndIn{Topic: parts, What: end, Words: "Du weißt nicht, welches Teil an dein Rad passt? Schick uns deine Rahmennummer, sie steht unter dem Tretlager. Wir suchen dir das passende Teil heraus."})
	if _, err = s.Desk.Propose(d.agent, desk.Proposal{Op: "endCause", Input: ended, Kind: "growing", Ref: topicRef(parts), Rank: 20, Title: "Erledigt? " + end, Why: "Immer mehr fragen nach „Ersatzteile“: 11 in dieser Woche statt 2\n\n" + why + "\n\n" + end}); err != nil {
		return err
	}
	raw, _ := json.Marshal(map[string]any{"topic": d.topics["Werkstatt"]})
	_, err = s.Desk.Propose(d.agent, desk.Proposal{Op: "trustTopic", Input: raw, Kind: "trustTopic", Ref: topicRef(d.topics["Werkstatt"]), Rank: 10,
		Title: "Darf ich „Werkstatt“ allein beantworten?", Why: "Die letzten 40 Antworten dazu gingen unverändert raus.", Without: "Ich zeige dir weiter jede Antwort."})
	return err
}

var (
	topicLine  = regexp.MustCompile(`(?m)^(\d+)\. ([^:\n]+): `)
	demoAsked  = regexp.MustCompile(`(?m)^to (\d+), who asked: (.*)$`)
	demoSheet  = regexp.MustCompile(`(?s)<topic (\d+): ([^>]+)>\n(?:\([^\n]*\)\n)?What we tell customers:\n(.*?)\n(?:Files that can go along, by number: ([^\n]*)\n)?(?:How we go about it:|</topic>)`)
	demoTurn   = regexp.MustCompile(`(?s)<(The customer|We answered|We asked|[^|>]*, whom we asked|A colleague[^|>]*)[^>]*>\n(.*?)(?:\n<|\z)`)
	demoSlips  = strings.NewReplacer("nciht", "nicht", "udn", "und", "wiederrum", "wiederum", "vieleicht", "vielleicht", "ihc", "ich", "morgne", "morgen", "kanst", "kannst", "zurük", "zurück", "Addresse", "Adresse", "teh ", "the ")
	demoLate   = regexp.MustCompile(`(\p{Lu}\p{L}+) kommen [\p{L} ]*später`) // what a supplier says on the phone
	demoClause = regexp.MustCompile(`^[^,.!?:]+`)
	demoFrom   = regexp.MustCompile(`number \d+, (?:by \w+, from|with) ([^,.\n]+)`)
	demoEnds   = regexp.MustCompile(`[^.!?]+(?:\d\.\d+[^.!?]*)*[.!?]+`)
	demoGreets = regexp.MustCompile(`(?i)^(hallo|guten tag|hi|moin|liebes|danke|viele grüße|liebe grüße|lg)\b(?: [^\s,.!?]+)?(?:[,.!\n]|\z)`)
)

// demoThink answers in the example where no model is connected: by words, enough to see how it goes.
func demoThink(q thought) (string, any, string) {
	turns := demoTurn.FindAllStringSubmatch(strings.ReplaceAll(q.text, "\n<", "\n<\n<"), -1)
	newest, told, heard := q.text, "", ""
	for _, t := range turns {
		heard = ""
		switch {
		case t[1] == "The customer":
			newest = strings.TrimSpace(t[2])
		case strings.HasSuffix(t[1], ", whom we asked"):
			heard = strings.TrimSpace(t[2])
		case strings.HasPrefix(t[1], "A colleague") && strings.HasPrefix(strings.TrimSpace(t[2]), "Schreib kurz, was wir am Telefon"):
			told = "Abgemacht: " + told // which they noted there
		case strings.HasPrefix(t[1], "A colleague"):
			told = strings.TrimSpace(t[2])
		}
	}
	low := strings.ToLower(newest)
	switch q.what {
	case "tongue":
		return "answer", demoTongue(strings.TrimSpace(q.text)), ""
	case "sort":
		out := Sorted{Request: true, Lang: "de", Gist: demoGist(newest)}
		if strings.Contains(low, " the ") || strings.Contains(low, "do you") {
			out.Lang = "en"
		}
		out.Thanks = strings.Contains(low, "danke") && len(low) < 60 && !strings.Contains(low, "?")
		if strings.Contains(low, "nicht geholfen") || strings.Contains(low, "stimmt nicht") {
			out.Helped = "no"
		}
		if strings.Contains(low, "mit einem menschen") {
			out.Gist, out.Kinds = "", []gate.Kind{gate.Person}
		}
		for _, t := range demoTopics {
			if regexp.MustCompile(t.key).MatchString(low) {
				for _, l := range topicLine.FindAllStringSubmatch(q.system, -1) {
					if l[2] == t.title {
						_, _ = fmt.Sscan(l[1], &out.Topic)
					}
				}
				break
			}
		}
		if m := demoLate.FindStringSubmatch(newest); m != nil && strings.Contains(q.text, "Came by: phone") {
			return "answer", noted{Sorted: out, News: &Heard{Text: m[0] + ".", About: m[1]}}, ""
		}
		return "answer", out, ""
	case "write":
		name := "" // with the space before it
		if m := demoFrom.FindStringSubmatch(q.text); m != nil && !strings.Contains(m[1], "@") {
			name = " " + call(m[1])
		}
		if strings.Contains(heard, "Kettenschutz") {
			return "write", writeIn{Text: "Hallo" + name + ",\n\nden Kettenschutz gibt es noch, er passt für Räder mit 38 Zähnen und kostet 24,90 €.\n\nMöchtest du ihn haben? Dann bestellen wir ihn, und du kannst ihn bei uns abholen."}, ""
		}
		if heard != "" {
			return "write", writeIn{Text: "Hallo" + name + ",\n\nwir haben nachgefragt, und es ist spätestens in zwei Tagen erledigt."}, ""
		}
		if to := letter.Addresses(told); len(to) > 0 && slices.Contains(q.tools, "askOutside") {
			_, what, _ := strings.Cut(told, ": ")
			return "askOutside", outsideIn{To: to[0], Name: demoHouse(to[0]), Subject: demoGist(newest), Why: "Du hast gesagt, dort weiß es jemand.",
				Text:      "Guten Tag,\n\nwir brauchen Ihre Hilfe bei einer Anfrage: " + cmp.Or(what, demoGist(newest)) + "\n\nKönnen Sie bitte nachsehen und uns kurz schreiben, wie es steht?",
				Meanwhile: "Hallo" + name + ",\n\nwir fragen gerade nach und schreiben dir, sobald wir es wissen."}, ""
		}
		if right, ok := strings.CutPrefix(told, "Deine Antwort stimmte nicht. "); ok {
			return "write", writeIn{Text: "Hallo" + name + ",\n\nin meiner letzten Antwort stimmte etwas nicht, entschuldige. Richtig ist: " + right}, ""
		}
		if told != "" && strings.Contains(q.text, "nobody has asked us anything") {
			return "write", beginIn{Subject: strings.TrimRight(first(demoClause.FindString(told), 60), ",.!?: "), writeIn: writeIn{Text: "Hallo" + name + ",\n\n" + told}}, ""
		}
		if _, draft, ok := strings.Cut(told, "[Their own draft of the answer."); ok {
			_, draft, _ = strings.Cut(draft, "]\n")
			return "write", writeIn{Text: demoSlips.Replace(draft)}, ""
		}
		if told != "" {
			return "write", writeIn{Text: "Hallo" + name + ",\n\n" + strings.ToLower(told[:1]) + told[1:]}, ""
		}
		if strings.Contains(low, "mit einem menschen") {
			return "write", writeIn{Text: "Hallo" + name + ",\n\nab jetzt schreibst du mit mir persönlich. Was möchtest du noch wissen?"}, ""
		}
		if strings.Contains(q.text, "asks them to reply to this mail once") {
			return "write", writeIn{Text: "Hallo" + name + ",\n\ndamit wir sicher sind, dass wirklich du fragst: Antworte bitte einmal kurz auf diese Mail. Dann machen wir weiter."}, ""
		}
		if strings.Contains(q.text, "want their data deleted") {
			return "write", writeIn{Text: "Hallo" + name + ",\n\nwir löschen jetzt alles, was wir hier über dich gespeichert haben. Rechnungen müssen wir so lange aufbewahren, wie es das Gesetz verlangt."}, ""
		}
		var say []string
		var id int64
		var along string
		if m := demoSheet.FindStringSubmatch(q.text); m != nil {
			_, _ = fmt.Sscan(m[1], &id)
			along = m[4]
			for _, one := range demoEnds.FindAllString(m[3], -1) {
				l, fits := strings.ToLower(one), 0
				for _, w := range word.FindAllString(low, -1) {
					if len(w) > 4 && !stop[w] && strings.Contains(l, strings.TrimRight(w[:min(len(w), 7)], "\xc3")) {
						fits++
					}
				}
				if fits > 0 && len(say) < 3 {
					say = append(say, strings.TrimSpace(one))
				}
			}
		}
		if len(say) == 0 {
			return "ask", askIn{Question: strings.TrimRight(orElse(demoGist(newest), "Was antworten wir hier"), ".?") + "?", Why: name + " wartet auf die Antwort, und in keinem Thema steht etwas dazu."}, ""
		}
		out := writeIn{Text: "Hallo" + name + ",\n\n" + strings.Join(say, " "), Topics: []int64{id}}
		for _, f := range strings.Split(along, "; ") { // one whose name says what they ask about
			n, title, _ := strings.Cut(f, ": ")
			for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) }) {
				if x, err := strconv.ParseInt(n, 10, 64); err == nil && len(w) > 7 && strings.Contains(low, w) && len(out.Files) == 0 {
					out.Files, out.Text = []int64{x}, out.Text+" Wie es geht, siehst du im Anhang."
				}
			}
		}
		return "write", out, ""
	case "second-look":
		return "answer", Doubts{Statements: []string{}, Unasked: []string{}}, ""
	case "learn":
		m := demoSheet.FindStringSubmatch(q.text)
		i := strings.Index(q.text, "about this request:\n")
		if m == nil || i < 0 {
			return "answer", kept{}, ""
		}
		what := strings.TrimSpace(q.text[i+len("about this request:\n"):])
		if _, newer, ok := strings.Cut(what, "disagrees with that:\n"); ok {
			what = newer
		}
		if strings.HasPrefix(what, "Frag bitte per Mail") {
			return "answer", kept{}, ""
		}
		return "answer", kept{Keep: true, What: first(what, 160), Tell: strings.TrimSpace(m[3] + " " + what)}, ""
	case "others":
		out := sameMistake{Same: []int64{}}
		_, asked, _ := strings.Cut(q.text, "The customer had asked: ")
		asked, wrong, _ := strings.Cut(asked, "\nThe wrong answer:\n")
		_, right, _ := strings.Cut(wrong, "\n\nWhat a colleague said is right:\n")
		right, _, _ = strings.Cut(right, "\n\nThe other answers:\n")
		for _, m := range demoAsked.FindAllStringSubmatch(q.text, -1) {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && m[2] == asked {
				out.Same, out.Text = append(out.Same, id), "in meiner letzten Antwort stimmte etwas nicht, entschuldige. Richtig ist: "+right
			}
		}
		return "answer", out, ""
	case "turn":
		return "answer", turned{}, ""
	case "form":
		return "answer", map[string]any{"fields": []string{}}, "" // the rules read the example's sentences
	case "gather":
		return "answer", demoFound(q.text), ""
	case "translate":
		return "answer", translated{}, ""
	case "correct":
		return "answer", corrected{demoSlips.Replace(q.text)}, ""
	case "cause":
		return "answer", Cause{Cause: "Viele fragen dasselbe, der Grund steht in keiner der Anfragen.", End: "Die Antwort sichtbar auf die Website schreiben."}, ""
	}
	if slices.Contains(q.tools, "useMore") {
		if said, ok := demoOrdered(q.last); ok {
			return "", nil, said
		}
		if in := demoOrder(strings.Split(q.text, "\n\n[They are looking at")[0]); in != nil && q.round == 0 {
			return "useMore", map[string]any{"tool": "addRoutine", "input": in}, ""
		}
	}
	if q.round == 0 && slices.Contains(q.tools, "findRequests") {
		ask := strings.Split(q.text, "\n\n[They are looking at")[0]
		if regexp.MustCompile(`(?i)wartet|heute|zu tun|waiting|today`).MatchString(ask) {
			return "findRequests", map[string]any{"waits": true, "limit": 5}, ""
		}
		return "findRequests", map[string]any{"text": ask, "limit": 5}, ""
	}
	var got Requests
	if json.Unmarshal([]byte(q.last), &got) != nil || len(got.Requests) == 0 {
		return "", nil, "Dazu finde ich hier nichts. Das ist das Beispiel: Ein echtes Modell ist nicht verbunden, deshalb verstehe ich nur einfache Fragen."
	}
	var b strings.Builder
	b.WriteString("Das habe ich gefunden:\n\n")
	for _, r := range got.Requests {
		fmt.Fprintf(&b, "- [%s](#request/%d): %s\n", r.Name, r.ID, r.Gist)
	}
	return "", nil, b.String()
}

// demoHouse is what the house behind an address is called, as far as the address says.
func demoHouse(address string) string {
	_, d, _ := strings.Cut(address, "@")
	d, _, _ = strings.Cut(d, ".")
	if d == "" {
		return address
	}
	return strings.ToUpper(d[:1]) + d[1:]
}

var demoDocument = regexp.MustCompile(`(?s)<document "([^"]+)">\n(.*)\n</document>`)

var demoSentence = regexp.MustCompile(`(?s).+?(?:[.!?](?:\s+|$)|$)`)

func first3(s string) []string {
	w := strings.Fields(s)
	return w[:min(3, len(w))]
}

// demoFound makes one topic of a text, named like its file: the example has no model that could do more.
func demoFound(text string) found {
	m := demoDocument.FindStringSubmatch(text)
	if m == nil {
		return found{Topics: []foundTopic{}}
	}
	name, _, _ := strings.Cut(m[1], ".")
	f := foundTopic{Title: name, Covers: "Was in " + m[1] + " steht", Tell: first(strings.TrimSpace(m[2]), 1200)}
	for _, t := range demoSheet.FindAllStringSubmatch(text, -1) {
		if !strings.EqualFold(t[2], name) {
			continue
		}
		// A sentence that begins like one there is replaces it.
		says := demoSentence.FindAllString(strings.TrimSpace(t[3]), -1)
		for _, s := range demoSentence.FindAllString(f.Tell, -1) {
			begin := strings.Join(first3(s), " ")
			if i := slices.IndexFunc(says, func(x string) bool { return strings.Join(first3(x), " ") == begin }); i >= 0 {
				says[i] = s
			} else {
				says = append(says, s)
			}
		}
		for i := range says {
			says[i] = strings.TrimSpace(says[i])
		}
		f.New, f.Tell = f.Tell, strings.Join(says, " ")
	}
	return found{Topics: []foundTopic{f}}
}

func demoGist(s string) string {
	if a, rest, ok := strings.Cut(s, "\n"); ok && strings.HasPrefix(a, "Subject: ") {
		s = rest
	}
	s = strings.TrimSpace(demoGreets.ReplaceAllString(strings.TrimSpace(s), ""))
	for _, one := range demoEnds.FindAllString(s, -1) {
		if strings.HasSuffix(one, "?") {
			return first(strings.TrimSuffix(strings.TrimSpace(one), "?"), 120)
		}
	}
	return first(s, 120)
}

// demoLogo is a wheel, as the example's website shows it.
const demoLogo = `<svg xmlns="http://www.w3.org/2000/svg" width="180" height="180" viewBox="0 0 180 180"><rect width="180" height="180" fill="#0f6b4f"/><g fill="none" stroke="#fff" stroke-width="9" stroke-linecap="round"><circle cx="90" cy="90" r="54"/><path stroke-width="6" d="M90 90V44M90 90l40 23M90 90l-40 23M90 90l40-23M90 90l-40-23M90 90v46"/></g><circle cx="90" cy="90" r="10" fill="#fff"/></svg>`
