package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
)

// State says who acts next on a request.
type State string

const (
	Working State = "working" // the agent
	You     State = "you"     // a person here
	Waiting State = "waiting" // the customer, or the clock
	Done    State = "done"
	Aside   State = "aside" // it was no request
)

// Channel is how a request came.
type Channel string

const (
	ByMail      Channel = "mail"
	ByPage      Channel = "page"
	ByPhone     Channel = "phone"
	ByAssistant Channel = "assistant"
	ByUs        Channel = "us" // we wrote first
)

// Customer is someone who asked.
type Customer struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Company string `json:"company,omitempty"`
	Lang    string `json:"lang,omitempty"`
	Note    string `json:"note,omitempty" jsonschema:"what is good to know about them; never told to them"`
	At      string `json:"at"`
}

// Called is how we name them.
func (c Customer) Called() string {
	for _, s := range []string{c.Name, c.Email, c.Phone} {
		if s != "" {
			return s
		}
	}
	return nameless.Both()
}

// open: the agent or a person here is to do something about it.
func (r Request) open() bool { return r.State == Working || r.State == You }

// Request is one matter of one customer.
type Request struct {
	ID         int64       `json:"id" jsonschema:"its number, which customers see too"`
	Customer   int64       `json:"customer"`
	Name       string      `json:"name" jsonschema:"the customer's name"`
	Email      string      `json:"email,omitempty"`
	Phone      string      `json:"phone,omitempty"`
	Box        int64       `json:"-" db:"box"`
	Channel    Channel     `json:"channel"`
	Subject    string      `json:"subject,omitempty"`
	Gist       string      `json:"gist" jsonschema:"what they want, in one sentence"`
	Topic      int64       `json:"topic,omitempty"`
	TopicTitle string      `json:"topicTitle,omitempty" db:"topic_title"`
	State      State       `json:"state" jsonschema:"working: the agent is on it; you: a person here decides; waiting: for the customer or a day; done; aside: it was no request"`
	Why        string      `json:"why,omitempty" jsonschema:"why it is done or set aside"`
	Kinds      []gate.Kind `json:"kinds" db:"kinds,json" jsonschema:"why a person always looks at this one"`
	Person     bool        `json:"person,omitempty" jsonschema:"they asked for a person: nothing here is answered without one, until it is over"`
	Urgent     int         `json:"urgent" jsonschema:"0 not, 1 soon, 2 now"`
	UrgentWhy  string      `json:"urgentWhy,omitempty" db:"urgent_why"`
	UrgentBy   string      `json:"-" db:"urgent_by"`
	Lang       string      `json:"lang,omitempty"`
	Owner      string      `json:"owner,omitempty" jsonschema:"the colleague who took it"`
	OwnerName  string      `json:"ownerName,omitempty" db:"owner_name"`
	OwnerAt    string      `json:"-" db:"owner_at"`
	DueAt      string      `json:"dueAt,omitempty" db:"due_at" jsonschema:"the day we promised something, or the law set"`
	DueWhy     string      `json:"dueWhy,omitempty" db:"due_why"`
	Call       bool        `json:"call,omitempty" db:"-" jsonschema:"they are called, not written to: they left no mail address, or someone said that one of us calls; noteCall says how it went"`
	Writes     bool        `json:"writes,omitempty" jsonschema:"they were called, and get in writing what was agreed: with a mail address by mail, else on the page where they asked"`
	SayFirst   string      `json:"sayFirst,omitempty" db:"-" jsonschema:"they tell of danger and nobody has spoken to them yet: what to say on the phone before anything else"`
	Todo       string      `json:"todo,omitempty" jsonschema:"what an answer that has left still has someone do"`
	Said       string      `json:"said,omitempty" jsonschema:"the colleague who last said or wrote something about it since the customer wrote; empty: nobody has touched it"`
	Asks       string      `json:"asks,omitempty" jsonschema:"whom outside we asked about it and wait for, by name; the customer goes on waiting for us"`
	WaitsSince string      `json:"waitsSince,omitempty" db:"waits_since" jsonschema:"since when the customer waits for us; empty: they do not"`
	Later      string      `json:"later,omitempty" jsonschema:"when what waits here for a person comes back, because someone put it off until then"`
	Maybe      int64       `json:"maybe,omitempty" jsonschema:"their other open request this seems to belong to; joinRequests makes them one"`
	MaybeGist  string      `json:"maybeGist,omitempty" db:"maybe_gist"`
	Joined     int64       `json:"-" db:"joined"`
	Happy      int         `json:"happy" jsonschema:"1: they said it helped, -1: it did not"`
	Token      string      `json:"-" db:"token"`
	ReadTo     int64       `json:"-" db:"read_to"`
	At         string      `json:"at"`
	LastAt     string      `json:"lastAt" db:"last_at"`
	AnsweredAt string      `json:"answeredAt,omitempty" db:"answered_at"`
	DoneAt     string      `json:"doneAt,omitempty" db:"done_at"`
	Found      string      `json:"found,omitempty" jsonschema:"looked for by words: the line they stand in"`
	Stands     string      `json:"stands,omitempty" db:"-" jsonschema:"just put in: with whom it stands, where that is not plain; say so to whoever had it noted"`
	Answer     string      `json:"answer,omitempty" db:"-" jsonschema:"looked for with alone: how the answer it gave by itself begins"`
}

