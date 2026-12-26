package service

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Which days an answer has somebody come on, and whether we are there then: closed days by the day (S-67), public
// holidays nobody has said anything about (S-80). By code: a model reads "Saturday" and thinks of the opening hours.

// What a notice says of a day.
type standing string

const (
	isShut  standing = "shut"
	isShort standing = "short" // we are there, at other hours
	isOpen  standing = "open"  // as on any other day
)

var (
	// usual, less and upFront are how a notice speaks of a day beside "open" and "closed".
	usual   = regexp.MustCompile(`(?i)\b(normal\w*|wie (immer|sonst|gewohnt|üblich)|regulär\w*|gewohnt\w*|as (usual|always)|regular|usual)\b`)
	less    = regexp.MustCompile(`(?i)\b(nur|kürzer|früher|eher|(andere|geänderte|verkürzte)\w* (öffnungs)?zeiten|only|shorter|early|earlier|(other|different|reduced) (opening )?hours|(vor|nach)?mittags?)\b`)
	upFront = regexp.MustCompile(`(?i)^[^:]*\b(zu|geschlossen|offen|closed|shut|open)\b[^:]*$|^[^:]*geöffnet[^:]*$`)
	parts   = regexp.MustCompile(`[;()]|[,:](?:\s|$)|\s[–—-]\s|\s(?:aber|doch|sonst|danach|dann|but|then|after that)\s`)
)

// fromTo are hours with a dash between them, which parts nothing.
var fromTo = regexp.MustCompile(`(\d)\s?[–—-]\s?(\d)`)

// standsIn is what one part of a sentence says of the day beside it.
func standsIn(part string) standing {
	off, on := shut.MatchString(part) || closes.MatchString(part), open.MatchString(part)
	switch {
	case usual.MatchString(part):
		return isOpen
	case (off || on) && (less.MatchString(part) || timed(part)), !off && !on && timed(part):
		return isShort
	case off:
		return isShut
	case on:
		return isOpen
	}
	return ""
}

// readsOf is the first part of a text that says something, and what.
func readsOf(text string) (standing, string) {
	for _, p := range parts.Split(fromTo.ReplaceAllString(text, "$1–$2"), -1) {
		if x := standsIn(p); x != "" {
			return x, strings.Trim(p, " .,;:!?")
		}
	}
	return "", ""
}

// dayRead is a day or some that a notice names, what it says of them and in which words.
type dayRead struct {
	proof.Span
	is    standing
	words string
}

// reading takes a notice apart: "Am 25. haben wir zu, am 29. normal offen und an Silvester von 10 bis 13 Uhr" says
// something else of each day. What it says stands behind the day, or behind the one it goes with; before it only where
// a sentence begins like that: "Zu ist am 1. Januar".
func reading(text string, near time.Time) []dayRead {
	spans := slices.DeleteFunc(proof.Spans(text, near), func(x proof.Span) bool { return x.Back })
	out := make([]dayRead, len(spans))
	for i := len(spans) - 1; i >= 0; i-- {
		x := dayRead{Span: spans[i]}
		x.is, x.words = readsOf(x.After)
		first := i == 0 || spans[i-1].Around != x.Around
		if x.is == "" && first && upFront.MatchString(x.Before) {
			x.is, x.words = readsOf(x.Before)
		}
		if x.is == "" && x.Joined && i+1 < len(out) {
			x.is, x.words = out[i+1].is, out[i+1].words
		}
		if x.is == "" && first {
			x.is, x.words = readsOf(x.Before)
		}
		out[i] = x
	}
	for i := range out { // "Zu ist am 24., 25. und 26. Dezember"
		if i > 0 && out[i].is == "" && out[i-1].Joined {
			out[i].is, out[i].words = out[i-1].is, out[i-1].words
		}
	}
	return out
}

