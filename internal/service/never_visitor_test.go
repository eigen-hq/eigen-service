package service

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/who"
)

// Whoever comes to the page for customers is nobody of the company, and never the app itself: having no name opens
// them no file that is somebody's own.
func TestAVisitorIsNeverTheAppItself(t *testing.T) {
	w := start(t)
	ctx := visitor(httptest.NewRequest("GET", "/ask", nil))
	if me := who.From(ctx); me.Via != who.Visitor || me.Via.Hand() || me.Admin || me.Sub != "" {
		t.Fatalf("%+v", me)
	}
	alone, err := w.s.Files.Put(who.With(w.ctx, who.Person{Sub: "ada", Via: who.Page}), "plan.txt", strings.NewReader("Nur für mich."))
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{ctx, who.With(w.ctx, who.Person{}), who.With(w.ctx, who.Person{Via: who.Page})} {
		if err := w.s.mayFile(ctx, alone); err == nil {
			t.Fatalf("%+v opens what is somebody's own", who.From(ctx))
		}
	}
	if err := w.s.mayFile(w.s.rule(w.ctx), alone); err != nil {
		t.Fatal(err)
	}
}
