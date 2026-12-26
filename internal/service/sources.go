package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// What a company tells its customers mostly stands somewhere already: a price list, the terms, a page
// of questions and answers. People hand it over, and topics come of it. What they confirmed before
// changes only with their yes.

// Source is something the agent read to learn from.
type Source struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name" jsonschema:"the document's name, or the website's address"`
	File   int64   `json:"file,omitempty" jsonschema:"the document itself"`
	Mime   string  `json:"mime,omitempty"`
	URL    string  `json:"url,omitempty"`
	Text   string  `json:"-" db:"text"`
	State  string  `json:"state" jsonschema:"reading, done, or failed when it could not be read to the end"`
	Fresh  []int64 `json:"fresh" db:"fresh,json" jsonschema:"topics written from it, by number"`
	Asks   []int64 `json:"asks" db:"asks,json" jsonschema:"topics a person had confirmed and it would change, each only with their yes"`
	Unread int     `json:"unread" jsonschema:"how many of the topics written from it nobody has confirmed yet"`
	Card   int64   `json:"card,omitempty" jsonschema:"the first of its changes that still waits for a yes"`
	ByName string  `json:"byName,omitempty" db:"by_name" jsonschema:"who gave it"`
	At     string  `json:"at"`
}

type Sources struct {
	Sources []Source `json:"sources" jsonschema:"the newest first"`
	Topics  int      `json:"topics" jsonschema:"how many topics there are in all"`
}

type sourceIn struct {
	Source int64 `json:"source" jsonschema:"its number"`
}

type documentIn struct {
	File int64  `json:"file,omitempty" jsonschema:"the number of the uploaded file; without file and text it is the one this person gave last"`
	Name string `json:"name,omitempty" jsonschema:"what the document is called, when it comes as text"`
	Text string `json:"text,omitempty" jsonschema:"the document's words, when there is no file"`
}

// One that is no longer waiting or being read and never got to its end has failed.
const sources = `SELECT id, name, file, coalesce((SELECT f.mime FROM kit_file f WHERE f.id=x_source.file),'') AS mime, url, text, fresh, asks, by_name, at,
	(SELECT count(*) FROM topic t, json_each(x_source.fresh) f WHERE t.id=f.value AND t.gone=0 AND t.released=0) AS unread,
	coalesce((SELECT min(p.id) FROM proposal p, json_each(x_source.asks) a WHERE p.kind='renew' AND p.ref='topic/'||a.value AND p.state='open'),0) AS card, CASE WHEN state='reading' AND NOT EXISTS (
	SELECT 1 FROM kit_job j WHERE j.kind IN ('learnFile','learnSite') AND j.key=CAST(x_source.id AS TEXT) AND j.state IN ('waiting','running')) THEN 'failed' ELSE state END AS state FROM x_source `

func (s *Service) source(ctx context.Context, id int64) (Source, error) {
	x, err := store.One[Source](ctx, s.DB, sources+`WHERE id=?`, id)
	if err != nil {
		return x, fault.Missing("Dieses Dokument", "This document").With(err)
	}
	return x, nil
}

