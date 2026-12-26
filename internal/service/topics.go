package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// Topic is something customers ask about.
type Topic struct {
	ID         int64        `json:"id"`
	Title      string       `json:"title"`
	Covers     string       `json:"covers" jsonschema:"which questions belong to it, in one sentence"`
	Tell       string       `json:"tell" jsonschema:"what customers may be told: facts, prices, days, links. Every fact in an answer is looked up here"`
	How        string       `json:"how,omitempty" jsonschema:"how we go about it here; never reaches a customer"`
	Released   bool         `json:"released" jsonschema:"a person here confirmed what it tells customers"`
	ReleasedBy string       `json:"releasedBy,omitempty" db:"released_by"`
	Alone      bool         `json:"alone" jsonschema:"the agent answers it without asking"`
	AloneAt    string       `json:"aloneAt,omitempty" db:"alone_at"`
	Shown      bool         `json:"shown" jsonschema:"customers find what it tells on the page where they ask, before they write"`
	AskedAt    string       `json:"-" db:"asked_at"`
	Origin     string       `json:"origin,omitempty" jsonschema:"where it comes from: mail, website, document, answer or person"`
	Cause      string       `json:"cause,omitempty" jsonschema:"what makes people ask this, and what would end it"`
	Ended      string       `json:"ended,omitempty" jsonschema:"what people did about the cause, and after an empty line the words they put on the website"`
	EndedAt    string       `json:"endedAt,omitempty" db:"ended_at" jsonschema:"when; two weeks later the agent looks whether it helped"`
	EndedN     int          `json:"endedN,omitempty" db:"ended_n" jsonschema:"how many requests about it came in the week before"`
	FileIDs    []int64      `json:"-" db:"files,json"`
	Files      []files.File `json:"files,omitempty" db:"-" jsonschema:"what goes along with answers on it, such as a form or a manual, where a customer needs it"`
	Turns      []PriceTurn  `json:"turns,omitempty" db:"-" jsonschema:"prices in what it tells that change on a day to come: until then the old one is told, from then on the new one, and the old one goes out of the text by itself"`
	Gone       bool         `json:"-" db:"gone"`
	At         string       `json:"at"`
	ChangedAt  string       `json:"changedAt" db:"changed_at"`
	Next       string       `json:"next,omitempty" db:"-" jsonschema:"what a person still has to do about what was just changed"`
	Still      []Still      `json:"still,omitempty" db:"-" jsonschema:"other topics that still tell the price that just went. Say so, and change it there, too, where it is the price of the same thing"`
	Lost       []string     `json:"lost,omitempty" db:"-" jsonschema:"what the change took out of tell: facts that stand nowhere in it any more. Say it, and put back what should have stayed"`
}

// out: a person said yes to its text going to customers without anyone reading each answer. Confirmed alone is not
// enough for that: what an AI wrote in a talk counts as confirmed because someone reads the answers (S-12).
func (t Topic) out() bool { return t.Released && (t.Alone || t.Shown) }

// TopicLife is a topic with how it goes.
type TopicLife struct {
	Topic
	Asked   int   `json:"asked" jsonschema:"requests in the last 90 days"`
	ByAgent int   `json:"byAgent" jsonschema:"answers it gave alone in the last 90 days"`
	ByUs    int   `json:"byUs" jsonschema:"answers a person released or wrote in the last 90 days"`
	Changed int   `json:"changed" jsonschema:"how many of the agent's answers a person changed first"`
	Read    int   `json:"read" jsonschema:"answers it gave alone that a person read over in the last 90 days"`
	Wrong   int   `json:"wrong" jsonschema:"of those, how many were not right"`
	InARow  int   `json:"inARow" jsonschema:"answers in a row that went out unchanged"`
	Needed  int   `json:"needed" jsonschema:"how many in a row it takes until the agent asks to answer alone"`
	Weeks   []int `json:"weeks" jsonschema:"requests per week, the last 12, the oldest first"`
}

// TopicWhole is a topic with what the agent learned for it.
type TopicWhole struct {
	TopicLife
	Lessons []Lesson `json:"lessons" jsonschema:"what it learned here, the newest first"`
}

