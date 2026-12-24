package cause

import (
	"testing"
	"time"
)

func TestWaves(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	var asks []Ask
	add := func(topic int64, n int, from, step time.Duration) {
		for i := range n {
			asks = append(asks, Ask{topic, now.Add(-from - time.Duration(i)*step)})
		}
	}
	add(1, 60, time.Hour, 22*time.Hour) // about one a day, as ever
	if w := Sudden(asks, now); len(w) != 0 {
		t.Errorf("an ordinary day: %+v", w)
	}
	if w := Growing(asks, now); len(w) != 0 {
		t.Errorf("an ordinary week: %+v", w)
	}
	add(2, 6, 10*time.Minute, 15*time.Minute) // the shop's pay page broke
	if w := Sudden(asks, now); len(w) != 1 || w[0].Topic != 2 || w[0].Now != 6 {
		t.Errorf("an outage: %+v", w)
	}
	add(3, 14, 5*time.Hour, 11*time.Hour) // twice a day this week
	add(3, 8, 8*24*time.Hour, 6*24*time.Hour)
	if w := Growing(asks, now); len(w) != 2 || w[0].Topic != 3 {
		t.Errorf("a growing topic: %+v", w)
	}
	if w := Growing(asks[60:66], now); w != nil {
		t.Error("no weeks to compare with")
	}
}
