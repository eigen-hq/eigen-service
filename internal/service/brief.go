package service

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// What an AI reads of the big answers. The page draws where each fact stands in a text, how the weeks went and what a
// file weighs; whoever has it read out needs who wants what, what a yes does, and what is wrong with it (S-91). Each of
// these is the whole answer with some of it left out, so what is new in it comes along by itself.

// none leaves a field of the whole answer out.
type none = *struct{}

func each[A, B any](l []A, f func(A) B) []B {
	out := make([]B, len(l))
	for i, x := range l {
		out[i] = f(x)
	}
	return out
}

func (s *Service) briefs() {
	set := func(name string, f func(ctx context.Context, out any) any) {
		s.R.Get(name).Brief = f
	}
	set("getToday", op.Short(s.briefToday))
	set("getRequest", op.Short(s.briefWhole))
	// url is where it opens: whoever searches the whole cell at once goes there from what was found.
	type found struct {
		lineRequest
		URL string `json:"url"`
	}
	set("findRequests", op.Short(func(_ context.Context, l Requests) any {
		return struct {
			Requests
			List []found `json:"requests"`
		}{l, each(l.Requests, func(r Request) found {
			x := lineOfRequest(r)
			if l.Total <= 5 {
				x.Email = r.Email
			}
			return found{x, "/to/" + ref(r.ID)}
		})}
	}))
	set("findCustomers", op.Short(func(_ context.Context, l Customers) any {
		type somebody struct {
			Known
			URL string `json:"url"`
		}
		return struct {
			Customers
			List []somebody `json:"customers"`
		}{l, each(l.Customers, func(c Known) somebody { return somebody{c, "/to/" + customerRef(c.ID)} })}
	}))
	set("listTopics", op.Short(func(_ context.Context, l Topics) any {
		return map[string]any{"topics": each(l.Topics, lineOfTopic)}
	}))
	set("getTopic", op.Short(func(_ context.Context, t TopicWhole) any {
		return struct {
			oneTopic
			Lessons []lineLesson `json:"lessons"`
		}{oneTopic{TopicLife: t.TopicLife, Files: each(t.Files, lineOfFile)}, each(t.Lessons[:min(5, len(t.Lessons))], lineOfLesson)}
	}))
	set("tellAgent", op.Short(s.briefTold))
	set("writeFirst", op.Short(func(_ context.Context, b Begun) any {
		return struct {
			lineRequest
			Says string `json:"says"`
		}{lineOfRequest(b.Request), b.Says}
	}))
	set("sendAnswer", op.Short(func(ctx context.Context, x Sent) any {
		return struct {
			Sent
			Hint string `json:"hint,omitempty"`
		}{x, s.unkeptIn(ctx, x.Message)}
	}))
	set("checkAnswer", op.Short(func(_ context.Context, c Checked) any { return briefCheck(&c, true) }))
	set("listProposals", s.briefCards)
	set("getProposal", op.Short(func(ctx context.Context, p desk.Proposal) any { return s.lineOfCard(ctx, p, true) }))
	set("acceptProposal", op.Short(s.briefAccepted))
	// What changes one request or topic answers what it is now, in one line.
	for _, o := range s.R.All() {
		switch {
		case o.Brief != nil:
		case o.Answers(reflect.TypeFor[desk.Proposal]()): // put off, declined, handed on
			o.Brief = op.Short(func(ctx context.Context, p desk.Proposal) any {
				l := s.lineOfCard(ctx, p, false)
				l.Yes, l.Why, l.Without = "", "", ""
				return l
			})
		case o.Answers(reflect.TypeFor[Request]()):
			o.Brief = op.Short(func(_ context.Context, r Request) any { return lineOfRequest(r) })
		case o.Answers(reflect.TypeFor[Topic]()):
			o.Brief = op.Short(func(_ context.Context, t Topic) any {
				return struct {
					oneTopic
					Asked   none `json:"asked,omitempty"` // how it goes stands in getTopic
					ByAgent none `json:"byAgent,omitempty"`
					ByUs    none `json:"byUs,omitempty"`
					Changed none `json:"changed,omitempty"`
					Read    none `json:"read,omitempty"`
					Wrong   none `json:"wrong,omitempty"`
					InARow  none `json:"inARow,omitempty"`
					Needed  none `json:"needed,omitempty"`
				}{oneTopic: oneTopic{TopicLife: TopicLife{Topic: t}, Files: each(t.Files, lineOfFile)}}
			})
		}
	}
}

