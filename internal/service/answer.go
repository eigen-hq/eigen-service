package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

const (
	// personWait is how long a person can recall what they sent, agentWait how long anyone can stop
	// what the agent sends by itself.
	personWait = 20 * time.Second
	agentWait  = 2 * time.Minute
)

// Answer is an answer, ready to send.
type Answer struct {
	Request int64   `json:"request"`
	Text    string  `json:"text" jsonschema:"the whole answer as the customer reads it, from the greeting on, without closing words and name: those are added"`
	To      string  `json:"to,omitempty" jsonschema:"another mail address of theirs, where the one we have leads nowhere; it is kept"`
	Topics  []int64 `json:"topics,omitempty" jsonschema:"the topics its facts come from"`
	Files   []int64 `json:"files,omitempty" jsonschema:"files to send along, by number"`
	// A promise becomes a day on which the request comes back.
	Promise    string `json:"promise,omitempty" jsonschema:"what the answer promises to do later, in a few words; empty when it promises nothing"`
	PromiseDay string `json:"promiseDay,omitempty" jsonschema:"by which day (2026-01-31)"`
	Draft      string `json:"draft,omitempty" jsonschema:"what the agent had written; leave it as it is"`
	Ours       string `json:"ours,omitempty" jsonschema:"what the agent's text says in the company's language, where it is in another one; leave it as it is"`
	Private    bool   `json:"private,omitempty" jsonschema:"only to the customer, not to those they copied in"`
	Besides    string `json:"besides,omitempty" jsonschema:"what a colleague should do beside this answer; the customer never sees it"`
	// Doubts are what the second look did not find anywhere.
	Doubts []string `json:"doubts,omitempty" jsonschema:"what the second look found nowhere; leave it as it is"`
}

// Sent is what became of an answer.
type Sent struct {
	Message  int64  `json:"message"`
	LeavesAt string `json:"leavesAt" jsonschema:"until then recallAnswer takes it back"`
	Told     bool   `json:"told,omitempty" jsonschema:"there is no mail address: it counts as told by phone"`
}

// Checked is where the facts of an answer come from, and why it waits.
type Checked struct {
	Facts  []proof.Fact  `json:"facts"`
	Holds  []gate.Reason `json:"holds" jsonschema:"why it does not leave by itself; empty: it could"`
	Doubts []string      `json:"doubts" jsonschema:"what the second look found nowhere"`
	Back   *Back         `json:"back,omitempty" jsonschema:"the last answer did not arrive: nobody has read it"`
	Ending string        `json:"ending" jsonschema:"what is added below the text when it leaves"`
	To     string        `json:"to,omitempty" jsonschema:"the address it goes to"`
	Was    string        `json:"was,omitempty" jsonschema:"their address so far, where this answer goes to another one"`
	Typed  bool          `json:"typed,omitempty" jsonschema:"someone typed that address on the public page, and nothing ever came from it: nobody knows whether it is theirs"`
	Files  []files.File  `json:"files,omitempty" jsonschema:"what goes along"`
	Copies []mail.Who    `json:"copies,omitempty" jsonschema:"who gets a copy, because the customer copied them in"`
}

