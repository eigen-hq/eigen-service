package service

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// A call is a call (S-85): whoever left only a number is called, not written to, and so is whoever we said we
// would call. Somebody does it and says how it went. That stands in the conversation, for us alone.

// rang is a call one of us made. The type called names things, so the word is taken.
const (
	rang    = "called"
	reached = "reached"
	missed  = "missed"
	// inWriting is the state of a call whose outcome they get in writing (S-102).
	inWriting = "write"
)

// CallIn is how a call went.
type CallIn struct {
	Request int64  `json:"request"`
	Reached bool   `json:"reached" jsonschema:"they were spoken to; false: nobody answered, and it comes back by itself in one or two hours, at the latest the next morning"`
	Text    string `json:"text,omitempty" jsonschema:"what was said or agreed, in a sentence. Only colleagues see it"`
	Day     op.Day `json:"day,omitempty" jsonschema:"the day something is to happen because of it: it comes back by itself then. Left out: the day the text names"`
	Write   bool   `json:"write,omitempty" jsonschema:"they get it in writing, too: the agent writes it, and a person says yes. It goes by mail, or onto their page where they asked there and left only a number"`
}

// CallNoted is where the request stands after a call.
type CallNoted struct {
	Request
	Message int64  `json:"message"`
	Back    string `json:"back,omitempty" jsonschema:"when it comes back by itself: a day, or a time where nobody answered"`
}

func (s *Service) callOps() {
	op.Add(s.R, op.Op{Name: "noteCall", Kind: op.Write, Retold: []string{"text"}, Does: words.T{De: "Anruf festhalten", En: "Note how a call went"}, Title: words.T{De: "Anruf festgehalten", En: "Noted how a call went"},
		About: "Notes that a colleague called a customer: spoken to, with what was agreed, or nobody answered. Spoken to settles the request, or keeps it until the day that was agreed; what lay ready for them goes. Nobody answered brings it back by itself. Nothing is sent. For a call that came in use createRequest."},
		s.noteCall)
}

func (s *Service) noteCall(ctx context.Context, in CallIn) (out CallNoted, err error) {
	r, err := s.request(ctx, in.Request)
	if err != nil {
		return out, err
	}
	note(ctx, r)
	in.Text = strings.TrimSpace(in.Text)
	me, local := who.From(ctx), now().In(s.Config.Zone)
	row := store.Set{"request": r.ID, "dir": rang, "author": "person", "by_sub": me.Sub, "by_name": me.Name, "via": missed, "text": in.Text, "topic": r.Topic, "at": stamp()}
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if !in.Reached {
			back := s.tryAgain(local)
			row["send_at"], out.Back = store.Time(back), store.Time(back)
			if out.Message, err = s.DB.Insert(ctx, "message", row); err != nil {
				return err
			}
			return s.callLater(ctx, r, back)
		}
		// What lay ready for them was said now: it stays with the call, and so does what we owe them with it.
		was, _ := s.prepared(ctx, r.ID)
		row["via"], row["quote"] = reached, was.Text
		if in.Write = in.Write && (r.Email != "" || r.Channel == ByPage); in.Write {
			row["state"] = inWriting
		}
		if out.Message, err = s.DB.Insert(ctx, "message", row); err != nil {
			return err
		}
		set := store.Set{"last_at": stamp(), "waits_since": "", "why": "", "kinds": spoken(r.Kinds)}
		if r.AnsweredAt == "" && r.Channel != ByUs {
			set["answered_at"] = stamp()
		}
		if r.State != Done && r.State != Aside {
			set["state"] = Waiting
		}
		on, what := string(in.Day), in.Text
		if on == "" {
			on = coming(in.Text, local)
		}
		if on == "" && was.Promise != "" && string(was.PromiseDay) > day(local) {
			on, what = string(was.PromiseDay), was.Promise
		}
		switch {
		case lawful(r): // the law's day stays
		case on != "":
			set["due_at"], set["due_why"], set["done_at"], set["state"] = on, orElse(what, words.T{De: "Am Telefon abgemacht", En: "Agreed on the phone"}.Both()), "", Waiting
			out.Back = on
		case r.DueAt <= day(local) || callsBack.MatchString(r.DueWhy): // that was this call
			set["due_at"], set["due_why"] = "", ""
		}
		if in.Write {
			set["state"], set["done_at"] = Working, ""
			if _, err := s.DB.Insert(ctx, "message", store.Set{"request": r.ID, "dir": "note", "author": "person", "by_sub": me.Sub, "by_name": me.Name, "at": stamp(),
				"text": words.T{De: "Schreib kurz, was wir am Telefon besprochen haben.", En: "Write briefly what we said on the phone."}.In(s.Lang())}); err != nil {
				return err
			}
		}
		if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
			return err
		}
		if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
			return err
		}
		if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
			return err
		}
		if err := s.leave(ctx, r, out.Message, was.Besides); err != nil {
			return err
		}
		if set["state"] == Working {
			return s.look(ctx, r.ID)
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if err = s.reindex(ctx, r.ID); err != nil {
		return out, err
	}
	out.Request, err = s.request(ctx, r.ID)
	return out, err
}