// lineRequest is a request in a list.
type lineRequest struct {
	Request
	Customer   none   `json:"customer,omitempty"`
	Email      string `json:"email,omitempty"`
	Phone      none   `json:"phone,omitempty"`
	Channel    none   `json:"channel,omitempty"`
	Subject    none   `json:"subject,omitempty"`
	Topic      string `json:"topic,omitempty"`
	TopicTitle none   `json:"topicTitle,omitempty"`
	Kinds      none   `json:"kinds,omitempty"`
	Urgent     int    `json:"urgent,omitempty"`
	Lang       none   `json:"lang,omitempty"`
	OwnerName  none   `json:"ownerName,omitempty"` // owner is their name already
	Happy      int    `json:"happy,omitempty"`
	At         none   `json:"at,omitempty"`
	AnsweredAt none   `json:"answeredAt,omitempty"`
	DoneAt     none   `json:"doneAt,omitempty"`
	LastAt     string `json:"lastAt,omitempty"`
}

func lineOfRequest(r Request) lineRequest {
	l := lineRequest{Request: r, Topic: r.TopicTitle, Urgent: r.Urgent, Happy: r.Happy, LastAt: r.LastAt}
	if r.LastAt == r.WaitsSince {
		l.LastAt = ""
	}
	return l
}

// lineCard is a prepared step: what a yes to it does, and why.
type lineCard struct {
	ID      int64          `json:"proposal,omitempty"`
	Title   string         `json:"title"`
	Yes     string         `json:"yes,omitempty"`
	Why     string         `json:"why,omitempty"`
	Without string         `json:"without,omitempty"`
	Ref     string         `json:"ref,omitempty"`
	For     string         `json:"for,omitempty"`
	State   desk.State     `json:"state,omitempty"`
	Until   string         `json:"until,omitempty"`
	Answer  string         `json:"answer,omitempty"`
	Text    string         `json:"text,omitempty"`
	Input   map[string]any `json:"input,omitempty"`
}

// workings are the fields of a step that say how it came to be, or that its card says in words.
var workings = []string{"request", "text", "ours", "draft", "written", "topics", "inner", "doubts", "unasked", "before", "besides", "learned", "meanwhile", "meanwhileOurs", "since", "wave"}

// lineOfCard is a card in a list, or in full with the text it sends.
func (s *Service) lineOfCard(ctx context.Context, p desk.Proposal, full bool) lineCard {
	l := lineCard{ID: p.ID, Title: p.Title, Yes: s.yes(ctx, p).In(who.From(ctx).Lang), Why: p.Why, Without: p.Without, Ref: p.Ref, For: p.For, Until: p.Until, Answer: p.Answer}
	if p.State != "open" {
		l.State = p.State
	}
	if !full {
		return l
	}
	if json.Unmarshal(p.Input, &l.Input) == nil {
		l.Text, _ = l.Input["text"].(string)
		maps.DeleteFunc(l.Input, func(k string, _ any) bool { return slices.Contains(workings, k) })
	}
	return l
}

func (s *Service) briefCards(ctx context.Context, out any) any {
	var l struct {
		Proposals []desk.Proposal `json:"proposals"`
	}
	if raw, err := json.Marshal(out); err != nil || json.Unmarshal(raw, &l) != nil {
		return out
	}
	return map[string]any{"proposals": each(l.Proposals, func(p desk.Proposal) lineCard { return s.lineOfCard(ctx, p, false) })}
}

// briefAccepted says what a yes did. What the step answered is told where the next one may need it.
func (s *Service) briefAccepted(ctx context.Context, a desk.Accepted) any {
	out := struct {
		ID     int64           `json:"proposal"`
		Title  string          `json:"title"`
		State  desk.State      `json:"state"`
		Until  string          `json:"until,omitempty"`
		Result json.RawMessage `json:"result,omitempty"`
		Hint   string          `json:"hint,omitempty"`
	}{ID: a.Proposal.ID, Title: a.Proposal.Title, State: a.Proposal.State, Until: a.Proposal.Until}
	if len(a.Result) < 400 {
		out.Result = a.Result
	}
	var x Sent
	if a.Proposal.Op == "sendAnswer" && json.Unmarshal(a.Result, &x) == nil {
		out.Hint = s.unkeptIn(ctx, x.Message)
	}
	return out
}

