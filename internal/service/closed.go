package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// Whoever waits on a day nobody is here hears that, and from when on somebody is (S-101). By code, from what customers
// are told anyway: a notice, or a public holiday nobody has said we work on.

// nobody says on which days no one is here at all.
func (s *Service) nobody(ctx context.Context) (func(d time.Time) bool, error) {
	ns, err := s.notices(ctx)
	if err != nil {
		return nil, err
	}
	said, err := s.saidHolidays(ctx)
	return func(d time.Time) bool {
		f, _ := feasted(d)
		return festive(d) && !said[f.key(d)] || slices.ContainsFunc(ns, func(n Notice) bool {
			is, _ := s.on(n, d) // shorter hours are no day off
			return is == isShut && closes.MatchString(n.Text)
		})
	}, err
}

// closedNow says whether nobody is here today, and the day somebody is again; "" where nobody knows it.
func (s *Service) closedNow(ctx context.Context) (closed bool, opens string, err error) {
	gone, err := s.nobody(ctx)
	today := now().In(s.Config.Zone)
	if err != nil || !gone(today) {
		return false, "", err
	}
	h, here, ok, err := s.habit(ctx)
	if err != nil || here {
		return false, "", err
	}
	for i := 1; ok && i < 28; i++ {
		if d := today.AddDate(0, 0, i); h.days[d.Weekday()] && !gone(d) {
			return true, day(d), nil
		}
	}
	return true, "", nil
}

// sos is the number for an emergency where the company is; "" where we do not know it.
func (s *Service) sos() string {
	if at := s.Config.Zone.String(); strings.HasPrefix(at, "Europe/") || !strings.Contains(at, "/") {
		return "112"
	}
	return ""
}

// aboutData is the first message somebody asked in for what we keep about them, or to have it deleted. What we answer
// from there on is for that person alone. No words say it: then all of it is.
func aboutData(ms []Message) int64 {
	for _, m := range ms {
		if m.Dir != "in" {
			continue
		}
		text := m.Subject + "\n" + m.Text
		if erases, _ := gate.Rights(text); erases || slices.Contains(gate.Signs(text), gate.Privacy) {
			return m.ID
		}
	}
	return 0
}

// tongueKey holds the language somebody reads the page in, where the apps' two are not enough.
type tongueKey struct{}

// tongueOf is the language somebody reads our words for a time in.
func tongueOf(ctx context.Context) string {
	if l, ok := ctx.Value(tongueKey{}).(string); ok && sayings[l].hour != "" {
		return l
	}
	return who.From(ctx).Lang
}
