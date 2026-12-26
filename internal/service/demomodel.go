package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// demoModel stands in for a model in the example and in tests: it speaks the gateway's protocol, and
// think says what it answers.
type demoModel struct {
	// think gets what is asked for (sort, write, second-look, learn, gather, junk, cause, turn, others, tongue, form or talk), what the
	// house knows and the newest words, and answers a tool with its input, or only text (tool "").
	think func(q thought) (tool string, in any, text string)
	// slow is how long a thought takes, so the example feels like the real thing.
	slow time.Duration
}

type thought struct {
	what, system, text string
	tools              []string
	round              int    // tool answers since the person last spoke
	last               string // the newest tool answer
}

func (d *demoModel) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct {
		Choice   any `json:"tool_choice"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name       string `json:"name"`
				Parameters struct {
					Properties map[string]any `json:"properties"`
				} `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if _, forced := in.Choice.(map[string]any); forced || in.Choice == "required" { // as newer models do
		return &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"tool_choice: type \"tool\" and \"any\" are not supported for this model"}}`)), Request: r}, nil
	}
	var q thought
	for _, m := range in.Messages {
		var t string
		if json.Unmarshal(m.Content, &t) != nil {
			var ps []struct{ Text string }
			_ = json.Unmarshal(m.Content, &ps)
			for _, p := range ps {
				t += p.Text + "\n"
			}
		}
		switch m.Role {
		case "system":
			q.system = t
		case "user":
			t, _, _ = strings.Cut(t, "\n\n[How the cards of this talk stand now") // the kit's own note below what the person said
			q.text, q.round, q.last = t, 0, ""
		case "tool":
			q.round++
			q.last = t
		}
	}
	for _, t := range in.Tools {
		q.tools = append(q.tools, t.Function.Name)
	}
	q.what = "talk"
	if len(in.Tools) > 0 {
		has := func(k string) bool { return in.Tools[0].Function.Parameters.Properties[k] != nil }
		switch {
		case q.tools[0] == "write":
			q.what = "write"
		case q.tools[0] != "answer":
		case has("gist"):
			q.what = "sort"
		case has("statements"):
			q.what = "second-look"
		case has("keep"):
			q.what = "learn"
		case has("real"):
			q.what = "junk"
		case has("cause"):
			q.what = "cause"
		case has("topics"):
			q.what = "gather"
		case has("corrected"):
			q.what = "correct"
		case has("translation"):
			q.what = "tongue"
		case has("tell"):
			q.what = "turn"
		case has("same"):
			q.what = "others"
		case has("text"):
			q.what = "translate"
		case has("fields"):
			q.what = "form"
		}
	}
	if d.slow > 0 && q.what != "second-look" { // nobody watches that one, and the example has many answers to begin with
		select {
		case <-time.After(d.slow):
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	tool, args, text := d.think(q)
	delta := map[string]any{"content": text}
	if tool != "" {
		a, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		delta["tool_calls"] = []any{map[string]any{"index": 0, "id": fmt.Sprintf("c%d", len(in.Messages)), "type": "function", "function": map[string]any{"name": tool, "arguments": string(a)}}}
	}
	c, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}, "usage": map[string]int{"prompt_tokens": len(raw) / 4, "completion_tokens": 100}})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(c) + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}