func (s *Service) answerOps() {
	op.Add(s.R, op.Op{Name: "prepareAnswer", Kind: op.Write, Title: words.T{De: "Antwort geschrieben", En: "Wrote an answer"},
		About: "Lays an answer to a customer ready. Every price, date, number and link in it is looked up in the topics named and in the conversation; it says what stands nowhere. A person decides on it, or it leaves by itself where the topic allows that."},
		s.prepareAnswer)
	op.Add(s.R, op.Op{Name: "sendAnswer", Kind: op.Reach, Counter: "recallAnswer", Title: words.T{De: "Antwort gesendet", En: "Sent an answer"},
		About: "Sends an answer to the customer, from the address they wrote to."},
		func(ctx context.Context, in Answer) (Sent, error) { return s.send(ctx, in, false) },
		op.Card(func(ctx context.Context, in Answer) (string, string) {
			r, err := s.request(ctx, in.Request)
			if err != nil {
				return "", ""
			}
			// A yes sends it there, with these: whoever says it has to read that first.
			to := words.T{De: "Antwort an " + r.Name, En: "Answer to " + r.Name}
			if in.To != "" && !strings.EqualFold(in.To, r.Email) {
				to.De, to.En = to.De+" an die neue Adresse "+in.To, to.En+" at the new address "+in.To
			}
			var with []string
			for _, id := range in.Files {
				if f, err := s.Files.Get(ctx, id); err == nil {
					with = append(with, f.Name)
				}
			}
			if len(with) > 0 {
				to.De, to.En = to.De+", mit "+strings.Join(with, ", "), to.En+", with "+strings.Join(with, ", ")
			}
			return to.In(who.From(ctx).Lang), ref(r.ID)
		}))
	op.Add(s.R, op.Op{Name: "recallAnswer", Kind: op.Write, Title: words.T{De: "Antwort zurückgeholt", En: "Recalled an answer"},
		About: "Takes back an answer that has not left yet. It lies ready again as it was."},
		s.recall)
	op.Add(s.R, op.Op{Name: "checkAnswer", Kind: op.Read, Title: words.T{De: "Antwort prüfen", En: "Check an answer"},
		About: "Looks up where each fact of a text would come from, before it is sent."},
		func(ctx context.Context, in Answer) (Checked, error) {
			c, err := s.check(ctx, in)
			if err != nil {
				return Checked{}, err
			}
			return *c, nil
		})
	op.Add(s.R, op.Op{Name: "sendWord", Kind: op.Reach, Lasting: "The customer has the mail.", Title: words.T{De: "Schon mal Bescheid gegeben", En: "Sent word in the meantime"},
		About: "Writes to a customer at once while a colleague still has to do or find out something: that it is here, who looks at it, what to do until then. It is no answer, the request stays open. A card with a question or a task may hold a text for it (meanwhile)."},
		s.sendWord,
		op.Card(func(ctx context.Context, in wordIn) (string, string) {
			r, err := s.request(ctx, in.Request)
			if err != nil {
				return "", ""
			}
			return words.T{De: r.Name + " schon mal Bescheid geben, an " + r.Email, En: "Send " + r.Name + " word in the meantime, to " + r.Email}.In(who.From(ctx).Lang), ref(r.ID)
		}))
	op.Add(s.R, op.Op{Name: "tellAgent", Kind: op.Write, Title: words.T{De: "Gesagt, was zu tun ist", En: "Said what to do"},
		About: "Tells the agent of this app something about a request, in plain words: what to answer, what was done, what it asked for. It writes the answer anew with it, and asks whether the same holds for requests like it."},
		s.tellAgent)
	op.Add(s.R, op.Op{Name: "answerMany", Kind: op.Reach, Lasting: "Each customer has their mail.", Title: words.T{De: "Vielen geschrieben", En: "Wrote to many"},
		About: "Writes the same news to everyone of several open requests, each with their name, in their own request. For an outage that is over or a delay everyone waits on. Find the requests first."},
		s.answerMany,
		op.Card(func(ctx context.Context, in ManyIn) (string, string) {
			ids, _ := s.many(ctx, in)
			n := len(ids)
			return words.T{De: fmt.Sprintf("%d Menschen dasselbe schreiben", n), En: fmt.Sprintf("Write the same to %d people", n)}.In(who.From(ctx).Lang), ""
		}))
}

