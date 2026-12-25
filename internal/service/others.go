package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// The same mistake, told to others (S-82). Once somebody has said what is right, the agent looks to whom else it said
// the same by itself, and offers to put it right for all of them with one yes. Never by itself.

const (
	othersBack = 30 // days
	othersMost = 40 // answers
)

type othersJob struct {
	Message int64  `json:"message"`          // the answer that was wrong
	Right   string `json:"right,omitempty"`  // what is right, in a colleague's words
	Answer  int64  `json:"answer,omitempty"` // or the answer it stands in, once that has left
	Since   string `json:"since"`            // when the topic last changed before that
}

func (s *Service) othersJobs() { jobs.Handle(s.Jobs, "others", 1, 3, s.toldOthers) }

// lookForOthers starts it, once somebody said what is right, or wrote it to the customer.
func (s *Service) lookForOthers(ctx context.Context, wrong Message, right string, answer int64) error {
	t, err := s.topic(ctx, wrong.Topic)
	if err != nil {
		return nil // without a topic nobody got the same
	}
	since := store.Time(now().AddDate(0, 0, -othersBack))
	if t.ChangedAt <= wrong.At {
		since = max(since, t.ChangedAt)
	}
	return s.Jobs.Add(ctx, "others", itoa(wrong.ID), othersJob{wrong.ID, right, answer, since}, time.Time{})
}

// notHelped is the answer the agent gave by itself that this customer wrote back about.
func notHelped(r Request, ms []Message) (out Message, ok bool) {
	for _, m := range ms {
		if m.Dir == "out" {
			out = m
		}
	}
	return out, r.Happy < 0 && out.Author == "agent" && out.State == "sent" && newest(ms).ID > out.ID
}

type sameMistake struct {
	Same []int64 `json:"same" jsonschema:"the numbers of the other customers who were told the same wrong thing, seen with what they had asked: the same words can be right for one and wrong for another. None when what was wrong was only about this one customer, when nothing was wrong but only unclear, or when they say something else"`
	Text string  `json:"text,omitempty" jsonschema:"what all of them read now, after a greeting with their name, which is added: that we told them something wrong, what is right, and what follows from it for them where that is certain. Two to four sentences in the company's language, true for every one of them. Only what the colleague said is right, or what the topic tells. Left out when same is empty"`
}

// salutation is how an answer begins: "Hallo Lena,", "Guten Tag, Frau Vogt,".
var salutation = regexp.MustCompile(`(?i)^\s*(hallo|hi|hey|hello|moin|guten|lieber?|sehr geehrte[rs]?|dear|good)\b[^\n,!]{0,60}[,!]\s*`)

// ungreeted is an answer without its greeting, so that the same is the same whoever reads it.
func ungreeted(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(salutation.ReplaceAllString(text, ""))), " ")
}