type Topics struct {
	Topics []TopicLife `json:"topics"`
}

type topicIn struct {
	Topic int64 `json:"topic" also:"title" jsonschema:"the topic's number"`
}

// TopicChange changes what is given; without a topic it makes a new one.
type TopicChange struct {
	Topic    int64    `json:"topic,omitempty" jsonschema:"the topic's number; left out, a new one is made"`
	Title    *string  `json:"title,omitempty" jsonschema:"two or three words"`
	Covers   *string  `json:"covers,omitempty" jsonschema:"which questions belong to it, in one sentence"`
	Tell     *string  `json:"tell,omitempty" jsonschema:"all that customers may be told; for one new sentence take add"`
	Add      string   `json:"add,omitempty" jsonschema:"in place of tell: a sentence that comes in, the rest stays"`
	Replace  string   `json:"replace,omitempty" jsonschema:"with add: the words that go for it, exactly as they stand in tell"`
	How      *string  `json:"how,omitempty" jsonschema:"all of how we go about it here; never reaches a customer"`
	Cause    *string  `json:"cause,omitempty" jsonschema:"what makes people ask this, and what would end it"`
	Files    *[]int64 `json:"files,omitempty" jsonschema:"all files that go along with answers on it, by number; for one more take sendAlong"`
	Released *bool    `json:"released,omitempty" jsonschema:"true when the person says that this is right: they are asked once more, with the new sentences"`
	Also     []int64  `json:"also,omitempty" jsonschema:"other topics, by number, that told the old price of the same thing: the new one comes in there, too, and nothing else changes. oldPrices and still say which"`
	Learned  []News   `json:"learned,omitempty" jsonschema:"where it was learned; usually left out"`
}

// News is one thing a topic learned.
type News struct {
	What    string `json:"what" jsonschema:"what is new, in one sentence"`
	Request int64  `json:"request,omitempty" jsonschema:"the request it came up in"`
	File    int64  `json:"file,omitempty" jsonschema:"the document it stands in"`
	By      string `json:"by,omitempty" jsonschema:"who said it"`
}

const newTopic = `SELECT * FROM topic `

func (s *Service) topic(ctx context.Context, id int64) (Topic, error) {
	t, err := store.One[Topic](ctx, s.DB, newTopic+`WHERE id=? AND gone=0`, id)
	if err != nil {
		return t, fault.Missing("Dieses Thema", "This topic").With(err)
	}
	return s.filled(ctx, t), nil
}

// mayShow says why customers cannot read a topic on their page yet.
func mayShow(t Topic) error {
	if strings.TrimSpace(t.Tell) == "" {
		return nothingToTell()
	}
	return nil
}