// sources are what the facts of an answer may come from.
func (s *Service) sources(ctx context.Context, r Request, ms []Message, topics []int64) ([]proof.Source, error) {
	var out []proof.Source
	seen := map[int64]bool{}
	for _, id := range append([]int64{r.Topic}, topics...) {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		t, err := s.topic(ctx, id)
		if err != nil {
			continue // the topic is gone since: it proves nothing
		}
		out = append(out, proof.Source{Ref: topicRef(t.ID), Name: t.Title, Text: t.Tell})
	}
	h, err := s.house(ctx)
	if err != nil {
		return nil, err
	}
	house := h.Website + "\n" + h.About + "\n" + s.Company(ctx)
	if r.Box != 0 {
		a, _ := store.One[string](ctx, s.DB, `SELECT address FROM box WHERE id=?`, r.Box)
		house += "\n" + a
	}
	if r.ID != 0 { // its number, as our mails name it
		house += "\n#" + itoa(r.ID)
	}
	out = append(out, proof.Source{Ref: "house", Name: words.T{De: "Über uns", En: "About us"}.In(who.From(ctx).Lang), Text: house})
	ns, err := s.notices(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range ns {
		out = append(out, proof.Source{Ref: "notice/" + itoa(n.ID), Name: words.T{De: "Gerade gilt", En: "True right now"}.In(who.From(ctx).Lang), Text: n.Text + "\n" + n.Starts + "\n" + n.Ends})
	}
	for _, m := range ms {
		x := proof.Source{Ref: "message/" + itoa(m.ID), Name: m.ByName, Text: m.Subject + "\n" + m.Text}
		switch {
		case m.Dir == "in":
			x.Said = true
			x.Text += "\n" + m.Signature
		case m.Dir == "out" && m.State == "failed", m.Dir == between:
			continue
		case m.Author == "agent" && m.Dir == "note":
			continue
		}
		// What a colleague wrote, in an answer or a note, is our word.
		if m.Via == relayed {
			x.Name = words.T{De: "Gespräch mit " + m.ByName, En: "Talk with " + m.ByName}.In(who.From(ctx).Lang)
		}
		out = append(out, x)
	}
	return out, nil
}

func (s *Service) checkCard(ctx context.Context, p desk.Proposal) (*Checked, error) {
	var a Answer
	if err := json.Unmarshal(p.Input, &a); err != nil {
		return nil, err
	}
	return s.check(ctx, a)
}

func (s *Service) check(ctx context.Context, a Answer) (*Checked, error) {
	r, err := s.request(ctx, a.Request)
	if err != nil {
		return nil, err
	}
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	return s.checkIn(ctx, r, ms, a)
}

// checkIn checks an answer to this conversation.
func (s *Service) checkIn(ctx context.Context, r Request, ms []Message, a Answer) (*Checked, error) {
	src, err := s.sources(ctx, r, ms, a.Topics)
	if err != nil {
		return nil, err
	}
	facts := proof.Check(a.Text, src)
	in := gate.In{Lang: r.Lang, Kinds: r.Kinds, Facts: facts, Owned: r.Owner != "", Unfounded: a.Doubts, Besides: a.Besides != ""}
	if t, err := s.topic(ctx, r.Topic); err == nil {
		in.Topic, in.Released, in.Alone = true, t.Released, t.Alone
	}
	// What the other topics tell counts only once a person confirmed it, too.
	for _, id := range a.Topics {
		if t, err := s.topic(ctx, id); err == nil && !t.Released {
			in.Released = false
		}
	}
	for _, m := range ms {
		in.Relayed, in.Doubtful = in.Relayed || m.Via == relayed, in.Doubtful || m.Via == doubtful
		switch {
		case m.Dir == "out" && m.Author == "agent":
			in.InARow++
		case m.Dir == "out":
			in.InARow, in.Noted = 0, false
		case m.Dir == "note" && m.Author == "person":
			in.InARow, in.Noted = 0, true
		case m.Dir == "in":
			for _, f := range m.Files {
				if !readable(f.Mime, f.Size) {
					in.Unread++
				}
			}
		}
	}
	for _, m := range ms {
		in.Unread += len(m.Lost)
	}
	if n := readables(ms); n > mostFiles {
		in.Unread += n - mostFiles
	}
	if r.Email != "" {
		n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer WHERE c.email=? AND m.dir='out' AND m.author='agent' AND m.at>?`, r.Email, store.Time(now().AddDate(0, 0, -1)))
		if err != nil {
			return nil, err
		}
		in.Often = n >= gate.MostADay
	}
	lang := who.From(ctx).Lang
	out := &Checked{Facts: facts, Holds: gate.Holds(in, lang), Doubts: a.Doubts, Ending: s.ending(ctx, r, who.From(ctx), false), Copies: s.copies(ctx, ms, r, a)}
	out.To, out.Typed = r.Email, r.Email != "" && r.Channel == ByPage && !slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "in" && m.Via == string(ByMail) })
	if a.To != "" && !strings.EqualFold(a.To, r.Email) {
		out.To, out.Was, out.Typed = a.To, r.Email, false
	}
	for _, id := range a.Files {
		if f, err := s.Files.Get(ctx, id); err == nil {
			out.Files = append(out.Files, f)
		}
	}
	if b := backOf(ms); b != nil && b.Again == "" {
		out.Back = b
		out.Holds = append([]gate.Reason{{Code: "back", Says: words.T{De: "Die letzte Antwort kam nicht an. ", En: "The last answer did not arrive. "}.In(lang) + b.Says}}, out.Holds...)
	}
	return out, nil
}

// mostCopies is how many people an answer goes to beside the customer.
const mostCopies = 10

// copies are those the customer copied in on their last mail, without us and themselves.
func (s *Service) copies(ctx context.Context, ms []Message, r Request, a Answer) []mail.Who {
	out := []mail.Who{}
	if a.Private || r.Email == "" {
		return out
	}
	var last []mail.Who
	for _, m := range ms {
		if m.Dir == "in" {
			last = m.Cc
		}
	}
	seen := map[string]bool{strings.ToLower(r.Email): true, strings.ToLower(a.To): true}
	for _, o := range s.ours(ctx) {
		seen[strings.ToLower(o)] = true
	}
	for _, w := range last {
		if k := strings.ToLower(w.Address); !seen[k] && len(out) < mostCopies {
			seen[k], out = true, append(out, w)
		}
	}
	return out
}

// readable: a model can read it.
func readable(mime string, size int64) bool {
	return size < 5<<20 && (strings.HasPrefix(mime, "image/") && !strings.Contains(mime, "svg") || mime == "application/pdf" || strings.HasPrefix(mime, "text/"))
}

// mostFiles is how many attachments a model gets with a request.
const mostFiles = 6

// readables counts the attachments a model could read.
func readables(ms []Message) (n int) {
	for _, m := range ms {
		for _, f := range m.Files {
			if m.Dir != "out" && readable(f.Mime, f.Size) {
				n++
			}
		}
	}
	return n
}

// attached are the newest attachments a model can read.
func (s *Service) attached(ctx context.Context, ms []Message) ([]ai.File, error) {
	var out []ai.File
	for i := len(ms) - 1; i >= 0; i-- {
		for _, f := range ms[i].Files {
			if ms[i].Dir != "out" && readable(f.Mime, f.Size) && len(out) < mostFiles {
				_, data, err := s.Files.Read(ctx, f.ID)
				if err != nil {
					return nil, err
				}
				out = append(out, ai.File{ID: f.ID, Name: f.Name, Mime: f.Mime, Data: data})
			}
		}
	}
	return out, nil
}

// Prepared says what became of a written answer.
type Prepared struct {
	Left    bool          `json:"left" jsonschema:"it leaves by itself"`
	Card    int64         `json:"card,omitempty" jsonschema:"the card a person decides on"`
	Holds   []gate.Reason `json:"holds" jsonschema:"why it waits for a person"`
	Nowhere []string      `json:"nowhere" jsonschema:"facts in it that stand nowhere we can look up"`
}

// Written is an answer as it is written.
type Written struct {
	Request    int64   `json:"request"`
	Text       string  `json:"text" jsonschema:"the whole answer as the customer reads it, from the greeting on, in their language, without closing words and name: those are added"`
	Topics     []int64 `json:"topics,omitempty" jsonschema:"every topic a fact in it comes from, by number"`
	Files      []int64 `json:"files,omitempty" jsonschema:"files to send along, by number"`
	Ours       string  `json:"ours,omitempty" jsonschema:"where the customer writes in another language than the company's: the same answer in the company's, for whoever releases it"`
	Promise    string  `json:"promise,omitempty" jsonschema:"what it promises we do later, in a few words; left out when it promises nothing"`
	PromiseDay string  `json:"promiseDay,omitempty" jsonschema:"by which day (2026-01-31)"`
	Besides    string  `json:"besides,omitempty" jsonschema:"what a colleague should do beside this answer, in one short sentence; with it someone reads the answer first"`
}

type strictKey struct{}

// strict makes prepareAnswer refuse facts that stand nowhere, so the agent puts them right first.
func strict(ctx context.Context) context.Context { return context.WithValue(ctx, strictKey{}, true) }

// first is what the agent hears about its first try and can put right by itself.
func (s *Service) first(ctx context.Context, r Request, a Answer, c *Checked) error {
	if once, _ := ctx.Value(strictKey{}).(bool); !once {
		return nil
	}
	var open, said []string
	for _, f := range c.Facts {
		switch {
		case f.State == proof.Open:
			open = append(open, f.Text)
		case !f.Holds():
			said = append(said, f.Text)
		}
	}
	switch {
	case len(open) > 0:
		return nowhere(open)
	case a.Ours == "" && s.foreign(r):
		return needsOurs()
	case len(said) > 0 && len(c.Holds) == 1 && c.Holds[0].Code == "open-facts": // all that keeps it here
		return onlyTheirs(said)
	}
	return nil
}

func onlyTheirs(facts []string) *fault.Fault {
	q := strings.Join(facts, ", ")
	return fault.New(409, "only-theirs",
		"Das hat nur der Kunde gesagt: "+q+". | Darum müsste jemand die Antwort erst lesen. | Lass es weg, wenn die Antwort es nicht braucht, oder schreib „an dem Samstag“, „für deine Bestellung“; sonst schick sie noch einmal so.",
		"Only the customer said this: "+q+". | Because of it someone would have to read the answer first. | Leave it out where the answer does without it, or say \"on that Saturday\", \"for your order\"; else hand it in as it is.")
}

// nowhere: the agent hears it once and may take it out or ask; what stays goes to a person, marked.
func nowhere(facts []string) *fault.Fault {
	q := strings.Join(facts, ", ")
	return fault.New(409, "stands-nowhere",
		"Das steht nirgends: "+q+". | Weder in den Themen noch im Gespräch. | Lass es weg, nenn das Thema, in dem es steht, oder frag jemanden aus dem Team.",
		"This stands nowhere: "+q+". | Neither in the topics named nor in the conversation. | Leave it out, name the topic it stands in, or ask a colleague.")
}

func needsOurs() *fault.Fault {
	return fault.New(400, "needs-ours",
		"Die Antwort steht in einer anderen Sprache. | Wer sie freigibt, muss wissen, was darin steht. | Gib in ours denselben Text in der Sprache der Firma mit.",
		"The answer is in another language. | Whoever releases it has to know what it says. | Give the same text in the company's language in ours.")
}

func (s *Service) prepareAnswer(ctx context.Context, w Written) (Prepared, error) {
	a := Answer{Request: w.Request, Text: w.Text, Topics: w.Topics, Files: w.Files, Ours: strings.TrimSpace(w.Ours), Promise: w.Promise, PromiseDay: w.PromiseDay, Besides: strings.TrimSpace(w.Besides)}
	var out Prepared
	r, err := s.request(ctx, a.Request)
	if err != nil {
		return out, err
	}
	a.Text = strings.TrimSpace(a.Text)
	if a.Text == "" {
		return out, fault.Bad("Die Antwort ist leer. | | ", "The answer is empty. | | ")
	}
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return out, err
	}
	c, err := s.checkIn(ctx, r, ms, a)
	if err != nil {
		return out, err
	}
	for _, f := range c.Facts {
		if f.State == proof.Open {
			out.Nowhere = append(out.Nowhere, f.Text)
		}
	}
	if err := s.first(ctx, r, a, c); err != nil {
		return out, err
	}
	out.Holds = c.Holds
	me := who.From(ctx)
	if me.Via != who.Auto {
		out.Holds = append(out.Holds, gate.Reason{Code: "asked", Says: words.T{De: "Du wolltest es vorher sehen.", En: "You wanted to see it first."}.In(me.Lang)})
	}
	if len(out.Holds) == 0 {
		if a.Doubts, err = s.secondLook(ctx, r, ms, a); err != nil {
			return out, err
		}
		if len(a.Doubts) > 0 {
			if c, err = s.checkIn(ctx, r, ms, a); err != nil {
				return out, err
			}
			out.Holds = c.Holds
		}
	}
	a.Draft = a.Text
	if len(out.Holds) == 0 {
		_, err = s.send(store.Begin(ctx, &store.Act{Op: "sendAnswer", Title: words.T{De: "Selbst beantwortet", En: "Answered by itself"}, Counter: "recallAnswer"}), a, true)
		out.Left = err == nil
		return out, err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return out, err
	}
	// One request, one thing to decide: an answer settles what was asked about it.
	if err = s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
		return out, err
	}
	lang := s.Lang()
	p, err := s.Desk.Propose(ctx, desk.Proposal{Op: "sendAnswer", Input: raw, Kind: "sendAnswer", Ref: ref(r.ID), For: r.Owner, Rank: rank(r),
		Title: words.T{De: "Antwort an " + r.Name, En: "Answer to " + r.Name}.In(lang), Why: out.Holds[0].Says})
	if err != nil {
		return out, err
	}
	out.Card = p.ID
	note(ctx, r)
	return out, s.DB.Update(ctx, "request", r.ID, store.Set{"state": You, "last_at": store.Now()})
}

// rank puts what is grave first, then what is urgent.
func rank(r Request) int {
	n := 30 + 20*r.Urgent
	for _, k := range r.Kinds {
		switch k {
		case gate.Danger:
			n += 60
		case gate.Law, gate.Unhappy, gate.Person:
			n += 15
		default:
			n += 5
		}
	}
	return n
}

// send takes an answer on its way. It leaves a little later, so it can be recalled.
func (s *Service) send(ctx context.Context, a Answer, byItself bool) (Sent, error) {
	me := who.From(ctx)
	r, err := s.request(ctx, a.Request)
	if err != nil {
		return Sent{}, err
	}
	a.Text = strings.TrimSpace(a.Text)
	if a.Text == "" {
		return Sent{}, fault.Bad("Die Antwort ist leer. | | Schreib etwas, oder schließ die Anfrage ab.", "The answer is empty. | | Write something, or close the request.")
	}
	if a.To != "" && !strings.EqualFold(a.To, r.Email) {
		c, err := s.customer(ctx, r.Customer)
		if err != nil {
			return Sent{}, err
		}
		if _, err = s.address(ctx, c, a.To); err != nil {
			return Sent{}, err
		}
		if r, err = s.request(ctx, r.ID); err != nil {
			return Sent{}, err
		}
	}
	var last Message
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return Sent{}, err
	}
	for _, m := range ms {
		if m.Dir == "out" && m.State == "leaving" {
			return Sent{}, oneLeaves()
		}
		if m.Dir == "in" {
			last = m
		}
	}
	if b := backOf(ms); b != nil && b.Why == "gone" && b.To == r.Email {
		return Sent{}, fault.New(409, "address-gone",
			"An "+b.To+" kommt nichts an. | Diese Adresse gibt es nicht, die letzte Antwort kam zurück. | Trag die richtige ein, oder ruf kurz an.",
			"Nothing arrives at "+b.To+". | There is no such address, the last answer came back. | Put in the right one, or give them a call.").Then("changeAddress")
	}
	at, author, name := now().Add(personWait), "person", me.Name
	if byItself {
		at, author, name = now().Add(agentWait), "agent", ""
		if last.Via == string(ByPage) {
			at = now() // someone sits in front of the page and waits
		}
	}
	if a.Text != a.Draft {
		a.Ours = "" // it says what stood there before
	}
	set := store.Set{"request": r.ID, "dir": "out", "author": author, "ours": a.Ours, "by_sub": me.Sub, "by_name": name, "text": a.Text, "signature": s.ending(ctx, r, me, byItself), "draft": a.Draft, "topic": r.Topic, "topics": orNone(a.Topics), "files": orNone(a.Files),
		"subject": letter.WithNumber(orElse(last.Subject, r.Subject), r.ID), "state": "leaving", "send_at": store.Time(at), "at": store.Now()}
	out := Sent{LeavesAt: store.Time(at)}
	var box Box
	switch {
	case r.Email == "":
		// Nobody to write to: the answer was told, by phone or in person.
		set["state"], set["via"], set["send_at"] = "sent", "phone", ""
		out.Told, out.LeavesAt = true, ""
	case r.Channel == ByMail || r.Channel == ByPage || r.Channel == ByPhone || r.Channel == ByAssistant:
		if box, err = s.boxFor(ctx, r); err != nil {
			return Sent{}, err
		}
		set["via"], set["mail_id"] = "mail", mail.NewID(box.Address)
		if !byItself { // anyone can copy anyone in: what no person read goes to the one who asked
			set["cc"] = s.copies(ctx, ms, r, a)
		}
		if last.MailID != "" {
			set["refs"] = append(append([]string{}, last.Refs...), last.MailID)
		}
	}
	promised := store.Parse(a.PromiseDay)
	law := false
	for _, k := range r.Kinds {
		law = law || k == gate.Privacy
	}
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		// Two may have said yes in the same moment.
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=? AND dir='out' AND state='leaving'`, r.ID); err != nil || n > 0 {
			if err == nil {
				err = oneLeaves()
			}
			return err
		}
		if out.Message, err = s.DB.Insert(ctx, "message", set); err != nil {
			return err
		}
		q := store.Set{"state": Waiting, "waits_since": "", "last_at": store.Now(), "done_at": ""}
		if r.AnsweredAt == "" {
			q["answered_at"] = store.Now()
		}
		if !law { // the law's day stays until the matter is closed
			q["due_at"], q["due_why"] = "", ""
		}
		if a.Promise != "" && !promised.IsZero() {
			q["due_at"], q["due_why"] = day(promised), a.Promise
		}
		if r.Box == 0 && box.ID != 0 {
			q["box"] = box.ID
		}
		if err := s.DB.Update(ctx, "request", r.ID, q); err != nil {
			return err
		}
		note(ctx, r)
		if err := s.reindex(ctx, r.ID); err != nil {
			return err
		}
		if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
			return err
		}
		if out.Told {
			return nil
		}
		return s.Jobs.Add(ctx, "send", itoa(out.Message), sendJob{out.Message}, at)
	})
	if err == nil && a.Draft != "" && !byItself {
		err = s.Jobs.Add(ctx, "learn", itoa(out.Message), sendJob{out.Message}, at.Add(time.Second))
	}
	return out, err
}

