package service

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Opening hours say nothing about a public holiday (S-80): "Saturday from 10 to 15" is wrong on 26 December, and
// nobody finds out before they stand at the door. So the team is asked once, two weeks ahead, and until somebody has
// said something no answer about such a day leaves by itself.

// feast is a holiday, or the evening before one.
type feast struct {
	name  words.T // of the day
	group words.T // of the holidays it belongs to
	eve   bool    // Christmas Eve, New Year's Eve: a working day that mostly ends early
	some  bool    // a holiday in a few states only
}

// feasted says which holiday a day is.
func feasted(d time.Time) (feast, bool) {
	same := func(de, en string) feast { return feast{name: words.T{De: de, En: en}, group: words.T{De: de, En: en}} }
	at := d.Location().String()
	german := at == "Europe/Berlin" || !strings.Contains(at, "/")
	christmas, newYear, easter := words.T{De: "Weihnachten", En: "Christmas"}, words.T{De: "Neujahr", En: "New Year"}, words.T{De: "Ostern", En: "Easter"}
	switch d.Format("01-02") {
	case "01-01":
		return feast{name: words.T{De: "Neujahr", En: "New Year's Day"}, group: newYear}, true
	case "01-06":
		f := same("Heilige Drei Könige", "Epiphany")
		f.some = true
		return f, true
	case "05-01":
		return same("1. Mai", "1 May"), true
	case "10-03":
		return same("3. Oktober", "3 October"), german
	case "10-31":
		f := same("Reformationstag", "Reformation Day")
		f.some = true
		return f, german
	case "11-01":
		f := same("Allerheiligen", "All Saints' Day")
		f.some = true
		return f, true
	case "12-24":
		return feast{name: words.T{De: "Heiligabend", En: "Christmas Eve"}, group: christmas, eve: true}, true
	case "12-25":
		return feast{name: words.T{De: "Weihnachten", En: "Christmas Day"}, group: christmas}, true
	case "12-26":
		return feast{name: words.T{De: "Weihnachten", En: "Boxing Day"}, group: christmas}, true
	case "12-31":
		return feast{name: words.T{De: "Silvester", En: "New Year's Eve"}, group: newYear, eve: true}, true
	}
	// Easter, by Gauss, and what counts from it.
	y := d.Year()
	c := y / 100
	k := (19*(y%19) + c - c/4 - (8*c+13)/25 + 15) % 30
	k -= k / 28 * (1 - 29/(k+1)*((21-y%19)/11))
	j := (y + y/4 + k + 2 - c + c/4) % 7
	sunday := time.Date(y, 3, 28+k-j, 0, 0, 0, 0, d.Location())
	for n, f := range map[int]feast{
		-2: {name: words.T{De: "Karfreitag", En: "Good Friday"}, group: easter}, 1: {name: words.T{De: "Ostermontag", En: "Easter Monday"}, group: easter},
		39: same("Christi Himmelfahrt", "Ascension Day"), 50: {name: words.T{De: "Pfingstmontag", En: "Whit Monday"}, group: words.T{De: "Pfingsten", En: "Whitsun"}},
		60: {name: words.T{De: "Fronleichnam", En: "Corpus Christi"}, group: words.T{De: "Fronleichnam", En: "Corpus Christi"}, some: true},
	} {
		if day(sunday.AddDate(0, 0, n)) == day(d) {
			return f, true
		}
	}
	return feast{}, false
}

// festive are holidays most offices keep somewhere. One too many only makes what we say come true earlier.
func festive(d time.Time) bool {
	f, ok := feasted(d)
	return ok && !f.eve && !f.some
}

// key is what is kept about a day: a holiday of a few states is one here or not, and that each year.
func (f feast) key(d time.Time) string {
	if f.some {
		return f.name.En
	}
	return day(d)
}

// is says which day that is, for whoever has to say whether we are there.
func (f feast) is(d, now time.Time) words.T {
	name, on := weekdays[d.Weekday()], dated(day(d))
	switch day(d) {
	case day(now):
		name = words.T{De: "Heute", En: "Today"}
	case day(now.AddDate(0, 0, 1)):
		name = words.T{De: "Morgen", En: "Tomorrow"}
	}
	switch {
	case f.eve:
		return words.T{De: name.De + " ist " + f.name.De + ".", En: name.En + " is " + f.name.En + "."}
	case f.some:
		return words.T{De: name.De + " ist der " + on.De + ", in manchen Bundesländern ein Feiertag.", En: name.En + " is " + on.En + ", a public holiday in some states."}
	}
	return words.T{De: name.De + " ist der " + on.De + ", ein Feiertag.", En: name.En + " is " + on.En + ", a public holiday."}
}

