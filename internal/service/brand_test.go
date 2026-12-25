package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

func TestThePageWearsTheirLook(t *testing.T) {
	w := start(t)
	w.s.App.UI = fstest.MapFS{"ask.html": {Data: []byte(`<!doctype html><html lang="de"><body>`)}, "ask.js": {Data: []byte(`color = set.color || "#16161a"`)}}
	srv := httptest.NewServer(w.s.Handler())
	defer srv.Close()
	get := func(path string) (int, http.Header, string) {
		w.Helper()
		r, err := http.Get(srv.URL + path)
		w.ok(err)
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		w.ok(err)
		return r.StatusCode, r.Header, string(b)
	}
	w.ok(w.s.DB.Update(w.ctx, "house", 1, store.Set{"page": true, "website": "https://radwerk.example"}))
	if code, _, _ := get("/ask/logo"); code != 404 {
		t.Error("a logo out of nothing")
	}
	if _, _, page := get("/ask"); strings.Contains(page, "data-color") {
		t.Error(page)
	}

	// Its website has one: the page and the button wear its color.
	_, err := w.s.keepLogo(w.ctx, "site/https://radwerk.example", "image/svg+xml", []byte(demoLogo))
	w.ok(err)
	h := do[House](w, "getHouse", nil)
	if h.Brand.Color != "#0f6b4f" || h.Brand.From != "site" || h.Brand.Logo == "" {
		t.Fatalf("%+v", h.Brand)
	}
	if _, _, page := get("/ask"); !strings.Contains(page, `<html data-color="#0f6b4f" lang="de">`) {
		t.Error(page)
	}
	if _, _, js := get("/ask.js"); !strings.Contains(js, `"#0f6b4f"`) {
		t.Error(js)
	}
	if code, head, body := get(h.Brand.Logo); code != 200 || body != demoLogo || head.Get("Content-Type") != "image/svg+xml" || !strings.Contains(head.Get("Content-Security-Policy"), "sandbox") {
		t.Error(code, head)
	}

	// Whoever wants it otherwise says so, and gets it back.
	if h = do[House](w, "changeHouse", map[string]any{"color": "E30613"}); h.Brand.Color != "#e30613" || h.Brand.From != "site" {
		t.Errorf("%+v", h.Brand)
	}
	if h = do[House](w, "changeHouse", map[string]any{"color": "none"}); h.Brand.Color != "" {
		t.Errorf("%+v", h.Brand)
	}
	f, err := w.s.Files.Put(w.ctx, "logo.svg", strings.NewReader(strings.ReplaceAll(demoLogo, "#0f6b4f", "#7a1fa2")))
	w.ok(err)
	if h = do[House](w, "changeHouse", map[string]any{"color": "", "logo": f.ID}); h.Brand.Color != "#7a1fa2" || h.Brand.From != "own" {
		t.Errorf("%+v", h.Brand)
	}
	f, err = w.s.Files.Put(w.ctx, "preise.txt", strings.NewReader("4,90 €"))
	w.ok(err)
	for _, x := range []map[string]any{{"color": `red"><script>`}, {"logo": f.ID}, {"logo": 4711}} {
		if _, err := op.Call[House](w.ctx, w.s.R, "changeHouse", x); err == nil {
			t.Errorf("%v was taken", x)
		}
	}
	if h = do[House](w, "changeHouse", map[string]any{"logo": 0}); h.Brand.Color != "#0f6b4f" {
		t.Errorf("%+v", h.Brand)
	}
}