// on is what a notice says of a day, and in which words; "" where it says nothing. Of two that name it the one that
// names fewer days counts: closed from 24 December to 3 January, on the 29th we are there.
func (s *Service) on(n Notice, d time.Time) (standing, string) {
	x := day(d)
	if x < n.Starts || n.Ends != "" && x > n.Ends {
		return "", ""
	}
	whole := func() (standing, string) {
		switch {
		case closes.MatchString(n.Text):
			return isShut, n.Text
		case shuts(n.Text):
			return isShort, n.Text
		case open.MatchString(n.Text):
			return isOpen, n.Text
		}
		return "", ""
	}
	order := map[standing]int{isShut: 3, isOpen: 2, isShort: 1}
	var is standing
	var words string
	names, hit, least := false, false, 0
	for _, l := range reading(n.Text, store.Parse(n.At).In(s.Config.Zone)) {
		from, to := day(l.From), day(l.To)
		if l.Till {
			from = n.Starts
		}
		if l.Since && from == to {
			to = "9999"
		}
		names = names || to >= n.Starts
		if x < from || to < x {
			continue
		}
		long := 1 << 20
		if to != "9999" {
			long = int(store.Parse(to).Sub(store.Parse(from)).Hours() / 24)
		}
		if !hit || long < least || long == least && order[l.is] > order[is] {
			hit, least, is, words = true, long, l.is, l.words
		}
	}
	switch {
	case hit && is != "":
		return is, words
	case hit || !names:
		return whole()
	}
	return "", ""
}

// shutOn: we are closed on that day, or there at other hours.
func (s *Service) shutOn(n Notice, d time.Time) bool {
	is, _ := s.on(n, d)
	return shuts(n.Text) && (is == isShut || is == isShort)
}

// shuts: it says that we are closed, or when we are back.
func shuts(text string) bool { return shut.MatchString(text) || again.MatchString(text) }

var again = regexp.MustCompile(`(?i)\b(wieder (für (euch|sie) )?(da|offen|geöffnet)|(back|open again|reopen) (on|from|in))\b`)

// speaks: it says something of whether we are there on that day.
func (s *Service) speaks(n Notice, d time.Time) bool {
	is, _ := s.on(n, d)
	return is != "" && (shuts(n.Text) || open.MatchString(n.Text))
}

// shutDays are the days ahead a notice says we are closed on, or there at other hours; sixty where nobody knows its end.
func (s *Service) shutDays(n Notice) (out []string) {
	for i, t := 0, now().In(s.Config.Zone); i < 60; i++ {
		if d := t.AddDate(0, 0, i); s.shutOn(n, d) {
			out = append(out, day(d))
		}
	}
	return out
}

var (
	// there is what a sentence says that has somebody come, or be told, brought or sent something by a day.
	there = regexp.MustCompile(`(?i)\b(da|passt|geht|klappt|gern|gerne|fertig|bereit|komm\w*|hol\w*|bring\w*|liefer\w*|schick\w*|versend\w*|meld\w*|ruf\w*|termine?|reserv\w*|bis|ab|by|until|ready|works?|fine|come|drop|pick|collect|deliver\w*|ship\w*|arrives?|call|reply|write|appointment|slot|suits?)\b|abhol|vorbei|abgabe|spätestens|zustell`)
	// visit is what an answer says that names no day to someone who asked about one.
	visit = regexp.MustCompile(`(?i)\b(ja|yes|passt|klappt|(wir|jemand) (ist|sind)[^.]{0,20} da|komm\w*|fertig|ready|works|fine|come)\b|abhol|vorbei`)
	feier = regexp.MustCompile(`(?i)feiertag|(public|bank) holiday|\bholidays\b`)
)

func timed(text string) bool {
	return slices.ContainsFunc(proof.Check(text, nil), func(f proof.Fact) bool { return f.Kind == "time" })
}

// known is what is said here about single days, looked up once for an answer.
type known struct {
	s       *Service
	said    map[string]bool
	notices []Notice
	src     []proof.Source
	ms      []Message
	written time.Time // the day the answer was written on; zero: today
}

// next is the day a weekday means: said on a Friday, "Friday" is the one in a week, for today is called today. Where the
// customer named a day by its date, or today, it is that one.
func (k *known) next(x proof.Span, wrote time.Time, asked bool) time.Time {
	if !x.Weekday || !x.From.Equal(x.To) {
		return x.From
	}
	if asked {
		for _, y := range k.named() {
			if y.Weekday() == x.From.Weekday() && !y.Before(x.From) {
				return y
			}
		}
	}
	if day(x.From) == day(wrote) {
		return x.From.AddDate(0, 0, 7)
	}
	return x.From
}