func orNone(l []int64) []int64 {
	if l == nil {
		return []int64{}
	}
	return l
}

func oneLeaves() error {
	return fault.New(409, "one-leaves", "Es geht gerade schon eine Antwort hinaus. | | Warte einen Moment, oder hol sie zurück.", "An answer is on its way out already. | | Wait a moment, or recall it.").Then("recallAnswer")
}

type sendJob struct {
	Message int64 `json:"message"`
}

// recall takes an answer back that has not left, and lays it ready again.
func (s *Service) recall(ctx context.Context, in struct {
	Message int64 `json:"message"`
}) (Request, error) {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=? AND dir='out'`, in.Message)
	if err != nil {
		return Request{}, fault.Missing("Diese Antwort", "This answer").With(err)
	}
	if m.State != "leaving" {
		return Request{}, fault.New(409, "left",
			"Die Antwort ist schon draußen. | Eine Mail lässt sich nicht zurückholen. | Schreib eine zweite, die es richtigstellt.",
			"The answer has left. | A mail cannot be taken back. | Write a second one that puts it right.").Then("sendAnswer")
	}
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return r, err
	}
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		set, err := s.takeBack(ctx, r, m)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(Answer{Request: r.ID, Text: m.Text, Topics: m.Topics, Files: m.FileIDs, Draft: m.Draft, Ours: m.Ours, Private: len(m.Cc) == 0, Promise: r.DueWhy, PromiseDay: r.DueAt})
		if err != nil {
			return err
		}
		note(ctx, r)
		if _, err := s.Desk.Propose(ctx, desk.Proposal{Op: "sendAnswer", Input: raw, Kind: "sendAnswer", Ref: ref(r.ID), For: r.Owner, Rank: rank(r),
			Title: words.T{De: "Antwort an " + r.Name, En: "Answer to " + r.Name}.In(s.Lang()), Why: words.T{De: "Du hast sie zurückgeholt.", En: "You recalled it."}.In(s.Lang())}); err != nil {
			return err
		}
		set["state"] = You
		return s.DB.Update(ctx, "request", r.ID, set)
	})
	if err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}

// takeBack removes an answer that has not left. It returns what is true of its request without it.
func (s *Service) takeBack(ctx context.Context, r Request, m Message) (store.Set, error) {
	if err := s.DB.Delete(ctx, "message", m.ID); err != nil {
		return nil, err
	}
	for _, k := range []string{"send", "learn"} {
		if _, err := s.Jobs.Drop(ctx, k, itoa(m.ID)); err != nil {
			return nil, err
		}
	}
	since, _ := store.One[string](ctx, s.DB, `SELECT at FROM message WHERE request=? AND dir='in' AND id>coalesce((SELECT max(id) FROM message WHERE request=? AND dir='out'),0) ORDER BY id LIMIT 1`, r.ID, r.ID)
	set := store.Set{"waits_since": since}
	if !slices.Contains(r.Kinds, gate.Privacy) { // the law's day stays
		set["due_at"], set["due_why"] = "", ""
	}
	if n, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=? AND dir='out'`, r.ID); n == 0 {
		set["answered_at"] = ""
	}
	return set, nil
}