func (s *Service) topicOps() {
	op.Add(s.R, op.Op{Name: "listTopics", Kind: op.Read, Title: words.T{De: "Themen ansehen", En: "See topics"},
		About: "Everything customers ask about, the most asked first: what they are told, whether the agent answers alone, and how it goes. Use it to answer what we tell customers about something."},
		func(ctx context.Context, _ app.None) (Topics, error) {
			l, err := s.topics(ctx, 0)
			return Topics{l}, err
		})
	op.Add(s.R, op.Op{Name: "findTopics", Kind: op.Read, Title: words.T{De: "Thema suchen", En: "Find a topic"},
		About: "Which topics a few words stand in, the best first, each with the one sentence that says it. For a quick look, such as what something costs while a customer is on the phone."},
		s.findTopics)
	op.Add(s.R, op.Op{Name: "getTopic", Kind: op.Read, Title: words.T{De: "Thema ansehen", En: "See a topic"},
		About: "One topic in full: what customers are told, how we go about it, how it goes, and what was learned lately."},
		func(ctx context.Context, in topicIn) (TopicWhole, error) {
			l, err := s.topics(ctx, in.Topic)
			if err != nil || len(l) == 0 {
				return TopicWhole{}, fault.Missing("Dieses Thema", "This topic").With(err)
			}
			out := TopicWhole{TopicLife: l[0]}
			out.Lessons, err = store.All[Lesson](ctx, s.DB, `SELECT *, coalesce((SELECT f.mime FROM kit_file f WHERE f.id=lesson.file),'') AS mime FROM lesson WHERE topic=? ORDER BY id DESC LIMIT 20`, in.Topic)
			return out, err
		})
	op.Add(s.R, op.Op{Name: "oldPrices", Kind: op.Read, Rare: true, Title: words.T{De: "Alten Preis gesucht", En: "Looked for the old price"},
		About: "Before a price changes: which other topics tell the old one, too, and how each would read. Give the topic's new text, or only the old price and the new one, then its new text comes back in here. changeTopic takes that as tell, and the numbers of the others in also."},
		s.oldPrices)
	op.Add(s.R, op.Op{Name: "changeTopic", Kind: op.Write, Retold: []string{"tell", "add", "how"}, Does: words.T{De: "Etwas merken", En: "Keep something in mind"}, Title: words.T{De: "Gemerkt", En: "Kept in mind"},
		About: "Keeps a fact or a rule for all answers to come, in a new topic or one there is. Facts for customers go into tell (one new sentence: add), how colleagues handle it into how, what is always sent along into files. With released the person confirms the new sentences with a yes, and until then the old ones hold. While released is false in the answer, a person reads each answer that uses it, and someone still has to confirm it: say so, with the link (next)."},
		s.changeTopic, op.Asks("Confirming what customers are told", s.confirms), op.Card(s.confirming), op.Reads(s.confirmed), op.Try(s.confirmable), op.Right(s.woven), carries(s, func(in TopicChange) []int64 {
			if in.Files == nil {
				return nil
			}
			return *in.Files
		}))
	// Reach: from then on answers leave the house without anyone reading them.
	op.Add(s.R, op.Op{Name: "trustTopic", Kind: op.Reach, Counter: "askFirst", Title: words.T{De: "Allein antworten lassen", En: "Let it answer alone"},
		About: "Lets the agent answer a topic by itself from now on, only when the person says so for this topic. That its facts are right is another thing: changeTopic with released. Law, personal data, cancellations, money back and danger still go to a person. askFirst takes it back at once."},
		func(ctx context.Context, in topicIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			if err := trustable(t); err != nil && fault.Of(err).Code != "already-alone" {
				return t, err
			}
			// One yes, one change: whether it also stands on the page for customers is a switch of its own.
			set := store.Set{"alone": true, "alone_at": store.Now(), "changed_at": store.Now()}
			if !t.Released { // whoever lets it answer alone has said that what it tells is right
				set["released"], set["released_by"] = true, who.From(ctx).Name
			}
			return s.settleTopic(ctx, t, set)
		},
		op.Card(func(ctx context.Context, in topicIn) (string, string) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return "", ""
			}
			return words.T{De: "Darf ich „" + t.Title + "“ allein beantworten?", En: "May I answer “" + t.Title + "” by myself?"}.Both(), topicRef(t.ID)
		}), op.Reads(func(ctx context.Context, in topicIn) string {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return ""
			}
			did := s.record(ctx, t.ID)
			if !t.Released {
				did = words.T{De: did.De + "\n\nMit deinem Ja sagst du auch, dass das stimmt: „" + t.Tell + "“", En: did.En + "\n\nYour yes also says that this is right: “" + t.Tell + "”"}
			}
			return did.In(who.From(ctx).Lang)
		}), op.Try(func(ctx context.Context, in topicIn) error {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return err
			}
			return trustable(t)
		}))
	op.Add(s.R, op.Op{Name: "askFirst", Kind: op.Write, Does: words.T{De: "Wieder vorher fragen lassen", En: "Have it ask first again"}, Title: words.T{De: "Vorher fragen lassen", En: "Made it ask first"},
		About: "Makes the agent ask a person before each answer on a topic again, at once and without a yes. It is how trustTopic is taken back."},
		func(ctx context.Context, in topicIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			// That is a "not yet": it takes a longer streak until it asks again, and never asks right back.
			return s.settleTopic(ctx, t, store.Set{"alone": false, "asked_at": store.Now(), "changed_at": store.Now()})
		})
	op.Add(s.R, op.Op{Name: "showTopic", Kind: op.Reach, Counter: "hideTopic", Does: words.T{De: "Auf die Kundenseite stellen", En: "Put on the customers' page"}, Title: words.T{De: "Auf die Kundenseite gestellt", En: "Put on the customers' page"},
		About: "Shows what a topic tells customers on the page where they ask, so they find the answer without writing. The person's yes also confirms that its text is right."},
		func(ctx context.Context, in topicIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			if err := mayShow(t); err != nil {
				return t, err
			}
			set := store.Set{"shown": true, "changed_at": store.Now()}
			if !t.Released { // whoever puts it before customers has read it, and says that it is right
				set["released"], set["released_by"] = true, who.From(ctx).Name
			}
			return s.settleTopic(ctx, t, set)
		},
		op.Card(func(ctx context.Context, in topicIn) (string, string) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return "", ""
			}
			return words.T{De: "„" + t.Title + "“ auf der Kundenseite zeigen", En: "Show “" + t.Title + "” on the customers' page"}.Both(), topicRef(t.ID)
		}), op.Reads(func(ctx context.Context, in topicIn) string {
			t, _ := s.topic(ctx, in.Topic)
			if t.Tell != "" && !t.Released {
				return words.T{De: "Mit deinem Ja sagst du auch, dass das stimmt: „" + t.Tell + "“", En: "Your yes also says that this is right: “" + t.Tell + "”"}.In(who.From(ctx).Lang)
			}
			return t.Tell
		}), op.Try(func(ctx context.Context, in topicIn) error {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return err
			}
			return mayShow(t)
		}))
	op.Add(s.R, op.Op{Name: "hideTopic", Kind: op.Write, Rare: true, Does: words.T{De: "Von der Kundenseite nehmen", En: "Take off the customers' page"}, Title: words.T{De: "Von der Kundenseite genommen", En: "Took off the customers' page"},
		About: "Takes a topic off the page where customers ask. It is still used for answers."},
		func(ctx context.Context, in topicIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			return s.settleTopic(ctx, t, store.Set{"shown": false, "changed_at": store.Now()})
		})
	op.Add(s.R, op.Op{Name: "mergeTopics", Kind: op.Write, Rare: true, Does: words.T{De: "Themen zusammenlegen", En: "Merge topics"}, Title: words.T{De: "Themen zusammengelegt", En: "Merged topics"},
		About: "Puts one topic into another when they are about the same: requests move along. Afterwards change the texts and files of the one that stays, if something of the other is missing there."},
		func(ctx context.Context, in struct {
			From int64 `json:"from" jsonschema:"the topic that goes"`
			Into int64 `json:"into" jsonschema:"the topic that stays"`
		}) (Topic, error) {
			a, err := s.topic(ctx, in.From)
			if err != nil {
				return a, err
			}
			b, err := s.topic(ctx, in.Into)
			if err != nil || a.ID == b.ID {
				return b, err
			}
			// What nobody has confirmed does not become confirmed by moving.
			set := store.Set{}
			if a.Released || who.From(ctx).Via == who.Page {
				all, err := s.carried(ctx, union(b.FileIDs, a.FileIDs))
				if err != nil {
					return b, err
				}
				set["files"] = all
			}
			store.Note(ctx, topicRef(b.ID), a.Title+" → "+b.Title)
			err = s.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
				for _, q := range []string{`UPDATE request SET topic=? WHERE topic=?`, `UPDATE message SET topic=? WHERE topic=?`} {
					if _, err := tx.ExecContext(ctx, q, b.ID, a.ID); err != nil {
						return err
					}
				}
				if b.EndedAt != "" { // the week it is measured by had more of them now
					n, err := s.askedBefore(ctx, b.ID, store.Parse(b.EndedAt))
					if err != nil {
						return err
					}
					set["ended_n"] = n
				}
				if len(set) > 0 {
					if err := s.DB.Update(ctx, "topic", b.ID, set); err != nil {
						return err
					}
				}
				return s.dropTopic(ctx, a)
			})
			if err != nil {
				return b, err
			}
			return s.topic(ctx, b.ID)
		})
	op.Add(s.R, op.Op{Name: "removeTopic", Kind: op.Write, Rare: true, Does: words.T{De: "Thema entfernen", En: "Remove a topic"}, Title: words.T{De: "Thema entfernt", En: "Removed a topic"},
		About: "Takes a topic away. Its requests stay; new ones like them have no topic until one fits."},
		func(ctx context.Context, in topicIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			store.Note(ctx, topicRef(t.ID), t.Title)
			return t, s.dropTopic(ctx, t)
		})
}