// tryAgain is when to call once more: in one or two hours, at the latest the next morning somebody is here.
func (s *Service) tryAgain(local time.Time) time.Time {
	back := local.Add(90 * time.Minute).Truncate(15 * time.Minute)
	if back.Hour() >= 8 && back.Hour() < 18 && day(back) == day(local) {
		return back
	}
	if local.Hour() >= 8 {
		back = local.AddDate(0, 0, 1)
	}
	for !works(back) {
		back = back.AddDate(0, 0, 1)
	}
	return midday(back, 8*60)
}

// callLater puts what waits here for a person off until then. Where nothing does, the call itself waits.
func (s *Service) callLater(ctx context.Context, r Request, back time.Time) error {
	_, n, err := s.DB.Exec(ctx, `UPDATE proposal SET state='later', until=? WHERE ref=? AND state IN ('open','failed','later')`, store.Time(back), ref(r.ID))
	if err != nil {
		return err
	}
	if n == 0 {
		raw, err := json.Marshal(TellIn{Request: r.ID})
		if err != nil {
			return err
		}
		if _, err := s.Desk.Propose(ctx, desk.Proposal{Op: "tellAgent", Input: raw, Kind: "handover", Ref: ref(r.ID), For: r.Owner, Rank: rank(r), State: "later", Until: store.Time(back),
			Title: words.T{De: r.Name + " noch einmal anrufen", En: "Call " + r.Name + " once more"}.Both(), Why: r.Gist}); err != nil {
			return err
		}
	}
	set := store.Set{"last_at": stamp(), "done_at": "", "why": ""}
	if r.State != Working { // else the agent is still writing what to say
		set["state"] = You
	}
	return s.DB.Update(ctx, "request", r.ID, set)
}

// holdOff keeps what the agent has just laid ready away until the next call, where nobody answered the last one.
func (s *Service) holdOff(ctx context.Context, r Request) error {
	back, err := store.One[string](ctx, s.DB, `SELECT send_at FROM message WHERE request=?1 AND dir=?2 AND via=?3 AND send_at>?4 AND id>(SELECT coalesce(max(id),0) FROM message WHERE request=?1 AND (dir IN ('in','out') OR dir=?2 AND via=?5)) ORDER BY id DESC LIMIT 1`, r.ID, rang, missed, stamp(), reached)
	if err != nil {
		return nil //nolint:nilerr // nobody missed them
	}
	_, _, err = s.DB.Exec(ctx, `UPDATE proposal SET state='later', until=? WHERE ref=? AND state='open'`, back, ref(r.ID))
	return err
}

// prepared is the answer that lies ready for a request.
func (s *Service) prepared(ctx context.Context, request int64) (a Answer, ok bool) {
	raw, err := store.One[string](ctx, s.DB, `SELECT input FROM proposal WHERE ref=? AND op='sendAnswer' AND state IN ('open','later','timed','failed') ORDER BY id DESC LIMIT 1`, ref(request))
	return a, err == nil && json.Unmarshal([]byte(raw), &a) == nil
}