// free names the holidays of the next days to a model: a Friday looks like any other in a date.
func (s *Service) free(ctx context.Context) string {
	var l, open, eves []string
	said, _ := s.saidHolidays(ctx)
	ns, _ := s.notices(ctx)
	for i, t := 0, now().In(s.Config.Zone); i < 9; i++ {
		d := t.AddDate(0, 0, i)
		f, ok := feasted(d)
		if !ok || f.some {
			continue
		}
		x, known := d.Format("Monday, 2 January"), said[f.key(d)]
		switch {
		case f.eve && !known && !slices.ContainsFunc(ns, func(n Notice) bool { return s.speaks(n, d) }):
			eves = append(eves, x)
		case f.eve:
		case known && !slices.ContainsFunc(ns, func(n Notice) bool { return s.shutOn(n, d) }):
			open = append(open, x)
		default:
			l = append(l, x)
		}
	}
	out := ""
	for _, x := range []struct {
		says string
		days []string
	}{{"Public holidays in many places", l}, {"Many close early or all day, and nobody has said how it is here", eves}, {"Public holidays on which we work as on any other day", open}} {
		if len(x.days) > 0 {
			out += ". " + x.says + ": " + strings.Join(x.days, "; ")
		}
	}
	return out
}

// saidHolidays are those somebody has said something about.
func (s *Service) saidHolidays(ctx context.Context) (map[string]bool, error) {
	l, err := store.All[string](ctx, s.DB, `SELECT day FROM holiday`)
	out := map[string]bool{}
	for _, x := range l {
		out[x] = true
	}
	return out, err
}

const (
	askAhead = 14 // days before the first of them the team is asked
	together = 6  // days between two that are asked about in one go
)

// feasts are holidays that lie together: Christmas and New Year's Day with the evenings before them.
type feasts []time.Time