// deliver hands an answer to the mail server once its time is there.
func (s *Service) deliver(ctx context.Context, in sendJob) error {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Message)
	if err != nil || m.State != "leaving" {
		return nil // recalled
	}
	r, err := s.request(ctx, m.Request)
	if err != nil {
		return err
	}
	out := mail.Out{ID: m.MailID, To: []mail.Who{{Name: r.Name, Address: r.Email}}, Cc: m.Cc, Subject: m.Subject, Text: m.Text + "\n\n" + m.Signature, Auto: m.Author != "person"}
	if out.To[0].Name == r.Email {
		out.To[0].Name = ""
	}
	if n := len(m.Refs); n > 0 {
		out.InReplyTo, out.References = m.Refs[n-1], m.Refs[:n-1]
	}
	// What came from the public page is not quoted: anyone can type anyone's address there, and we
	// would carry their words to a stranger.
	// A mail's sender proves no more, so an answer nobody read quotes nothing.
	if last, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE request=? AND dir='in' AND via IN ('mail','doubt') AND id<? ORDER BY id DESC LIMIT 1`, r.ID, m.ID); err == nil && m.Author != "agent" {
		out.Text += "\n\n" + s.quote(last, r)
	}
	for _, id := range m.FileIDs {
		f, data, err := s.Files.Read(ctx, id)
		if err != nil {
			return err
		}
		out.Files = append(out.Files, mail.Attachment{Name: f.Name, Mime: f.Mime, Data: data})
	}
	ctx = store.Begin(ctx, &store.Act{Op: "-"})
	if s.Demo {
		return s.DB.Update(ctx, "message", m.ID, store.Set{"state": "sent"})
	}
	b, err := s.boxFor(ctx, r)
	if err != nil {
		return s.stuck(ctx, r, m, err)
	}
	box, err := s.mailbox(b)
	if err != nil {
		return s.stuck(ctx, r, m, err)
	}
	raw, err := box.Send(ctx, out)
	if err != nil {
		if c := fault.Of(err).Code; c == "mail-refused" || c == "mailbox-refused" {
			return s.stuck(ctx, r, m, err)
		}
		return err // the server is away: again in a while
	}
	if err := s.DB.Update(ctx, "message", m.ID, store.Set{"state": "sent", "at": store.Now()}); err != nil {
		return err
	}
	if err := box.File(ctx, raw, m.MailID); err != nil {
		s.Log.Warn("no copy in the sent folder", "request", r.ID, "error", err)
	}
	return nil
}

func (s *Service) quote(m Message, r Request) string {
	at := store.Parse(m.At).In(s.Config.Zone)
	head := "On " + at.Format("2 January 2006 at 15:04") + ", " + m.ByName + " wrote:"
	if r.Lang == "de" {
		head = "Am " + at.Format("02.01.2006 um 15:04") + " schrieb " + m.ByName + ":"
	}
	lines := strings.Split(m.Text, "\n")
	if len(lines) > 60 {
		lines = append(lines[:60], "…")
	}
	return head + "\n> " + strings.Join(lines, "\n> ")
}

// endings are the closing words, and the line below an answer no person released, in the
// customer's language. The law asks that people know when a machine wrote to them (AI Act, article
// 50), and nothing here switches it off.
var endings = map[string][2]string{
	"de": {"Viele Grüße", "Diese Antwort hat unsere KI geschrieben. Lieber ein Mensch? Antworte einfach mit „Mensch“, oder hier: "},
	"en": {"Kind regards", "Our AI wrote this answer. Rather a person? Just reply with “person”, or here: "},
	"fr": {"Cordialement", "Cette réponse a été rédigée par notre IA. Vous préférez une personne ? Répondez simplement « person », ou ici : "},
	"es": {"Saludos cordiales", "Esta respuesta la ha escrito nuestra IA. ¿Prefieres hablar con una persona? Responde «person», o aquí: "},
	"it": {"Cordiali saluti", "Questa risposta è stata scritta dalla nostra IA. Preferisci una persona? Rispondi «person», oppure qui: "},
	"nl": {"Met vriendelijke groet", "Dit antwoord is geschreven door onze AI. Liever een mens? Antwoord met “person”, of hier: "},
	"pl": {"Pozdrawiamy", "Tę odpowiedź napisała nasza sztuczna inteligencja. Wolisz rozmowę z człowiekiem? Odpowiedz „person” albo tutaj: "},
	"pt": {"Com os melhores cumprimentos", "Esta resposta foi escrita pela nossa IA. Prefere uma pessoa? Responda “person”, ou aqui: "},
	"tr": {"Saygılarımızla", "Bu yanıtı yapay zekâmız yazdı. Bir insanla mı görüşmek istersiniz? “person” diye yanıtlayın ya da buradan: "},
}

// ending is what stands below an answer: from the person who released it, or from the AI, which says so.
func (s *Service) ending(ctx context.Context, r Request, me who.Person, byItself bool) string {
	e, ok := endings[r.Lang]
	if !ok {
		if e = endings["en"]; r.Lang == "" {
			e = endings[s.Lang()]
		}
	}
	house := s.Company(ctx)
	if byItself {
		return strings.TrimSpace(e[0]+"\n"+house) + "\n\n" + e[1] + s.Config.URL + "/ask/" + r.Token
	}
	return strings.TrimSpace(e[0] + "\n" + strings.TrimSpace(me.Name+"\n"+house))
}

// TellIn is something a colleague says about a request.
type TellIn struct {
	Request int64   `json:"request"`
	Text    string  `json:"text" jsonschema:"what to answer, what was done, or the answer to what the agent asked, in plain words"`
	Files   []int64 `json:"files,omitempty"`
	Word
}

// Word is what a card with a question or a task offers to tell the customer at once.
type Word struct {
	Meanwhile     string `json:"meanwhile,omitempty" jsonschema:"on a card: what the customer could hear at once, with sendWord. Leave it out when telling the agent something"`
	MeanwhileOurs string `json:"meanwhileOurs,omitempty" jsonschema:"the same in the company's language"`
}

// relayed marks a colleague's word that an AI wrote down in a talk with them. It may have read a stranger's
// mail or another app right before, so what it wrote reaches a customer only once a person has seen it (S-12).
const relayed = "talk"

// doubtful marks a mail of a machine, or one whose sender our mail server does not believe.
const doubtful = "doubt"

func (s *Service) tellAgent(ctx context.Context, in TellIn) (Request, error) {
	r, err := s.request(ctx, in.Request)
	if err != nil {
		return r, err
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return r, fault.Bad("Was soll ich wissen? | | Ein Satz genügt, zum Beispiel: Ja, das geht bis Freitag.", "What should I know? | | One sentence is enough, such as: Yes, that works by Friday.")
	}
	note(ctx, r)
	if err := s.heard(ctx, r, in.Text, in.Files); err != nil {
		return r, err
	}
	if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
		return r, err
	}
	set := store.Set{"state": Working, "why": "", "done_at": "", "last_at": store.Now()}
	// What it answered by itself and is not out yet was written without knowing this.
	if m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE request=? AND dir='out' AND author='agent' AND state='leaving'`, r.ID); err == nil {
		back, err := s.takeBack(ctx, r, m)
		if err != nil {
			return r, err
		}
		maps.Copy(set, back)
	}
	if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
		return r, err
	}
	if err := s.look(ctx, r.ID); err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}

