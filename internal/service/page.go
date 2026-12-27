package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// The page where customers ask. Whoever has a request's link sees what was said on this page and our
// answers to it, nothing else: an address anyone can type is no proof of who they are.

// Asked is what a customer sees of their request.
type Asked struct {
	Number  int64    `json:"number"`
	State   string   `json:"state"` // working, people, answered, done
	Turns   []Spoken `json:"turns"`
	Mail    string   `json:"mail,omitempty"`   // where we write to, in part
	Unsent  bool     `json:"unsent,omitempty"` // nothing went there yet: the address or number can still be put right
	Phone   string   `json:"phone,omitempty"`  // where we ring them instead, in part
	Missed  string   `json:"missed,omitempty"` // when we rang last, and nobody picked up
	Again   string   `json:"again,omitempty"`  // when we try once more, about
	Who     string   `json:"who,omitempty"`    // the first name of whoever took it
	Grave   string   `json:"grave,omitempty"`  // unsafe: something may be dangerous; sorry: they are angry, or not well
	SOS     string   `json:"sos,omitempty"`    // the number for an emergency, where something may be dangerous
	Lost    bool     `json:"lost,omitempty"`   // the answer stands here, but the mail with it did not arrive
	Reply   bool     `json:"reply,omitempty"`  // our mail asks them to answer it once: it is about their data, and anyone could have typed that address
	Happy   int      `json:"happy"`
	Company string   `json:"company"`
	Usually string   `json:"usually,omitempty"` // by when a person's answer mostly comes, such as "by this afternoon" (see when.go)
	Late    bool     `json:"late,omitempty"`    // it takes longer than it mostly does, a person's answer or the agent's
	Closed  bool     `json:"closed,omitempty"`  // nobody is here today
	Opens   string   `json:"opens,omitempty"`   // the day somebody is again
	ByMail  bool     `json:"byMail,omitempty"`  // they wrote a mail: what was said stands there, not here
	Shut    bool     `json:"shut,omitempty"`    // it goes on by mail alone: see parted
}

// Spoken is one thing said.
type Spoken struct {
	Mine   bool         `json:"mine"`
	By     string       `json:"by,omitempty"`
	AI     bool         `json:"ai,omitempty"`
	Call   bool         `json:"call,omitempty"`   // said on the phone: the text is the answer we had for it, if there was one
	Mailed bool         `json:"mailed,omitempty"` // it stands in a mail and not here, since it is for its reader alone
	Text   string       `json:"text"`
	Files  []SpokenFile `json:"files,omitempty"`
	At     string       `json:"at"`
}

// SpokenFile is a file that came along.
type SpokenFile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	URL  string `json:"url,omitempty"` // where it lies, of what goes with an answer on the page
}

