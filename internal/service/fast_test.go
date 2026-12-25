package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

// A year and a half of a shop with a hundred requests a day: the pages open at once all the same, and
// what runs by itself every few minutes costs next to nothing. The limits are ten times what it takes.
func TestStaysFast(t *testing.T) {
	w := start(t)
	first := w.topic("Versand", shipping, true).ID
	for range 19 {
		w.topic("Noch ein Thema", shipping, true)
	}
	const many = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<50000), d AS (SELECT i, strftime('%Y-%m-%dT%H:%M:%fZ','now','-'||((50000-i)*15)||' minutes') AS at FROM n) `
	w.ok(w.s.DB.Do(w.ctx, func(ctx context.Context, _ *store.Tx) error {
		for _, q := range []string{
			`INSERT INTO customer (id,name,email,at) ` + many + `SELECT i,'Kunde '||i,'k'||i||'@kunde.example',at FROM d WHERE i<=10000`,
			`INSERT INTO request (id,customer,channel,gist,state,topic,token,at,last_at,answered_at,done_at) ` + many + `SELECT i,i%10000+1,'mail','Fragt nach Paket '||i,'done',?+i%20,'t'||i,at,at,at,at FROM d`,
			`INSERT INTO message (request,dir,author,text,at) ` + many + `SELECT i,'in','customer','Hallo, wo ist mein Paket? Es ist seit Tagen unterwegs, und niemand sagt mir, was los ist.',at FROM d`,
			`INSERT INTO message (request,dir,author,text,draft,state,topic,at) ` + many + `SELECT i,'out',CASE i%3 WHEN 0 THEN 'person' ELSE 'agent' END,'Hallo, es kommt morgen an.','Hallo, es kommt morgen an.','sent',?+i%20,at FROM d`,
			`INSERT INTO x_find (kind,id,text) ` + many + `SELECT 'request',i,'Fragt nach Paket '||i FROM d`,
		} {
			var args []any
			if strings.Contains(q, "?+") {
				args = []any{first}
			}
			if _, _, err := w.s.DB.Exec(ctx, q, args...); err != nil {
				return err
			}
		}
		return nil
	}))
	type fast struct {
		name  string
		limit time.Duration
		do    func()
	}
	see := func(name string, limit time.Duration, in map[string]any) fast {
		return fast{name, limit, func() { do[any](w, name, in) }}
	}
	run := func(name string, limit time.Duration, f func(context.Context) error) fast {
		return fast{name, limit, func() { w.ok(f(w.ctx)) }}
	}
	for _, f := range []fast{
		see("getToday", 400*time.Millisecond, map[string]any{}),
		see("findRequests", 50*time.Millisecond, map[string]any{}),
		see("findRequests", 900*time.Millisecond, map[string]any{"text": "Paket 4711"}),
		see("getNumbers", 3*time.Second, map[string]any{"from": time.Now().AddDate(-1, 0, 0).Format(time.DateOnly)}),
		see("listTopics", 600*time.Millisecond, map[string]any{}),
		see("getTopic", 200*time.Millisecond, map[string]any{"topic": first}),
		see("getRequest", 50*time.Millisecond, map[string]any{"request": 25000}),
		run("due", 50*time.Millisecond, w.s.due),
		run("waves", 50*time.Millisecond, w.s.waves),
		run("stillOn", 50*time.Millisecond, w.s.stillOn),
		run("catchUp", 50*time.Millisecond, w.s.catchUp),
		run("sweep", 50*time.Millisecond, w.s.sweep),
		run("forgetOld", 50*time.Millisecond, w.s.forgetOld),
	} {
		took := time.Hour
		for i := 0; i < 3 && took > f.limit; i++ { // slow once is the machine, slow three times is us
			at := time.Now()
			f.do()
			took = min(took, time.Since(at))
		}
		t.Log(f.name, took.Round(100*time.Microsecond))
		if took > f.limit {
			t.Errorf("%s took %s with 50000 requests, at most %s", f.name, took, f.limit)
		}
	}
}
