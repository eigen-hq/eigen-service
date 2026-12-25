package service

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Notice is what holds for a while: closed until Monday, parcels take longer, a recall. It goes into
// every answer it matters to, stands on the page where customers ask, and ends by itself.
type Notice struct {
	ID     int64  `json:"id"`
	Text   string `json:"text" jsonschema:"as customers read it, in one or two sentences"`
	Starts string `json:"starts" jsonschema:"the first day it holds (2026-01-31)"`
	Ends   string `json:"ends,omitempty" jsonschema:"the last day it holds; empty: until someone ends it"`
	ByName string `json:"byName,omitempty" db:"by_name"`
	At     string `json:"at"`
}

type Notices struct {
	Notices []Notice `json:"notices"`
}

func (n Notice) span() string {
	if n.Ends == "" {
		return " (since " + n.Starts + ")"
	}
	return " (from " + n.Starts + " to " + n.Ends + ")"
}

// begun is its first day where somebody named one. The day it was written down, or its first by default, is
// not what we tell customers: it would prove "come on Friday" on a Friday.
func (n Notice) begun(s *Service) string {
	if n.Starts > s.dayOf(store.Parse(n.At)) {
		return n.Starts
	}
	return ""
}

var (
	shut = regexp.MustCompile(`(?i)\b(zu|geschlossen|geschlossene[nrs]?|schlie(ß|ss)en|betriebs(ferien|urlaub)|ferien|urlaub|closed|shut|closing|holidays?|fermons|fermeture|cerrad[oa]s?|chius[oia]|gesloten|zamknię\w*|fechad[oa]s?)\b|\bfermé|\bkapalı|nicht (für euch |für sie )?(geöffnet|offen|da\b)|(andere|geänderte|verkürzte) öffnungszeiten|\b(not open|other (opening )?hours)\b`)
	open = regexp.MustCompile(`(?i)\b(offen|open(s|ed|ing)?|ouvert[es]*|abiert[oa]s?|apert[oia]|geopend|otwart\w*|abert[oa]s?|vorbei(kommen|bringen|schauen)|kommt? (gern |gerne |einfach )?vorbei|abhol(en|bereit)|(come|drop|stop) (by|in)|pick (it |them )?up)\b|geöffnet|öffnungszeit|açık`)
)

// passedOver is a notice that says we are closed, now or within two weeks, while an answer has someone come
// and says nothing of it.
func (s *Service) passedOver(ctx context.Context, text string, facts []proof.Fact) (string, error) {
	hour := slices.ContainsFunc(facts, func(f proof.Fact) bool { return f.Kind == "time" })
	if shut.MatchString(text) || !hour && !open.MatchString(text) {
		return "", nil
	}
	l, err := s.notices(ctx)
	soon := s.dayOf(now().AddDate(0, 0, 14))
	for _, n := range l {
		if n.Starts <= soon && shut.MatchString(n.Text) {
			return n.Text, err
		}
	}
	return "", err
}

// daysIn are the first and the last day a notice names in its own words: from 27 December to 5 January, until
// Friday, on the 31st. Empty is what it does not say.
func (s *Service) daysIn(text string) (from, to string) {
	var l []string
	for _, d := range append(proof.Named(text, now().In(s.Config.Zone)), numbered(text, now().In(s.Config.Zone))...) {
		if x := day(d); !slices.Contains(l, x) {
			l = append(l, x)
		}
	}
	slices.Sort(l)
	switch {
	case len(l) == 0 || len(l) > 2 || often.MatchString(text):
		return "", ""
	case len(l) == 2:
		return l[0], l[1]
	case until.MatchString(text):
		return "", l[0]
	case since.MatchString(text):
		return l[0], ""
	}
	return l[0], l[0]
}

var (
	until = regexp.MustCompile(`(?i)\b(bis|until|till|through|by)\b`)
	since = regexp.MustCompile(`(?i)\b(ab|seit|von|vom|from|since|starting)\b`)
	often = regexp.MustCompile(`(?i)\b(montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag)s\b|\b(mon|tues|wednes|thurs|fri|satur|sun)days\b|\b(jede[nrs]?|every)\b`)
)

// numbered are the days somebody names by their number alone: from the 31st to the 3rd, on the 2nd. It is the next
// with that number, or the last before the day it ends on where that one has its month.
func numbered(text string, near time.Time) (out []time.Time) {
	on := func(from time.Time, step int, said string) time.Time {
		n, _ := strconv.Atoi(said)
		for i := 0; i < 62 && n > 0; i++ {
			if d := from.AddDate(0, 0, i*step); d.Day() == n {
				return d
			}
		}
		return time.Time{}
	}
	m, month := bareDays.FindStringSubmatch(text), false
	if m == nil {
		if m = bareDay.FindStringSubmatch(text); m != nil && !monthly.MatchString(m[2]) {
			return []time.Time{on(near, 1, m[1])}
		}
		return nil
	}
	if month = monthly.MatchString(m[3]); month {
		ends := proof.Named("am "+m[2]+". "+strings.TrimLeft(m[3], ". "), near)
		if len(ends) != 1 {
			return nil
		}
		return []time.Time{on(ends[0], -1, m[1])}
	}
	from := on(near, 1, m[1])
	return []time.Time{from, on(from, 1, m[2])}
}