// settleTopic keeps who answers a topic; the question about it is settled with that.
func (s *Service) settleTopic(ctx context.Context, t Topic, set store.Set) (Topic, error) {
	store.Note(ctx, topicRef(t.ID), t.Title)
	if err := s.DB.Update(ctx, "topic", t.ID, set); err != nil {
		return t, err
	}
	if _, ok := set["alone"]; ok {
		if err := s.Desk.Drop(ctx, topicRef(t.ID), "trustTopic"); err != nil {
			return t, err
		}
	}
	return s.topic(ctx, t.ID)
}

func topicRef(id int64) string { return "topic/" + itoa(id) }

func (s *Service) dropTopic(ctx context.Context, t Topic) error {
	if err := s.DB.Update(ctx, "topic", t.ID, store.Set{"gone": true, "alone": false}); err != nil {
		return err
	}
	if err := s.Desk.Drop(ctx, topicRef(t.ID), ""); err != nil {
		return err
	}
	return s.index(ctx, "topic", t.ID)
}

func (s *Service) changeTopic(ctx context.Context, in TopicChange) (Topic, error) {
	me := who.From(ctx)
	set := store.Set{"changed_at": store.Now()}
	var t Topic
	if in.Topic != 0 {
		var err error
		if t, err = s.topic(ctx, in.Topic); err != nil {
			return t, err
		}
	} else if in.Title == nil || strings.TrimSpace(*in.Title) == "" {
		return t, noTitle()
	}
	in, err := weave(t, in)
	if err != nil {
		return t, err
	}
	was, draft := t.Tell, !t.Released
	for k, v := range map[string]struct {
		to  *string
		now *string
	}{"title": {in.Title, &t.Title}, "covers": {in.Covers, &t.Covers}, "tell": {in.Tell, &t.Tell}, "how": {in.How, &t.How}, "cause": {in.Cause, &t.Cause}} {
		if v.to != nil && strings.TrimSpace(*v.to) != *v.now {
			*v.now = strings.TrimSpace(*v.to)
			set[k] = *v.now
		}
	}
	if in.Files != nil {
		ids, err := s.carried(ctx, *in.Files)
		if err != nil {
			return t, err
		}
		if !slices.Equal(ids, t.FileIDs) {
			set["files"] = ids
		}
	}
	// What a person writes is released by writing it. What an AI writes while a person talks to it is that
	// person's word too, as long as they read each answer that comes of it: where answers leave alone, or
	// customers read it on the page, they read the text first (S-12). By itself an agent can only suggest:
	// Auto reaches this through a card.
	open := t.Alone || t.Shown
	// An assistant of theirs lives elsewhere, and nobody here has seen what it read before it wrote this.
	read := me.Via == who.Page || me.Via != who.Auto && me.Via != who.Assistant && !open
	_, told := set["tell"]
	_, gives := set["files"]
	switch {
	case in.Released != nil && *in.Released && t.Tell == "":
		if len(set) == 1 { // a yes to nothing
			return t, nothingToTell()
		}
		set["released"] = false
	case in.Released != nil:
		set["released"] = *in.Released && read
	case told || gives && (t.Released || !read):
		set["released"] = me.Sub != "" && read
	case len(set) > 1 && open && !read: // the rest steers the same answers
		set["released"] = false
	}
	if r, _ := set["released"].(bool); r {
		set["released_by"] = me.Name
	}
	if in.Topic == 0 {
		set["at"], set["origin"] = store.Now(), origin(ctx)
		store.Note(ctx, "", t.Title)
		if t.ID, err = s.DB.Insert(ctx, "topic", set); err != nil {
			return t, err
		}
	} else {
		store.Note(ctx, topicRef(t.ID), t.Title)
		if err = s.DB.Update(ctx, "topic", t.ID, set); err != nil {
			return t, err
		}
	}
	if err = s.index(ctx, "topic", t.ID, t.Title, t.Covers, t.Tell); err != nil {
		return t, err
	}
	for _, n := range in.Learned {
		if _, _, err := s.DB.Exec(ctx, `INSERT INTO lesson (topic,request,file,what,by_name,at,act) VALUES (?,(SELECT coalesce(max(id),0) FROM request WHERE id=?),?,?,?,?,(SELECT act FROM kit_now))`, t.ID, n.Request, n.File, first(n.What, 300), orElse(n.By, me.Name), store.Now()); err != nil {
			return t, err
		}
	}
	if t, err = s.topic(ctx, t.ID); err == nil && !t.Released && t.Tell != "" && me.Via != who.Page {
		t.Next = words.T{De: "Bestätigen, dass es stimmt: ", En: "Confirm that it is right: "}.In(me.Lang) + strings.TrimRight(s.Config.URL, "/") + "/to/" + topicRef(t.ID)
	}
	t.Lost = lost(was, t.Tell)
	if err == nil && in.Topic != 0 && told {
		t.Still, err = s.priceAlong(ctx, t, was, in)
		if swaps := proof.Swapped(was, t.Tell); err == nil && t.Released && len(swaps) > 0 {
			err = s.priceReady(ctx, t, swaps)
		}
	}
	if err == nil && in.Topic != 0 && t.Released && (draft || told && !slices.Equal(prices(was), prices(t.Tell))) { // what lies ready may name the price from before
		err = s.Jobs.Add(ctx, "reckon", itoa(now().UnixNano()), reckonJob{Topic: t.ID, Over: prices(was)}, time.Time{})
	}
	if err == nil && told && t.Tell != "" { // a question to a colleague may be answered by it
		err = s.Jobs.Add(ctx, "reckon", "told/"+itoa(t.ID), reckonJob{Told: t.ID}, time.Time{})
	}
	return t, err
}