func (s *Service) sourceOps() {
	op.Add(s.R, op.Op{Name: "listSources", Kind: op.Read, Rare: true, Title: words.T{De: "Gelesenes ansehen", En: "See what was read"},
		About: "The documents and websites topics were learned from, the newest first: how far reading is, and what came of each."},
		func(ctx context.Context, _ app.None) (Sources, error) {
			l, err := store.All[Source](ctx, s.DB, sources+`ORDER BY at DESC, id DESC LIMIT 30`)
			if err != nil {
				return Sources{}, err
			}
			n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM topic WHERE gone=0`)
			return Sources{l, n}, err
		})
	op.Add(s.R, op.Op{Name: "readDocument", Kind: op.Write, Rare: true, Does: words.T{De: "Dokument lesen", En: "Read a document"}, Title: words.T{De: "Dokument gelesen", En: "Read a document"},
		About: "Writes topics from a document the company has: a price list, its terms, questions and answers. Takes a minute or two. A person confirms each new topic, and what they confirmed before changes only with their yes."},
		s.readDocument, carries(s, func(in documentIn) []int64 { return some(in.File) }))
	op.Add(s.R, op.Op{Name: "forgetSource", Kind: op.Final, Rare: true, Does: words.T{De: "Dokument löschen", En: "Delete a document"}, Title: words.T{De: "Dokument gelöscht", En: "Deleted a document"},
		About: "Deletes a document that was read, for good. The topics written from it stay."},
		s.forgetSource,
		op.Card(func(ctx context.Context, in sourceIn) (string, string) {
			x, err := s.source(ctx, in.Source)
			if err != nil {
				return "", ""
			}
			return words.T{De: "„" + x.Name + "“ löschen", En: "Delete “" + x.Name + "”"}.Both(), ""
		}))
}

func (s *Service) readDocument(ctx context.Context, in documentIn) (Source, error) {
	if !s.AI.Ready() {
		return Source{}, ai.None()
	}
	me := who.From(ctx)
	x := Source{Name: strings.TrimSpace(in.Name), Text: strings.TrimSpace(in.Text), ByName: me.Name}
	if x.Text == "" {
		if in.File == 0 {
			in.File, _ = store.One[int64](ctx, s.DB, `SELECT id FROM kit_file WHERE by_sub=? AND at>? ORDER BY id DESC LIMIT 1`, me.Sub, store.Time(now().Add(-24*time.Hour)))
		}
		if in.File == 0 {
			return Source{}, fault.Bad("Welches Dokument soll ich lesen? | Hier ist noch keines angekommen. | Zieh es ins Fenster oder wähle es aus.", "Which document shall I read? | None has arrived here yet. | Drop it into the window or choose it.").Then("readDocument")
		}
		f, err := s.Files.Get(ctx, in.File)
		if err != nil {
			return Source{}, err
		}
		// Look at once whether it can be read, so nobody waits for nothing.
		if _, _, err := s.says(ctx, f); err != nil {
			return Source{}, err
		}
		x.File, x.Name = f.ID, cmp.Or(x.Name, f.Name)
	}
	x.Name = cmp.Or(first(x.Name, 120), words.T{De: "Dokument", En: "Document"}.In(me.Lang))
	store.Note(ctx, "", x.Name)
	return s.reads(ctx, x, "learnFile")
}

// reads notes what is being read and lines it up. The same website once more takes its old place.
func (s *Service) reads(ctx context.Context, x Source, job string) (Source, error) {
	id, _, err := s.DB.Exec(ctx, `INSERT INTO x_source (name,file,url,text,state,by_name,at) VALUES (?,?,?,?,'reading',?,?)`, x.Name, x.File, x.URL, x.Text, x.ByName, store.Now())
	if err != nil {
		return x, err
	}
	if x.URL != "" || x.File != 0 {
		if _, _, err := s.DB.Exec(ctx, `DELETE FROM x_source WHERE id<>? AND file=? AND url=?`, id, x.File, x.URL); err != nil {
			return x, err
		}
	}
	if err := s.Jobs.Add(ctx, job, itoa(id), sourceIn{id}, time.Time{}); err != nil {
		return x, err
	}
	s.DB.Tell("source")
	return s.source(ctx, id)
}

func (s *Service) forgetSource(ctx context.Context, in sourceIn) (Source, error) {
	x, err := s.source(ctx, in.Source)
	if err != nil {
		return x, err
	}
	if _, err := s.Jobs.Drop(ctx, "learnFile", itoa(x.ID)); err != nil {
		return x, err
	}
	if x.File != 0 {
		if err := s.Files.Forget(ctx, x.File); err != nil && fault.Of(err).Status != 404 {
			return x, err
		}
		if _, _, err := s.DB.Exec(ctx, `UPDATE lesson SET file=0 WHERE file=?`, x.File); err != nil {
			return x, err
		}
	}
	_, _, err = s.DB.Exec(ctx, `DELETE FROM x_source WHERE id=?`, x.ID)
	s.DB.Tell("source", "lesson")
	return x, err
}

const (
	asItIs = 5 << 20 // a picture or PDF up to this size goes to the model as it is
	onceAt = 60_000  // how much text it reads at once
)

// says is what stands in a document: its words, or the file itself where only a look at it tells.
func (s *Service) says(ctx context.Context, f files.File) (string, []ai.File, error) {
	_, data, err := s.Files.Read(ctx, f.ID)
	if err != nil {
		return "", nil, err
	}
	switch {
	case f.Mime == "application/pdf":
		if _, err := s.Files.Sizes(ctx, f); err != nil {
			return "", nil, err
		}
		if f.Size < asItIs {
			break
		}
		p, err := scan.Read(ctx, data, false)
		if errors.Is(err, scan.ErrHeavy) {
			return "", nil, fault.New(413, "too-heavy", "Diese Datei ist zu groß, um sie hier zu lesen. | Sie braucht mehr Zeit oder Speicher, als da ist. | Gib mir nur die Seiten, auf die es ankommt, oder den Text daraus.",
				"This file is too big to read here. | It takes more time or memory than there is. | Give me only the pages that matter, or their text.").With(err)
		}
		if err != nil || p.Scanned() {
			return "", nil, tooMuch().With(err)
		}
		return p.Text, nil, nil
	case strings.HasPrefix(f.Mime, "image/") && !strings.Contains(f.Mime, "svg"):
		if f.Size >= asItIs {
			return "", nil, tooMuch()
		}
	default:
		text, err := files.Words(f.Name, data, 4*onceAt)
		return text, nil, err
	}
	return "", []ai.File{{ID: f.ID, Name: f.Name, Mime: f.Mime, Data: data}}, nil
}

func tooMuch() *fault.Fault {
	return fault.New(413, "too-many-pictures", "In dieser Datei sind zu große Bilder. | Bilder und eingescannte Seiten lese ich bis 5 MB. | Gib mir nur die Seiten, auf die es ankommt, oder eine kleinere Fassung.",
		"The pictures in this file are too big. | I read pictures and scanned pages up to 5 MB. | Give me only the pages that matter, or a smaller version.")
}

// learnFile reads what someone handed over.
func (s *Service) learnFile(ctx context.Context, in sourceIn) error {
	x, err := s.source(ctx, in.Source)
	if err != nil {
		return nil // deleted meanwhile
	}
	if !s.AI.Ready() {
		return ai.None()
	}
	text, fs := x.Text, []ai.File(nil)
	if x.File != 0 {
		f, err := s.Files.Get(ctx, x.File)
		if err != nil {
			return nil
		}
		if text, fs, err = s.says(ctx, f); err != nil {
			return err
		}
	}
	if len(fs) > 0 {
		return s.took(ctx, x, "document", []string{fmt.Sprintf("The document %q is attached.", x.Name)}, fs)
	}
	var parts []string
	for _, p := range parted(text, onceAt) {
		parts = append(parts, fmt.Sprintf("<document %q>\n%s\n</document>", x.Name, p))
	}
	return s.took(ctx, x, "document", parts, nil)
}

// took learns from a source part by part, and keeps what came of it.
func (s *Service) took(ctx context.Context, x Source, origin string, parts []string, fs []ai.File) error {
	fresh, asks := []int64{}, []int64{}
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		g, err := s.gather(ctx, origin, &x, p, fs)
		if err != nil {
			return err
		}
		fresh, asks = append(fresh, g.fresh...), append(asks, g.asks...)
	}
	slices.Sort(fresh)
	slices.Sort(asks)
	f, _ := json.Marshal(slices.Compact(fresh))
	a, _ := json.Marshal(slices.Compact(asks))
	_, _, err := s.DB.Exec(ctx, `UPDATE x_source SET state='done', fresh=?, asks=? WHERE id=?`, string(f), string(a), x.ID)
	s.DB.Tell("source")
	return err
}

// parted cuts a long text between two paragraphs, or at least between two lines.
func parted(text string, most int) []string {
	var out []string
	for text = strings.TrimSpace(text); len(text) > most; {
		at := most
		for _, sep := range []string{"\n\n", "\n", " "} {
			if i := strings.LastIndex(text[:most], sep); i > most/2 {
				at = i
				break
			}
		}
		for !utf8.RuneStart(text[at]) {
			at--
		}
		out, text = append(out, text[:at]), strings.TrimSpace(text[at:])
	}
	return append(out, text)
}

// suggest lays a change of a confirmed topic before a person, with what is new in it.
func (s *Service) suggest(ctx context.Context, x Source, t Topic, c TopicChange, news string) error {
	return s.askToChange(ctx, t, c, desk.Proposal{Kind: "renew",
		Why: words.T{De: "Das ist neu in „" + x.Name + "“: ", En: "This is new in “" + x.Name + "”: "}.Both() + strings.TrimSpace(news)})
}

// askToChange lays a change of a confirmed topic before a person. One topic, one thing to decide: what was
// suggested before and nobody has looked at yet goes into it.
func (s *Service) askToChange(ctx context.Context, t Topic, c TopicChange, p desk.Proposal) error {
	soon, err := s.suggested(ctx)
	if err != nil {
		return err
	}
	if was, ok := soon[t.ID]; ok {
		if c.Tell == nil {
			c.Tell = was.Tell
		}
		if c.How == nil {
			c.How = was.How
		}
		for _, n := range slices.Backward(was.Learned) {
			if !slices.Contains(c.Learned, n) {
				c.Learned = slices.Insert(c.Learned, 0, n)
			}
		}
		if !strings.Contains(was.why, p.Why) {
			p.Why = strings.TrimSpace(was.why + "\n" + p.Why)
		}
	}
	if c.Tell != nil { // the same price stands in other topics, too: one yes for all of them
		l, err := s.stillTold(ctx, t.ID, proof.Swapped(t.Tell, *c.Tell))
		if err != nil {
			return err
		}
		for _, x := range l {
			if x.Same && !slices.Contains(c.Also, x.Topic) {
				c.Also = append(c.Also, x.Topic)
			}
		}
	}
	if p.Input, err = json.Marshal(c); err != nil {
		return err
	}
	p.Title = keeps(t, c).Both()
	p.Op, p.Ref, p.Rank = "changeTopic", topicRef(t.ID), 5
	if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE ref=? AND op=? AND state='later'`, store.Now(), p.Ref, p.Op); err != nil {
		return err
	}
	_, err = s.Desk.Propose(ctx, p)
	return err
}

type suggestion struct {
	TopicChange
	why string
}

// on is a topic as it would be with this.
func (c suggestion) on(t Topic) Topic {
	if c.Tell != nil {
		t.Tell = *c.Tell
	}
	if c.How != nil {
		t.How = *c.How
	}
	return t
}

// suggested are the changes of topics that wait for a yes: what comes on top builds on them.
func (s *Service) suggested(ctx context.Context) (map[int64]suggestion, error) {
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE op='changeTopic' AND state IN ('open','timed','later') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	out := map[int64]suggestion{}
	for _, p := range l {
		c := suggestion{why: p.Why}
		if err := json.Unmarshal(p.Input, &c.TopicChange); err != nil {
			return nil, errors.Join(errors.New("a suggestion that cannot be read"), err)
		}
		out[c.Topic] = c
	}
	return out, nil
}

// spoken are those of them that a colleague said, to the agent or to a customer: they hold, only not for everyone yet (S-121).
func (s *Service) spoken(ctx context.Context) (map[int64]suggestion, error) {
	l, err := s.suggested(ctx)
	maps.DeleteFunc(l, func(_ int64, c suggestion) bool {
		return c.Tell == nil || !slices.ContainsFunc(c.Learned, func(n News) bool { return n.Request != 0 && n.By != "" })
	})
	return l, err
}

// said is a topic with what a colleague said about it, for a draft that somebody reads.
func (c suggestion) said(t Topic) Topic {
	if c.Tell != nil {
		t.Tell, t.Released = *c.Tell, false
	}
	return t
}

// clear takes everything about a thing off the desk but the cards of one operation that a new one replaces.
func (s *Service) clear(ctx context.Context, ref, but string) error {
	_, _, err := s.DB.Exec(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE ref=? AND (state='later' OR state IN ('open','timed','failed') AND op<>?)`, store.Now(), ref, but)
	return err
}