// named are the days the customer named since our last answer, by their date or as today and tomorrow.
func (k *known) named() (out []time.Time) {
	for i := len(k.ms) - 1; i >= 0 && k.ms[i].Dir != "out"; i-- {
		if m := k.ms[i]; m.Dir == "in" {
			for _, x := range proof.Spans(m.Subject+"\n"+m.Text, store.Parse(m.At).In(k.s.Config.Zone)) {
				if !x.Weekday && !x.Of && x.From.Equal(x.To) {
					out = append(out, x.From)
				}
			}
		}
	}
	return out
}

// told: a colleague named this day since the customer last wrote.
func (k *known) told(d time.Time) bool {
	last := int64(0)
	for _, m := range k.ms {
		if m.Dir == "in" {
			last = m.ID
		}
	}
	return slices.ContainsFunc(k.ms, func(m Message) bool {
		return m.Dir == "note" && m.Author == "person" && m.ID > last && slices.ContainsFunc(proof.Spans(m.Text, store.Parse(m.At).In(k.s.Config.Zone)), func(x proof.Span) bool { return x.Has(d) })
	})
}

// shutBy is the notice that says we are closed on that day.
func (k *known) shutBy(d time.Time) *Notice {
	for _, n := range k.notices {
		if k.s.shutOn(n, d) && !k.told(d) {
			return &n
		}
	}
	return nil
}

// holiday is the reason why nobody knows whether we are there on that day; "" where it is one like any other, or
// somebody has said it. closed: the answer says that we are not.
func (k *known) holiday(d time.Time, closed bool, lang string) string {
	f, ok := feasted(d)
	if !ok || k.said[f.key(d)] || k.said[day(d)] || k.told(d) || slices.ContainsFunc(k.notices, func(n Notice) bool { return k.s.speaks(n, d) }) {
		return ""
	}
	last := slices.IndexFunc(k.ms, func(m Message) bool { return m.Dir == "note" && m.Author == "person" && m.ID > newest(k.ms).ID })
	if last >= 0 {
		return "" // whoever told us what to write had the day before them
	}
	for _, x := range k.src {
		if x.Said || !strings.HasPrefix(x.Ref, "topic/") && x.Ref != "house" {
			continue
		}
		for _, line := range strings.FieldsFunc(x.Text, func(r rune) bool { return strings.ContainsRune("\n!?;", r) }) {
			for _, part := range strings.Split(line, ". ") {
				if feier.MatchString(part) && (shut.MatchString(part) && closed || !shut.MatchString(part) && open.MatchString(part)) {
					return ""
				}
			}
		}
		if slices.ContainsFunc(proof.Spans(x.Text, d), func(x proof.Span) bool { return !x.Weekday && x.Has(d) }) {
			return ""
		}
	}
	out := f.is(d, now().In(k.s.Config.Zone))
	if closed {
		return words.T{De: out.De + " Habt ihr da zu?", En: out.En + " Are you closed then?"}.In(lang)
	}
	return words.T{De: out.De + " Habt ihr da offen?", En: out.En + " Are you open then?"}.In(lang)
}

func (s *Service) knownDays(ctx context.Context, ms []Message, src []proof.Source) (*known, error) {
	k := &known{s: s, src: src, ms: ms}
	var err error
	if k.said, err = s.saidHolidays(ctx); err != nil {
		return nil, err
	}
	k.notices, err = s.notices(ctx)
	return k, err
}

// closedOn is what an answer passes over that has somebody come on such a day.
func (s *Service) closedOn(n Notice, d, today time.Time) words.T {
	on := dated(day(d))
	de, en := "Am "+weekdays[d.Weekday()].De+", "+on.De+",", "On "+weekdays[d.Weekday()].En+", "+on.En+","
	switch day(d) {
	case day(today):
		de, en = "Heute", "Today"
	case day(today.AddDate(0, 0, 1)):
		de, en = "Morgen", "Tomorrow"
	}
	is, said := s.on(n, d)
	if is == isShut {
		return words.T{De: de + " habt ihr geschlossen. Davon sagt die Antwort nichts.", En: en + " you are closed. The answer says nothing of it."}
	}
	return words.T{De: de + " gilt: „" + first(said, 160) + "“ Davon sagt die Antwort nichts.", En: en + " this holds: “" + first(said, 160) + "” The answer says nothing of it."}
}

