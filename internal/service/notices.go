package service

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
	shut = regexp.MustCompile(`(?i)\bzu\s*([.,;:!?)“"]|$|\s(und|oder|bis|am|vom|von|wegen|über|zwischen)\b)|\b(zugemacht|geschlossen|geschlossene[nrs]?|schlie(ß|ss)en|betriebs(ferien|urlaub)|ferien|urlaub|closed|shut|closing|holidays?|fermons|fermeture|cerrad[oa]s?|chius[oia]|gesloten|zamknię\w*|fechad[oa]s?)\b|\bfermé|\bkapalı|nicht (für euch |für sie )?(geöffnet|offen|da\b)|(andere|geänderte|verkürzte) öffnungszeiten|\b(not open|other (opening )?hours)\b`)
	open = regexp.MustCompile(`(?i)\b(offen|open(s|ed|ing)?|ouvert[es]*|abiert[oa]s?|apert[oia]|geopend|otwart\w*|abert[oa]s?|vorbei(kommen|bringen|schauen)|kommt? (gern |gerne |einfach )?vorbei|abhol(en|bereit)|(come|drop|stop) (by|in)|pick (it |them )?up)\b|geöffnet|öffnungszeit|açık`)
)

// daysIn are the first and the last day a notice names in its own words: from 27 December to 5 January, from the 31st to
// the 3rd, until Friday. A day we are back on ends it the day before. Empty is what it does not say.
func (s *Service) daysIn(text string) (from, to string) {
	var first, last, back time.Time
	n, since, till := 0, false, false
	for _, x := range proof.Spans(text, now().In(s.Config.Zone)) {
		if x.Back {
			back = x.From
			continue
		}
		if n++; first.IsZero() || x.From.Before(first) {
			first = x.From
		}
		if x.To.After(last) {
			last = x.To
		}
		since, till = since || x.Since, till || x.Till
	}
	switch {
	case often.MatchString(text):
		return "", ""
	case n == 0:
		if !back.IsZero() {
			to = day(back.AddDate(0, 0, -1))
		}
		return "", to
	case !last.Equal(first):
		return day(first), day(last)
	case till:
		return "", day(last)
	case since && !back.IsZero():
		return day(first), day(back.AddDate(0, 0, -1))
	case since:
		return day(first), ""
	}
	return day(first), day(first)
}

var (
	spans = regexp.MustCompile(`(?i)\b(vom|von|from)\b.{1,40}\b(bis|until|till|to)\b`)
	often = regexp.MustCompile(`(?i)\b(montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag)s\b|\b(mon|tues|wednes|thurs|fri|satur|sun)days\b|\b(jede[nrs]?|every)\b`)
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
		About: "Tells customers what holds for a while: closed days, a delay, something broken. It goes before what topics say, stands on the page where they ask from a week before, and ends by itself after its last day. Use it whenever something has an end; what stays goes into changeTopic. When there is one on it already (listNotices), change that one by its number."},
		s.changeNotice,
		op.Card(func(ctx context.Context, in noticeIn) (string, string) {
			from, to, err := s.holdsFor(in)
			if err != nil {
				return "", ""
			}
			a, b := dated(from), dated(to)
			span := words.T{De: "ab " + a.De, En: "from " + a.En}
			switch {
			case to != "" && to == from:
				span = words.T{De: "am " + a.De, En: "on " + a.En}
			case to != "":
				span = words.T{De: a.De + " bis " + b.De, En: a.En + " to " + b.En}
			}
			if text := strings.TrimSpace(in.Text); brief(text) {
				span.De, span.En = span.De+": "+text, span.En+": "+text
			}
			return words.T{De: "Kunden sagen, " + span.De, En: "Tell customers, " + span.En}.Both(), ""
		}), op.Reads(func(ctx context.Context, in noticeIn) string {
			also := s.saidAlready(ctx, in).In(who.From(ctx).Lang)
			if brief(in.Text) {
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
			return words.T{De: "Kunden nicht mehr sagen: " + first(n.Text, 160), En: "No longer tell customers: " + first(n.Text, 160)}.Both(), ""
		}))
}

// brief: a title can say it whole. What is longer stands below it, never cut in the middle: a yes confirms every word.
func brief(text string) bool { return utf8.RuneCountInString(strings.TrimSpace(text)) <= 160 }

type noticeIn struct {
	Notice int64  `json:"notice,omitempty" jsonschema:"the notice's number, to change it"`
	Text   string `json:"text" jsonschema:"as customers read it, in one or two sentences, with the days written out"`
	Starts op.Day `json:"starts,omitempty" jsonschema:"the first day it holds. With neither day given, the days its text names count; else today"`
	Ends   op.Day `json:"ends,omitempty" jsonschema:"the last day it holds; left out: until someone ends it"`
	// Who waits for just that hears of it, too.
	Requests []int64 `json:"requests,omitempty" jsonschema:"requests that wait for an answer and that this changes: what lies ready for them is written anew"`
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
	if err := s.reckon(ctx, s.shutDays(n), in.Requests); err != nil {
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
		if from, to = s.daysIn(text); to == "" && shut.MatchString(text) && spans.MatchString(text) && !often.MatchString(text) && !timed(text) {
			// It would never end.
			return "", "", fault.Bad("Von wann bis wann? | Die Tage im Satz kann ich nicht sicher lesen. | Schreib sie mit Monat, zum Beispiel: vom 31. Dezember bis 3. Januar.", "From when to when? | I cannot read the days in the sentence for sure. | Write them with their month, such as: from 31 December to 3 January.")
		}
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