func (s *Service) public(mux *http.ServeMux) {
	page := func(w http.ResponseWriter, r *http.Request) {
		raw, err := fs.ReadFile(s.App.UI, "ask.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Robots-Tag", "noindex")
		// The company's website shows this page in a corner of its own. Nobody is signed in here, so
		// there is nothing another site could trick someone into.
		w.Header().Set("Content-Security-Policy", strings.Replace(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'", "frame-ancestors *", 1))
		if c := s.colorOf(r.Context()); c != "" { // there from the first moment, and not a blink later
			raw = bytes.Replace(raw, []byte("<html "), []byte(`<html data-color="`+c+`" `), 1)
		}
		_, _ = w.Write(raw)
	}
	mux.HandleFunc("GET /ask.js", s.Limit(120, s.giveButton))
	mux.HandleFunc("GET /ask/logo", s.Limit(120, s.giveLogo))
	mux.HandleFunc("GET /ask", s.Limit(60, page))
	mux.HandleFunc("GET /ask/{token}", s.Limit(60, page))
	mux.HandleFunc("GET /ask/api/house", s.Limit(60, s.speak(func(ctx context.Context, _ *http.Request) (any, error) {
		h, err := s.house(ctx)
		if err != nil {
			return nil, err
		}
		lang := who.From(ctx).Lang
		say, err := s.tongue(ctx, lang)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"company": s.Company(ctx), "open": h.Page, "website": h.Website, "imprint": h.Imprint, "privacy": h.Privacy, "keep": h.Keep, "phone": h.Phone, "speaks": s.Lang()}
		if h.Hello != "" {
			hello, _, in := say(h.Hello, "")
			out["hello"], out["lang"] = hello, in
		}
		if b, err := s.brand(ctx, h); err == nil {
			out["logo"], out["pale"] = b.Logo, b.Pale
		}
		if out["closed"], out["opens"], err = s.closedNow(ctx); err != nil {
			return nil, err
		}
		if out["usually"], _, err = s.usually(ctx, now()); err != nil {
			return nil, err
		}
		if b, err := s.boxFor(ctx, Request{}); err == nil && b.ID != 0 { // not the one the example makes up
			out["mail"] = b.Address
		}
		if h.Page {
			l, err := s.often(ctx, 6)
			if err != nil {
				return nil, err
			}
			for i, x := range l {
				l[i].Title, l[i].Text, l[i].Lang = say(x.Title, x.Text)
			}
			ns, err := s.shownNotices(ctx)
			if err != nil {
				return nil, err
			}
			type told struct {
				ID    int64  `json:"id"`
				Text  string `json:"text"`
				Lang  string `json:"lang"`
				Today bool   `json:"today,omitempty"` // it is about today: it cannot wait below the question
			}
			notices := []told{}
			for _, n := range ns {
				_, text, in := say("", n.Text)
				notices = append(notices, told{n.ID, text, in, s.aboutToday(n)})
			}
			out["often"], out["notices"] = l, notices
		}
		return out, nil
	})))
	// Sent as a body: what someone types and has not sent yet stands in no server's log.
	mux.HandleFunc("POST /ask/api/find", s.Limit(90, s.speak(s.whileOpen(func(ctx context.Context, r *http.Request) (any, error) {
		var in struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		l, err := s.fittingIn(ctx, who.From(ctx).Lang, first(in.Text, 600), 3)
		return map[string]any{"answers": l}, err
	}))))
	mux.HandleFunc("POST /ask/api/helped", s.Limit(12, s.speak(s.whileOpen(s.served))))
	mux.HandleFunc("POST /ask/api/file", s.Limit(10, s.takeFile))
	mux.HandleFunc("GET /ask/api/topic/{topic}/file/{id}", s.Limit(60, s.giveAlong))
	mux.HandleFunc("GET /ask/api/at/{token}/file/{id}", s.Limit(60, s.giveFile))
	mux.HandleFunc("GET /ask.md", s.Limit(60, s.answersAsText))
	assistants := s.Limit(60, s.forAssistants())
	mux.HandleFunc("POST /ask/mcp", assistants)
	mux.HandleFunc("GET /ask/mcp", assistants)
	mux.HandleFunc("GET /ask/api/at/{token}", s.Limit(120, s.speak(func(ctx context.Context, r *http.Request) (any, error) {
		x, err := s.byToken(ctx, r.PathValue("token"))
		if err != nil {
			return nil, err
		}
		return s.asked(ctx, x)
	})))
	mux.HandleFunc("POST /ask/api/new", s.Limit(6, s.speak(s.whileOpen(s.askNew))))
	mux.HandleFunc("POST /ask/api/at/{token}", s.Limit(12, s.speak(s.askMore)))
}

// speak answers JSON to someone nobody knows, in their language.
func (s *Service) speak(f func(ctx context.Context, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		ctx := visitor(r)
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "JSON only", http.StatusUnsupportedMediaType) // no other site's form gets in here
			return
		}
		out, err := f(ctx, r.WithContext(ctx))
		if err != nil {
			s.Fail(w, r.WithContext(ctx), err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

func (s *Service) byToken(ctx context.Context, token string) (Request, error) {
	id, err := store.One[int64](ctx, s.DB, `SELECT id FROM request WHERE token=?`, token)
	if err != nil || len(token) < 20 {
		return Request{}, fault.New(404, "no-such-request",
			"Diese Anfrage finde ich nicht. | Vielleicht fehlt ein Stück des Links, oder sie wurde gelöscht. | Am einfachsten ist eine neue Frage.",
			"I cannot find this request. | Perhaps a part of the link is missing, or it was deleted. | Just ask again.")
	}
	return s.itself(ctx, id)
}

var (
	reAddress = regexp.MustCompile(`([^\s@<>()\[\],;:"])[^\s@<>()\[\],;:"]*@([^\s@<>()\[\],;:"]+)`)
	reDial    = regexp.MustCompile(`\+?\d[\d (/).-]{4,22}\d`)
)

// partly is what they asked, with where the answer goes in part: most write it into the question, and whoever has the
// link reads that, too.
func partly(text, phone string) string {
	text = reAddress.ReplaceAllString(text, "$1…@$2")
	tel := digits.ReplaceAllString(phone, "")
	return reDial.ReplaceAllStringFunc(text, func(x string) string {
		n := digits.ReplaceAllString(x, "")
		if k := min(len(n), len(tel), 7); k > 4 && n[len(n)-k:] == tel[len(tel)-k:] { // 0341 or +49 341
			return "… " + n[len(n)-3:]
		}
		return x
	})
}

func (s *Service) asked(ctx context.Context, r Request) (Asked, error) {
	out := Asked{Number: r.ID, Happy: r.Happy, Company: s.Company(ctx), Turns: []Spoken{}, ByMail: r.Channel == ByMail}
	until, err := s.parted(ctx, r)
	if err != nil {
		return out, err
	}
	of, own := r, int64(0) // where its messages lie, and what they are marked with there
	if r.Joined != 0 {
		if of, err = s.request(ctx, r.ID); err != nil {
			return out, err
		}
		own = r.ID
	}
	if out.Shut = until != "" && (r.Joined != 0 || r.Channel == ByPage); out.Shut {
		out.ByMail = true
	}
	ms, err := s.messages(ctx, of.ID)
	if err != nil {
		return out, err
	}
	held, err := s.held(ctx, of, ms)
	if err != nil {
		return out, err
	}
	switch of.State {
	case Working:
		if out.State = "working"; held {
			out.State = "people" // the agent only prepares it
		}
	case You:
		out.State = "people"
	case Waiting:
		out.State = "answered"
	default:
		out.State = "done"
	}
	if n, d, ok := strings.Cut(r.Email, "@"); ok {
		out.Mail = n[:1] + "…@" + d
	} else if n := digits.ReplaceAllString(r.Phone, ""); r.Channel == ByPage && len(n) > 4 {
		out.Phone = "… " + n[len(n)-3:]
	}
	ms = slices.DeleteFunc(ms, func(m Message) bool { return m.Came != own || until != "" && m.Dir != "in" && m.At > until })
	b := backOf(ms)
	out.Unsent = !out.Shut && unsent(r, ms)
	judged := false // whether what they said about our answer still holds
	// Someone's data goes to the address that is theirs, and not to whoever typed it here.
	private := slices.Contains(of.Kinds, gate.Privacy)
	here, from := true, int64(0)
	if private {
		from = aboutData(ms)
	}
	out.ByMail = out.ByMail || private && r.Email != ""
	out.Reply = private && r.Channel == ByPage && of.State != Done && guessed(r, ms)
	// What stands in our mail alone is said to be there, wherever it would stand here.
	withheld := func(m Message) {
		if r.Channel == ByPage && r.Email != "" {
			out.Turns, out.Missed = append(out.Turns, Spoken{By: first1(m.ByName), AI: m.Author == "agent", Mailed: true, At: m.At}), ""
		}
	}
	var said []string // what they wrote here
	var tell *Message // the answer somebody has ready to tell them on the phone
	for _, m := range ms {
		if m.Dir == "in" {
			said, tell = append(said, m.Text), nil
			here = here && !(private && r.Email != "" && m.ID >= from)
			// From the first mail on, what we answer speaks of what stood in it: that is for its sender, not for who has this link.
			if m.Via != string(ByPage) {
				here, out.ByMail = false, out.ByMail || r.Email != ""
			}
		}
		if m.Dir != between && m.Who == nil {
			judged = m.Dir == "in"
		}
		switch {
		case m.Dir == "out" && !here && (m.Via == string(ByPhone) || m.State == "failed" && !guessed(r, ms)):
		case m.Dir == "out" && m.Via == string(ByPhone):
			tell = &m
			if n := len(out.Turns); n > 0 && out.Turns[n-1].Call && out.Turns[n-1].Text == "" && !private { // they had just hung up
				out.Turns[n-1].Text, tell = m.Text, nil
			}
		case m.Dir == "called" && m.Via == "missed":
			out.Missed, out.Again = m.At, ""
			if at := store.Parse(m.SendAt).Round(time.Hour); at.After(now()) {
				out.Again = store.Time(at)
			}
		case m.Dir == "called": // they picked up
			x := Spoken{By: first1(m.ByName), Call: true, At: m.At} // what a colleague noted of the call is for us
			if tell != nil && !private {
				x.Text = tell.Text
			}
			out.Turns, out.Missed, tell = append(out.Turns, x), "", nil
		case m.Dir == "in" && m.Via == string(ByPage):
			out.Turns = append(out.Turns, Spoken{Mine: true, Text: partly(m.Text, r.Phone), At: m.At, Files: spokenFiles(m)})
		case m.Dir == "out" && m.State == "failed" && (r.Channel != ByPage || m.Back == nil || b == nil):
			// Another one took its place.
		case m.Dir == "out" && !here && (m.State != "leaving" || m.Tries > 0):
			withheld(m)
		case m.Dir == "out" && (m.State != "leaving" || m.Tries > 0) && r.Channel == ByPage: // sent once more: it stood here before
			out.Turns, out.Missed = append(out.Turns, Spoken{By: first1(m.ByName), AI: m.Author == "agent", Text: m.Text, At: m.At, Files: spokenFiles(m)}), ""
		case m.Dir == "out" && m.State == "leaving": // it is nearly there
			if out.State = "working"; held || m.Author == "person" {
				out.State = "people"
			}
		case m.Dir == between && m.Author == "person" && !here:
			withheld(m)
		case m.Dir == between && m.Author == "person" && r.Channel == ByPage:
			out.Turns = append(out.Turns, Spoken{By: first1(m.ByName), Text: m.Text, At: m.At})
		}
	}
	if out.Happy < 0 && !judged {
		out.Happy = 0 // another answer came since, and it may be the right one
	}
	if n := len(out.Turns); b != nil && n > 0 && !out.Turns[n-1].Mine {
		out.State, out.Lost = "answered", !onUs(b.Why) // they can read it here, also while our mailbox has a problem
	}
	if out.State == "answered" && out.Mail == "" && (tell != nil || out.Missed != "") {
		out.State = "people" // the answer is there, and nobody has told them yet
	}
	if out.Grave = tone(said, of.Kinds); out.Grave == "unsafe" {
		out.SOS = s.sos()
	}
	switch {
	case out.Shut:
	case out.State == "people":
		out.Who = first1(of.OwnerName)
		if out.Closed, out.Opens, err = s.closedNow(ctx); err != nil {
			return out, err
		}
		out.Usually, out.Late, err = s.usually(ctx, store.Parse(of.WaitsSince))
		out.Late = out.Late && !out.Closed // that nobody is here is the reason
	case out.State == "working":
		since := store.Parse(orElse(of.WaitsSince, of.LastAt))
		out.Late = !since.IsZero() && now().Sub(since) > slow
	}
	return out, err
}

// slow is how long an answer of the agent takes at most, where nothing is in its way.
const slow = 2 * time.Minute

func first1(name string) string { return strings.Split(name, " ")[0] }

// harm: whoever writes so is in danger themselves, and nothing they bought is.
var harm = regexp.MustCompile(`(?i)suicid|suizid|selbstmord|umbringen|leben nehmen|nicht mehr leben|kill myself`)

// tone is how the page has to sound: nobody smiles at someone who fell off their bike. By the words alone, so it is
// right from the first moment; what the agent read adds to it.
func tone(said []string, kinds []gate.Kind) string {
	kinds = slices.Clone(kinds)
	for _, m := range said { // one by one: what they wrote before has been read
		kinds = append(kinds, gate.Signs(m)...)
	}
	has := func(l ...gate.Kind) bool {
		return slices.ContainsFunc(l, func(k gate.Kind) bool { return slices.Contains(kinds, k) })
	}
	switch {
	case has(gate.Danger) && !slices.ContainsFunc(said, harm.MatchString):
		return "unsafe"
	case has(gate.Danger, gate.Angry, gate.Staff):
		return "sorry"
	}
	return ""
}

// byPerson: a person has it and keeps it (S-88). They asked for one, or one of us wrote to them on their page.
func byPerson(r Request, ms []Message) bool {
	return r.Person || r.Channel == ByPage && slices.ContainsFunc(ms, func(m Message) bool {
		return m.Author == "person" && (m.Dir == "out" && m.State != "failed" || m.Dir == between || m.Dir == "called")
	})
}

var digits = regexp.MustCompile(`\D`)

// held says whether a person has it, or something about it lay before one since our last answer. Then it stays
// with them for whoever waits, also while the agent reads what they added.
func (s *Service) held(ctx context.Context, r Request, ms []Message) (bool, error) {
	if byPerson(r, ms) || slices.Contains(r.Kinds, gate.Person) || r.State == You {
		return true, nil
	}
	return store.One[bool](ctx, s.DB, `SELECT EXISTS(SELECT 1 FROM proposal WHERE ref=? AND at>coalesce((SELECT max(at) FROM message WHERE request=? AND dir='out' AND state<>'leaving'),''))`, ref(r.ID), r.ID)
}

// whileOpen lets a call through while the page is on.
func (s *Service) whileOpen(f func(ctx context.Context, r *http.Request) (any, error)) func(ctx context.Context, r *http.Request) (any, error) {
	return func(ctx context.Context, r *http.Request) (any, error) {
		h, err := s.house(ctx)
		if err != nil {
			return nil, err
		}
		if !h.Page {
			return nil, fault.New(404, "closed", "Hier kann man gerade nicht fragen. | | Per Mail sind wir erreichbar.", "Nobody can ask here right now. | | Please write us a mail.")
		}
		return f(ctx, r)
	}
}

// How many questions one address, one network with all it adds to them, and all of them together, ask on the page
// in an hour, and how much goes on in one request.
const (
	mostAnHour  = 5
	mostFromOne = 60
	mostFromAll = 300
	mostInOne   = 10
)

// lately counts the questions on the page within an hour: those of one mailbox or phone, and all of them.
func (s *Service) lately(ctx context.Context, to string) (one, all int, err error) {
	type from struct{ Email, Phone string }
	l, err := store.All[from](ctx, s.DB, `SELECT c.email, c.phone FROM request r JOIN customer c ON c.id=r.customer WHERE r.channel='page' AND r.at>?`, store.Time(now().Add(-time.Hour)))
	for _, x := range l {
		if x.Phone == to || letter.Mailbox(x.Email) == letter.Mailbox(to) {
			one++
		}
	}
	return one, len(l), err
}

// mayAsk: anyone can type anyone's address or number here, and each question makes a mail to it, or a call. And each
// costs a model's time, and someone here theirs.
func (s *Service) mayAsk(ctx context.Context, to string) error {
	one, all, err := s.lately(ctx, to)
	switch {
	case err != nil:
		return err
	case one >= mostAnHour:
		return fault.New(429, "many-questions", "Von dort kamen gerade schon mehrere Fragen. | | In einer davon geht es weiter, oder in einer Stunde hier.", "Several questions have just come from there. | | Go on in one of them, or here in an hour.")
	case all >= mostFromAll:
		return veryMany()
	}
	return nil
}

func veryMany() error {
	return fault.New(429, "very-many", "Gerade fragen hier sehr viele auf einmal. | | Eine Mail an uns geht nicht verloren.", "Very many people are asking here at once. | | A mail to us will not get lost.")
}

// newQuestion is what someone sends from the page, or their assistant for them.
type newQuestion struct {
	Text, Name, Email, Trap string   // Email: for a person a phone number does as well
	Key                     string   // the same when it is sent once more, because no answer came back
	Sure                    bool     // the address is right as it is
	Person                  bool     // they want a person from the start
	Like                    string   // the link's secret of an earlier question of theirs: the answer goes where that one's did
	Files                   []string // what they put there before
}

func (s *Service) askNew(ctx context.Context, r *http.Request) (any, error) {
	var in newQuestion
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | Bitte noch einmal versuchen.", "That did not arrive in full. | | Please try again.").With(err)
	}
	if in.Trap != "" { // a field nobody sees. A browser may have filled it for a person, so this is said, and the page empties it
		return nil, fault.New(400, "once-more", "Bitte noch einmal auf „Abschicken“ drücken. | Ein verstecktes Feld war ausgefüllt, das sonst nur Automaten ausfüllen. | Der Text steht noch da.",
			"Please press “Send” once more. | A hidden field was filled in, which usually only machines do. | Your text is still there.")
	}
	return s.ask(ctx, in)
}

// ask takes in a question, or answers with a doubt about the address (see doubt).
func (s *Service) ask(ctx context.Context, in newQuestion) (any, error) {
	if x := s.arrived(ctx, in.Key); x != 0 { // it is here already, only our word about it got lost
		if r, err := s.itself(ctx, x); err == nil {
			if l := s.left(ctx, in.Files); len(l) > 0 { // a photo they put there since
				_, err = s.more(ctx, r, moreIn{Files: l})
			}
			return map[string]string{"token": r.Token}, err
		}
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, fault.Bad("Worum geht es? | | Ein Satz genügt.", "What is it about? | | One sentence is enough.")
	}
	if err := tooLong(in.Text); err != nil {
		return nil, err
	}
	if in.Email == "" && in.Like != "" {
		if err := s.like(ctx, &in); err != nil {
			return nil, err
		}
	}
	a, tel := letter.Address(in.Email).Address, ""
	if in.Person && a == "" {
		if tel = letter.Phone(in.Email); tel == "" {
			return nil, noWhere()
		}
		if err := s.missing(tel); err != nil {
			return nil, err
		}
	}
	switch {
	case tel != "":
		if err := s.mayAsk(ctx, tel); err != nil {
			return nil, err
		}
	case a == "":
		return nil, badAddress()
	default:
		if d := s.doubt(ctx, a, in.Sure); d != nil {
			return d, nil
		}
		if err := s.mayAsk(ctx, a); err != nil {
			return nil, err
		}
	}
	if !s.spend(ctx, "ask", 1, mostFromOne, time.Hour) {
		return nil, veryMany()
	}
	var out Request
	err := s.once(ctx, in.Key, func(ctx context.Context) (x int64, err error) {
		files, err := s.claim(ctx, in.Files)
		if err != nil {
			return 0, err
		}
		out, err = s.open(ctx, came{who: mail.Who{Name: first(in.Name, 120), Address: a}, phone: tel, channel: ByPage, text: in.Text, files: files, at: now()})
		if err == nil && in.Person {
			err = s.DB.Update(ctx, "request", out.ID, store.Set{"person": true, "kinds": kindsOf([]gate.Kind{gate.Person}, out.Kinds), "gist": first(s.wantsCall(out, out.Gist), 200)})
		}
		return out.ID, err
	})
	if err == nil && out.ID == 0 { // sent twice in the same moment
		out, err = s.itself(ctx, s.arrived(ctx, in.Key))
	}
	return map[string]string{"token": out.Token}, err
}

// missing asks about a number that cannot be one: whoever types it in a hurry would wait for a call that never comes.
func (s *Service) missing(tel string) error {
	if !letter.Lacks(tel, s.Config.Zone.String() == "Europe/Berlin") {
		return nil
	}
	return fault.New(400, "short-number", "Da fehlen wohl Ziffern: "+tel+". | | Bitte noch einmal hinsehen, dann rufen wir an.", "Some digits seem to be missing: "+tel+". | | Please have another look, then we can call.")
}

func noWhere() error {
	return fault.Bad("Wohin geht die Antwort? | | Eine Mailadresse genügt, zum Beispiel lena@beispiel.de, oder eine Telefonnummer.", "Where does the answer go? | | A mail address is enough, such as lena@example.com, or a phone number.")
}

// like takes the address and the name from an earlier question. The device keeps that one's link and no address: they
// see it in part there, as on its page. One where our mail came back is no address to go on with.
func (s *Service) like(ctx context.Context, in *newQuestion) error {
	r, err := s.byToken(ctx, in.Like)
	if err != nil {
		return noWhere()
	}
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	if r.Channel != ByPage || backOf(ms) != nil {
		return noWhere()
	}
	in.Email, in.Sure, in.Name = orElse(r.Email, r.Phone), true, orElse(in.Name, self(ms[:min(1, len(ms))]))
	return nil
}

// wantsCall puts before what someone wants that they left a number and no address, so whoever has it in
// front of them picks up the phone.
func (s *Service) wantsCall(r Request, gist string) string {
	if r.Channel != ByPage || r.Email != "" || r.Phone == "" {
		return gist
	}
	return words.T{De: "Möchte angerufen werden, " + r.Phone + ": ", En: "Wants a call, " + r.Phone + ": "}.In(s.Lang()) + gist
}

// textMost is how much someone writes at once on the page, in characters: a few pages.
const textMost = 20000

func tooLong(text string) error {
	n := utf8.RuneCountInString(text)
	if n <= textMost {
		return nil
	}
	return fault.Bad(fmt.Sprintf("Das ist zu lang für eine Nachricht. | Es sind %d Zeichen, %d gehen. Nichts davon ist verloren, es steht noch da. | Bitte kürzen, oder als Datei anhängen.", n, textMost),
		fmt.Sprintf("This is too long for one message. | It has %d characters, %d work. Nothing is lost, it still stands there. | Please shorten it, or attach it as a file.", n, textMost))
}

// arrived is the request something from the page went into, by the key the page gave it; 0 when it is new.
func (s *Service) arrived(ctx context.Context, key string) int64 {
	if key == "" {
		return 0
	}
	x, _ := store.One[int64](ctx, s.DB, `SELECT request FROM x_asked WHERE key=?`, key)
	return x
}

// once takes in what came from the page, unless what has this key came already.
func (s *Service) once(ctx context.Context, key string, take func(ctx context.Context) (int64, error)) error {
	return s.act(ctx, "receive", words.T{De: "Frage über die Seite", En: "A question on the page"}, func(ctx context.Context) error {
		return s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			if s.arrived(ctx, key) != 0 {
				return nil
			}
			x, err := take(ctx)
			if err != nil || len(key) < 16 || len(key) > 80 {
				return err
			}
			_, _, err = s.DB.Exec(ctx, `INSERT INTO x_asked (key,request,at) VALUES (?,?,?)`, key, x, stamp())
			return err
		})
	})
}