const requests = `SELECT r.id, r.customer, c.name, c.email, coalesce(nullif(r.phone,''), (SELECT j.phone FROM request j WHERE j.joined=r.id AND j.joined<>0 AND j.phone<>'' ORDER BY j.id DESC LIMIT 1), c.phone) AS phone, coalesce(r.box,0) AS box, r.channel, r.subject, r.gist, coalesce(r.topic,0) AS topic, coalesce(t.title,'') AS topic_title, r.state, r.why, r.kinds, r.person,
  r.urgent, r.urgent_why, r.urgent_by, r.lang, r.owner, r.owner_at, coalesce(p.name,'') AS owner_name, r.due_at, r.due_why, coalesce((SELECT title FROM proposal WHERE kind='todo' AND state IN ('open','later') AND ref IN (SELECT 'todo/'||id FROM message WHERE request=r.id) ORDER BY id LIMIT 1),'') AS todo,
  EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND m.dir='called' AND m.state='write' AND m.id>coalesce((SELECT max(id) FROM message WHERE request=r.id AND dir IN ('in','out')),0)) AS writes,
  coalesce((SELECT by_name FROM message WHERE request=r.id AND author='person' AND id>coalesce((SELECT max(id) FROM message WHERE request=r.id AND dir='in'),0) ORDER BY id DESC LIMIT 1),'') AS said, r.asks, r.waits_since, CASE r.state WHEN 'working' THEN '' ELSE coalesce((SELECT max(until) FROM proposal WHERE ref='request/'||r.id AND state='later'),'') END AS later, coalesce(o.id,0) AS maybe, coalesce(o.gist,'') AS maybe_gist, r.joined, r.happy, r.token, r.read_to, r.at, r.last_at, r.answered_at, r.done_at
  FROM request r JOIN customer c ON c.id=r.customer LEFT JOIN topic t ON t.id=r.topic LEFT JOIN kit_person p ON p.sub=r.owner
  LEFT JOIN request o ON o.id=r.maybe AND o.customer=r.customer AND o.state IN ('working','you','waiting') `

// nameless is somebody who called and did not say who they are.
var nameless = words.T{De: "Ohne Namen", En: "No name"}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Request, error) {
	l, err := store.All[Request](ctx, s.DB, requests+where, args...)
	for i, r := range l {
		if l[i].Call = byPhone(r); l[i].Call && r.AnsweredAt == "" && slices.Contains(r.Kinds, gate.Danger) {
			said, _ := store.One[string](ctx, s.DB, `SELECT coalesce(group_concat(text, char(10)),'') FROM message WHERE request=? AND dir='in'`, r.ID)
			l[i].SayFirst = sayFirst(said, r.Kinds).In(who.From(ctx).Lang)
		}
		if r.Name == "" {
			l[i].Name = orElse(orElse(r.Email, r.Phone), nameless.In(who.From(ctx).Lang))
		}
	}
	return l, err
}

// request is the one a number leads to: the one it was joined to, where it was.
func (s *Service) request(ctx context.Context, id int64) (Request, error) {
	r, err := s.itself(ctx, id)
	if err == nil && r.Joined != 0 {
		return s.itself(ctx, r.Joined)
	}
	return r, err
}

