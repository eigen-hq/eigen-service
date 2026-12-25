package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
)

// People and their assistants call things by name: Lena's request, the topic Versand. Where a name can mean
// only one thing here, it is as good as its number; else the answer says which there are.

func (s *Service) naming() {
	s.R.Named("topic", "title", s.topicCalled)
	s.R.Named("customer", "name or mail address", s.customerCalled)
	s.R.Named("request", "#12, or the customer when they have one open", s.requestCalled)
}

// number reads #12 and what stands in a link, such as topic/12.
func number(said, kind string) int64 {
	n, _ := strconv.ParseInt(strings.TrimPrefix(strings.TrimLeft(said, "#"), kind+"/"), 10, 64)
	return n
}

// called is one thing with a name.
type called struct {
	ID    int64
	Name  string
	Email string
	About string
}

// byName finds what is called so: exactly, else as a part of it.
func byName(all []called, said string) []called {
	ws := strings.Fields(said)
	for len(ws) > 1 && polite[strings.ToLower(ws[0])] { // Frau Vogt
		ws = ws[1:]
	}
	f := table.Fold(strings.Join(ws, " "))
	if f == "" {
		return nil
	}
	is := func(c called) bool {
		return table.Fold(c.Name) == f || strings.EqualFold(c.Email, strings.TrimSpace(said))
	}
	if out := slices.DeleteFunc(slices.Clone(all), func(c called) bool { return !is(c) }); len(out) > 0 {
		return out
	}
	if out := slices.DeleteFunc(slices.Clone(all), func(c called) bool { return !strings.Contains(table.Fold(c.Name), f) }); len(out) > 0 {
		return out
	}
	return slices.DeleteFunc(slices.Clone(all), func(c called) bool { return c.Email != "" || plural(table.Fold(c.Name)) != plural(f) }) // the topic, said for many
}

// list names a few of them with their numbers.
func list(cs []called) string {
	var out []string
	for _, c := range cs[:min(len(cs), 8)] {
		out = append(out, fmt.Sprintf("%s (%d)", strings.TrimSpace(c.Name+" "+c.About), c.ID))
	}
	if len(cs) > 8 {
		out = append(out, "…")
	}
	return strings.Join(out, ", ")
}

func (s *Service) topicCalled(ctx context.Context, said string) (int64, error) {
	if n := number(said, "topic"); n != 0 {
		return n, nil
	}
	all, err := store.All[called](ctx, s.DB, `SELECT id, title AS name, '' AS email, '' AS about FROM topic WHERE gone=0 ORDER BY title`)
	if err != nil {
		return 0, err
	}
	switch l := byName(all, said); len(l) {
	case 1:
		return l[0].ID, nil
	case 0:
		return 0, fault.New(404, "no-such-topic", "Ein Thema „"+first(said, 60)+"“ gibt es nicht. | "+nearly(all, said).De+" | Sieh nach, wie sie heißen.", "There is no topic “"+first(said, 60)+"”. | "+nearly(all, said).En+" | See what they are called.").Then("listTopics")
	default:
		return 0, fault.New(409, "which-topic", "Welches Thema ist gemeint? | „"+first(said, 60)+"“ passt auf mehrere: "+list(l)+". | Nimm die Nummer.", "Which topic is meant? | “"+first(said, 60)+"” fits several: "+list(l)+". | Take its number.")
	}
}

func (s *Service) customerCalled(ctx context.Context, said string) (int64, error) {
	if n := number(said, "customer"); n != 0 {
		return n, nil
	}
	all, err := store.All[called](ctx, s.DB, `SELECT id, name, email, email AS about FROM customer ORDER BY id DESC`)
	if err != nil {
		return 0, err
	}
	switch l := byName(all, said); len(l) {
	case 1:
		return l[0].ID, nil
	case 0:
		return 0, fault.New(404, "no-such-customer", "„"+first(said, 60)+"“ kenne ich hier nicht. | "+nearly(all, said).De+" | Such mit einem Teil des Namens oder der Mailadresse.", "I do not know “"+first(said, 60)+"” here. | "+nearly(all, said).En+" | Look with a part of the name or the mail address.").Then("findCustomers")
	default:
		return 0, fault.New(409, "which-customer", "Wer ist gemeint? | „"+first(said, 60)+"“ passt auf mehrere: "+list(l)+". | Nimm die Nummer oder die Mailadresse.", "Who is meant? | “"+first(said, 60)+"” fits several: "+list(l)+". | Take the number or the mail address.")
	}
}

func (s *Service) requestCalled(ctx context.Context, said string) (int64, error) {
	if n := number(said, "request"); n != 0 {
		return n, nil
	}
	all, err := store.All[called](ctx, s.DB, `SELECT r.id, c.name, c.email, '„'||r.gist||'“' AS about FROM request r JOIN customer c ON c.id=r.customer
		WHERE r.joined=0 AND r.state IN ('working','you','waiting') ORDER BY r.last_at DESC`)
	if err != nil {
		return 0, err
	}
	switch l := byName(all, said); len(l) {
	case 1:
		return l[0].ID, nil
	case 0:
		return 0, fault.New(404, "nothing-open", "Von „"+first(said, 60)+"“ ist gerade nichts offen. | "+nearly(all, said).De+" | Such in allen Anfragen, auch in den abgeschlossenen.", "Nothing of “"+first(said, 60)+"” is open right now. | "+nearly(all, said).En+" | Look through all requests, the closed ones too.").Then("findRequests")
	default:
		return 0, fault.New(409, "which-request", "Welche Anfrage ist gemeint? | Auf „"+first(said, 60)+"“ passen mehrere: "+list(l)+". | Nimm die Nummer.", "Which request is meant? | “"+first(said, 60)+"” fits several: "+list(l)+". | Take its number.")
	}
}
