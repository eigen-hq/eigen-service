package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What goes along with answers (S-42): the return form, the manual, a size chart. A person gives it to a
// topic once; from then on the agent sends it to whoever needs it, and the page hands it out. By itself
// it attaches nothing else.

const (
	alongMost = 5        // files of one topic
	alongSize = 10 << 20 // all of them together: a mail has to carry them
)

// AlongIn is one file more that goes with a topic.
type AlongIn struct {
	Topic int64 `json:"topic" also:"title"`
	File  int64 `json:"file" jsonschema:"its number"`
}

func (s *Service) alongOps() {
	op.Add(s.R, op.Op{Name: "sendAlong", Kind: op.Write, Rare: true, Does: words.T{De: "Immer mitschicken", En: "Always send along"}, Title: words.T{De: "Geht ab jetzt mit", En: "Goes along from now on"},
		About: "Sends one more file along with the answers on a topic from now on, wherever a customer needs it: a form, a manual, a size chart. It reaches everyone who asks, so nothing that belongs to one customer. To take one away, give changeTopic the files that stay."},
		func(ctx context.Context, in AlongIn) (Topic, error) {
			t, err := s.topic(ctx, in.Topic)
			if err != nil {
				return t, err
			}
			return s.changeTopic(ctx, TopicChange{Topic: t.ID, Files: new(union(t.FileIDs, []int64{in.File}))})
		}, carries(s, func(in AlongIn) []int64 { return some(in.File) }))
}

// filled is a topic with the files that go along with its answers.
func (s *Service) filled(ctx context.Context, t Topic) Topic {
	for _, id := range t.FileIDs {
		if f, err := s.Files.Get(ctx, id); err == nil {
			t.Files = append(t.Files, f)
		}
	}
	t.Turns = s.turning(t)
	return t
}

// carried are the files that answers on a topic may carry from now on.
func (s *Service) carried(ctx context.Context, ids []int64) ([]int64, error) {
	out, size := []int64{}, int64(0)
	for _, id := range ids {
		if slices.Contains(out, id) {
			continue
		}
		f, err := s.Files.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(takes, func(k string) bool { return strings.HasPrefix(f.Mime, k) }) {
			return nil, fault.New(415, "not-this-kind", "„"+f.Name+"“ kann ich Kunden nicht schicken. | Viele Postfächer nehmen diese Art Datei nicht an. | Als PDF oder Bild geht es.",
				"I cannot send “"+f.Name+"” to customers. | Many mailboxes refuse this kind of file. | As a PDF or a picture it works.")
		}
		// What one customer sent, what was put together for one, or what only one ever got from us, is not for all
		// the others.
		n, err := store.One[int](ctx, s.DB, `SELECT EXISTS (SELECT 1 FROM x_upload WHERE file=?1) OR EXISTS (SELECT 1 FROM kit_file WHERE id=?1 AND copy_of<>'') OR EXISTS (SELECT 1 FROM message m JOIN request r ON r.id=m.request, json_each(m.files) f WHERE f.value=?1 AND (m.dir='in' OR r.kinds LIKE '%"privacy"%'))
			OR EXISTS (SELECT 1 FROM message m, json_each(m.files) f WHERE f.value=?1) AND (SELECT count(DISTINCT r.customer) FROM message m JOIN request r ON r.id=m.request, json_each(m.files) x JOIN kit_file f ON f.id=x.value WHERE f.sha256=?2)=1`, id, f.SHA256)
		if err != nil {
			return nil, err
		}
		if n != 0 {
			return nil, fault.New(409, "one-customers-file", "„"+f.Name+"“ gehört zu einem einzelnen Kunden. | Mit dem Thema bekämen es alle, die danach fragen. | Ist es wirklich für alle, dann lade es von deinem Computer hoch.",
				"“"+f.Name+"” belongs to one customer. | With the topic everyone who asks would get it. | If it really is for everyone, upload it from your computer.")
		}
		out, size = append(out, id), size+f.Size
	}
	if len(out) > alongMost || size > alongSize {
		return nil, fault.New(413, "too-much-along", "Das ist zu viel für eine Mail. | Bis zu 5 Dateien mit zusammen 10 MB gehen zu einem Thema. | Lass weg, was selten jemand braucht, oder nimm kleinere Dateien.",
			"This is too much for one mail. | Up to 5 files of 10 MB together go with a topic. | Leave out what few people need, or take smaller files.")
	}
	return out, nil
}

// strays are the files of an answer that none of these topics hands out as a person confirmed it: the topic of
// the request (its), or another one that customers get answers from without anyone reading them.
func strays(ids []int64, ts []Topic, its int64) []int64 {
	var out []int64
	for _, id := range ids {
		if !slices.ContainsFunc(ts, func(t Topic) bool {
			return t.Released && (t.ID == its || t.Alone || t.Shown) && slices.Contains(t.FileIDs, id)
		}) {
			out = append(out, id)
		}
	}
	return out
}

// attachable: the agent sends along only what one of its topics has. It hears so, and leaves the rest out.
func (s *Service) attachable(ctx context.Context, r Request, topics, ids []int64) error {
	for _, id := range ids {
		ok := false
		for _, n := range append([]int64{r.Topic}, topics...) {
			if t, err := s.topic(ctx, n); err == nil && slices.Contains(t.FileIDs, id) {
				ok = true
			}
		}
		if !ok {
			return fault.New(409, "no-such-file", fmt.Sprintf("Die Datei %d hat keines der genannten Themen. | | Lass sie weg, oder nenn das Thema, zu dem sie gehört.", id),
				fmt.Sprintf("None of the topics named has the file %d. | | Leave it out, or name the topic it belongs to.", id))
		}
	}
	return nil
}