// closedDays are the days a notice still says something else of than the topics do, in one sentence. "" where nobody
// knows its end.
func (s *Service) closedDays(n Notice) words.T {
	var off, short []time.Time
	for _, x := range s.shutDays(n) {
		d := store.Parse(x)
		if is, _ := s.on(n, d); is == isShut {
			off = append(off, d)
		} else {
			short = append(short, d)
		}
	}
	if len(off)+len(short) == 0 || n.Ends == "" && len(off)+len(short) > 40 {
		return words.T{}
	}
	a, b := listed(off), listed(short)
	switch {
	case len(short) == 0:
		return words.T{De: upper(a.De) + " habt ihr zu.", En: "You are closed " + a.En + "."}
	case len(off) == 0:
		return words.T{De: upper(b.De) + " habt ihr andere Zeiten.", En: "You keep other hours " + b.En + "."}
	}
	return words.T{De: upper(a.De) + " habt ihr zu, " + b.De + " andere Zeiten.", En: "You are closed " + a.En + ", and keep other hours " + b.En + "."}
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// listed says days as one says them: "am 25. und 26. Dezember und vom 2. bis 6. Januar".
func listed(l []time.Time) words.T {
	var de, en []string
	for i := 0; i < len(l); {
		run := i + 1
		for run < len(l) && day(l[run-1].AddDate(0, 0, 1)) == day(l[run]) {
			run++
		}
		if a, b := l[i], l[run-1]; run-i > 2 {
			from := words.T{De: strconv.Itoa(a.Day()) + ".", En: strconv.Itoa(a.Day())}
			if a.Month() != b.Month() {
				from = dated(day(a))
			}
			de, en = append(de, "vom "+from.De+" bis "+dated(day(b)).De), append(en, "from "+from.En+" to "+dated(day(b)).En)
			i = run
			continue
		}
		// Those of one month together, up to the next long run.
		var d, e []string
		m := l[i].Month()
		for ; i < len(l) && l[i].Month() == m && (len(d) == 0 || i+2 >= len(l) || day(l[i].AddDate(0, 0, 2)) != day(l[i+2])); i++ {
			d, e = append(d, strconv.Itoa(l[i].Day())+"."), append(e, strconv.Itoa(l[i].Day()))
		}
		de, en = append(de, "am "+enumerate(d, "und")+" "+months[m-1]), append(en, "on "+enumerate(e, "and")+" "+m.String())
	}
	return words.T{De: strings.Join(de, " und "), En: strings.Join(en, " and ")}
}

func enumerate(l []string, and string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " " + and + " " + l[len(l)-1]
}

// away is why an answer waits that has somebody come on a day we are not there, or may not be. The day is marked
// in it. text is what is read, marks whose facts they are.
func (s *Service) away(ctx context.Context, text string, leaves time.Time, k *known, facts []proof.Fact, marks bool) ([]proof.Fact, []gate.Reason) {
	lang, today := who.From(ctx).Lang, day(leaves)
	var out []gate.Reason
	add := func(code proof.Off, says string, at *proof.Span) {
		if !slices.ContainsFunc(out, func(r gate.Reason) bool { return r.Says == says }) {
			out = append(out, gate.Reason{Code: string(code), Says: says})
		}
		if at == nil || !marks {
			return
		}
		hit := false
		for i, f := range facts {
			if f.Start < at.End && at.Start < f.End {
				hit = true
				if f.Off == "" {
					facts[i].State, facts[i].Off, facts[i].Ref, facts[i].Name, facts[i].Quote = proof.Open, code, "", "", says
				}
			}
		}
		if !hit { // "today" is no fact of its own
			facts = append(facts, proof.Fact{Text: at.Text, Kind: "date", Start: at.Start, End: at.End, State: proof.Open, Off: code, Quote: says})
			sort.SliceStable(facts, func(i, j int) bool { return facts[i].Start < facts[j].Start })
		}
	}
	heard := func(n *Notice) bool { // it goes by the hours of just that notice
		return slices.ContainsFunc(facts, func(f proof.Fact) bool { return f.Kind == "time" && f.Ref == "notice/"+itoa(n.ID) })
	}
	about := func(d time.Time, closed bool, at *proof.Span) {
		if n := k.shutBy(d); n != nil && !closed && !heard(n) {
			add(proof.Shut, s.closedOn(*n, d, now().In(s.Config.Zone)).In(lang), at)
		} else if n == nil {
			if why := k.holiday(d, closed, lang); why != "" {
				add(proof.Free, why, at)
			}
		}
	}
	named, wrote := false, leaves
	if !k.written.IsZero() {
		wrote = k.written
	}
	for _, x := range proof.Spans(text, leaves) {
		if on := k.next(x, wrote, true); !on.Equal(x.From) {
			x.From, x.To = on, on
		}
		if x.Of || x.Listed || x.Back || day(x.To) < today {
			continue
		}
		closed, comes := shut.MatchString(x.Around), open.MatchString(x.Around) || there.MatchString(x.Around) || timed(x.Around)
		if !closed && !comes || feier.MatchString(x.Around) && !closed && !open.MatchString(x.Around) {
			continue
		}
		named = true
		for d := x.From; !d.After(x.To) && d.Before(x.From.AddDate(0, 0, 21)); d = d.AddDate(0, 0, 1) {
			if on := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, s.Config.Zone); day(on) >= today && (x.From.Equal(x.To) || d.Equal(x.From) || d.Equal(x.To)) {
				about(on, closed, &x)
			}
		}
	}
	if named {
		return facts, out
	}
	hour, says := false, shut.MatchString(text)
	if marks { // they are this text's
		hour = slices.ContainsFunc(facts, func(f proof.Fact) bool { return f.Kind == "time" })
	} else {
		hour = timed(text)
	}
	if !hour && !says && !open.MatchString(text) && !visit.MatchString(text) {
		return facts, out
	}
	// It names no day itself: then it is about the one they asked for.
	asked := false
	for i := len(k.ms) - 1; i >= 0 && k.ms[i].Dir != "out"; i-- {
		if m := k.ms[i]; m.Dir == "in" {
			at := store.Parse(m.At).In(s.Config.Zone)
			for _, x := range proof.Spans(m.Subject+"\n"+m.Text, at) {
				on := k.next(x, at, false)
				if x.Of || x.Listed || day(on) < today || !x.From.Equal(x.To) {
					continue
				}
				asked = true
				about(time.Date(on.Year(), on.Month(), on.Day(), 12, 0, 0, 0, s.Config.Zone), says, nil)
			}
		}
	}
	if asked || says || !hour && !open.MatchString(text) {
		return facts, out
	}
	for _, n := range k.notices {
		if !shuts(n.Text) || heard(&n) {
			continue
		}
		days := s.shutDays(n)
		ahead := 14
		if !slices.ContainsFunc(days, func(d string) bool { return !festive(store.Parse(d)) }) {
			ahead = 2 // that nobody is there at Christmas surprises no one: only right before it
		}
		if len(days) == 0 || days[0] > s.dayOf(leaves.AddDate(0, 0, ahead)) {
			continue
		}
		if x := s.closedDays(n); x.De != "" {
			add(proof.Shut, words.T{De: x.De + " Davon sagt die Antwort nichts.", En: x.En + " The answer says nothing of it."}.In(lang), nil)
			break
		}
		since := words.T{De: "Gerade gilt", En: "True right now"}
		if n.Starts > today {
			on := dated(n.Starts)
			since = words.T{De: "Ab " + on.De + " gilt", En: "True from " + on.En + " on"}
		}
		add(proof.Shut, words.T{De: since.De + ": „" + n.Text + "“ Davon sagt die Antwort nichts.", En: since.En + ": “" + n.Text + "” The answer says nothing of it."}.In(lang), nil)
		break
	}
	return facts, out
}