// callsBack: what is due is a call.
var callsBack = regexp.MustCompile(`(?i)zurückruf|zurückzuruf|rückruf|anzurufen|\banruf(en)?\b|\bruf(e|en|t|st)?\b|\bcalls?\b`)

// byPhone: they are called, not written to. They left no address, or somebody said that one of us calls. What was
// agreed on the phone ("he brings it on Tuesday") is no call until something is to be said again.
func byPhone(r Request) bool {
	if r.Writes {
		return false
	}
	if r.State == Waiting && r.DueWhy != "" || r.Email != "" {
		return r.DueAt != "" && callsBack.MatchString(r.DueWhy)
	}
	return r.Channel != ByUs
}

var (
	// wantsBack: a noted call says that one of us is to call.
	wantsBack  = regexp.MustCompile(`(?i)zurückruf|zurückzuruf|zurückgeruf|rückruf|\bruf(e|en|t|st)?\b.{0,80}zurück|\bcall(s|ed|ing)?\b.{0,40}\bback\b|\b(bitte|soll|sollen|muss|please|should|must)\b.{0,80}(anrufen|angerufen|\bcall\b|\bphone\b)`)
	partOfDay  = regexp.MustCompile(`(?i)\b(?:(?:ab|bis|nach|vor|um|gegen|zwischen|after|before|by|at|until|between)\s+\d{1,2}(?:[:.]\d{2})?(?:\s*(?:und|and|-|bis)\s*\d{1,2}(?:[:.]\d{2})?)?(?:\s*(?:uhr|am|pm|o'clock))?|(?:am\s+|heute\s+|morgen\s+)?(?:vormittags?|mittags?|nachmittags?|abends?)|in the (?:morning|afternoon|evening))`)
	theDayOf   = regexp.MustCompile(`(?i)^(am|heute|morgen)\s+`)
	germanPart = regexp.MustCompile(`(?i)^(vormittag|mittag|nachmittag|abend)s?$`)
	// The points in a date end no sentence.
	sentence = regexp.MustCompile(`(?:\d\.\d{1,2}\.(?:\d|\s+\p{Ll})|\d\.(?:\d|\s*(?:Jan|Feb|Mär|Mar|Apr|Mai|May|Jun|Jul|Aug|Sep|Okt|Oct|Nov|Dez|Dec))|[^.!?\n])+[.!?]*`)
)

// saidIt: the last clause of a note says that they were told everything: "erledigt, hab ihr beides gesagt". Not what they
// were told ("hab ihr gesagt, dass ...") and not what is still open ("noch nicht erledigt").
var saidIt = regexp.MustCompile(`(?i)(?:^\s*|[.,;:!–-]\s*|\b(?:und|schon|bereits|alles|damit|hat sich)\s+)(?:erledigt|beantwortet|geklärt|sorted|settled|all done|answered(?: already)?|already answered)[\s.!]*$|` +
	`\bhab(?:e|en)?\s+(?:ich\s+|wir\s+)?(?:(?:ihr|ihm|ihnen|es|das|dem kunden|der kundin)\s+)*(?:alles|beides|es|das|schon|gleich|direkt|bereits)\s+(?:\pL+\s+)?(?:gesagt|erklärt|beantwortet|geklärt)[\s.!]*$|` +
	`\b(?:told|answered)\s+(?:her|him|them)\s+(?:both|everything|all of it|it all|already|on the spot)[\s.!]*$`)

func settledBy(line string) bool { return saidIt.MatchString(line) }

// settledNote: whoever noted it told them everything already, and we promised nothing.
func (s *Service) settledNote(text string) bool {
	l := sentence.FindAllString(strings.TrimSpace(text), -1)
	return len(l) > 0 && settledBy(l[len(l)-1]) && !wantsBack.MatchString(text) && s.promises(text) == nil
}

