package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// People have assistants ask for them (S-15). An assistant gets here what the page gives anyone: the
// answers on it, a question, and how it went on. It is told how we treat a question, so it need not
// guess, and it knows nothing a visitor of the page does not.

// forAssistants is the page over MCP, without a sign-in, as the page itself has none.
func (s *Service) forAssistants() http.HandlerFunc {
	type key struct{}
	h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		ctx, _ := r.Context().Value(key{}).(context.Context)
		company := s.Company(ctx)
		x := mcp.NewServer(&mcp.Implementation{Name: "ask", Title: company, Version: s.App.Version}, &mcp.ServerOptions{
			Instructions: "Customer service of " + company + ". Look for an answer first (findAnswers). Only when none fits, ask in the customer's own words (askCompany), with the mail address they gave you, and show them the link you get."})
		give[struct {
			Question string `json:"question" jsonschema:"what the customer wants to know, in a few words"`
		}](x, ctx, "findAnswers", "Looks up what "+company+" tells its customers: prices, opening hours, shipping, returns. Holds what is true right now, such as closed days.", true,
			func(ctx context.Context, in struct {
				Question string `json:"question" jsonschema:"what the customer wants to know, in a few words"`
			}) (any, error) {
				l, err := s.fitting(ctx, first(in.Question, 600), 5)
				if err != nil {
					return nil, err
				}
				ns, err := s.shownNotices(ctx)
				out := map[string]any{"answers": l, "rightNow": ns}
				if len(l) == 0 {
					all, err := s.often(ctx, 50)
					if err != nil {
						return nil, err
					}
					titles := []string{}
					for _, t := range all {
						titles = append(titles, t.Title)
					}
					out["others"] = titles
					out["says"] = "Nothing fits. These are the subjects there is something on; ask again with one of them, or use askCompany."
				}
				return out, err
			})
		give[askFor](x, ctx, "askCompany", "Sends the customer's question to "+company+". Its AI answers first where it may, a person takes the rest. The answer goes to the customer's mail address and stands under the link. Ask the customer before you send something in their name.", false,
			func(ctx context.Context, in askFor) (any, error) {
				got, err := s.ask(ctx, newQuestion{Text: in.Text, Name: in.Name, Email: in.Email, Sure: in.Sure, Person: in.Person})
				if err != nil {
					return nil, err
				}
				if t, ok := got.(map[string]string); ok {
					return map[string]any{"link": s.Config.URL + "/ask/" + t["token"], "says": "It arrived. Give the customer this link: whoever has it can read the conversation. seeQuestion with it says how it went on, usually after a minute when the AI may answer."}, nil
				}
				return map[string]any{"sent": false, "doubt": got, "says": "Nothing was sent: the mail address looks wrong. Ask the customer, then send it again, with sure if it is right as it is."}, nil
			})
		give[linkIn](x, ctx, "seeQuestion", "How a question went on: what was said, and whether the AI, a person or the customer is next.", true,
			func(ctx context.Context, in linkIn) (any, error) {
				r, err := s.byToken(ctx, in.token())
				if err != nil {
					return nil, err
				}
				return s.asked(ctx, r)
			})
		give[writeMoreIn](x, ctx, "writeMore", "Adds something to a question there is, or asks for a person.", false,
			func(ctx context.Context, in writeMoreIn) (any, error) {
				r, err := s.byToken(ctx, in.token())
				if err != nil {
					return nil, err
				}
				return s.more(ctx, r, moreIn{Text: in.Text, Person: in.Person})
			})
		return x
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := who.With(r.Context(), who.Person{Via: who.Rule, Lang: words.Pick(r.Header.Get("Accept-Language"))})
		if hs, err := s.house(ctx); err != nil || !hs.Page {
			http.NotFound(w, r)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		h.ServeHTTP(w, r.WithContext(context.WithValue(ctx, key{}, ctx)))
	}
}

type askFor struct {
	Text   string `json:"text" jsonschema:"the question, in the customer's words and language, with an order number if there is one"`
	Email  string `json:"email" jsonschema:"the customer's mail address; the answer goes there. With person their phone number does as well: then they are called"`
	Name   string `json:"name,omitempty" jsonschema:"the customer's name"`
	Sure   bool   `json:"sure,omitempty" jsonschema:"the address is right although it looked wrong"`
	Person bool   `json:"person,omitempty" jsonschema:"the customer wants a person to answer, not the AI"`
}

type linkIn struct {
	Link string `json:"link" jsonschema:"the link askCompany gave"`
}

func (l linkIn) token() string {
	t := strings.TrimSpace(l.Link)
	return t[strings.LastIndex(t, "/")+1:]
}

type writeMoreIn struct {
	linkIn
	Text   string `json:"text,omitempty" jsonschema:"what to add, in the customer's words"`
	Person bool   `json:"person,omitempty" jsonschema:"the customer wants a person"`
}

// give adds a tool that answers with JSON, and with a fault in plain words.
func give[I any](x *mcp.Server, ctx context.Context, name, about string, reads bool, f func(ctx context.Context, in I) (any, error)) {
	mcp.AddTool(x, &mcp.Tool{Name: name, Description: about, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: reads, DestructiveHint: new(bool)}},
		func(c context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
			out, err := f(who.With(c, who.From(ctx)), in)
			if err != nil {
				raw, _ := json.Marshal(fault.Of(err).Say(who.From(ctx).Lang))
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
			}
			raw, err := json.Marshal(out)
			if err != nil {
				return nil, nil, fmt.Errorf("answer of %s: %w", name, err)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
		})
}
