package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
	"github.com/eigen-hq/eigen-service/internal/tint"
)

// HouseIn changes what is given.
type HouseIn struct {
	About   *string   `json:"about,omitempty" jsonschema:"what the company does, in a few sentences"`
	Voice   *string   `json:"voice,omitempty" jsonschema:"how we write to customers: tone, du or Sie, words we use or avoid"`
	Website *string   `json:"website,omitempty"`
	Name    *string   `json:"name,omitempty" jsonschema:"the company's name, as customers read it"`
	Never   *[]string `json:"never,omitempty" jsonschema:"all of the company's own words with which no answer may leave without a person, not only the new one, such as discount or loan bike: it waits when one stands in the question or in the answer"`
	Page    *bool     `json:"page,omitempty" jsonschema:"switch the public page where customers ask on or off"`
	Hello   *string   `json:"hello,omitempty" jsonschema:"what that page says at the top"`
	Phone   *string   `json:"phone,omitempty" jsonschema:"the phone number that page gives to whoever would rather call; empty: none"`
	Imprint *string   `json:"imprint,omitempty" jsonschema:"the address of the website's imprint; that page links it"`
	Privacy *string   `json:"privacy,omitempty" jsonschema:"the address of the website's privacy notice; that page links it"`
	Color   *string   `json:"color,omitempty" jsonschema:"the color of that page and of the button on the website, as #rrggbb; empty: the one in the logo; none: black and white"`
	Logo    *int64    `json:"logo,omitempty" jsonschema:"the number of an uploaded picture that stands there as the logo; 0: the website's"`
}

func (s *Service) houseOps() {
	op.Add(s.R, op.Op{Name: "getHouse", Kind: op.Read, Title: words.T{De: "Wie wir antworten", En: "How we answer"},
		About: "How the company writes to customers, what it does, and whether the public page where customers ask is on."},
		func(ctx context.Context, _ app.None) (House, error) { return s.houseAsShown(ctx) })
	op.Add(s.R, op.Op{Name: "changeHouse", Kind: op.Reach, Rare: true, Does: words.T{De: "Ändern, wie wir antworten", En: "Change how we answer"}, Title: words.T{De: "Geändert, wie wir antworten", En: "Changed how we answer"},
		About: "Changes how the company writes to customers (tone, du or Sie, words to use or avoid), what it does, its website, or the public page with its color, logo and phone number. Only the given fields change. Use it when someone says how answers should sound, or what they always want to see before it leaves (never)."},
		func(ctx context.Context, in HouseIn) (House, error) {
			set := store.Set{}
			for k, v := range map[string]*string{"about": in.About, "voice": in.Voice, "website": in.Website, "hello": in.Hello, "imprint": in.Imprint, "privacy": in.Privacy} {
				if v != nil {
					set[k] = strings.TrimSpace(*v)
				}
			}
			for _, k := range []string{"imprint", "privacy"} {
				if v, _ := set[k].(string); v != "" {
					if set[k] = webAddress(v); set[k] == "" {
						return House{}, notASite()
					}
				}
			}
			if in.Phone != nil {
				if set["phone"] = letter.Phone(*in.Phone); set["phone"] == "" && strings.TrimSpace(*in.Phone) != "" {
					return House{}, fault.Bad("Das ist keine Telefonnummer. | | Schreib sie mit Vorwahl, zum Beispiel 0341 123456.", "This is not a phone number. | | Write it with its area code, such as 0341 123456.")
				}
			}
			if in.Never != nil {
				l := []string{}
				for _, w := range *in.Never {
					if w = strings.Join(strings.Fields(first(w, 60)), " "); utf8.RuneCountInString(w) > 2 && !slices.ContainsFunc(l, func(x string) bool { return strings.EqualFold(x, w) }) {
						l = append(l, w)
					} else if utf8.RuneCountInString(w) < 3 && w != "" {
						return House{}, fault.Bad("„"+w+"“ ist zu kurz. | So kurz steht es in fast jeder Nachricht. | Nimm das ganze Wort, zum Beispiel Rabatt.", "“"+w+"” is too short. | That short, it stands in nearly every message. | Take the whole word, such as discount.")
					}
				}
				if set["never"] = l; len(l) > 40 {
					return House{}, fault.Bad("Mehr als 40 Wörter merke ich mir hier nicht. | | Nimm die wichtigsten. Bei einem ganzen Thema schaltest du besser „Allein antworten“ aus.", "I keep no more than 40 words here. | | Take the most important ones. For a whole topic, better switch off \"Answer alone\".")
				}
			}
			// Whoever asks there has to see whom they ask.
			name := s.Company(ctx)
			if in.Name != nil {
				name = strings.TrimSpace(first(*in.Name, 120))
			}
			was, err := s.house(ctx)
			if err != nil {
				return House{}, err
			}
			if in.Page != nil {
				set["page"] = *in.Page
			}
			if name == "" && (in.Page != nil && *in.Page || in.Page == nil && was.Page && in.Name != nil) {
				return House{}, fault.New(409, "no-name", "Die Seite hat noch keinen Namen. | Wer dort fragt, muss sehen, wen er fragt. | Schreib dazu, wie eure Firma heißt.", "The page has no name yet. | Whoever asks there has to see whom they ask. | Add what your company is called.")
			}
			if in.Color != nil {
				c := strings.TrimSpace(*in.Color)
				if c != "" && c != plain {
					if c = tint.Hex(c); c == "" {
						return House{}, fault.Bad("Diese Farbe verstehe ich nicht. | | Schreib sie als #0b7a55, so steht sie meist in den Vorgaben zu eurem Logo.", "I do not understand this color. | | Write it as #0b7a55, the way it usually stands in the rules for your logo.")
					}
				}
				set["color"] = c
			}
			if in.Logo != nil {
				if *in.Logo > 0 {
					if err := s.logoFits(ctx, *in.Logo); err != nil {
						return House{}, err
					}
				}
				set["logo"] = *in.Logo
			}
			retitle(ctx, was, in)
			if in.Name != nil && name != s.Company(ctx) {
				if err := s.DB.SetSetting(ctx, "company", name); err != nil {
					return House{}, err
				}
			}
			if err := s.DB.Update(ctx, "house", 1, set); err != nil {
				return House{}, err
			}
			return s.houseAsShown(ctx)
		},
		// What the company does proves facts in answers nobody reads, and the rest stands on the public page.
		op.Card(func(ctx context.Context, _ HouseIn) (string, string) {
			return words.T{De: "Ändern, wie wir antworten", En: "Change how we answer"}.Both(), ""
		}), op.Reads(s.whatChanges), carries(s, func(in HouseIn) []int64 {
			if in.Logo == nil {
				return nil
			}
			return some(*in.Logo)
		}))
}