// lineCheck is what is wrong with a text, and where its facts come from.
type lineCheck struct {
	Nowhere []string   `json:"nowhere,omitempty"`
	Holds   []string   `json:"holds,omitempty"`
	Facts   []lineFact `json:"facts,omitempty"`
	To      string     `json:"to,omitempty"`
	Typed   string     `json:"typed,omitempty"`
	Rights  string     `json:"rights,omitempty"`
	Copies  []mail.Who `json:"copies,omitempty"`
	Files   []string   `json:"files,omitempty"`
	Missing *Missing   `json:"missing,omitempty"`
}

type lineFact struct {
	Text string `json:"text"`
	From string `json:"from,omitempty"`
	Off  string `json:"off,omitempty"`
}

func briefCheck(c *Checked, facts bool) *lineCheck {
	if c == nil {
		return nil
	}
	l := &lineCheck{Typed: c.Typed, Rights: c.Rights, Copies: c.Copies, Files: each(c.Files, func(f files.File) string { return f.Name }), Missing: c.Missing}
	if facts || c.Was != "" {
		l.To = c.To
	}
	for _, h := range c.Holds {
		l.Holds = append(l.Holds, h.Says)
	}
	l.Nowhere = append(l.Nowhere, c.Doubts...)
	for _, f := range c.Facts {
		switch {
		case f.State == proof.Open:
			if !slices.Contains(l.Nowhere, f.Text) {
				l.Nowhere = append(l.Nowhere, f.Text)
			}
		case facts:
			l.Facts = append(l.Facts, lineFact{f.Text, orElse(f.Name, f.Ref), string(f.Off)})
		}
	}
	return l
}

// lineDecision is something to decide: the step, who it is for, and what to look at first.
type lineDecision struct {
	lineCard
	Request *askedBy `json:"request,omitempty"`
	Asked   string   `json:"asked,omitempty"`
	Tells   string   `json:"tells,omitempty"`
	*lineCheck
	People []string `json:"people,omitempty"`
	Handed *Handed  `json:"handed,omitempty"`
}

// askedBy is the request a decision is about: that it waits, all of them do.
type askedBy struct {
	lineRequest
	Gist   string `json:"gist,omitempty"`
	State  none   `json:"state,omitempty"`
	LastAt none   `json:"lastAt,omitempty"`
}

// inFull is how many decisions come with all there is to read, shortText is what each of them may bring along, and
// latelyTo how many of the answers it gave alone are there.
const (
	inFull    = 3
	shortText = 600
	latelyTo  = 8
)

