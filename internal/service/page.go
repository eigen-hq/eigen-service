package service

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"
	"strings"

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
}

// Spoken is one thing said.
type Spoken struct {
	Mine bool   `json:"mine"`
	By   string `json:"by,omitempty"`
	AI   bool   `json:"ai,omitempty"`
	Text string `json:"text"`
	At   string `json:"at"`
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
		_, _ = w.Write(raw)
	}
	mux.HandleFunc("GET /ask", s.Limit(60, page))
	mux.HandleFunc("GET /ask/{token}", s.Limit(60, page))
	mux.HandleFunc("GET /ask/api/house", s.Limit(60, s.speak(func(ctx context.Context, _ *http.Request) (any, error) {
		h, err := s.house(ctx)
		return map[string]any{"company": s.Company(ctx), "hello": h.Hello, "open": h.Page, "website": h.Website}, err
	})))
	mux.HandleFunc("GET /ask/api/at/{token}", s.Limit(120, s.speak(func(ctx context.Context, r *http.Request) (any, error) {
		x, err := s.byToken(ctx, r.PathValue("token"))
		if err != nil {
			return nil, err
		}
		return s.asked(ctx, x)
	})))
	mux.HandleFunc("POST /ask/api/new", s.Limit(6, s.speak(s.askNew)))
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
	out := Asked{Number: r.ID, Happy: r.Happy, Company: s.Company(ctx), Turns: []Spoken{}}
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
	for _, m := range ms {
		switch {
		case m.Dir == "in" && m.Via == string(ByPage):
			out.Turns = append(out.Turns, Spoken{Mine: true, Text: m.Text, At: m.At})
		case m.Dir == "out" && m.State == "failed" && (r.Channel != ByPage || m.Back == nil || m.Back.Why == "here" || b == nil):
			// It never left us, or another one took its place.
		case m.Dir == "out" && (m.State != "leaving" || m.Tries > 0) && r.Channel == ByPage: // sent once more: it stood here before
			out.Turns = append(out.Turns, Spoken{By: strings.Split(m.ByName, " ")[0], AI: m.Author == "agent", Text: m.Text, At: m.At})
		case m.Dir == "out" && m.State == "leaving":
			out.State = "working" // it is nearly there
		}
	}
	if n := len(out.Turns); b != nil && b.Why != "here" && n > 0 && !out.Turns[n-1].Mine {
		out.State, out.Lost = "answered", true // they can read it here
	}
	return out, err
}

func (s *Service) askNew(ctx context.Context, r *http.Request) (any, error) {
	h, err := s.house(ctx)
	if err != nil {
		return nil, err
	}
	if !h.Page {
		return nil, fault.New(404, "closed", "Hier kann man gerade nicht fragen. | | Per Mail sind wir erreichbar.", "Nobody can ask here right now. | | Please write us a mail.")
	}
	var in struct {
		Text, Name, Email, Trap string
		Sure                    bool // the address is right as it is
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | Bitte noch einmal versuchen.", "That did not arrive in full. | | Please try again.").With(err)
	}
	if in.Trap != "" { // a field nobody sees. A browser may have filled it for a person, so this is said, and the page empties it
		return nil, fault.New(400, "once-more", "Bitte noch einmal auf „Fragen“ drücken. | Ein verstecktes Feld war ausgefüllt, das sonst nur Automaten ausfüllen. | Der Text steht noch da.",
			"Please press “Ask” once more. | A hidden field was filled in, which usually only machines do. | Your text is still there.")
	}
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
	var out Request
	err = s.act(ctx, "receive", words.T{De: "Frage über die Seite", En: "A question on the page"}, func(ctx context.Context) error {
		out, err = s.open(ctx, came{who: mail.Who{Name: first(in.Name, 120), Address: a}, channel: ByPage, text: first2(in.Text, 8000), at: now()})
		return err
	})
	return map[string]string{"token": out.Token}, err
}

func (s *Service) askMore(ctx context.Context, r *http.Request) (any, error) {
	x, err := s.byToken(ctx, r.PathValue("token"))
	if err != nil {
		return nil, err
	}
	var in struct {
		Text   string
		Email  string // where the answer goes instead
		Happy  int
		Person bool
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | Bitte noch einmal versuchen.", "That did not arrive in full. | | Please try again.").With(err)
	}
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
	case in.Happy < 0 || in.Person || in.Text != "":
		if in.Text == "" {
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
			if x, err = s.open(ctx, came{who: mail.Who{Name: c.Name, Address: c.Email}, phone: c.Phone, channel: ByPage, text: in.Text, at: now(), request: x.ID}); err != nil || !in.Person && in.Happy >= 0 {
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