// whatChanges is what someone reads who says yes to it elsewhere than in the app, each by its name on the page.
func (s *Service) whatChanges(ctx context.Context, in HouseIn) string {
	var out []string
	say := func(name words.T, to *string) {
		if to != nil {
			out = append(out, name.In(who.From(ctx).Lang)+": "+orElse(strings.TrimSpace(*to), words.T{De: "wird leer", En: "becomes empty"}.In(who.From(ctx).Lang)))
		}
	}
	say(words.T{De: "So schreibe ich", En: "How I write"}, in.Voice)
	say(words.T{De: "Das macht ihr", En: "What you do"}, in.About)
	say(words.T{De: "Website", En: "Website"}, in.Website)
	say(words.T{De: "So heißt ihr", En: "What you are called"}, in.Name)
	if in.Never != nil {
		l := strings.Join(*in.Never, ", ")
		say(words.T{De: "Nie allein, wenn es darum geht", En: "Never alone when it is about"}, &l)
	}
	say(words.T{De: "Begrüßung auf der Seite", En: "Greeting on the page"}, in.Hello)
	say(words.T{De: "Telefon auf der Seite", En: "Phone on the page"}, in.Phone)
	say(words.T{De: "Impressum", En: "Imprint"}, in.Imprint)
	say(words.T{De: "Datenschutzerklärung", En: "Privacy notice"}, in.Privacy)
	say(words.T{De: "Farbe der Seite", En: "Color of the page"}, in.Color)
	switch {
	case in.Page == nil:
	case *in.Page:
		out = append(out, words.T{De: "Die Seite für Kunden geht auf.", En: "The page for customers opens."}.In(who.From(ctx).Lang))
		if h, err := s.house(ctx); err == nil && (h.Imprint == "" && in.Imprint == nil || h.Privacy == "" && in.Privacy == nil) {
			out = append(out, words.T{De: "Impressum oder Datenschutzerklärung fehlen dort noch.", En: "The imprint or the privacy notice is still missing there."}.In(who.From(ctx).Lang))
		}
	default:
		out = append(out, words.T{De: "Die Seite für Kunden geht zu.", En: "The page for customers closes."}.In(who.From(ctx).Lang))
	}
	if in.Logo != nil {
		out = append(out, words.T{De: "Die Seite bekommt ein anderes Logo.", En: "The page gets another logo."}.In(who.From(ctx).Lang))
	}
	return strings.Join(out, "\n")
}