// callBack reads in a colleague's note of a call who is to call back, and by when: "Tom soll nachmittags zurückrufen".
// Code reads it, so it counts at once and also while no model answers: a name counts only where exactly one person
// here has it, a day only where it is still to come.
func (s *Service) callBack(ctx context.Context, text, customer string) (owner, on, why string, err error) {
	local := now().In(s.Config.Zone)
	for _, line := range sentence.FindAllString(text, -1) {
		if !wantsBack.MatchString(line) {
			continue
		}
		if owner, err = s.named(ctx, line, customer); err != nil {
			return "", "", "", err
		}
		part := partOfDay.FindString(line)
		// The day is a date of its own: tomorrow, "morgen Vormittag" would be wrong.
		if x := theDayOf.ReplaceAllString(part, ""); germanPart.MatchString(x) {
			part = strings.TrimSuffix(strings.ToLower(x), "s") + "s"
		}
		if l := ahead(line, local); len(l) > 0 {
			on = day(l[0])
		}
		if on == "" && part != "" {
			on = day(local)
		}
		w := words.T{De: "Zurückrufen", En: "Call back"}
		if part != "" {
			w.De, w.En = w.De+", "+part, w.En+", "+part
		}
		return owner, on, w.Both(), nil
	}
	return "", "", "", nil
}

// named is the one colleague a sentence names, by first or whole name. The customer may be called the same.
func (s *Service) named(ctx context.Context, line, customer string) (sub string, err error) {
	type mate struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
	}
	all, err := store.All[mate](ctx, s.DB, `SELECT sub, name FROM kit_person WHERE active=1 AND gone=0 AND name<>''`)
	if err != nil {
		return "", err
	}
	names := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && r != '-' })
	}
	theirs := names(customer)
	said := slices.DeleteFunc(names(line), func(w string) bool { return slices.Contains(theirs, w) })
	var found []string
	for _, p := range all {
		if f := strings.Fields(strings.ToLower(p.Name)); slices.Contains(said, f[0]) || len(f) > 1 && len(f[len(f)-1]) > 3 && slices.Contains(said, f[len(f)-1]) {
			found = append(found, p.Sub)
		}
	}
	if len(found) != 1 {
		return "", nil
	}
	return found[0], nil
}

// partOf is a part of a day in one word with it: "Dienstagabend", and "Dienstag morgen", which is not tomorrow.
var partOf = regexp.MustCompile(`(?i)(montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonnabend|sonntag) ?(morgen|früh|vormittag|mittag|nachmittag|abend|nacht)([^\pL]|$)`)

// short is a weekday as people note it, "bis Fr" or "Di 14 Uhr". With nothing beside it, it may be another word: "So machen wir das".
var (
	short     = regexp.MustCompile(`(^|[^\pL])((?:[Aa]m|[Bb]is|[Aa]b|[Nn]ächsten|[Kk]ommenden) )?(Mo|Di|Mi|Do|Fr|Sa|So)\.?( (?:\d{1,2}(?::\d\d)? ?Uhr|früh|vormittags?|mittags?|nachmittags?|abends?))?([^\pL]|$)`)
	weekdayOf = map[string]string{"Mo": "Montag", "Di": "Dienstag", "Mi": "Mittwoch", "Do": "Donnerstag", "Fr": "Freitag", "Sa": "Samstag", "So": "Sonntag"}
)

