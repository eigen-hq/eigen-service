package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// HouseIn changes what is given.
type HouseIn struct {
	About   *string `json:"about,omitempty" jsonschema:"what the company does, in a few sentences"`
	Voice   *string `json:"voice,omitempty" jsonschema:"how we write to customers: tone, du or Sie, words we use or avoid"`
	Website *string `json:"website,omitempty"`
	Page    *bool   `json:"page,omitempty" jsonschema:"switch the public page where customers ask on or off"`
	Hello   *string `json:"hello,omitempty" jsonschema:"what that page says at the top"`
}

func (s *Service) houseOps() {
	op.Add(s.R, op.Op{Name: "getHouse", Kind: op.Read, Title: words.T{De: "Wie wir antworten", En: "How we answer"},
		About: "How the company writes to customers, what it does, and whether the public page where customers ask is on."},
		func(ctx context.Context, _ app.None) (House, error) { return s.house(ctx) })
	op.Add(s.R, op.Op{Name: "changeHouse", Kind: op.Write, Title: words.T{De: "Geändert, wie wir antworten", En: "Changed how we answer"},
		About: "Changes how the company writes to customers (tone, du or Sie, words to use or avoid), what it does, its website, or the public page. Only the given fields change. Use it when someone says how answers should sound."},
		func(ctx context.Context, in HouseIn) (House, error) {
			set := store.Set{}
			for k, v := range map[string]*string{"about": in.About, "voice": in.Voice, "website": in.Website, "hello": in.Hello} {
				if v != nil {
					set[k] = strings.TrimSpace(*v)
				}
			}
			if in.Page != nil {
				set["page"] = *in.Page
			}
			if err := s.DB.Update(ctx, "house", 1, set); err != nil {
				return House{}, err
			}
			return s.house(ctx)
		})
}

// prompt is what the agent in a talk knows about this app.
func (s *Service) prompt(ctx context.Context) string {
	h, _ := s.house(ctx)
	n := func(q string) int { v, _ := store.One[int](ctx, s.DB, q); return v }
	return fmt.Sprintf(`This app is where customers' requests are answered. You read each request, write the answer, and send it by yourself where a person let you; the rest waits for them on the page Today. What you know stands in topics: "tell" is what customers may be told, "how" is how we go about it and never reaches a customer, "alone" says whether you answer the topic without asking.
When someone tells you a fact or a rule for answering, keep it in the topic it belongs to (changeTopic), and say in which. When someone reports a call or a visit, put it in with createRequest. When someone says what to answer, use tellAgent with their words, and the answer is written anew. To write to many at once, use answerMany.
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
