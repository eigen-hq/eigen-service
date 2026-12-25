package service

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"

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
	Mail    string   `json:"mail,omitempty"` // where we write to, in part
	Lost    bool     `json:"lost,omitempty"` // the answer stands here, but the mail with it did not arrive
	Happy   int      `json:"happy"`
	Company string   `json:"company"`
	Usually int      `json:"usually,omitempty"` // how many minutes a person here usually takes, where one is on it
	ByMail  bool     `json:"byMail,omitempty"`  // they wrote a mail: what was said stands there, not here
}

// Spoken is one thing said.
type Spoken struct {
	Mine  bool         `json:"mine"`
	By    string       `json:"by,omitempty"`
	AI    bool         `json:"ai,omitempty"`
	Text  string       `json:"text"`
	Files []SpokenFile `json:"files,omitempty"`
	At    string       `json:"at"`
}

// SpokenFile is a file that came along.
type SpokenFile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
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
		_, _ = w.Write(raw)
	}
	mux.HandleFunc("GET /ask", s.Limit(60, page))
	mux.HandleFunc("GET /ask/{token}", s.Limit(60, page))
	mux.HandleFunc("GET /ask/api/house", s.Limit(60, s.speak(func(ctx context.Context, _ *http.Request) (any, error) {
		h, err := s.house(ctx)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"company": s.Company(ctx), "hello": h.Hello, "open": h.Page, "website": h.Website, "imprint": h.Imprint, "privacy": h.Privacy, "keep": h.Keep}
		if b, err := s.boxFor(ctx, Request{}); err == nil {
			out["mail"] = b.Address
		}
		if h.Page {
			if out["often"], err = s.often(ctx, 6); err != nil {
				return nil, err
			}
			out["notices"], err = s.shownNotices(ctx)
		}
		return out, err
	})))
	mux.HandleFunc("GET /ask/api/find", s.Limit(90, s.speak(s.whileOpen(func(ctx context.Context, r *http.Request) (any, error) {
		l, err := s.fitting(ctx, first(r.URL.Query().Get("q"), 600), 3)
		return map[string]any{"answers": l}, err
	}))))
	mux.HandleFunc("POST /ask/api/helped", s.Limit(12, s.speak(s.whileOpen(s.served))))
	mux.HandleFunc("POST /ask/api/file", s.Limit(10, s.takeFile))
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
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		ctx := who.With(r.Context(), who.Person{Via: who.Rule, Lang: words.Pick(r.Header.Get("Accept-Language"))})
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
	return s.request(ctx, id)
}