// moreIn is what someone adds on their page.
type moreIn struct {
	Text   string
	Key    string // as with a new question
	Email  string // where the answer goes instead: a mail address, or a number we call
	Sure   bool   // that address is right as it is
	Happy  int
	Person bool
	Files  []string
}

func (s *Service) askMore(ctx context.Context, r *http.Request) (any, error) {
	x, err := s.byToken(ctx, r.PathValue("token"))
	if err != nil {
		return nil, err
	}
	var in moreIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | Bitte noch einmal versuchen.", "That did not arrive in full. | | Please try again.").With(err)
	}
	return s.more(ctx, x, in)
}

func (s *Service) more(ctx context.Context, x Request, in moreIn) (any, error) {
	if s.arrived(ctx, in.Key) != 0 { // as in ask: only a photo they put there since is new
		in = moreIn{Files: s.left(ctx, in.Files)}
	}
	in.Text = strings.TrimSpace(in.Text)
	a, err := s.asked(ctx, x)
	if n := len(a.Turns); n > 0 && !a.Turns[n-1].Mine && !a.Turns[n-1].AI {
		in.Happy = 0 // what a person said is not judged
	}
	if err == nil {
		err = tooLong(in.Text)
	}
	switch {
	case err != nil:
	case a.Shut:
		err = fault.New(409, "by-mail-now", "Hier geht es per Mail weiter. | Unsere Antwort kommt an "+a.Mail+", damit sie niemand sonst liest. | Was noch fehlt, passt in eine Antwort darauf. Für etwas anderes ist hier Platz für eine neue Frage.",
			"This goes on by mail. | Our answer comes to "+a.Mail+", so nobody else reads it. | Write there what is missing, or ask a new question here.")
	case in.Email != "" && letter.Address(in.Email).Address == "" && letter.Phone(in.Email) != "" && s.missing(letter.Phone(in.Email)) != nil:
		err = s.missing(letter.Phone(in.Email))
	case in.Email != "" && letter.Address(in.Email).Address == "" && letter.Phone(in.Email) != "" && !a.Unsent:
		// Our mail with this link is out, and it may lie with someone else: a number is something they say now.
		return s.more(ctx, x, moreIn{Person: true, Key: in.Key, Text: sayings[tongueOf(ctx)].call + letter.Phone(in.Email)})
	case in.Email != "":
		if to := letter.Address(in.Email).Address; to != "" {
			if d := s.doubt(ctx, to, in.Sure); d != nil {
				return d, nil
			}
		}
		err = s.elsewhere(ctx, x, in.Email)
	case in.Happy > 0:
		err = s.act(ctx, "happy", words.T{De: "Hat geholfen", En: "It helped"}, func(ctx context.Context) error {
			note(ctx, x)
			if err := s.DB.Update(ctx, "request", x.ID, store.Set{"happy": 1}); err != nil {
				return err
			}
			if x.State == Waiting && x.DueAt == "" {
				_, err := s.close(ctx, x, Done, words.T{De: "Hat geholfen", En: "It helped"}.Both())
				return err
			}
			return nil
		})
	case in.Happy < 0 || in.Person || in.Text != "" || len(in.Files) > 0:
		ms, bad := s.messages(ctx, x.ID)
		if bad != nil {
			return nil, bad
		}
		n, hour := 0, store.Time(now().Add(-time.Hour))
		for _, m := range ms {
			if m.Dir == "in" && m.Via == string(ByPage) && m.At > hour {
				n++
			}
		}
		if n >= mostInOne || !s.spend(ctx, "ask", 1, mostFromOne, time.Hour) {
			return nil, fault.New(429, "much-at-once", "Das war viel auf einmal. | Alles bis hierhin ist angekommen. Was gerade geschrieben wurde, steht noch da. | Weiter geht es in einer Stunde, oder als Antwort auf unsere Mail.", "That was a lot at once. | All of it so far has arrived. What was just written still stands there. | It goes on in an hour, or as a reply to our mail.")
		}
		if in.Text == "" && len(in.Files) == 0 {
			if in.Text = sayings[tongueOf(ctx)].person; !in.Person {
				in.Text = sayings[tongueOf(ctx)].unhelped + " " + in.Text
			}
		}
		err = s.once(ctx, in.Key, func(ctx context.Context) (int64, error) {
			files, err := s.claim(ctx, in.Files)
			if err != nil {
				return 0, err
			}
			if in.Happy < 0 {
				if err := s.unhappy(ctx, x); err != nil {
					return 0, err
				}
			}
			c, err := s.customer(ctx, x.Customer)
			if err != nil {
				return 0, err
			}
			x, err := s.open(ctx, came{who: mail.Who{Name: asker(x, ms), Address: c.Email}, phone: c.Phone, channel: ByPage, text: in.Text, files: files, at: now(), request: x.ID})
			if err != nil || !in.Person && in.Happy >= 0 {
				return x.ID, err
			}
			// Asked for a person: nothing read later may overlook it.
			return x.ID, s.DB.Update(ctx, "request", x.ID, store.Set{"person": true, "kinds": kindsOf([]gate.Kind{gate.Person}, x.Kinds)})
		})
	}
	if err != nil {
		return nil, err
	}
	if x, err = s.itself(ctx, x.ID); err != nil {
		return nil, err
	}
	return s.asked(ctx, x)
}