func (s *Service) customer(ctx context.Context, id int64) (Customer, error) {
	c, err := store.One[Customer](ctx, s.DB, `SELECT * FROM customer WHERE id=?`, id)
	if err != nil {
		return c, fault.Missing("Diesen Menschen", "This person").With(err)
	}
	return c, nil
}

// Message is one thing said in a request.
type Message struct {
	ID        int64        `json:"id"`
	Request   int64        `json:"request"`
	Dir       string       `json:"dir" jsonschema:"in: from the customer; out: our answer; note: from a colleague, never sent; between: a word in the meantime that someone is on it, no answer yet; asked: our question to someone outside; told: what they wrote back; handed: what a colleague said to the one they gave it to; called: a call one of us made, with what was said. The customer never sees these four"`
	Author    string       `json:"author" jsonschema:"customer, person, agent or rule; outside: someone we asked"`
	Who       *mail.Who    `json:"who,omitempty" db:"who,json" jsonschema:"of asked and told: whom we asked, or who wrote back"`
	BySub     string       `json:"-" db:"by_sub"`
	ByName    string       `json:"byName,omitempty" db:"by_name"`
	NotedBy   string       `json:"notedBy,omitempty" db:"noted_by" jsonschema:"of what they said on the phone: the colleague who wrote it down"`
	Via       string       `json:"via,omitempty" jsonschema:"mail, page or phone; form: a website's form, or anyone's server, wrote it for them; doubt: the sender is not proved; of a note: talk when an AI wrote it down in a talk with them; of a call one of us made: reached or missed"`
	Text      string       `json:"text"`
	Ours      string       `json:"ours,omitempty" jsonschema:"the same in the company's language, where it was written in another one"`
	Cc        []mail.Who   `json:"cc,omitempty" db:"cc,json" jsonschema:"who else got it"`
	Signature string       `json:"signature,omitempty"`
	Quote     string       `json:"quote,omitempty" jsonschema:"of a call one of us made: what lay ready to be said"`
	Subject   string       `json:"subject,omitempty"`
	FileIDs   []int64      `json:"-" db:"files,json"`
	Files     []files.File `json:"files" db:"-"`
	Lost      []string     `json:"lost,omitempty" db:"lost,json" jsonschema:"attachments that came and are not here; they lie in the mailbox"`
	MailID    string       `json:"-" db:"mail_id"`
	Refs      []string     `json:"-" db:"refs,json"`
	Draft     string       `json:"draft,omitempty" jsonschema:"what the agent had written, where a person changed it before sending; of a note: the text a colleague had begun, for the agent to change"`
	Topics    []int64      `json:"-" db:"topics,json"`
	Topic     int64        `json:"-" db:"topic"`
	State     string       `json:"state,omitempty" jsonschema:"of an answer: leaving (it can still be recalled), sent or failed"`
	Back      *Back        `json:"back,omitempty" db:"back,json" jsonschema:"why it did not arrive"`
	Tries     int          `json:"-" db:"tries"` // how often it went out once more
	Seen      int          `json:"seen,omitempty" jsonschema:"of an answer the agent gave alone: 1 a person read it and it was right, -1 it was not"`
	SeenBy    string       `json:"seenBy,omitempty" db:"seen_by"`
	SeenAt    string       `json:"-" db:"seen_at"`
	Came      int64        `json:"came,omitempty" db:"came" jsonschema:"the number of the request it came to, where that was joined to this one"`
	SendAt    string       `json:"sendAt,omitempty" db:"send_at" jsonschema:"when it leaves"`
	At        string       `json:"at"`
}

// claimed: whoever wrote it only says who they are. Anyone types anyone's address on the page and in a website's form,
// and what an AI took down it may have read in a stranger's mail.
func (m Message) claimed() bool {
	return m.Via == string(ByPage) || m.Via == byForm || m.Via == doubtful || m.Via == junked || m.Via == relayed
}

// asker is how we name whoever asks where they may read it: on the page as they named themselves there. The name we
// know for an address is not told to whoever types it.
func asker(r Request, ms []Message) string {
	if r.Channel != ByPage || len(ms) == 0 || slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && !m.claimed() }) {
		return r.Name
	}
	return ms[0].ByName
}

