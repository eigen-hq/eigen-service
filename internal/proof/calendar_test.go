package proof

import (
	"testing"
	"time"
)

func TestDays(t *testing.T) {
	friday := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	note := []Source{{Ref: "message/1", Text: "Abholen ab Dienstag. Oder am 30.12. Am Donnerstag nicht."}, {Ref: "message/2", Said: true, Text: "Habt ihr am 12. Januar auf? Oder am 13. Januar?"}}
	for _, c := range []struct {
		in      string
		written time.Time
		want    map[string]string // text: state and what is off
	}{
		{"Seit heute Morgen, Freitag, klemmt die Zahlung.", friday, map[string]string{"Freitag": "proved"}},
		{"Seit heute Vormittag, Samstag, klemmt die Zahlung.", friday, map[string]string{"Samstag": "open wrong"}},
		{"Heute, Freitag, bis 18 Uhr.", friday, map[string]string{"Freitag": "proved", "18 Uhr": "open"}},
		{"Du kannst heute (Freitag) oder morgen, Samstag, kommen.", friday, map[string]string{"Freitag": "proved", "morgen": "open", "Samstag": "open"}},
		{"Komm morgen, Sonntag, vorbei.", friday, map[string]string{"morgen": "open", "Sonntag": "open wrong"}},
		{"Dein Paket kommt morgen, 26. Dezember, an.", friday, map[string]string{"morgen": "open", "26. Dezember": "open"}},
		{"Saturday, 1/2/2027 or Monday, 1/2/2027, not Friday, 1/2/2027.", friday, map[string]string{"Saturday": "open", "1/2/2027": "open", "Monday": "open", "Friday": "open wrong"}},
		{"Es war Dienstag, 27. Oktober, und wird Mittwoch, 27. Oktober.", friday, map[string]string{"Dienstag": "proved", "27. Oktober": "open", "Mittwoch": "open"}},
		{"Today, Friday, December 25, we are here.", friday, map[string]string{"Friday": "proved", "December 25": "proved"}},
		{"Heute, Samstag, sind wir da.", friday, map[string]string{"Samstag": "open wrong"}},
		{"Heute geht es noch.", friday, map[string]string{}},
		{"Heute geht es noch.", friday.AddDate(0, 0, -1), map[string]string{"Heute": "open stale"}},
		{"Heute, Donnerstag, geht es noch.", friday.AddDate(0, 0, -1), map[string]string{"Heute": "open stale", "Donnerstag": "proved"}},
		{"Ab Dienstag, 29. Dezember, oder Mittwoch, den 30.12.", friday, map[string]string{"Dienstag": "proved", "29. Dezember": "proved", "Mittwoch": "proved", "30.12.": "proved"}},
		{"Ab Dienstag, 28. Dezember.", friday, map[string]string{"Dienstag": "open wrong", "28. Dezember": "open"}},
		{"Ab Dienstag, 5. Januar.", friday, map[string]string{"Dienstag": "proved", "5. Januar": "open"}},
		{"Ja, am Dienstag, 12. Januar. Am 13. Januar nicht.", friday, map[string]string{"Dienstag": "proved", "12. Januar": "proved", "13. Januar": "said"}},
		{"Ja, Dienstag nächste Woche, dem 29. Dezember.", friday, map[string]string{"Dienstag": "proved", "29. Dezember": "proved"}},
		{"Ja, Dienstag nächste Woche, dem 28. Dezember.", friday, map[string]string{"Dienstag": "open wrong", "28. Dezember": "open"}},
		{"Guten Morgen, heute Morgen kam es an. Wir sind jeden Morgen da.", friday, map[string]string{}},
	} {
		got := map[string]string{}
		for _, f := range Days(c.in, Check(c.in, note), c.written, friday) {
			if got[f.Text] = string(f.State); f.Off != "" {
				got[f.Text] += " " + string(f.Off)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.in, got, c.want)
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %q is %q, want %q", c.in, k, got[k], v)
			}
		}
	}
}