func (s *Service) asked(ctx context.Context, r Request) (Asked, error) {
	out := Asked{Number: r.ID, Happy: r.Happy, Company: s.Company(ctx), Turns: []Spoken{}, ByMail: r.Channel == ByMail}
	switch r.State {
	case Working:
		if out.State = "working"; slices.Contains(r.Kinds, gate.Person) {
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
	}
	ms, err := s.messages(ctx, r.ID)
	b := backOf(ms)
	here := true // whoever wrote last did so on this page. What we answer to a mail is for its sender, not for who has this link.
	for _, m := range ms {
		if m.Dir == "in" {
			here = m.Via == string(ByPage)
		}
		switch {
		case m.Dir == "out" && !here:
		case m.Dir == "in" && m.Via == string(ByPage):
			out.Turns = append(out.Turns, Spoken{Mine: true, Text: m.Text, At: m.At, Files: spokenFiles(m)})
		case m.Dir == "out" && m.State == "failed" && (r.Channel != ByPage || m.Back == nil || m.Back.Why == "here" || b == nil):
			// It never left us, or another one took its place.
		case m.Dir == "out" && (m.State != "leaving" || m.Tries > 0) && r.Channel == ByPage: // sent once more: it stood here before
			out.Turns = append(out.Turns, Spoken{By: strings.Split(m.ByName, " ")[0], AI: m.Author == "agent", Text: m.Text, At: m.At, Files: spokenFiles(m)})
		case m.Dir == "out" && m.State == "leaving":
			out.State = "working" // it is nearly there
		case m.Dir == between && m.Author == "person" && here && r.Channel == ByPage:
			out.Turns = append(out.Turns, Spoken{By: strings.Split(m.ByName, " ")[0], Text: m.Text, At: m.At})
		}
	}
	if n := len(out.Turns); b != nil && b.Why != "here" && n > 0 && !out.Turns[n-1].Mine {
		out.State, out.Lost = "answered", true // they can read it here
	}
	if out.State == "people" && err == nil {
		out.Usually, err = s.usually(ctx)
	}
	return out, err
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

// How many questions one address, and all of them together, ask on the page in an hour.
const (
	mostAnHour  = 5
	mostFromAll = 300
)

// newQuestion is what someone sends from the page, or their assistant for them.
type newQuestion struct {
	Text, Name, Email, Trap string
	Sure                    bool     // the address is right as it is
	Files                   []string // what they put there before
}

func (s *Service) askNew(ctx context.Context, r *http.Request) (any, error) {
	var in newQuestion
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | Bitte noch einmal versuchen.", "That did not arrive in full. | | Please try again.").With(err)
	}
	if in.Trap != "" { // a field nobody sees. A browser may have filled it for a person, so this is said, and the page empties it
		return nil, fault.New(400, "once-more", "Bitte noch einmal auf „Fragen“ drücken. | Ein verstecktes Feld war ausgefüllt, das sonst nur Automaten ausfüllen. | Der Text steht noch da.",
			"Please press “Ask” once more. | A hidden field was filled in, which usually only machines do. | Your text is still there.")
	}
	return s.ask(ctx, in)
}

// ask takes in a question, or answers with a doubt about the address (see doubt).
func (s *Service) ask(ctx context.Context, in newQuestion) (any, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, fault.Bad("Worum geht es? | | Ein Satz genügt.", "What is it about? | | One sentence is enough.")
	}
	a := letter.Address(in.Email).Address
	if a == "" {
		return nil, badAddress()
	}
	if !in.Sure {
		if d := s.doubt(ctx, a); d != nil {
			return d, nil
		}
	}
	// Anyone can type anyone's address here, and each question makes a mail to it.
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request r JOIN customer c ON c.id=r.customer WHERE c.email=? AND r.channel='page' AND r.at>?`, strings.ToLower(a), store.Time(now().Add(-time.Hour))); err != nil || n >= mostAnHour {
		return nil, fault.New(429, "many-questions", "Mit dieser Adresse kamen gerade schon mehrere Fragen. | | Schreib zu einer davon weiter, oder versuch es in einer Stunde noch einmal.", "Several questions have just come with this address. | | Write on in one of them, or try again in an hour.").With(err)
	}
	// Each question costs a model's time, and someone here theirs.
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request WHERE channel='page' AND at>?`, store.Time(now().Add(-time.Hour))); err != nil || n >= mostFromAll {
		return nil, fault.New(429, "very-many", "Gerade fragen hier sehr viele auf einmal. | | Schreib uns bitte eine Mail, dann geht nichts verloren.", "Very many people are asking here at once. | | Please write us a mail, so nothing gets lost.").With(err)
	}
	files, err := s.claim(ctx, in.Files)
	if err != nil {
		return nil, err
	}
	var out Request
	err = s.act(ctx, "receive", words.T{De: "Frage über die Seite", En: "A question on the page"}, func(ctx context.Context) error {
		out, err = s.open(ctx, came{who: mail.Who{Name: first(in.Name, 120), Address: a}, channel: ByPage, text: first2(in.Text, 8000), files: files, at: now()})
		return err
	})
	return map[string]string{"token": out.Token}, err
}

// moreIn is what someone adds on their page.
type moreIn struct {
	Text   string
	Email  string // where the answer goes instead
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
	var err error
	in.Text = strings.TrimSpace(first2(in.Text, 8000))
	switch {
	case in.Email != "":
		err = s.elsewhere(ctx, x, in.Email)
	case in.Happy > 0:
		err = s.act(ctx, "happy", words.T{De: "Hat geholfen", En: "It helped"}, func(ctx context.Context) error {
			note(ctx, x)
			if err := s.DB.Update(ctx, "request", x.ID, store.Set{"happy": 1}); err != nil {
				return err
			}
			if x.State == Waiting && x.DueAt == "" {
				_, err := s.close(ctx, x, Done, words.T{De: "Hat geholfen", En: "It helped"}.In(s.Lang()))
				return err
			}
			return nil
		})
	case in.Happy < 0 || in.Person || in.Text != "" || len(in.Files) > 0:
		files, bad := s.claim(ctx, in.Files)
		if bad != nil {
			return nil, bad
		}
		if in.Text == "" && len(files) == 0 {
			in.Text = words.T{De: "Ich möchte bitte mit einem Menschen schreiben.", En: "I would like to write with a person, please."}.In(who.From(ctx).Lang)
			if !in.Person {
				in.Text = words.T{De: "Das hat mir nicht geholfen. Ich möchte bitte mit einem Menschen schreiben.", En: "That did not help me. I would like to write with a person, please."}.In(who.From(ctx).Lang)
			}
		}
		err = s.act(ctx, "receive", words.T{De: "Frage über die Seite", En: "A question on the page"}, func(ctx context.Context) error {
			if in.Happy < 0 {
				if err := s.unhappy(ctx, x); err != nil {
					return err
				}
			}
			c, err := s.customer(ctx, x.Customer)
			if err != nil {
				return err
			}
			if x, err = s.open(ctx, came{who: mail.Who{Name: c.Name, Address: c.Email}, phone: c.Phone, channel: ByPage, text: in.Text, files: files, at: now(), request: x.ID}); err != nil || !in.Person && in.Happy >= 0 {
				return err
			}
			// Asked for a person: nothing read later may overlook it.
			return s.DB.Update(ctx, "request", x.ID, store.Set{"kinds": kindsOf([]gate.Kind{gate.Person}, x.Kinds)})
		})
	}
	if err != nil {
		return nil, err
	}
	if x, err = s.request(ctx, x.ID); err != nil {
		return nil, err
	}
	return s.asked(ctx, x)
}