func (s *Service) briefToday(ctx context.Context, t Today) any {
	lang := who.From(ctx).Lang
	type working struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Gist  string `json:"gist"`
		Since string `json:"since"`
		Hangs bool   `json:"hangs,omitempty"`
	}
	type sent struct {
		Sent1
		Happy int    `json:"happy,omitempty"`
		Says  string `json:"says"`
	}
	type box struct {
		Address string `json:"address"`
		Fault   any    `json:"fault"`
	}
	var boxes []box
	for _, b := range t.Boxes {
		if b.Fault != nil {
			boxes = append(boxes, box{b.Address, b.Fault})
		}
	}
	i := -1
	return struct {
		Today
		Decisions []lineDecision `json:"decisions"`
		Working   []working      `json:"working"`
		Leaving   []Leaving      `json:"leaving"`
		Before    none           `json:"before,omitempty"`
		Days      none           `json:"days,omitempty"`
		Lately    []sent         `json:"lately"`
		Sample    none           `json:"sample,omitempty"`
		Lessons   []lineLesson   `json:"lessons,omitempty"`
		Boxes     []box          `json:"boxes,omitempty"`
	}{Today: t, Boxes: boxes,
		Decisions: each(t.Decisions, func(d Decision) lineDecision {
			i++
			l := lineDecision{lineCard: s.lineOfCard(ctx, d.Card, true), lineCheck: briefCheck(d.Check, false), Handed: d.Handed}
			l.Input = nil
			if !strings.Contains(l.Title, "…") && d.Card.Op == "sendAnswer" || i >= inFull && len(l.Text) > shortText {
				l.Text = "" // the title says it all, or getRequest does
			}
			if d.Request != nil {
				r := askedBy{lineRequest: lineOfRequest(*d.Request), Gist: d.Request.Gist}
				switch held := l.lineCheck != nil && len(l.Holds) > 0; { // said once is enough
				case held && (strings.HasPrefix(l.Why, r.Gist) || slices.Contains(l.Holds, l.Why)):
					l.Why = ""
				case strings.HasPrefix(l.Why, r.Gist):
					r.Gist = ""
				}
				l.Request, l.Ref = &r, ""
				if d.Card.Kind == "bare" {
					l.Title = bareTitle(*d.Request).In(lang)
				}
			}
			if i < inFull {
				l.Asked, l.Tells = first(d.Asked, 400), first(d.Tells, 400)
			}
			for _, r := range d.Same[:min(len(d.Same), 12)] {
				l.People = append(l.People, r.Name)
			}
			return l
		}),
		Working: each(t.Working, func(r Request) working {
			return working{r.ID, r.Name, r.Gist, r.LastAt, now().Sub(store.Parse(r.LastAt)) > stuckFor}
		}),
		Leaving: each(t.Leaving, func(l Leaving) Leaving { l.Text = begun(l.Text, 160); return l }),
		Lately:  each(t.Lately[:min(latelyTo, len(t.Lately))], func(x Sent1) sent { return sent{x, x.Happy, begun(x.Text, 220)} }),
		Lessons: each(t.Lessons[:min(3, len(t.Lessons))], lineOfLesson),
	}
}

// stuckFor is after how long a text that should be there in a minute is one to write by hand.
const stuckFor = 3 * time.Minute

func bareTitle(r Request) words.T {
	if r.Call && r.Email == "" {
		return words.T{De: r.Name + " anrufen: " + r.Gist, En: "Call " + r.Name + ": " + r.Gist}
	}
	return words.T{De: r.Name + " antworten: " + r.Gist, En: "Answer " + r.Name + ": " + r.Gist}
}

// longText is how much of one mail an AI reads in a conversation.
const longText = 3000

type lineMessage struct {
	Message
	Request   none       `json:"request,omitempty"`
	Author    string     `json:"author,omitempty"`
	Text      string     `json:"text"`
	Ours      none       `json:"ours,omitempty"`
	Signature none       `json:"signature,omitempty"`
	Quote     none       `json:"quote,omitempty"`
	Draft     none       `json:"draft,omitempty"`
	Files     []lineFile `json:"files,omitempty"`
	State     string     `json:"state,omitempty"`
	Back      string     `json:"back,omitempty"`
}

func lineOfMessage(m Message) lineMessage {
	l := lineMessage{Message: m, Text: m.Text, Files: each(m.Files, lineOfFile)}
	if r := []rune(m.Text); len(r) > longText {
		l.Text = string(r[:longText]) + " …"
	}
	if m.State != "sent" {
		l.State = m.State
	}
	if m.Dir == "out" { // who it was: the agent alone, or a colleague
		l.Author = m.Author
	}
	if m.Back != nil {
		l.Back = m.Back.Says
	}
	return l
}