// of is all of them that a day belongs to, the past ones, too.
func feastsOf(d time.Time) feasts {
	f, ok := feasted(d)
	if !ok {
		return nil
	}
	if f.some {
		return feasts{d}
	}
	out := feasts{d}
	for _, dir := range []int{-1, 1} {
		for at, n := d, 1; n <= together; n++ {
			if x := at.AddDate(0, 0, dir*n); func() bool { f, ok := feasted(x); return ok && !f.some }() {
				out, at, n = append(out, x), x, 0
			}
		}
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}

// next are the first ones from a day on, without those before it.
func nextFeasts(from time.Time) feasts {
	for i := range 370 {
		if l := feastsOf(from.AddDate(0, 0, i)); l != nil {
			return slices.DeleteFunc(l, func(d time.Time) bool { return day(d) < day(from) })
		}
	}
	return nil
}

// names is what one calls them: "Weihnachten und Neujahr".
func (l feasts) names() words.T {
	var de, en []string
	for _, d := range l {
		if f, _ := feasted(d); !slices.Contains(de, f.group.De) {
			de, en = append(de, f.group.De), append(en, f.group.En)
		}
	}
	return words.T{De: strings.Join(de, " und "), En: strings.Join(en, " and ")}
}

// shut is what customers read where we keep all of them: "Am 25. und 26. Dezember und am 1. Januar …".
func (l feasts) shut() words.T {
	x := listed(slices.DeleteFunc(slices.Clone(l), func(d time.Time) bool { f, _ := feasted(d); return f.eve }))
	return words.T{De: upper(x.De) + " haben wir geschlossen.", En: "We are closed " + x.En + "."}
}

func (l feasts) days() (out []string) {
	for _, d := range l {
		out = append(out, day(d))
	}
	return out
}

// HolidaysIn says when we are there on public holidays.
type HolidaysIn struct {
	Day   op.Day `json:"day,omitempty" jsonschema:"one of the holidays meant (2026-12-25), those close to it belong to it; left out: the next ones"`
	Usual bool   `json:"usual,omitempty" jsonschema:"we are there on them as on any other day"`
	Say   string `json:"say,omitempty" jsonschema:"what holds then in one or two sentences, as customers read it, where it is neither closed nor as usual: Vom 24. Dezember bis 3. Januar haben wir geschlossen"`
}

// Holidays is what was kept about them.
type Holidays struct {
	Days   []string `json:"days" jsonschema:"the days meant"`
	Notice *Notice  `json:"notice,omitempty" jsonschema:"what customers are told; left out where all is as usual"`
}

var asUsual = regexp.MustCompile(`(?i)\b(wie (immer|sonst|gewohnt|üblich)|ganz normal|normal (offen|geöffnet|da)|as (usual|always)|like (always|any other))`)

// feastsMeant are the holidays that are answered for, and what customers read of it; "" where all is as usual.
func (s *Service) feastsMeant(in HolidaysIn) (feasts, noticeIn, error) {
	zone, today := s.Config.Zone, now().In(s.Config.Zone)
	l := nextFeasts(today)
	if in.Day != "" {
		d, err := time.ParseInLocation(time.DateOnly, string(in.Day), zone)
		if l = feastsOf(d); err != nil || len(l) == 0 {
			return nil, noticeIn{}, fault.Bad("An dem Tag ist kein Feiertag. | | Was für einzelne Tage gilt, sag Kunden mit einem Hinweis.", "That day is no public holiday. | | What holds on single days, tell customers with a notice.").Then("changeNotice")
		}
	}
	l = slices.DeleteFunc(l, func(d time.Time) bool { return day(d) < day(today) })
	if len(l) == 0 {
		return nil, noticeIn{}, fault.Bad("Diese Feiertage sind schon vorbei. | | ", "These holidays are over already. | | ")
	}
	say := strings.TrimSpace(in.Say)
	n := noticeIn{Text: say}
	switch {
	case in.Usual || say != "" && asUsual.MatchString(say) && !shut.MatchString(say) && len(proof.Named(say, today)) == 0:
		return l, noticeIn{}, nil
	case say == "":
		shut := slices.DeleteFunc(slices.Clone(l), func(d time.Time) bool { f, _ := feasted(d); return f.eve })
		if len(shut) == 0 {
			return l, noticeIn{}, nil // only the evening before is left
		}
		n = noticeIn{Text: l.shut().In(s.Lang()), Starts: op.Day(day(shut[0])), Ends: op.Day(day(shut[len(shut)-1]))}
	default:
		from, to := s.daysIn(say)
		if from == "" && to == "" { // "nur Heiligabend kürzer"
			from, to = day(l[0]), day(l[len(l)-1])
		}
		n.Starts, n.Ends = op.Day(from), op.Day(to)
	}
	_, _, err := s.holdsFor(n)
	return l, n, err
}

func (s *Service) holidayOps() {
	// Reach: customers read it on the page. No counter: undo takes all of it back, the notice, too.
	op.Add(s.R, op.Op{Name: "sayHolidays", Kind: op.Reach, Does: words.T{De: "Feiertage klären", En: "Settle the holidays"}, Title: words.T{De: "Feiertage geklärt", En: "Settled the holidays"},
		About: "Says when the company is there on the public holidays that come next: closed on them and else as usual (say nothing more), there as on any other day (usual), or something else in a sentence (say). Customers hear of it wherever it matters, prepared answers about these days are written anew, and nobody is asked about them again. Until someone says it, no answer about such a day leaves by itself. Only with the person's own word."},
		s.sayHolidays,
		op.Card(func(ctx context.Context, in HolidaysIn) (string, string) {
			l, n, err := s.feastsMeant(in)
			if err != nil {
				return "", ""
			}
			if n.Text == "" {
				return words.T{De: l.names().De + ": Wir sind da wie immer", En: l.names().En + ": we are there as usual"}.In(who.From(ctx).Lang), ""
			}
			if !brief(n.Text) { // what a yes confirms is never cut: it stands below
				return words.T{De: l.names().De + ": Das sage ich Kunden", En: l.names().En + ": this is what I tell customers"}.In(who.From(ctx).Lang), ""
			}
			return words.T{De: "Kunden sagen: " + n.Text, En: "Tell customers: " + n.Text}.In(who.From(ctx).Lang), ""
		}), op.Reads(func(_ context.Context, in HolidaysIn) string {
			if _, n, err := s.feastsMeant(in); err == nil && !brief(n.Text) {
				return n.Text
			}
			return "" // the title says it
		}), op.Try(func(_ context.Context, in HolidaysIn) error { _, _, err := s.feastsMeant(in); return err }))
}

func (s *Service) sayHolidays(ctx context.Context, in HolidaysIn) (Holidays, error) {
	l, n, err := s.feastsMeant(in)
	if err != nil {
		return Holidays{}, err
	}
	out := Holidays{Days: l.days()}
	store.Note(ctx, "", l.names().In(s.Lang()))
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		said, err := s.saidHolidays(ctx)
		if err != nil {
			return err
		}
		for _, d := range l {
			f, _ := feasted(d)
			k := f.key(d)
			if f.some && n.Text != "" {
				k = day(d) // closed this year: next year it is asked again
			}
			if said[k] {
				continue
			}
			if _, err := s.DB.Insert(ctx, "holiday", store.Set{"day": k, "by_name": who.From(ctx).Name, "at": stamp()}); err != nil {
				return err
			}
		}
		days := l.days()
		if n.Text != "" {
			x, err := s.keepNotice(ctx, n)
			if err != nil {
				return err
			}
			out.Notice, days = &x, append(days, s.shutDays(x)...)
		}
		if err := s.Desk.Drop(ctx, l.ref(), ""); err != nil {
			return err
		}
		return s.reckon(ctx, days, nil)
	})
	return out, err
}

