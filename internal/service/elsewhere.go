package service

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// "Take down a request for Hotel Adler": whoever says so means somebody the company knows, not somebody this app
// knows. So whom nobody has written from here yet is looked up where they stand, as the person who asks and with that
// person's rights. Any app that offers findPeople, findCompanies or listPartners will do, and none is needed (S-98).

// Whom is a customer as people name them: the number here, a name, or a mail address.
type Whom string

// UnmarshalJSON takes the number as it is.
func (w *Whom) UnmarshalJSON(b []byte) error {
	if b = bytes.TrimSpace(b); len(b) == 0 || b[0] != '"' {
		if *w = Whom(b); *w == "null" || *w == "0" {
			*w = ""
		}
		return nil
	}
	return json.Unmarshal(b, (*string)(w))
}

func whom(r *op.Registry) {
	op.Shape[Whom](r, &jsonschema.Schema{Types: []string{"integer", "string"}})
}

// somebodyNamed is who is meant: a customer here, else somebody the other apps know or an address, still without a number.
func (s *Service) somebodyNamed(ctx context.Context, w Whom) (Customer, error) {
	said := strings.TrimSpace(string(w))
	if said == "" {
		return Customer{}, nil
	}
	id, err := s.customerCalled(ctx, said)
	if err == nil {
		return s.customer(ctx, id)
	}
	if fault.Of(err).Code != "no-such-customer" {
		return Customer{}, err
	}
	a := letter.Address(said)
	l, asked := s.inOtherApps(ctx, orElse(a.Address, said))
	switch {
	case len(l) == 1:
		return l[0], nil
	case a.Address != "": // whoever has it is new here
		return Customer{Name: a.Name, Email: a.Address}, nil
	case len(l) > 1:
		var names []string
		for _, c := range l[:min(len(l), 6)] {
			names = append(names, c.introduced())
		}
		return Customer{}, fault.New(409, "which-customer", "Wer ist gemeint? | Zu „"+first(said, 60)+"“ kenne ich mehrere: "+strings.Join(names, ", ")+". | Nimm die Mailadresse.",
			"Who is meant? | For “"+first(said, 60)+"” I know several: "+strings.Join(names, ", ")+". | Take the mail address.")
	case asked:
		f := fault.Of(err)
		near := func(says string) string { return strings.TrimSpace(strings.Split(says, "|")[1]) }
		return Customer{}, fault.New(404, f.Code, "„"+first(said, 60)+"“ kenne ich nicht, und die anderen Apps auch nicht. | "+near(f.Says.De)+" | Ist jemand neu, sag mir Name und Mailadresse oder Telefon (name, email, phone).",
			"I do not know “"+first(said, 60)+"”, and neither do the other apps. | "+near(f.Says.En)+" | For somebody new, give the name and a mail address or phone number (name, email, phone).").Then("findCustomers")
	}
	return Customer{}, err
}

// introduced names somebody in a list of several.
func (c Customer) introduced() string {
	n := c.Name
	if c.Company != "" && c.Company != c.Name {
		n += ", " + c.Company
	}
	if c.Email != "" {
		n += " (" + c.Email + ")"
	}
	return n
}

// inOtherApps looks for somebody in the cell's other apps, as the person at work. asked: at least one of them answered.
// Whatever goes wrong there, work goes on without.
func (s *Service) inOtherApps(ctx context.Context, said string) (out []Customer, asked bool) {
	if s.Cell.Tools == "" || who.From(ctx).Sub == "" || len([]rune(said)) < 3 {
		return nil, false
	}
	said = justName(said)
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	all, err := s.Cell.OtherTools(ctx)
	if err != nil {
		s.Log.Warn("the other apps' tools", "error", err)
		return nil, false
	}
	var people struct {
		People []struct {
			Name    string   `json:"name"`
			Company string   `json:"company"`
			Mails   []string `json:"mails"`
			Call    string   `json:"call"`
			Lang    string   `json:"lang"`
			Left    string   `json:"left"`
		} `json:"people"`
	}
	var firms struct {
		Companies []struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		} `json:"companies"`
	}
	var partners struct {
		Partners []struct {
			Name  string `json:"name"`
			Email string `json:"email"`
			Staff bool   `json:"staff"`
		} `json:"partners"`
	}
	var asks sync.WaitGroup
	var mu sync.Mutex
	ask := func(tool string, into any) {
		i := slices.IndexFunc(all, func(t cell.Tool) bool { return strings.HasSuffix(t.Name, "_"+tool) })
		if i < 0 {
			return
		}
		asks.Go(func() {
			if err := s.Cell.Use(ctx, all[i].Name, map[string]any{"text": said}, into); err != nil {
				s.Log.Warn("another app", "tool", all[i].Name, "error", err)
				return
			}
			mu.Lock()
			asked = true
			mu.Unlock()
		})
	}
	ask("findPeople", &people)
	ask("findCompanies", &firms)
	ask("listPartners", &partners)
	asks.Wait()

	add := func(c Customer) {
		c.Email = strings.ToLower(strings.TrimSpace(c.Email))
		if i := slices.IndexFunc(out, func(o Customer) bool {
			return o.Email == c.Email && (c.Email != "" || table.Fold(o.Name) == table.Fold(c.Name))
		}); i < 0 {
			out = append(out, c)
		}
	}
	for _, p := range people.People {
		if p.Left != "" || !fits(said, p.Name, p.Company, strings.Join(p.Mails, " ")) {
			continue
		}
		c := Customer{Name: p.Name, Company: p.Company, Phone: p.Call, Lang: p.Lang}
		if len(p.Mails) > 0 {
			c.Email = p.Mails[0]
		}
		if i := slices.IndexFunc(p.Mails, func(m string) bool { return strings.EqualFold(m, said) }); i >= 0 {
			c.Email = p.Mails[i] // the one they named
		}
		add(c)
	}
	for _, p := range partners.Partners {
		if !p.Staff && fits(said, p.Name, p.Email) {
			add(Customer{Name: p.Name, Email: p.Email})
		}
	}
	for _, f := range firms.Companies {
		if fits(said, f.Name) && !slices.ContainsFunc(out, func(c Customer) bool {
			return c.Email != "" && table.Fold(orElse(c.Company, c.Name)) == table.Fold(f.Name)
		}) {
			add(Customer{Name: f.Name, Company: f.Name, Phone: f.Phone})
		}
	}
	// Who is called exactly so is meant, and whoever can be written to rather than who cannot.
	for _, better := range []func(c Customer) bool{
		func(c Customer) bool { return strings.EqualFold(c.Email, said) },
		func(c Customer) bool { return c.Email != "" && table.Fold(c.Name) == table.Fold(said) },
		func(c Customer) bool { return c.Email != "" },
	} {
		if l := slices.DeleteFunc(slices.Clone(out), func(c Customer) bool { return !better(c) }); len(l) > 0 {
			return l, asked
		}
	}
	return out, asked
}

// fits says whether every word somebody said stands in one of these.
func fits(said string, in ...string) bool {
	return slices.ContainsFunc(in, func(x string) bool {
		x = table.Fold(x)
		for _, w := range strings.Fields(said) {
			if !strings.Contains(x, table.Fold(w)) {
				return false
			}
		}
		return x != ""
	})
}

// justName is a name without its Frau or Herr.
func justName(said string) string {
	ws := strings.Fields(said)
	for len(ws) > 1 && polite[strings.ToLower(ws[0])] {
		ws = ws[1:]
	}
	return strings.Join(ws, " ")
}