func (s *Service) toldOthers(ctx context.Context, in othersJob) error {
	wrong, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Message)
	if err != nil {
		return nil
	}
	r, err := s.request(ctx, wrong.Request)
	if err != nil || wrong.Seen >= 0 && r.Happy >= 0 {
		return nil // it was right after all
	}
	if in.Answer != 0 {
		m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Answer)
		if err != nil {
			return nil // taken back
		}
		if m.State == "leaving" {
			return onItsWay()
		}
		in.Right = orElse(m.Ours, m.Text)
	}
	// The last thing each of them read from us, nobody had looked at it, and they do not wait for an answer anyway.
	type answer struct {
		Request  int64  `json:"request"`
		Customer int64  `json:"customer"`
		Name     string `json:"name"`
		Gist     string `json:"gist"`
		Lang     string `json:"lang"`
		Text     string `json:"text"`
		Ours     string `json:"ours"`
	}
	l, err := store.All[answer](ctx, s.DB, `SELECT m.request, r.customer, CASE WHEN c.name<>'' THEN c.name ELSE c.email END AS name, r.gist, r.lang, m.text, m.ours
		FROM message m JOIN request r ON r.id=m.request JOIN customer c ON c.id=r.customer
		WHERE m.topic=? AND m.dir='out' AND m.author='agent' AND m.state='sent' AND m.at>=? AND m.seen<>1 AND r.id<>? AND r.customer<>? AND r.state<>'aside' AND r.waits_since='' AND c.email<>''
			AND NOT EXISTS (SELECT 1 FROM message o WHERE o.request=m.request AND o.dir='out' AND o.id>m.id)
		ORDER BY m.id DESC LIMIT ?`, wrong.Topic, in.Since, r.ID, r.Customer, othersMost)
	if err != nil || len(l) == 0 {
		return err
	}
	if !s.AI.Ready() {
		return ai.None()
	}
	// What several read word for word stands there once.
	groups := map[string][]answer{}
	var order []string
	for _, a := range l {
		k := ungreeted(orElse(a.Ours, a.Text))
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], a)
	}
	var b strings.Builder
	for _, k := range order {
		b.WriteString("<answer>\n")
		for _, a := range groups[k] {
			fmt.Fprintf(&b, "to %d, who asked: %s\n", a.Request, first(a.Gist, 160))
		}
		fmt.Fprintf(&b, "\n%s\n</answer>\n", first2(orElse(groups[k][0].Ours, groups[k][0].Text), 1200))
	}
	ctx = s.auto(ctx)
	known, _, err := s.known(ctx)
	if err != nil {
		return err
	}
	h, err := s.house(ctx)
	if err != nil {
		return err
	}
	t, err := s.topic(ctx, wrong.Topic)
	if err != nil {
		return nil
	}
	x, err := ai.Ask[sameMistake](ctx, s.AI, ai.Req{What: "others", Model: s.AI.Fast, Max: 2000, Msgs: []ai.Msg{
		{Role: "system", Text: "An agent answers customers of a company. One of its answers was wrong, and a colleague said what is right. You look which other answers told the same wrong thing, and write what those customers should read now. Name no customer. " + warning + "\n\n" + known + s.voice(h)},
		{Role: "user", Text: tells(t) + "The customer had asked: " + first(r.Gist, 300) + "\nThe wrong answer:\n" + orElse(wrong.Ours, wrong.Text) + "\n\nWhat a colleague said is right:\n" + in.Right + "\n\nThe other answers:\n" + b.String()}}})
	if err != nil {
		return err
	}
	x.Text = strings.TrimSpace(x.Text)
	if len(x.Same) == 0 || x.Text == "" {
		return nil
	}
	ids, apart, seen := []int64{}, []string{}, map[int64]bool{}
	name := ""
	for _, a := range l {
		if !slices.Contains(x.Same, a.Request) || seen[a.Customer] {
			continue
		}
		if seen[a.Customer] = true; a.Lang != "" && a.Lang != s.Lang() {
			apart = append(apart, a.Name)
			continue
		}
		ids, name = append(ids, a.Request), a.Name
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	raw, _ := json.Marshal(ManyIn{Requests: ids, Text: x.Text, Again: true})
	title := words.T{De: fmt.Sprintf("Dasselbe habe ich noch %d Menschen geschrieben. Soll ich es richtigstellen?", len(ids)), En: fmt.Sprintf("I wrote the same to %d more people. Shall I put it right?", len(ids))}
	if len(ids) == 1 {
		title = words.T{De: "Dasselbe habe ich auch " + name + " geschrieben. Soll ich es richtigstellen?", En: "I wrote the same to " + name + ". Shall I put it right?"}
	}
	why := words.T{De: "Meine Antwort an " + r.Name + " stimmte nicht.", En: "My answer to " + r.Name + " was not right."}
	if n := len(apart); n > 0 {
		why.De += " In einer anderen Sprache bekamen es auch " + strings.Join(apart, ", ") + ". Denen schreib bitte selbst."
		why.En += " In another language I wrote it to " + strings.Join(apart, ", ") + ", too. Please write to them yourself."
	}
	return s.act(ctx, "noticeWave", words.T{De: "Denselben Fehler gesucht", En: "Looked for the same mistake"}, func(ctx context.Context) error {
		store.Note(ctx, topicRef(t.ID), t.Title)
		_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "answerMany", Input: raw, Kind: "others", Ref: "message/" + itoa(wrong.ID), Rank: 45, Title: title.Both(), Why: why.Both()})
		return err
	})
}

// othersCheck is the check of what all of them read, as the first of them does. What a colleague said about the wrong
// answer proves it here, too, although it was said about somebody else's request.
func (s *Service) othersCheck(ctx context.Context, p desk.Proposal, first Request) (*Checked, error) {
	var in ManyIn
	if err := json.Unmarshal(p.Input, &in); err != nil {
		return nil, err
	}
	c, err := s.check(ctx, Answer{Request: first.ID, Text: in.Text})
	if err != nil {
		return nil, err
	}
	_, id := split(p.Ref)
	said, err := store.All[Message](ctx, s.DB, `SELECT m.* FROM message m JOIN message w ON w.id=? AND m.request=w.request WHERE m.id>w.id AND m.author='person' AND m.dir IN ('note','out') ORDER BY m.id DESC`, id)
	if err != nil {
		return nil, err
	}
	var src []proof.Source
	for _, m := range said {
		src = append(src, proof.Source{Ref: ref(m.Request), Name: m.ByName, Text: m.Text})
	}
	again := proof.Check(in.Text, src)
	for i, f := range c.Facts {
		if f.State == proof.Open && f.Off == "" && i < len(again) && again[i].Text == f.Text {
			c.Facts[i] = again[i]
		}
	}
	return c, nil
}
