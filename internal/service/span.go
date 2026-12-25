package service

import (
	"context"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Span is how it went over some days, and over as many right before them.
type Span struct {
	From   string  `json:"from"`
	To     string  `json:"to" jsonschema:"the last day that counts"`
	Went   Numbers `json:"went"`
	Before Numbers `json:"before" jsonschema:"the same number of days right before, to compare with"`
	// Days that have not gone by yet compare badly.
	BeforeFrom string      `json:"beforeFrom" jsonschema:"the first of those days before"`
	BeforeTo   string      `json:"beforeTo" jsonschema:"the last of them"`
	Whole      bool        `json:"whole" jsonschema:"the last day is over; false: it is still going on, so it has fewer so far: say so"`
	Topics     []TopicSpan `json:"topics" jsonschema:"what was asked about, the most asked first"`
	Oldest     string      `json:"oldest,omitempty" jsonschema:"the day of the oldest request there is. What lies before it was before this app, or has been deleted: say so when they ask about it, and compare with nothing from then"`
}

// TopicSpan is one topic in it.
type TopicSpan struct {
	Topic  int64  `json:"topic,omitempty" jsonschema:"left out: requests without a topic"`
	Title  string `json:"title,omitempty"`
	Came   int    `json:"came" jsonschema:"requests about it"`
	Before int    `json:"before" jsonschema:"in the days before"`
	Alone  int    `json:"alone" jsonschema:"answers on it the agent gave by itself"`
	Wrong  int    `json:"wrong" jsonschema:"of its answers, how many a person found not right, or the customer said did not help"`
}

// longestSpan is how many days are counted at once.
const longestSpan = 3 * 366

func (s *Service) spanOps() {
	op.Add(s.R, op.Op{Name: "getNumbers", Kind: op.Read, Title: words.T{De: "Zahlen ansehen", En: "See the numbers"},
		About: "How the service went over any days: how many asked and about what, how many answers the agent gave by itself, how fast the first answer was, how many it helped, and the same for the days before. Use it for: how did December go, are we getting faster, what do people ask about most this month. It counts the team as a whole, never one colleague."},
		func(ctx context.Context, in struct {
			From string `json:"from,omitempty" jsonschema:"the first day (2026-01-31); 30 days up to the last when left out"`
			To   string `json:"to,omitempty" jsonschema:"the last day; today when left out"`
		}) (Span, error) {
			local := now().In(s.Config.Zone)
			to := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.Config.Zone)
			from, err := to, error(nil)
			if in.To != "" {
				if to, err = time.ParseInLocation(time.DateOnly, in.To, s.Config.Zone); err != nil {
					return Span{}, noDay()
				}
			}
			if from = to.AddDate(0, 0, -29); in.From != "" {
				if from, err = time.ParseInLocation(time.DateOnly, in.From, s.Config.Zone); err != nil {
					return Span{}, noDay()
				}
			}
			days := int(to.Sub(from).Hours()/24+0.5) + 1
			if days < 1 || days > longestSpan {
				return Span{}, fault.Bad("Dafür kann ich nichts zählen. | Der erste Tag muss vor dem letzten liegen, und es gehen bis zu drei Jahre auf einmal. | Nenn mir einen anderen Zeitraum.",
					"I cannot count that. | The first day has to lie before the last, and up to three years work at once. | Name other days.")
			}
			return s.span(ctx, from, to.AddDate(0, 0, 1), from.AddDate(0, 0, -days))
		})
}

func noDay() error {
	return fault.Bad("Diesen Tag verstehe ich nicht. | | Schreib ihn so: 2026-01-31.", "I do not understand this day. | | Write it like this: 2026-01-31.")
}

func (s *Service) span(ctx context.Context, from, end, before time.Time) (Span, error) {
	out := Span{From: s.dayOf(from), To: s.dayOf(end.Add(-time.Second)), BeforeFrom: s.dayOf(before), BeforeTo: s.dayOf(from.Add(-time.Second)), Whole: !end.After(now())}
	var err error
	if out.Went, err = s.numbers(ctx, from, end); err != nil {
		return out, err
	}
	if out.Before, err = s.numbers(ctx, before, from); err != nil {
		return out, err
	}
	if out.Oldest, err = store.One[string](ctx, s.DB, `SELECT coalesce(min(at),'') FROM request`); err != nil {
		return out, err
	}
	if out.Oldest != "" {
		out.Oldest = s.dayOf(store.Parse(out.Oldest))
	}
	out.Topics, err = store.All[TopicSpan](ctx, s.DB, `SELECT coalesce(r.topic,0) AS topic, coalesce(t.title,'') AS title, sum(r.at>=?1) AS came, sum(r.at<?1) AS before,
			(SELECT count(*) FROM message m WHERE m.topic=r.topic AND m.dir='out' AND m.author='agent' AND m.state<>'failed' AND m.at>=?1 AND m.at<?2) AS alone,
			sum(r.at>=?1 AND (r.happy=-1 OR r.id IN (SELECT request FROM message WHERE seen=-1))) AS wrong
		FROM request r LEFT JOIN topic t ON t.id=r.topic WHERE r.at>=?3 AND r.at<?2 AND r.state<>'aside' AND r.channel<>'us'
		GROUP BY r.topic ORDER BY came DESC, before DESC, title LIMIT 30`, store.Time(from), store.Time(end), store.Time(before))
	return out, err
}