// prices are the amounts a text names, in its order.
func prices(text string) (out []string) {
	for _, f := range proof.Check(text, nil) {
		if f.Kind == "money" {
			out = append(out, f.Text)
		}
	}
	return out
}

func noTitle() *fault.Fault {
	return fault.Bad("Wie soll das Thema heißen? | | Zwei oder drei Wörter genügen.", "What is the topic called? | | Two or three words are enough.")
}

type originKey struct{}

func origin(ctx context.Context) string {
	if o, _ := ctx.Value(originKey{}).(string); o != "" {
		return o
	}
	return "person"
}

func from(ctx context.Context, o string) context.Context {
	return context.WithValue(ctx, originKey{}, o)
}

// topics are all (id 0) or one of them, with how they go.
func (s *Service) topics(ctx context.Context, id int64) ([]TopicLife, error) {
	ts, err := store.All[Topic](ctx, s.DB, newTopic+`WHERE gone=0 AND (?=0 OR id=?)`, id, id)
	if err != nil {
		return nil, err
	}
	type asked struct {
		Topic int64  `json:"topic"`
		At    string `json:"at"`
	}
	as, err := store.All[asked](ctx, s.DB, `SELECT topic, at FROM request WHERE topic IS NOT NULL AND state<>'aside' AND (?=0 OR topic=?) AND at>=?`, id, id, store.Time(now().AddDate(0, 0, -90)))
	if err != nil {
		return nil, err
	}
	out := make([]TopicLife, len(ts))
	at := map[int64]*TopicLife{}
	for i, t := range ts {
		out[i] = TopicLife{Topic: s.filled(ctx, t), Weeks: make([]int, 12), Needed: gate.Streak}
		if t.AskedAt != "" {
			out[i].Needed = gate.Longer
		}
		at[t.ID] = &out[i]
		past, err := s.past(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		out[i].InARow, _ = gate.Ready(past, store.Parse(t.AskedAt))
	}
	for _, a := range as {
		if t := at[a.Topic]; t != nil {
			t.Asked++
			if w := 11 - int(now().Sub(store.Parse(a.At))/(7*24*time.Hour)); w >= 0 && w < 12 {
				t.Weeks[w]++
			}
		}
	}
	type answered struct {
		Topic   int64  `json:"topic"`
		Author  string `json:"author"`
		N       int    `json:"n"`
		Changed int    `json:"changed"`
		Read    int    `json:"read"`
		Wrong   int    `json:"wrong"`
	}
	ns, err := store.All[answered](ctx, s.DB, `SELECT topic, author, count(*) AS n, coalesce(sum(draft<>'' AND draft<>text),0) AS changed, sum(seen<>0) AS read, sum(seen=-1) AS wrong FROM message WHERE dir='out' AND topic<>0 AND (?=0 OR topic=?) AND at>=? GROUP BY topic, author`, id, id, store.Time(now().AddDate(0, 0, -90)))
	if err != nil {
		return nil, err
	}
	for _, n := range ns {
		if t := at[n.Topic]; t != nil {
			if n.Author == "agent" {
				t.ByAgent, t.Read, t.Wrong = t.ByAgent+n.N, n.Read, n.Wrong
			} else {
				t.ByUs, t.Changed = t.ByUs+n.N, t.Changed+n.Changed
			}
		}
	}
	sortBy(out, func(a, b TopicLife) bool {
		if a.Asked != b.Asked {
			return a.Asked > b.Asked
		}
		return a.Title < b.Title
	})
	return out, nil
}

// past is how the agent's answers to a topic went, the newest first.
func (s *Service) past(ctx context.Context, topic int64) ([]gate.Past, error) {
	type p struct {
		Text  string `json:"text"`
		Draft string `json:"draft"`
		Happy int    `json:"happy"`
		At    string `json:"at"`
		Told  bool   `json:"told"` // a colleague had to tell it something first
	}
	l, err := store.All[p](ctx, s.DB, `SELECT m.text, m.draft, r.happy, m.at,
		EXISTS (SELECT 1 FROM message n WHERE n.request=m.request AND n.dir='note' AND n.author='person' AND n.id<m.id AND NOT EXISTS (SELECT 1 FROM message o WHERE o.request=m.request AND o.dir='out' AND o.id>n.id AND o.id<m.id)) AS told
		FROM message m JOIN request r ON r.id=m.request WHERE m.topic=? AND m.dir='out' AND m.draft<>'' ORDER BY m.at DESC, m.id DESC LIMIT 40`, topic)
	var out []gate.Past
	for _, x := range l {
		out = append(out, gate.Past{Changed: x.Told || changed(x.Draft, x.Text), Unhappy: x.Happy < 0, At: store.Parse(x.At)})
	}
	return out, err
}

// turns: words that turn a sentence into its opposite.
var turns = regexp.MustCompile(`(?i)^\P{L}*(nicht|kein\pL*|nie|ohne|nur|erst|ja|nein|doch|not|no|never|without|only|yes|n't|cannot|can't|don't)\P{L}*$`)

// changed: more than a word or two differ, so the person knew better.
func changed(draft, sent string) bool {
	a, b := strings.Fields(strings.ToLower(draft)), strings.Fields(strings.ToLower(sent))
	n := map[string]int{}
	for _, w := range a {
		n[w]++
	}
	for _, w := range b {
		n[w]--
	}
	d := 0
	for w, k := range n {
		if k != 0 && (strings.ContainsAny(w, "0123456789") || turns.MatchString(w)) {
			return true // a number is never a matter of taste, and neither is a yes or a no
		}
		d += max(k, -k)
	}
	return d > 4
}