// goesAlong is what the agent reads about a topic's files.
func goesAlong(t Topic) string {
	if len(t.Files) == 0 {
		return ""
	}
	var l []string
	for _, f := range t.Files {
		l = append(l, fmt.Sprintf("%d: %s", f.ID, f.Name))
	}
	return "Files that can go along, by number: " + strings.Join(l, "; ") + "\n"
}

// offerAlong asks whether a file goes with a topic from now on, once people attached it by hand for the
// second time, for someone else.
func (s *Service) offerAlong(ctx context.Context, in sendJob) error {
	m, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE id=?`, in.Message)
	if err != nil || m.Author != "person" {
		return nil // taken back
	}
	if m.State == "leaving" {
		return onItsWay()
	}
	t, err := s.topic(ctx, m.Topic)
	if err != nil {
		return nil
	}
	has := map[string]bool{}
	for _, f := range t.Files {
		has[f.SHA256] = true
	}
	for _, id := range m.FileIDs {
		f, err := s.Files.Get(ctx, id)
		if err != nil || has[f.SHA256] {
			continue
		}
		n, err := store.One[int](ctx, s.DB, `SELECT count(DISTINCT r.customer) FROM message m JOIN request r ON r.id=m.request, json_each(m.files) x JOIN kit_file f ON f.id=x.value WHERE m.dir='out' AND m.author='person' AND m.topic=? AND f.sha256=? AND m.at>=?`, t.ID, f.SHA256, store.Time(now().AddDate(0, 0, -90)))
		if err != nil || n < 2 {
			return err
		}
		if _, err := s.carried(ctx, append(slices.Clone(t.FileIDs), id)); err != nil {
			continue // not for everyone, or no room for it
		}
		raw, err := json.Marshal(AlongIn{Topic: t.ID, File: id})
		if err != nil {
			return err
		}
		// Asked once is enough, whatever they said. Attached again it has another number, and is the same file.
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM proposal p JOIN kit_file f ON f.id=json_extract(p.input,'$.file') WHERE p.ref=? AND p.kind='along' AND f.sha256=?`, topicRef(t.ID), f.SHA256); err != nil {
			return err
		} else if n > 0 {
			continue
		}
		return s.act(ctx, "sendAlong", words.T{De: "Vorgeschlagen, etwas immer mitzuschicken", En: "Suggested to always send something along"}, func(ctx context.Context) error {
			_, err := s.Desk.Propose(ctx, desk.Proposal{Op: "sendAlong", Input: raw, Kind: "along", Ref: topicRef(t.ID), Rank: 10,
				Title:   words.T{De: "Soll „" + f.Name + "“ immer mitgehen?", En: "Shall “" + f.Name + "” always go along?"}.Both(),
				Why:     words.T{De: "Ihr habt es bei „" + t.Title + "“ jetzt zum zweiten Mal angehängt. Ich kann es von selbst mitschicken, wenn jemand es braucht.", En: "You attached it a second time now on “" + t.Title + "”. I can send it along by myself when someone needs it."}.Both(),
				Without: words.T{De: "Ihr hängt es weiter von Hand an.", En: "You go on attaching it by hand."}.Both()})
			return err
		})
	}
	return nil
}

// giveAlong hands a topic's file to a visitor of the page, as long as the topic stands there.
func (s *Service) giveAlong(w http.ResponseWriter, r *http.Request) {
	ctx := who.With(r.Context(), who.Person{Via: who.Rule, Lang: words.Pick(r.Header.Get("Accept-Language"))})
	r = r.WithContext(ctx)
	topic, _ := strconv.ParseInt(r.PathValue("topic"), 10, 64)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	h, err := s.house(ctx)
	if err == nil {
		var n int
		n, err = store.One[int](ctx, s.DB, `SELECT count(*) FROM topic t, json_each(t.files) f WHERE t.id=? AND f.value=? AND `+showable, topic, id)
		if err == nil && (n == 0 || !h.Page) {
			err = fault.Missing("Diese Datei", "This file")
		}
	}
	if err == nil {
		err = s.Files.Serve(w, r, id)
	}
	if err != nil {
		s.Fail(w, r, err)
	}
}

// links are the files of a topic on the page, with where they lie.
func (s *Service) links(ctx context.Context, x Shown) []SpokenFile {
	var out []SpokenFile
	for _, id := range x.FileIDs {
		if f, err := s.Files.Get(ctx, id); err == nil {
			out = append(out, SpokenFile{ID: f.ID, Name: f.Name, Mime: f.Mime, URL: fmt.Sprintf("%s/ask/api/topic/%d/file/%d", s.Config.URL, x.Topic, f.ID)})
		}
	}
	return out
}

// carries names what goes along with an answer, for whoever reads it over.
func (s *Service) carries(ctx context.Context, a Answer) string {
	var l []string
	for _, id := range a.Files {
		if f, err := s.Files.Get(ctx, id); err == nil {
			l = append(l, f.Name)
		}
	}
	if len(l) == 0 {
		return ""
	}
	return "Attached to it: " + strings.Join(l, ", ") + ".\n\n"
}

// union is all of a, and what b has beside it.
func union(a, b []int64) []int64 {
	out := slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
