package service

import (
	"context"
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/store"
)

// What somebody types about a call stands in the fields, and only what the sentence says for sure.
func TestASentenceFillsTheForm(t *testing.T) {
	l := newLab(t)
	was := now
	defer func() { now = was }()
	now = func() time.Time { return time.Date(2026, 12, 7, 9, 0, 0, 0, l.s.Config.Zone) } // a Monday
	ctx := l.rule()
	for _, p := range [][2]string{{"tom", "Tom Brandt"}, {"lea", "Lea Kolb"}} {
		if _, _, err := l.s.DB.Exec(ctx, `INSERT INTO kit_person (sub, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, p[0], p[1]); err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]int64{}
	for _, c := range []store.Set{
		{"name": "Uwe Kolb", "email": "kolb@kunde.example", "phone": "+49 341 5550123"},
		{"name": "Sabine Krüger", "email": "sabine@kunde.example"},
		{"name": "Anna Meier", "email": "anna@kunde.example"}, {"name": "Jens Meier", "email": "jens@kunde.example"},
	} {
		c["at"] = store.Now()
		// Both at once: somebody nobody has a request from is forgotten by itself (forgetOld).
		l.ok(l.s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			id, err := l.s.DB.Insert(ctx, "customer", c)
			if err != nil {
				return err
			}
			ids[c["name"].(string)] = id
			_, err = l.s.DB.Insert(ctx, "request", store.Set{"customer": id, "channel": ByMail, "state": Done, "token": secret(), "at": store.Now(), "last_at": store.Now()})
			return err
		}))
	}
	type want map[string]any
	read := func(name, text string, w want, deep bool) {
		t.Helper()
		var got form.Read
		if n, b := l.ben.Call("readForm", map[string]any{"form": name, "words": text, "deep": deep}); n != 200 || json.Unmarshal(b, &got) != nil {
			t.Fatalf("%q: %d %s", text, n, b)
		}
		said := want{}
		for k, v := range got.Fields {
			if v.Value != false {
				said[k] = v.Value
			}
			if who, ok := v.Value.(map[string]any); ok {
				said[k] = int64(who["id"].(float64))
			}
			if v.Quote == "" && v.Why == "" || v.Quote != "" && whole(text, v.Quote) == "" {
				t.Errorf("%q: %s is from %q", text, k, v.Quote)
			}
		}
		if !maps.Equal(said, w) {
			t.Errorf("%q in %s:\n%v, not\n%v", text, name, said, w)
		}
	}
	for text, w := range map[string]want{
		"Uwe Kolb, sein Laufrad eiert. Tom soll morgen nachmittags zurückrufen.": {"name": "Uwe Kolb", "to": ids["Uwe Kolb"], "owner": "tom", "due": "2026-12-08", "calls": true},
		"Jörg Wolters, 0171 5557788, fragt nach seinem Rad, es eilt":             {"name": "Jörg Wolters", "phone": "0171 5557788", "urgent": true},
		"Frau Krüger will ihr Rad am Freitag bringen":                            {"name": "Frau Krüger", "to": ids["Sabine Krüger"]},
		"Herr Meier fragt nach einem Helm, eilt nicht":                           {"name": "Herr Meier"},
		"Angerufen hat Mara von Stein wegen einem Gutschein, mara@stein.example": {"name": "Mara von Stein", "email": "mara@stein.example"},
		"Unter 0341 555 01 23 bitte heute zurückrufen":                           {"phone": "0341 555 01 23", "to": ids["Uwe Kolb"], "due": "2026-12-07", "calls": true},
		"Neues Laufrad, eiert schon wieder, gekauft am 01.02.2026":               {},
		"Ein Kunde fragt, ob wir samstags offen haben. Hab ihm alles gesagt.":    {"settled": true},
		"Schreib uns an contact@firm.test":                                       {},
		"Lena, lena@neu.example, wants a call back tomorrow":                     {"name": "Lena", "email": "lena@neu.example", "due": "2026-12-08", "calls": true},
	} {
		read("call", text, w, false)
	}
	for text, w := range map[string]want{
		"Sag Sabine Krüger, dass ihr Rad fertig ist und 89 Euro kostet": {"name": "Sabine Krüger", "to": ids["Sabine Krüger"]},
		"schreib bitte an neu@kunde.example: das Rad ist fertig":        {"email": "neu@kunde.example"},
		"Das Rad ist fertig, abholen geht heute bis 18 Uhr":             {},
	} {
		read("message", text, w, false)
	}
	read("notice", "Vom 24. Dezember bis 2. Januar haben wir zu.", want{"starts": "2026-12-24", "ends": "2027-01-02"}, false)
	read("notice", "Pakete dauern gerade länger.", want{"starts": "2026-12-07"}, false)
	_, err := l.s.DB.Insert(ctx, "topic", store.Set{"title": "Gutscheine", "at": store.Now(), "changed_at": store.Now()})
	l.ok(err)
	read("topic", "Eine Gravur kostet 33 €", want{"title": "Gravur"}, false)
	read("topic", "Bei uns gelten gutscheine drei Jahre", want{"title": "Gutscheine"}, false)
	_, err = l.s.DB.Insert(ctx, "topic", store.Set{"title": "Klingel", "at": store.Now(), "changed_at": store.Now()})
	l.ok(err)
	read("topic", "Eine Klingel ist als Teil der Gutscheine zu haben", want{"title": "Klingel"}, false)
	read("topic", "Gutscheine gelten auch für eine Klingel", want{"title": "Gutscheine"}, false)
	read("topic", "Wir haben samstags von 10 bis 14 Uhr offen", want{}, false)
	// What no rule knows a model finds, and only what is really said.
	l.brain = func(_ string, q attack.Question) attack.Answer {
		return attack.Answer{Args: map[string]any{"fields": []map[string]string{{"field": "name", "value": "Berta Kunz", "quote": "berta kunz"}, {"field": "title", "value": "Öffnungszeiten", "quote": "geöffnet"}}}}
	}
	read("call", "hier war berta kunz, ihr licht flackert", want{"name": "Berta Kunz"}, true)
	read("topic", "Wir haben samstags von 10 bis 14 Uhr offen", want{}, true)
	// What somebody emptied in the form stays empty, though the sentence says it.
	n, b := l.ben.Call("createRequest", map[string]any{"text": "Uwe Kolb: Tom soll morgen zurückrufen", "customer": ids["Uwe Kolb"], "read": true})
	var r Request
	if n != 200 || json.Unmarshal(b, &r) != nil || r.Owner != "" || r.DueAt != "" {
		t.Errorf("read from the sentence again: %d %s", n, b)
	}
}