// offDays says the same of what stands on a card with a question or a task: what the customer could hear meanwhile.
func (s *Service) offDays(ctx context.Context, p desk.Proposal, request int64) ([]gate.Reason, error) {
	var in TellIn
	if p.Op != "tellAgent" || json.Unmarshal(p.Input, &in) != nil || in.Meanwhile == "" {
		return nil, nil
	}
	ms, err := s.messages(ctx, request)
	if err != nil {
		return nil, err
	}
	k, err := s.knownDays(ctx, ms, nil)
	if err != nil {
		return nil, err
	}
	_, out := s.away(ctx, orElse(in.MeanwhileOurs, in.Meanwhile), now().In(s.Config.Zone), k, nil, false)
	return out, nil
}

type reckonJob struct {
	Days     []string `json:"days,omitempty"`
	Requests []int64  `json:"requests,omitempty"`
	Topic    int64    `json:"topic,omitempty"` // whose prices changed
	Over     []string `json:"over,omitempty"`  // what it told before
	Told     int64    `json:"told,omitempty"`  // the topic that says something new
}

// reckon has what lies ready looked at once more after somebody said something about single days, or something that
// touches these requests.
func (s *Service) reckon(ctx context.Context, days []string, requests []int64) error {
	if len(days)+len(requests) == 0 {
		return nil
	}
	slices.Sort(days)
	return s.Jobs.Add(ctx, "reckon", itoa(now().UnixNano()), reckonJob{Days: slices.Compact(days), Requests: requests}, time.Time{})
}

