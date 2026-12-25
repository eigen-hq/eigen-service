package service

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

func TestTodayIsAnotherDayTomorrow(t *testing.T) {
	w := start(t)
	tries := 0
	german := map[time.Weekday]string{0: "Sonntag", 1: "Montag", 2: "Dienstag", 3: "Mittwoch", 4: "Donnerstag", 5: "Freitag", 6: "Samstag"}
	today := now().In(w.s.Config.Zone)
	w.think = func(q thought) (string, any, string) {
		if q.what == "sort" {
			return "answer", Sorted{Request: true, Gist: "Fragt, wann wir nachsehen", Lang: "de"}, ""
		}
		switch tries++; tries {
		case 1:
			return "write", writeIn{Text: "Hallo Lena, heute, " + german[(today.Weekday()+1)%7] + ", sehen wir nach."}, ""
		case 2:
			if !strings.Contains(q.last, "does not fit the date") {
				t.Errorf("it hears that the day is wrong: %s", q.last)
			}
			return "write", writeIn{Text: "Hallo Lena, heute sehen wir nach."}, ""
		}
		return "write", writeIn{Text: "Hallo Lena, heute, " + german[today.Weekday()] + ", sehen wir nach."}, ""
	}
	w.mail("lena@kunde.example", "Rad", "Hallo, wann seht ihr nach?")
	x := w.only()
	if tries != 2 || len(x.Cards) != 1 || len(x.Check.Facts) != 0 {
		t.Fatalf("%d tries, %+v, %+v", tries, x.Cards, x.Check)
	}
	// For tomorrow it says so.
	c := do[Checked](w, "checkAnswer", Answer{Request: x.Request.ID, Text: "Hallo Lena, heute sehen wir nach.", Leaves: store.Time(now().Add(24 * time.Hour))})
	if len(c.Facts) != 1 || c.Facts[0].Off != "stale" {
		t.Errorf("for tomorrow: %+v", c.Facts)
	}
	w.ok(w.s.freshen(w.ctx))
	w.idle()
	if tries != 2 {
		t.Error("written today, it stays")
	}
	// It lies there over night.
	_, _, err := w.s.DB.Exec(store.Begin(w.ctx, &store.Act{Op: "-"}), `UPDATE proposal SET input=json_set(input,'$.written',?)`, day(today.AddDate(0, 0, -1)))
	w.ok(err)
	if x = w.only(); x.Check.Holds[0].Code != "stale" {
		t.Errorf("holds: %+v", x.Check.Holds)
	}
	w.ok(w.s.freshen(w.ctx))
	w.idle()
	x = w.only()
	if tries != 3 || len(x.Cards) != 1 || x.Check.Holds[0].Code == "stale" || x.Check.Facts[0].Ref != "calendar" {
		t.Fatalf("%d tries, %+v", tries, x.Check)
	}

	// What a colleague put into it stays theirs, over night too.
	_, _, err = w.s.DB.Exec(store.Begin(w.ctx, &store.Act{Op: "-"}), `UPDATE proposal SET input=json_set(input,'$.written',?,'$.text','Hallo Lena, heute sehen wir nach. Das geht auf uns.')`, day(today.AddDate(0, 0, -1)))
	w.ok(err)
	w.ok(w.s.freshen(w.ctx))
	w.idle()
	if tries != 3 {
		t.Error("a colleague's words are written over")
	}

	// A yes for the morning was to the version before: written anew, the card says so.
	do[any](w, "acceptProposal", map[string]any{"id": x.Cards[0].ID, "at": store.Time(now().Add(9 * time.Hour))})
	do[Prepared](w, "prepareAnswer", map[string]any{"request": x.Request.ID, "text": "Hallo Lena, wir sehen nach."})
	if x = w.only(); len(x.Cards) != 1 || x.Cards[0].State != "open" || !strings.Contains(x.Cards[0].Why, "Ja für später") {
		t.Errorf("%+v", x.Cards)
	}
}