// self is how whoever writes names themselves; empty: they gave no name. What leaves without anyone reading it names
// them so. The name we keep about them may be the word of an AI that read a stranger's mail.
func self(ms []Message) (name string) {
	for _, m := range ms {
		if m.Dir == "in" && m.Via != relayed {
			name = m.ByName
		}
	}
	if strings.Contains(name, "@") {
		return ""
	}
	return name
}

func (s *Service) messages(ctx context.Context, request int64) ([]Message, error) {
	l, err := store.All[Message](ctx, s.DB, `SELECT m.*, CASE WHEN m.dir='in' THEN coalesce(p.name,'') ELSE '' END AS noted_by FROM message m LEFT JOIN kit_person p ON p.sub=m.by_sub WHERE m.request=? ORDER BY m.id`, request)
	for i, m := range l {
		for _, id := range m.FileIDs {
			f, err := s.Files.Get(ctx, id)
			if err != nil && fault.Of(err).Status == 404 { // deleted since: that locks nobody out of the conversation
				f, err = files.File{ID: id, Name: words.T{De: "gelöschte Datei", En: "deleted file"}.In(s.Lang())}, nil
			}
			if err != nil {
				return l, err
			}
			l[i].Files = append(l[i].Files, f)
		}
		if m.Draft == m.Text {
			l[i].Draft = ""
		}
	}
	return l, err
}

// House is how the company answers.
type House struct {
	About   string   `json:"about" jsonschema:"what the company does, in a few sentences"`
	Voice   string   `json:"voice" jsonschema:"how we write to customers: tone, du or Sie, words we use or avoid"`
	Website string   `json:"website"`
	Page    bool     `json:"page" jsonschema:"the public page where customers ask is on"`
	Hello   string   `json:"hello,omitempty" jsonschema:"what that page says at the top; empty: the usual words"`
	Phone   string   `json:"phone,omitempty" jsonschema:"the number that page gives to whoever would rather call; empty: none"`
	Soon    int      `json:"soon" jsonschema:"after how many hours whoever still waits hears that a person is on it; 0: never"`
	Keep    int      `json:"keep" jsonschema:"how many months after it was settled a request is deleted for good; 0: never"`
	Imprint string   `json:"imprint,omitempty" jsonschema:"the address of the website's imprint; the public page links it"`
	Privacy string   `json:"privacy,omitempty" jsonschema:"the address of the website's privacy notice; the public page links it"`
	Color   string   `json:"color,omitempty" jsonschema:"the public page's color: #rrggbb; none: black and white; empty: the one in the logo"`
	Logo    int64    `json:"logo,omitempty" jsonschema:"a picture put in as the logo; 0: the website's"`
	Never   []string `json:"never" db:"never,json" jsonschema:"the company's own words with which no answer leaves without a person: it stands in the question or in the answer"`
	Always  []string `json:"always" db:"-" jsonschema:"what always goes to a person first, whatever a topic allows; nobody can change that"`
	Name    string   `json:"name" db:"-" jsonschema:"the company's name, as customers read it; empty: nobody said it yet"`
	Brand   Brand    `json:"brand" db:"-" jsonschema:"how the public page looks right now"`
}

// between is a word while someone waits: we are on it. A rule sends it, or a person. It answers nothing.
const between = "between"

// handed is a word from one colleague to the next, when a request went from one to the other. It is theirs
// alone: the agent neither acts on it nor reads it, and it proves nothing (S-65).
const handed = "handed"

func (s *Service) house(ctx context.Context) (House, error) {
	return store.One[House](ctx, s.DB, `SELECT about, voice, website, page, hello, phone, soon, keep, imprint, privacy, color, logo, never FROM house`)
}

func ref(id int64) string { return fmt.Sprintf("request/%d", id) }

// note names a request in the log.
func note(ctx context.Context, r Request) { store.Note(ctx, ref(r.ID), r.Name) }

// cards are the open steps, about one thing (then also what has its yes for later) or (ref empty) all
// of them, the weightiest first. One that was to happen later and did not work is open again.
func (s *Service) cards(ctx context.Context, ref string) ([]desk.Proposal, error) {
	return store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE (state IN ('open','failed') OR state IN ('timed','later') AND ?<>'') AND (?='' OR ref=?) ORDER BY rank DESC, id`, ref, ref, ref)
}

func first(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}

func day(t time.Time) string { return t.Format("2006-01-02") }