// ahead are the days from today on that a text about what is still to come names, the earliest first. Who says "am
// Dienstag" on a Tuesday means the next one: today is "heute".
func ahead(text string, local time.Time) []time.Time {
	var out []time.Time
	text = short.ReplaceAllStringFunc(text, func(x string) string {
		if m := short.FindStringSubmatch(x); m[2]+m[4] != "" {
			return m[1] + m[2] + weekdayOf[m[3]] + m[4] + m[5]
		}
		return x
	})
	for _, x := range proof.Spans(partOf.ReplaceAllString(text, "$1$3"), local) {
		if x.Weekday && x.From.Equal(x.To) && day(x.From) == day(local) {
			x.From = x.From.AddDate(0, 0, 7)
			x.To = x.From
		}
		for _, d := range []time.Time{x.From, x.To} {
			if day(d) >= day(local) {
				out = append(out, d)
			}
		}
	}
	if len(out) == 0 { // Spans knows single days: "nächste Woche", "in drei Tagen" and "Mitte Januar" are read here (S-127)
		for _, x := range form.Days(text, local) {
			if len(proof.Spans(x.Quote, local)) > 0 { // read above, and over: "am 24. Dezember" is not the one in a year
				continue
			}
			for _, d := range []string{x.First, x.Last} {
				if t, err := time.ParseInLocation(time.DateOnly, d, local.Location()); err == nil && d >= day(local) {
					out = append(out, t)
				}
			}
		}
	}
	if len(out) == 0 {
		out = loose(text, local)
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}

var (
	// loosely is a time to come that names no day: "in 2 bis 3 Tagen", "in den nächsten Tagen", "within 48 hours".
	loosely = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:in|innerhalb(?: von)?|binnen|within)(?: den| der| the)?( nächsten| kommenden| next)?(?: (\d{1,3}|zwei|drei|vier|fünf|two|three|four|five|(?:ein )?paar|einigen|wenigen|(?:a )?few|a couple of))?(?: ?(?:-|–|bis(?: zu)?|oder|to|or) ?(?:\d{1,3}|\pL+))? (stunden|hours|(?:werk|arbeits|working |business )?(?:tagen?|days)|wochen|weeks)(?:[^\pL]|$)`)
	weekend = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:am|übers|dieses|nächstes|kommendes|(?:at|on|over) the|this|next) (?:wochenende|weekend)(?:[^\pL]|$)`)
	howMany = map[string]int{"zwei": 2, "two": 2, "drei": 3, "three": 3, "vier": 4, "four": 4, "fünf": 5, "five": 5}
)

// loose are the first days on which something may be that nobody named a day for (S-127).
func loose(text string, local time.Time) (out []time.Time) {
	for _, m := range loosely.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(m[2])
		if n = cmp.Or(n, howMany[strings.ToLower(m[2])]); n == 0 && (err == nil || m[1]+m[2] == "") {
			continue // "in Tagen" says nothing
		}
		d := local
		switch strings.ToLower(m[3]) {
		case "stunden", "hours":
			if n < 24 {
				continue // that is today
			}
			d = d.AddDate(0, 0, n/24)
		case "tage", "tagen", "days":
			d = d.AddDate(0, 0, cmp.Or(n, 3))
		case "wochen", "weeks":
			d = d.AddDate(0, 0, 7*cmp.Or(n, 2))
		default: // working days
			for n = cmp.Or(n, 3); n > 0; {
				if d = d.AddDate(0, 0, 1); works(d) {
					n--
				}
			}
		}
		out = append(out, d)
	}
	if weekend.MatchString(text) {
		out = append(out, local.AddDate(0, 0, cmp.Or((6-int(local.Weekday())+7)%7, 7)))
	}
	return out
}

// coming is the first day after today a text names; empty: none.
func coming(text string, local time.Time) string {
	for _, d := range ahead(text, local) {
		if x := day(d); x > day(local) && d.Before(local.AddDate(0, 3, 0)) {
			return x
		}
	}
	return ""
}

// works: people are at work on such a day.
func works(d time.Time) bool {
	return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && !festive(d)
}

// nextDay is the next day somebody is here: what is put off comes back then, not on a holiday nobody works on.
func (s *Service) nextDay(ctx context.Context) string {
	l, _ := s.notices(ctx) // without them it is still a day people work on
	d := now().In(s.Config.Zone).AddDate(0, 0, 1)
	for range 60 {
		if works(d) && !slices.ContainsFunc(l, func(n Notice) bool { return closes.MatchString(n.Text) && s.shutOn(n, d) }) {
			break
		}
		d = d.AddDate(0, 0, 1)
	}
	return day(d)
}

// lies says that something lay with one colleague for more than a working day: then it is everyone's (S-87).
func (s *Service) lies(since string) bool {
	t := store.Parse(since).In(s.Config.Zone)
	for t = t.AddDate(0, 0, 1); !works(t); {
		t = t.AddDate(0, 0, 1)
	}
	return now().After(t)
}

