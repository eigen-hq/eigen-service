package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
)

// others puts tools of other apps behind a gateway: what each answers to a text.
func (w *world) others(tools map[string]func(text string) any) {
	gate := mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil)
	for name, f := range tools {
		gate.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var in struct{ Text string }
			_ = json.Unmarshal(r.Params.Arguments, &in)
			return &mcp.CallToolResult{StructuredContent: f(in.Text)}, nil
		})
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return gate }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"t","expires_in":300}`)
	})
	srv := httptest.NewServer(mux)
	w.Cleanup(srv.Close)
	w.s.Cell.Tools, w.s.Cell.TokenURL = srv.URL+"/mcp", srv.URL+"/token"
	w.s.Cell.Token = func(context.Context, string) (string, error) { return "mine", nil }
}

// S-98: "a request for Hotel Adler" works also when only the CRM or the ERP knows them, and never by guessing.
func TestWhomOnlyTheOtherAppsKnow(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	ai := aide{w}
	refused := func(said, code, says string) {
		t.Helper()
		err := ai.run(ai.as(), "createRequest", map[string]any{"customer": said, "text": "Fragt nach dem Preis"}, nil)
		if f := fault.Of(err); err == nil || f.Code != code || !strings.Contains(f.Says.De, says) {
			t.Fatalf("%s: %v", said, err)
		}
	}
	refused("Hotel Adler", "no-such-customer", "kenne ich hier nicht") // no other app is there, and none is spoken of
	type m = map[string]any
	w.others(map[string]func(string) any{
		"crm_findPeople": func(text string) any {
			all := []m{{"name": "Eva Brandt", "company": "Hotel Adler", "mails": []string{"eva@adler.example"}, "call": "0341 1"}, {"name": "Jan Reuter", "company": "Werft 9", "mails": []string{"jan@werft.example", "reuter@werft.example"}},
				{"name": "Ida Reuter", "company": "Werft 9", "mails": []string{"ida@werft.example"}}, {"name": "Udo Alt", "company": "Werft 9", "mails": []string{"udo@werft.example"}, "left": "2026-01-01"}}
			var out []m
			for _, p := range all {
				if raw, _ := json.Marshal(p); strings.Contains(strings.ToLower(string(raw)), strings.ToLower(text)) {
					out = append(out, p)
				}
			}
			return m{"people": out}
		},
		"crm_findCompanies": func(text string) any {
			if strings.Contains("café kurz", strings.ToLower(text)) {
				return m{"companies": []m{{"name": "Café Kurz", "phone": "0341 777"}}}
			}
			return m{"companies": []m{}}
		},
		"erp_listPartners": func(text string) any {
			if strings.Contains("hotel adler", strings.ToLower(text)) {
				return m{"partners": []m{{"name": "Hotel Adler", "email": "info@adler.example"}, {"name": "Tom Adler", "email": "tom@wir.example", "staff": true}}}
			}
			return m{"partners": []m{}}
		},
	})
	// Two who are called so are asked about, and whoever left the company is none of them.
	refused("Reuter", "which-customer", "Jan Reuter, Werft 9 (jan@werft.example), Ida Reuter, Werft 9 (ida@werft.example)")
	refused("Udo Alt", "no-such-customer", "die anderen Apps auch nicht")
	for _, x := range []struct{ said, name, mail, company, phone string }{
		{"Hotel Adler", "Hotel Adler", "info@adler.example", "", ""}, // called exactly so
		{"Frau Brandt", "Eva Brandt", "eva@adler.example", "Hotel Adler", "0341 1"},
		{"reuter@werft.example", "Jan Reuter", "reuter@werft.example", "Werft 9", ""}, // at the address they named
		{"Café Kurz", "Café Kurz", "", "Café Kurz", "0341 777"},
		{"neu@kunde.example", "", "neu@kunde.example", "", ""}, // nobody knows them: they are new
	} {
		var r Request
		ai.do("createRequest", map[string]any{"customer": x.said, "text": "Fragt nach dem Preis"}, &struct{ ID *int64 }{&r.ID})
		r = do[Whole](w, "getRequest", map[string]any{"request": r.ID}).Request
		if c, err := w.s.customer(w.ctx, r.Customer); err != nil || c.Name != x.name || c.Email != x.mail || c.Company != x.company || c.Phone != x.phone {
			t.Errorf("%s: %v %+v", x.said, err, c)
		}
	}
	// The same where we write first, and what is found opens from the cell's one search.
	ai.do("writeFirst", map[string]any{"customer": "Ida Reuter", "say": "Das Rad ist fertig."}, nil)
	var found struct {
		Requests []struct{ URL string }
	}
	if ai.do("findRequests", map[string]any{"text": "Ida Reuter"}, &found); len(found.Requests) == 0 || !strings.HasPrefix(found.Requests[0].URL, "/to/request/") {
		t.Fatalf("%+v", found)
	}
	// Nobody at work, nobody's rights: the app itself looks nowhere.
	if l, asked := w.s.inOtherApps(who.With(w.ctx, who.App(who.Auto, "de")), "Hotel Adler"); asked || len(l) != 0 {
		t.Fatal(l, asked)
	}
}