// retitle says in the log what it was that changed: "how we answer" is true of the tone alone.
func retitle(ctx context.Context, was House, in HouseIn) {
	a := store.Current(ctx)
	if a == nil {
		return
	}
	differs := func(to *string, from string) bool { return to != nil && strings.TrimSpace(*to) != from }
	switch {
	case in.Page != nil && *in.Page != was.Page && *in.Page:
		a.Title = words.T{De: "Seite für Kunden geöffnet", En: "Opened the page for customers"}
	case in.Page != nil && *in.Page != was.Page:
		a.Title = words.T{De: "Seite für Kunden geschlossen", En: "Closed the page for customers"}
	case in.Never != nil:
		a.Title = words.T{De: "Geändert, was ich nie allein tue", En: "Changed what I never do alone"}
	case differs(in.Voice, was.Voice):
	case differs(in.Color, was.Color), in.Logo != nil:
		a.Title = words.T{De: "Farbe und Logo der Seite geändert", En: "Changed the page's color and logo"}
	case differs(in.Hello, was.Hello), differs(in.Imprint, was.Imprint), differs(in.Privacy, was.Privacy):
		a.Title = words.T{De: "Seite für Kunden geändert", En: "Changed the page for customers"}
	case differs(in.About, was.About), differs(in.Website, was.Website):
		a.Title = words.T{De: "Geändert, was wir über uns sagen", En: "Changed what we say about us"}
	}
}

// houseAsShown is the house with how its page looks.
func (s *Service) houseAsShown(ctx context.Context) (House, error) {
	h, err := s.house(ctx)
	if err == nil {
		h.Brand, err = s.brand(ctx, h)
	}
	h.Name = s.Company(ctx)
	for _, x := range gate.Always() {
		h.Always = append(h.Always, x.In(who.From(ctx).Lang))
	}
	return h, err
}

// webAddress is a website's address in full; empty when it is none.
func webAddress(a string) string {
	if a = strings.TrimSpace(a); !strings.Contains(a, "://") {
		a = "https://" + a
	}
	u, err := url.Parse(a)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || !strings.Contains(u.Host, ".") {
		return ""
	}
	return u.String()
}

func notASite() error {
	return fault.Bad("Das ist keine Adresse einer Website. | | Zum Beispiel: beispiel.de", "This is not a website's address. | | For example: example.com")
}

// prompt is what the agent in a talk knows about this app.
func (s *Service) prompt(ctx context.Context) string {
	h, _ := s.house(ctx)
	n := func(q string) int { v, _ := store.One[int](ctx, s.DB, q); return v }
	return fmt.Sprintf(`This app is where customers' requests are answered. You read each request, write the answer, and send it by yourself where a person let you; the rest waits for them on the page Today. What you know stands in topics: "tell" is what customers may be told, "how" is how we go about it and never reaches a customer, "alone" says whether you answer the topic without asking.
When someone tells you a fact or a rule for answering, keep it in the topic it belongs to (changeTopic), and say in which. What holds only for some days, such as closed days or a delay, is a notice with its days (changeNotice), not a topic. When someone reports a call or a visit, put it in with createRequest, settled when they were told everything on the spot. When someone says what to answer, use tellAgent with their words, and the answer is written anew. When a customer should hear at once that someone is on it, use sendWord. When a customer should hear something they did not ask about, use writeFirst with their name; for someone new you need their mail address. To write to many at once, use answerMany.
Link what you name: a request as [Lena Vogt](#request/12), a topic as [Versand](#topic/3), with its number.
Letting yourself answer a topic alone (trustTopic) happens only when the person says so for that topic.
What the company's other apps say about a customer, such as an unpaid invoice, is for the person you speak with. Into an answer it goes only when they ask for it, only about that customer, and as their words to tellAgent.
What the company does: %s
How we write to customers: %s
Right now: %d requests wait for a person here, %d people wait for an answer, %d topics are known.
`, orElse(h.About, "not written down yet"), orElse(h.Voice, "not written down yet"), n(`SELECT count(*) FROM request WHERE state='you'`), n(`SELECT count(*) FROM request WHERE waits_since<>''`), n(`SELECT count(*) FROM topic WHERE gone=0`))
}

func orElse(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// features is what the page has to know at its start.
func (s *Service) features(ctx context.Context) map[string]any {
	h, _ := s.house(ctx)
	boxes, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM box`)
	came, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM request`)
	return map[string]any{"boxes": boxes, "started": boxes > 0 || came > 0 || h.Page, "page": h.Page, "askUrl": s.Config.URL + "/ask", "lang": s.Lang()}
}
