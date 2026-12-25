package service

import (
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/mail"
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
