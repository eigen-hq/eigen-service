package service

import (
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// A mailbox the cell made a moment ago is not at its mail server yet: that is no fault. And one that takes
// the place of another starts with nothing of it.
func TestANewMailbox(t *testing.T) {
	w := start(t)
	w.s.Demo = false
	w.s.Cell.Post = &mail.Box{IMAP: mail.Server{Host: "127.0.0.1", Port: 1, TLS: "none"}}
	keep := func(address string) Box {
		b, err := w.s.keepBox(w.ctx, store.Set{"address": address, "name": "Radwerk", "place": "cell", "at": store.Now()})
		w.ok(err)
		return b
	}
	a := keep("kontakt@firma.example")
	w.s.watch(w.ctx, a, false)
	if b, _ := w.s.box(w.ctx, a.ID); b.Fault != nil {
		t.Fatalf("a mailbox a moment old: %+v", b.Fault)
	}
	w.ok(w.s.DB.Update(w.ctx, "box", a.ID, store.Set{"at": store.Time(time.Now().Add(-time.Hour))}))
	a, _ = w.s.box(w.ctx, a.ID)
	w.s.watch(w.ctx, a, false)
	if b, _ := w.s.box(w.ctx, a.ID); b.Fault == nil {
		t.Fatal("an old one that cannot be read says so")
	}
	if b := keep("kontakt@firma.example"); b.ID != a.ID || b.Fault != nil {
		t.Fatalf("connected again: %+v", b)
	}
	w.s.watch(w.ctx, a, false) // it still has the old one in hand
	do[Box](w, "disconnectBox", map[string]any{"box": a.ID})
	if b := keep("service@firma.example"); b.ID == a.ID || b.Fault != nil {
		t.Fatalf("the next one: %+v", b)
	}
}

// A slip in the address is asked about before anything is tried with the password.
func TestASlipInTheMailbox(t *testing.T) {
	w := start(t)
	_, err := op.Call[Box](w.ctx, w.s.R, "connectBox", map[string]any{"address": "petra@gmx.dee", "password": "geheim"})
	if f := fault.Of(err); f.Code != "address-meant" || f.Raw.Error() != "petra@gmx.de" {
		t.Fatalf("%v", err)
	}
}

// The log says what changed, not always that we sound different.
func TestTheLogSaysWhatChanged(t *testing.T) {
	w := start(t)
	for _, x := range []struct {
		in   map[string]any
		says string
	}{
		{map[string]any{"page": true}, "Seite für Kunden geöffnet"},
		{map[string]any{"page": false}, "Seite für Kunden geschlossen"},
		{map[string]any{"color": "#0b7a55"}, "Farbe und Logo der Seite geändert"},
		{map[string]any{"voice": "Per du"}, "Geändert, wie wir antworten"},
		{map[string]any{"about": "Räder", "voice": "Per du"}, "Geändert, was wir über uns sagen"},
	} {
		do[House](w, "changeHouse", x.in)
		if got, err := store.One[string](w.ctx, w.s.DB, `SELECT title_de FROM kit_act ORDER BY id DESC LIMIT 1`); err != nil || got != x.says {
			t.Errorf("%v: %q, %v", x.in, got, err)
		}
	}
}