var (
	bareDays = regexp.MustCompile(`(?i)\b(?:vom|von|from)\s+(?:the\s+)?(\d{1,2})(?:\.|st|nd|rd|th)?\s+(?:bis|to|until|till)\s+(?:zum\s+|the\s+)?(\d{1,2})(?:st|nd|rd|th)?\b(\.?\s*[\pL\d:]*)`)
	bareDay  = regexp.MustCompile(`(?i)\b(?:am|on\s+the)\s+(\d{1,2})(?:\.|st|nd|rd|th)(\s*[\pL\d]*)`)
	monthly  = regexp.MustCompile(`(?i)^\.?\s*(\d|:|uhr|am\b|pm\b|jan|feb|mär|mar|apr|mai|may|jun|jul|aug|sep|okt|oct|nov|dez|dec)`)
)

// saidAlready names what customers read about the same days already.
func (s *Service) saidAlready(ctx context.Context, in noticeIn) words.T {
	from, to, err := s.holdsFor(in)
	if err != nil {
		return words.T{}
	}
	l, err := s.besideIt(ctx, Notice{ID: in.Notice, Starts: from, Ends: to})
	if err != nil || len(l) == 0 {
		return words.T{}
	}
	said := first(l[0].Text, 160)
	return words.T{De: "Für diese Tage steht schon da: „" + said + "“ Dann lesen Kunden beides.", En: "For these days it says already: “" + said + "” Customers then read both."}
}

// besideIt are the other notices that hold on some of the same days.
func (s *Service) besideIt(ctx context.Context, n Notice) ([]Notice, error) {
	l, err := s.notices(ctx)
	return slices.DeleteFunc(l, func(o Notice) bool {
		return o.ID == n.ID || o.Ends != "" && o.Ends < n.Starts || n.Ends != "" && n.Ends < o.Starts
	}), err
}

// dated is a day as one says it.
func dated(at string) words.T {
	d := store.Parse(at)
	if d.IsZero() {
		return words.T{De: at, En: at}
	}
	return words.T{De: strconv.Itoa(d.Day()) + ". " + months[d.Month()-1], En: d.Format("2 January")}
}

func (s *Service) today0() string { return s.dayOf(now()) }

func (s *Service) dayOf(t time.Time) string { return day(t.In(s.Config.Zone)) }

// notices are those that have not ended, the next to begin first.
func (s *Service) notices(ctx context.Context) ([]Notice, error) {
	return store.All[Notice](ctx, s.DB, `SELECT * FROM notice WHERE ends='' OR ends>=? ORDER BY starts, id`, s.today0())
}

func (s *Service) noticeOps() {
	op.Add(s.R, op.Op{Name: "listNotices", Kind: op.Read, Title: words.T{De: "Hinweise ansehen", En: "See notices"},
		About: "What holds for a while and is told to customers it matters to: closed days, delays, recalls. Those that have ended are left out."},
		func(ctx context.Context, _ app.None) (Notices, error) {
			l, err := s.notices(ctx)
			return Notices{l}, err
		})
	// Reach: from its first day on every customer can read it on the page.
	op.Add(s.R, op.Op{Name: "changeNotice", Kind: op.Reach, Counter: "endNotice", Does: words.T{De: "Kunden einen Hinweis geben", En: "Give customers a notice"}, Title: words.T{De: "Hinweis für Kunden", En: "A notice for customers"},
		About: "Tells customers what holds for a while: closed for holidays, a delay, something broken. Customers hear of it from now on wherever it matters to them, with the days it holds, and the page where they ask shows it from a week before. It goes before what topics say, and ends by itself after its last day. Use it whenever someone names something with an end. Is there one on it already (listNotices)? Then change that one by its number."},
		s.changeNotice,
		op.Card(func(ctx context.Context, in noticeIn) (string, string) {
			from, to, err := s.holdsFor(in)
			if err != nil {
				return "", ""
			}
			lang := who.From(ctx).Lang
			a, b := dated(from), dated(to)
			span := words.T{De: "ab " + a.De, En: "from " + a.En}
			switch {
			case to != "" && to == from:
				span = words.T{De: "am " + a.De, En: "on " + a.En}
			case to != "":
				span = words.T{De: a.De + " bis " + b.De, En: a.En + " to " + b.En}
			}
			return words.T{De: "Kunden sagen, " + span.De + ": " + first(in.Text, 160), En: "Tell customers, " + span.En + ": " + first(in.Text, 160)}.In(lang), ""
		}), op.Reads(func(ctx context.Context, in noticeIn) string {
			also := s.saidAlready(ctx, in).In(who.From(ctx).Lang)
			if first(in.Text, 160) == strings.TrimSpace(in.Text) {
				return also // the title says the rest
			}
			return strings.TrimSpace(in.Text + "\n\n" + also)
		}), op.Try(func(_ context.Context, in noticeIn) error {
			_, _, err := s.holdsFor(in)
			return err
		}))
	op.Add(s.R, op.Op{Name: "endNotice", Kind: op.Reach, Does: words.T{De: "Hinweis beenden", En: "End a notice"}, Title: words.T{De: "Hinweis beendet", En: "Ended a notice"},
		About: "Ends a notice for customers before its last day."},
		func(ctx context.Context, in struct {
			Notice int64 `json:"notice"`
		}) (Notices, error) {
			n, err := s.notice(ctx, in.Notice)
			if err != nil {
				return Notices{}, err
			}
			store.Note(ctx, "", first(n.Text, 80))
			if err := s.DB.Delete(ctx, "notice", n.ID); err != nil {
				return Notices{}, err
			}
			l, err := s.notices(ctx)
			return Notices{l}, err
		},
		op.Card(func(ctx context.Context, in struct {
			Notice int64 `json:"notice"`
		}) (string, string) {
			n, _ := s.notice(ctx, in.Notice)
			return words.T{De: "Kunden nicht mehr sagen: " + first(n.Text, 160), En: "No longer tell customers: " + first(n.Text, 160)}.In(who.From(ctx).Lang), ""
		}))
}