// heard keeps what a colleague says about a request, and has the agent learn from it.
func (s *Service) heard(ctx context.Context, r Request, text string, files []int64) error {
	me, via := who.From(ctx), ""
	if me.Via != who.Page {
		via = relayed
	}
	id, err := s.DB.Insert(ctx, "message", store.Set{"request": r.ID, "dir": "note", "author": "person", "by_sub": me.Sub, "by_name": me.Name, "via": via, "text": text, "files": orNone(files), "topic": r.Topic, "at": store.Now()})
	if err != nil {
		return err
	}
	return s.Jobs.Add(ctx, "learn", itoa(id), sendJob{id}, now().Add(10*time.Second))
}

// ManyIn is one answer for many.
type ManyIn struct {
	Requests []int64 `json:"requests,omitempty" jsonschema:"the requests' numbers"`
	Topic    int64   `json:"topic,omitempty" jsonschema:"in place of numbers: everyone who waits for an answer on this topic"`
	Since    string  `json:"since,omitempty" jsonschema:"with topic: only those who wrote since then"`
	Text     string  `json:"text" jsonschema:"what everyone reads, after a greeting with their name, which is added"`
	Done     bool    `json:"done,omitempty" jsonschema:"their requests are settled with it"`
}

type ManyOut struct {
	Sent int      `json:"sent"`
	Left []string `json:"left" jsonschema:"who got none, and why"`
}