// Noted is something we said we would do, with its day.
type Noted struct {
	Day  string `json:"day" jsonschema:"2026-01-31"`
	Text string `json:"text"`
}

var (
	weSay = regexp.MustCompile(`(?i)(^|[^\pL])(wir|ich|we|i|we['’]ll|i['’]ll)([^\pL]|$)`)
	weDo  = regexp.MustCompile(`(?i)(^|[^\pL])(meld|ruf|schick|send|liefer|bring|hol|schreib|bescheid|klär|prüf|kümmer|reparier|überweis|erstatt|zahl|bestell|tausch|komm|fertig|call|get back|let you know|deliver|ship|check|look into|write|finish|ready|repair|fix|refund|pay|transfer|order|exchange|come|get it)`)
	weDid = regexp.MustCompile(`(?i)(^|[^\pL])(haben|habe|hatten|wurde|wurden|have|had|was|were|könnt|kannst|können sie|can you|could you)([^\pL]|$)`)
	// asARule is how something always goes, and no promise: "Wir liefern in der Regel in drei Tagen".
	asARule = regexp.MustCompile(`(?i)(^|[^\pL])(in der regel|normalerweise|gewöhnlich|üblicherweise|meist|meistens|usually|normally|typically|as a rule)([^\pL]|$)`)
)

// promises finds where an answer says that we do something by a day to come, so it can come back then.
func (s *Service) promises(text string) *Noted {
	local := now().In(s.Config.Zone)
	for _, line := range sentence.FindAllString(text, -1) {
		if strings.HasSuffix(line, "?") || !weSay.MatchString(line) || !weDo.MatchString(line) || weDid.MatchString(line) || asARule.MatchString(line) {
			continue
		}
		if on := coming(line, local); on != "" {
			return &Noted{on, first(line, 160)}
		}
	}
	return nil
}

// orderNo is a number an order, an invoice or a job goes by, as people write it.
var orderNo = regexp.MustCompile(`(?i)(?:bestell\pL*|auftrag\pL*|rechnung\pL*|order|invoice|nummer|number|nr\.?|no\.|#)(?:\s*(?:nr\.?|nummer|number|no\.?))?[\s:#-]*([a-z]{0,4}-?\d{3,12})\b`)

// sameOrder: both name one order.
func sameOrder(a, b string) bool {
	in := func(x, y string) bool {
		for _, m := range orderNo.FindAllStringSubmatch(x, -1) {
			if ok, _ := regexp.MatchString(`(?i)(^|[^\pL\d])`+regexp.QuoteMeta(m[1])+`([^\pL\d]|$)`, y); ok {
				return true
			}
		}
		return false
	}
	return in(a, b) || in(b, a)
}

// sameMatter is another open request of this customer that names the same order as this first message; 0: none.
func (s *Service) sameMatter(ctx context.Context, r Request, text string) (int64, error) {
	type said struct {
		Request int64  `json:"request"`
		Text    string `json:"text"`
	}
	l, err := store.All[said](ctx, s.DB, `SELECT m.request, m.subject||' '||m.text AS text FROM message m JOIN request o ON o.id=m.request
		WHERE o.customer=? AND o.id<>? AND o.joined=0 AND o.state IN ('working','you','waiting') AND m.dir='in' ORDER BY m.id DESC LIMIT 30`, r.Customer, r.ID)
	for _, x := range l {
		if sameOrder(text, x.Text) {
			return x.Request, err
		}
	}
	return 0, err
}

// grave is what a message gives away by its words alone, before anyone has read it.
func grave(subject, text string) []gate.Kind {
	return byWords([]Message{{ID: 1, Dir: "in", Subject: subject, Text: text}}, 0)
}

// noName are words for not knowing it. A customer is not called so.
var noName = regexp.MustCompile(`(?i)^[\s?.–-]*$|^(ich )?(weiß|weiss)( ich)? (es )?nicht$|^(unbekannt|anonym|keine ahnung|kein name|ohne name|ohne namen|unknown|anonymous|no name|don['’]?t know|n/?a)[.?]*$`)