// ref is the same for all of them, whichever is the next.
func (l feasts) ref() string {
	if len(l) == 0 {
		return ""
	}
	return "holiday/" + strings.ReplaceAll(day(feastsOf(l[0])[0]), "-", "")
}

// comes: customers come here, or rely on hours.
func (s *Service) comes(ctx context.Context) (bool, error) {
	l, err := store.All[string](ctx, s.DB, `SELECT tell FROM topic WHERE gone=0 AND released=1 AND tell<>''`)
	return slices.ContainsFunc(l, func(t string) bool {
		return open.MatchString(t) && slices.ContainsFunc(proof.Check(t, nil), func(f proof.Fact) bool { return f.Kind == "time" || f.Kind == "weekday" })
	}), err
}

// askHolidays asks the team once when they are there on the holidays that come (S-80).
func (s *Service) askHolidays(ctx context.Context) error {
	today := now().In(s.Config.Zone)
	l := nextFeasts(today)
	said, err := s.saidHolidays(ctx)
	if err != nil {
		return err
	}
	ns, err := s.notices(ctx)
	if err != nil {
		return err
	}
	open := func(d time.Time) bool {
		f, _ := feasted(d)
		return !f.eve && d.Weekday() != time.Sunday && !said[f.key(d)] && !said[day(d)] && !slices.ContainsFunc(ns, func(n Notice) bool { return s.speaks(n, d) })
	}
	soon := day(feastsOf(l[0])[0]) <= day(today.AddDate(0, 0, askAhead))
	if s.Demo && os.Getenv("HOLIDAYS") == "ask" { // whatever day it is, of the next ones there is something to ask about
		for soon = true; !slices.ContainsFunc(l, open); {
			l = nextFeasts(l[len(l)-1].AddDate(0, 0, 1))
		}
	}
	f, _ := feasted(l[0])
	if !slices.ContainsFunc(l, open) { // somebody has said it, in whatever way
		return s.Desk.Drop(ctx, l.ref(), "")
	}
	asked, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=?`, l.ref())
	if err != nil || asked > 0 || !soon {
		return err
	}
	if ok, err := s.comes(ctx); err != nil || !ok {
		return err
	}
	in, _ := json.Marshal(HolidaysIn{Day: op.Day(day(l[0]))})
	names := l.names()
	title, why := words.T{De: names.De + ": Wann seid ihr da?", En: names.En + ": when are you there?"}, words.T{De: "Ich sage es dann allen, die danach fragen. Bis dahin geht keine Antwort zu diesen Tagen allein raus.", En: "I then tell everyone who asks. Until then no answer about these days leaves by itself."}
	if len(l) == 1 {
		on := dated(day(l[0]))
		if f.group.De != on.De {
			names = words.T{De: names.De + ", " + on.De, En: names.En + ", " + on.En}
		}
		title = words.T{De: names.De + ": Seid ihr da?", En: names.En + ": are you there?"}
	}
	if f.some {
		why = words.T{De: "In manchen Bundesländern ist das ein Feiertag. " + why.De, En: "In some states that is a public holiday. " + why.En}
	}
	return s.act(ctx, "askColleague", words.T{De: "Nach den Feiertagen gefragt", En: "Asked about the holidays"}, func(ctx context.Context) error {
		_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "sayHolidays", Kind: "holidays", Ref: l.ref(), Rank: 25, Input: in, Title: title.Both(), Why: why.Both()})
		return err
	})
}

// HolidayCard is what stands on the card that asks about holidays.
type HolidayCard struct {
	Days []string `json:"days" jsonschema:"the days it is about"`
	Shut string   `json:"shut,omitempty" jsonschema:"what customers read where we are closed on all of them; empty where only an evening before is left"`
	One  bool     `json:"one,omitempty" jsonschema:"it is one day only"`
}

func (s *Service) holidayCard(p desk.Proposal) *HolidayCard {
	var in HolidaysIn
	if json.Unmarshal(p.Input, &in) != nil {
		return nil
	}
	l, n, err := s.feastsMeant(HolidaysIn{Day: in.Day})
	if err != nil {
		return nil
	}
	return &HolidayCard{Days: l.days(), Shut: n.Text, One: len(l) == 1}
}