var hello = map[string]string{"de": "Hallo", "en": "Hello", "fr": "Bonjour", "es": "Hola", "it": "Buongiorno", "nl": "Hallo", "pl": "Dzień dobry", "pt": "Olá", "tr": "Merhaba"}

// many are the requests one answer goes to.
func (s *Service) many(ctx context.Context, in ManyIn) ([]int64, error) {
	if in.Topic == 0 {
		return in.Requests, nil
	}
	return store.All[int64](ctx, s.DB, `SELECT id FROM request WHERE topic=? AND waits_since<>'' AND at>=? AND kinds='[]' ORDER BY id`, in.Topic, in.Since)
}

func (s *Service) answerMany(ctx context.Context, in ManyIn) (ManyOut, error) {
	var out ManyOut
	ids, err := s.many(ctx, in)
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(in.Text) == "" || len(ids) == 0 {
		return out, fault.Bad("Wem soll ich was schreiben? | | Sag mir, um welche Anfragen es geht, und die Nachricht.", "What should I write to whom? | | Tell me which requests, and the message.")
	}
	for _, id := range ids {
		r, err := s.request(ctx, id)
		if err != nil {
			return out, err
		}
		h := hello[r.Lang]
		if h == "" {
			h = hello[s.Lang()]
		}
		name := r.Name
		if strings.Contains(name, "@") {
			name = ""
		}
		_, err = s.send(ctx, Answer{Request: id, Text: strings.TrimSpace(h+" "+name) + ",\n\n" + strings.TrimSpace(in.Text)}, false)
		if err != nil {
			out.Left = append(out.Left, r.Name+": "+fault.Of(err).Say(who.From(ctx).Lang).Error)
			continue
		}
		out.Sent++
		if in.Done {
			if err := s.DB.Update(ctx, "request", id, store.Set{"state": Done, "done_at": store.Now()}); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