type noticeIn struct {
	Notice int64  `json:"notice,omitempty" jsonschema:"the notice's number, to change it"`
	Text   string `json:"text" jsonschema:"as customers read it, in one or two sentences, with the days written out"`
	Starts op.Day `json:"starts,omitempty" jsonschema:"the first day it holds. With neither day given, the days its text names count; else today"`
	Ends   op.Day `json:"ends,omitempty" jsonschema:"the last day it holds; left out: until someone ends it"`
}

func (s *Service) notice(ctx context.Context, id int64) (Notice, error) {
	n, err := store.One[Notice](ctx, s.DB, `SELECT * FROM notice WHERE id=?`, id)
	if err != nil {
		return n, fault.Missing("Diesen Hinweis", "This notice").With(err)
	}
	return n, nil
}

// NoticeKept is a notice as it stands now.
type NoticeKept struct {
	Notice
	Beside []Notice `json:"beside,omitempty" jsonschema:"others that hold on some of the same days. Is one of them about the same thing, customers read both: end it (endNotice), or say so"`
}

func (s *Service) changeNotice(ctx context.Context, in noticeIn) (NoticeKept, error) {
	n, err := s.keepNotice(ctx, in)
	if err != nil {
		return NoticeKept{}, err
	}
	l, err := s.besideIt(ctx, n)
	return NoticeKept{n, l}, err
}

// holdsFor are the first and the last day a notice holds, or why it cannot be given like this.
func (s *Service) holdsFor(in noticeIn) (from, to string, err error) {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return "", "", fault.Bad("Was sollen Kunden wissen? | | Ein Satz genügt, zum Beispiel: Vom 24. Dezember bis 2. Januar ist zu.", "What should customers know? | | One sentence is enough, such as: We are closed from 24 December to 2 January.")
	}
	from, to = string(in.Starts), string(in.Ends)
	if from == "" && to == "" {
		from, to = s.daysIn(text)
	}
	from = orElse(from, s.today0())
	a, b := store.Parse(from), store.Parse(to)
	if a.IsZero() || to != "" && b.IsZero() {
		return "", "", fault.Bad("Welchen Tag meinst du? | | Nenn ihn mit Tag und Monat.", "Which day do you mean? | | Name it with day and month.")
	}
	if to != "" && (b.Before(a) || day(b) < s.today0()) {
		return "", "", fault.Bad("Das wäre schon vorbei. | Der letzte Tag liegt vor dem ersten oder vor heute. | Nenn einen späteren.", "That would be over already. | The last day is before the first, or before today. | Name a later one.")
	}
	if to != "" {
		to = day(b)
	}
	return day(a), to, nil
}

func (s *Service) keepNotice(ctx context.Context, in noticeIn) (Notice, error) {
	text := strings.TrimSpace(in.Text)
	from, to, err := s.holdsFor(in)
	if err != nil {
		return Notice{}, err
	}
	set := store.Set{"text": text, "starts": from, "ends": to, "by_name": who.From(ctx).Name}
	id := in.Notice
	store.Note(ctx, "", first(text, 80))
	if id != 0 {
		if _, err := s.notice(ctx, id); err != nil {
			return Notice{}, err
		}
		if err := s.DB.Update(ctx, "notice", id, set); err != nil {
			return Notice{}, err
		}
	} else {
		set["at"] = store.Now()
		var err error
		if id, err = s.DB.Insert(ctx, "notice", set); err != nil {
			return Notice{}, err
		}
	}
	return s.notice(ctx, id)
}

// shownNotices are what customers read on the page: what holds now, or begins within a week.
func (s *Service) shownNotices(ctx context.Context) ([]Notice, error) {
	l, err := s.notices(ctx)
	soon := day(now().In(s.Config.Zone).Add(7 * 24 * time.Hour))
	out := []Notice{}
	for _, n := range l {
		if n.Starts <= soon {
			n.ByName = "" // who of us wrote it is for us
			out = append(out, n)
		}
	}
	return out, err
}