func (s *Service) reckonJobs() { jobs.Handle(s.Jobs, "reckon", 1, 3, s.anew) }

// anew has the agent write anew what lies ready and passes over what was just said: an answer that has somebody come on
// a closed day, a question about it, one that only waited for this or that a topic answers by now. What a colleague typed stays, with the reason on it.
func (s *Service) anew(ctx context.Context, in reckonJob) error {
	if !s.AI.Ready() {
		return nil // the card says it, and nobody else could write it
	}
	ctx = s.auto(ctx)
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal p WHERE op IN ('sendAnswer','tellAgent') AND state IN ('open','later') AND ref LIKE 'request/%'
		AND NOT EXISTS (SELECT 1 FROM kit_job j WHERE j.kind='work' AND 'request/'||j.key=p.ref AND j.state IN ('waiting','running'))`)
	if err != nil {
		return err
	}
	for _, p := range l {
		_, id := split(p.Ref)
		again := slices.Contains(in.Requests, id)
		if p.Op == "sendAnswer" {
			var a Answer
			if json.Unmarshal(p.Input, &a) != nil || a.Draft == "" || a.Text != a.Draft {
				continue
			}
			if !again && len(in.Days) > 0 {
				c, err := s.check(ctx, a)
				if err != nil {
					continue
				}
				again = len(c.Holds) == 0 || slices.ContainsFunc(c.Holds, func(h gate.Reason) bool { return h.Code == string(proof.Shut) })
			}
			if !again && in.Topic != 0 {
				r, err := s.request(ctx, id)
				if err != nil || r.Topic != in.Topic && !slices.Contains(a.Topics, in.Topic) {
					continue
				}
				c, err := s.check(ctx, a)
				if err != nil {
					continue
				}
				// The customer may have named the old price: then it stands somewhere, and is over all the same.
				again = slices.ContainsFunc(c.Facts, func(f proof.Fact) bool {
					return f.Kind == "money" && (f.State == proof.Open || f.State == proof.Said && slices.ContainsFunc(in.Over, func(x string) bool { return proof.Amount(x) != "" && proof.Amount(x) == proof.Amount(f.Text) }))
				})
			}
		} else if !again {
			again = in.Told == 0 && s.asksOf(ctx, p, id, in.Days) || in.Told != 0 && s.settles(ctx, in.Told, p, id)
		}
		if again {
			if err := s.look(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// settles: a topic says something new, and this question to a colleague is about that. What they said to it already is on
// its way to the agent anyway, and a task is not done by a text.
func (s *Service) settles(ctx context.Context, topic int64, p desk.Proposal, request int64) bool {
	if p.Kind != "question" {
		return false
	}
	t, err := s.topic(ctx, topic)
	if err != nil {
		return false
	}
	soon, err := s.spoken(ctx)
	if t = soon[topic].said(t); err != nil || t.Tell == "" {
		return false
	}
	r, err := s.request(ctx, request)
	if err != nil {
		return false
	}
	ms, err := s.messages(ctx, request)
	return err == nil && (r.Topic == t.ID || speaksOf(t.Title+" "+t.Covers+" "+t.Tell, r, ms))
}

// asksOf: a question or a task speaks of one of these days, or the customer does.
func (s *Service) asksOf(ctx context.Context, p desk.Proposal, request int64, days []string) bool {
	var in TellIn
	_ = json.Unmarshal(p.Input, &in)
	ms, err := s.messages(ctx, request)
	if err != nil {
		return false
	}
	m := newest(ms)
	for text, at := range map[string]string{p.Title + "\n" + p.Why + "\n" + orElse(in.MeanwhileOurs, in.Meanwhile): p.At, m.Subject + "\n" + m.Text: m.At} {
		for _, x := range proof.Spans(text, store.Parse(at).In(s.Config.Zone)) {
			if !x.Of && !x.Listed && slices.ContainsFunc(days, func(d string) bool { return x.Has(store.Parse(d)) }) {
				return true
			}
		}
	}
	return false
}