func (s *Service) briefWhole(ctx context.Context, w Whole) any {
	type person struct {
		Customer
		Lang none `json:"lang,omitempty"`
		At   none `json:"at,omitempty"`
	}
	type request struct {
		lineRequest
		Channel Channel `json:"channel"`
		Subject string  `json:"subject,omitempty"`
		At      string  `json:"at"`
	}
	type topic struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Tell     string `json:"tell"`
		How      string `json:"how,omitempty"`
		Released bool   `json:"released"`
		Alone    bool   `json:"alone"`
	}
	r := request{lineOfRequest(w.Request), w.Request.Channel, w.Request.Subject, w.Request.At}
	out := struct {
		Whole
		Request  request       `json:"request"`
		Customer person        `json:"customer"`
		Messages []lineMessage `json:"messages"`
		Cards    []lineCard    `json:"cards"`
		Check    *lineCheck    `json:"check,omitempty"`
		Topic    *topic        `json:"topic,omitempty"`
		Others   []lineRequest `json:"others,omitempty"`
		Says     string        `json:"says,omitempty"`
	}{Whole: w, Request: r, Customer: person{Customer: w.Customer}, Messages: each(w.Messages, lineOfMessage), Check: briefCheck(w.Check, true), Others: each(w.Others[:min(5, len(w.Others))], lineOfRequest),
		Cards: each(w.Cards, func(p desk.Proposal) lineCard {
			l := s.lineOfCard(ctx, p, true)
			l.Ref = ""
			return l
		})}
	if t := w.Topic; t != nil {
		out.Topic = &topic{t.ID, t.Title, t.Tell, t.How, t.Released, t.Alone}
	}
	if w.Request.State == Working {
		out.Says = s.writing(ctx, w.Request)
	}
	return out
}

// writing says how it stands with a new answer.
func (s *Service) writing(ctx context.Context, r Request) string {
	before := ""
	if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal WHERE ref=? AND op='sendAnswer' AND state IN ('open','later')`, ref(r.ID)); err == nil && n > 0 {
		before = " The answer from before is there again, without what was said."
	}
	switch {
	case s.AI.Still() != nil:
		return "No model answers right now, so no new text comes for a while." + before + " With the words the person said, sendAnswer does it now."
	case now().Sub(store.Parse(r.LastAt)) > stuckFor:
		return "It has been writing for too long." + before + " With the words the person said, sendAnswer does it now."
	}
	return "It writes the answer anew, which takes about a minute. getRequest shows it then. Tell the person that nothing has been sent yet."
}

func (s *Service) briefTold(ctx context.Context, r Request) any {
	return struct {
		lineRequest
		Says string `json:"says"`
	}{lineOfRequest(r), s.writing(ctx, r)}
}

type lineFile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func lineOfFile(f files.File) lineFile { return lineFile{f.ID, f.Name} }

type lineLesson struct {
	Topic   int64  `json:"topic"`
	Request int64  `json:"request,omitempty"`
	What    string `json:"what"`
	ByName  string `json:"byName,omitempty"`
	Act     int64  `json:"act,omitempty"`
}

func lineOfLesson(l Lesson) lineLesson {
	return lineLesson{l.Topic, l.Request, first(l.What, 300), l.ByName, l.Act}
}

// oneTopic is a topic without what only the page draws.
type oneTopic struct {
	TopicLife
	ReleasedBy none       `json:"releasedBy,omitempty"`
	AloneAt    none       `json:"aloneAt,omitempty"`
	Origin     none       `json:"origin,omitempty"`
	EndedN     int        `json:"endedN,omitempty"`
	Files      []lineFile `json:"files,omitempty"`
	At         none       `json:"at,omitempty"`
	Weeks      none       `json:"weeks,omitempty"`
}

func lineOfTopic(t TopicLife) any {
	return struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Tell     string `json:"tell"`
		Released bool   `json:"released"`
		Alone    bool   `json:"alone"`
		Shown    bool   `json:"shown,omitempty"`
		Asked    int    `json:"asked"`
		ByAgent  int    `json:"byAgent,omitempty"`
		ByUs     int    `json:"byUs,omitempty"`
		Changed  int    `json:"changed,omitempty"`
		Wrong    int    `json:"wrong,omitempty"`
	}{t.ID, t.Title, first(t.Tell, 240), t.Released, t.Alone, t.Shown, t.Asked, t.ByAgent, t.ByUs, t.Changed, t.Wrong}
}

// unkeptIn is unkept for an answer that is on its way.
func (s *Service) unkeptIn(ctx context.Context, message int64) string {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, message)
	if err != nil {
		return ""
	}
	if r, err := s.request(ctx, m.Request); err != nil || r.DueAt != "" {
		return ""
	}
	return s.unkept(ctx, Answer{Text: strings.TrimSpace(m.Text)})
}
