package service

import (
	"testing"
	"time"
)

func TestByWhenAnAnswerComes(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	// Six weeks of a shop that answers Tuesday to Friday between nine and five, two hours after it was asked,
	// and once on a Sunday night.
	var l []wait
	for d := at("2026-10-06 00:00"); d.Before(at("2026-11-15 00:00")); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd >= time.Tuesday && wd <= time.Friday {
			for _, h := range []int{9, 11, 13, 15, 17} {
				l = append(l, wait{midday(d, h*60-120), midday(d, h*60)})
			}
		}
	}
	l = append(l, wait{at("2026-11-15 20:00"), at("2026-11-15 23:30")})
	h, ok := habitOf(l)
	if !ok || h.days != [7]bool{false, false, true, true, true, true, false} || h.takes != 2*time.Hour {
		t.Fatalf("%v %+v", ok, h)
	}
	for _, c := range []struct{ asked, now, want string }{
		{"2026-11-17 09:00", "", "bis heute Mittag"},
		{"2026-11-17 13:00", "", "bis heute Nachmittag"},
		{"2026-11-17 08:23", "", "bis heute Mittag"},
		{"2026-11-17 09:00", "2026-11-17 10:20", "in der nächsten Stunde"},
		{"2026-11-17 16:30", "", "bis morgen Mittag"},
		{"2026-11-20 16:30", "", "bis Dienstagmittag"}, // over the weekend
		{"2026-11-20 23:00", "2026-11-23 10:00", "bis morgen Mittag"},
		{"2026-12-24 16:30", "", "bis Dienstagmittag"}, // over Christmas
	} {
		asked, now := at(c.asked), at(c.asked)
		if c.now != "" {
			now = at(c.now)
		}
		if got := byWhen(h.by(asked, festive), now).De; got != c.want {
			t.Errorf("asked %s: %q, want %q", c.asked, got, c.want)
		}
	}
	if x := h.by(at("2026-11-17 09:00"), func(time.Time) bool { return true }); !x.IsZero() {
		t.Error("closed for good", x)
	}
	// Too little to go by: few answers, or all from the same two days.
	if _, ok := habitOf(l[:4]); ok {
		t.Error("four answers")
	}
	if _, ok := habitOf(l[:10]); ok {
		t.Error("two days")
	}
	for _, d := range []string{"2026-04-03", "2026-04-06", "2026-05-14", "2026-05-25", "2027-03-29", "2028-04-17", "2026-12-25"} {
		if !festive(at(d + " 12:00")) {
			t.Error(d, "is a holiday")
		}
	}
	if festive(at("2026-12-28 12:00")) || festive(at("2026-04-07 12:00")) {
		t.Error("a day like any other")
	}
	for text, want := range map[string]bool{
		"Vom 24. Dezember bis 2. Januar ist zu.": true, "Heute haben wir geschlossen.": true, "We are closed until Monday.": true, "Bis Freitag ist niemand da, wir haben Urlaub.": true,
		"Pakete brauchen gerade bis zu fünf Tage.": false, "Am Montag schließt die Werkstatt schon um 14 Uhr. Der Laden bleibt offen.": false,
	} {
		if closes.MatchString(text) != want {
			t.Errorf("%q closes: %v", text, !want)
		}
	}
}
