package service

import (
	"context"
	"errors"
	"maps"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Who hears nothing for a day writes again, or calls. Two answers to one matter contradict one another
// sooner or later, so both become one: one conversation, one answer, and either number leads there.

type joinIn struct {
	Request int64 `json:"request" jsonschema:"one of the two"`
	With    int64 `json:"with" jsonschema:"the other one, of the same customer"`
}

func (s *Service) joinOps() {
	op.Add(s.R, op.Op{Name: "joinRequests", Kind: op.Write, Counter: "partRequests", Does: words.T{De: "Anfragen zusammenlegen", En: "Join requests"}, Title: words.T{De: "Anfragen zusammengelegt", En: "Joined requests"},
		About: "Puts two requests of the same customer together when they are about the same matter: they wrote twice, or called after their mail. One conversation and one answer stay, and the agent writes it anew from both. What was prepared for either goes. Both numbers lead there from then on."},
		func(ctx context.Context, in joinIn) (Request, error) {
			a, err := s.request(ctx, in.Request)
			if err != nil {
				return a, err
			}
			b, err := s.request(ctx, in.With)
			if err != nil || a.ID == b.ID {
				return b, err
			}
			if a.Customer != b.Customer {
				return a, fault.New(409, "two-customers", "Diese Anfragen kommen von zwei verschiedenen Kunden. | Zusammengelegt würde einer lesen, was der andere schreibt. | Ist es derselbe Mensch mit zwei Adressen? Dann trag bei ihm zuerst die richtige ein.",
					"These requests are from two different customers. | Joined, one would read what the other writes. | Is it one person with two addresses? Then put in the right one there first.").Then("changeAddress")
			}
			if err := s.settled(ctx, a.ID, b.ID); err != nil {
				return a, err
			}
			// The older one stays. What came on the page goes into what did not: nobody has proved there whose
			// address it is.
			if (a.Channel == ByPage) != (b.Channel == ByPage) && a.Channel == ByPage || (a.Channel == ByPage) == (b.Channel == ByPage) && a.ID > b.ID {
				a, b = b, a
			}
			note(ctx, a)
			if err := s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return s.join(ctx, b, a) }); err != nil {
				return a, err
			}
			return s.request(ctx, a.ID)
		})
	op.Add(s.R, op.Op{Name: "partRequests", Kind: op.Write, Rare: true, Does: words.T{De: "Anfragen wieder trennen", En: "Part requests again"}, Title: words.T{De: "Anfragen wieder getrennt", En: "Parted requests again"},
		About: "Takes a request out of the one it was joined to, by a person or by the agent, because they are two matters after all. Each has its own conversation again, and the agent writes to each what is still open."},
		func(ctx context.Context, in struct {
			Request int64 `json:"request" jsonschema:"the number of the one that comes out, see came of its messages"`
		}) (Request, error) {
			r, err := s.itself(ctx, in.Request)
			if err != nil || r.Joined == 0 {
				return r, err
			}
			from, err := s.itself(ctx, r.Joined)
			if err != nil {
				return r, err
			}
			if err := s.settled(ctx, from.ID); err != nil {
				return r, err
			}
			note(ctx, r)
			err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := s.keepOpen(ctx, from); err != nil {
					return err
				}
				// What left while they were one went to both. Nobody gets it twice without someone looking.
				if t, err := store.One[string](ctx, s.DB, `SELECT text FROM message WHERE request=? AND dir='out' AND state='sent' AND at>? ORDER BY id DESC LIMIT 1`, from.ID, r.DoneAt); err == nil {
					if err := s.stillOpen(ctx, r.ID, words.T{De: "Schon hinaus, als beide zusammen waren: „", En: "Already left while both were one: “"}.In(s.Lang())+first(t, 600)+words.T{De: "“", En: "”"}.In(s.Lang())); err != nil {
						return err
					}
				}
				if _, _, err := s.DB.Exec(ctx, `UPDATE message SET request=?1, came=0 WHERE request=?2 AND came=?1`, r.ID, from.ID); err != nil {
					return err
				}
				if err := s.DB.Update(ctx, "request", r.ID, store.Set{"joined": 0}); err != nil {
					return err
				}
				if err := s.resume(ctx, r); err != nil || from.State == Done {
					return err
				}
				return s.resume(ctx, from)
			})
			if err != nil {
				return r, err
			}
			return s.itself(ctx, r.ID)
		})
}

// undone marks a note of what a person was to do or to answer about a request when its cards went.
const undone = "undone"

// keepOpen writes down what lies with a person about r before its cards go: joining and parting settle nothing.
func (s *Service) keepOpen(ctx context.Context, r Request) error {
	open, err := store.All[string](ctx, s.DB, `SELECT title FROM proposal WHERE ref=? AND op='tellAgent' AND state IN ('open','later','failed') ORDER BY id`, ref(r.ID))
	for _, t := range open {
		if err == nil {
			err = s.stillOpen(ctx, r.ID, words.T{De: "Noch offen: ", En: "Still open: "}.In(s.Lang())+words.Read(t, s.Lang()))
		}
	}
	return err
}

func (s *Service) stillOpen(ctx context.Context, request int64, what string) error {
	_, err := s.DB.Insert(ctx, "message", store.Set{"request": request, "dir": "note", "author": "agent", "via": undone, "text": what, "at": store.Now()})
	return err
}

// settled: no answer is on its way out of these.
func (s *Service) settled(ctx context.Context, ids ...int64) error {
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request IN (`+numbers(ids)+`) AND state='leaving' AND dir<>'between'`)
	if err == nil && n > 0 {
		return oneLeaves()
	}
	return err
}

// resume has a request go on from what stands in it: whoever wrote last is answered.
func (s *Service) resume(ctx context.Context, r Request) error {
	ms, err := s.messages(ctx, r.ID)
	if err != nil {
		return err
	}
	set := store.Set{"state": Waiting, "why": "", "done_at": "", "waits_since": "", "read_to": 0}
	asks, wrote, open := "", "", false
	for _, m := range ms {
		if m.Dir == "in" {
			wrote = m.At
		}
		switch {
		case m.Dir == "out" && m.State != "failed", m.Dir == rang && m.Via == reached:
			set["waits_since"], open = "", false
		case m.Via == undone:
			open = true
		case m.Dir == "in" && set["waits_since"] == "":
			set["waits_since"] = m.At
		case m.Dir == asked && m.State != "failed":
			asks = orElse(m.Who.Name, m.Who.Address)
		case m.Dir == told:
			asks = ""
		}
	}
	if open && set["waits_since"] == "" {
		set["waits_since"] = wrote
	}
	set["asks"] = asks
	if asks != "" && !lawful(r) {
		maps.Copy(set, s.askedUntil(asks, 0))
	}
	if set["waits_since"] != "" && asks == "" {
		set["state"] = Working
	}
	if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
		return err
	}
	if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
		return err
	}
	if err := s.reindex(ctx, r.ID); err != nil || set["state"] != Working {
		return err
	}
	return s.look(ctx, r.ID)
}

// join puts one request into another: what was said moves there, and it takes over what is stricter.
func (s *Service) join(ctx context.Context, r, into Request) error {
	if err := errors.Join(s.keepOpen(ctx, into), s.keepOpen(ctx, r)); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE message SET request=?1, came=CASE WHEN came=0 THEN ?2 ELSE came END WHERE request=?2`,
		`UPDATE request SET joined=?1 WHERE joined=?2`,
		`UPDATE lesson SET request=?1 WHERE request=?2`,
	} {
		if _, _, err := s.DB.Exec(ctx, q, into.ID, r.ID); err != nil {
			return err
		}
	}
	// Read anew: whoever joins them may have changed it just now.
	var err error
	if r, err = s.itself(ctx, r.ID); err != nil {
		return err
	}
	if err := s.DB.Update(ctx, "request", r.ID, store.Set{"joined": into.ID, "maybe": 0, "state": Aside, "no_by": "", "waits_since": "", "done_at": store.Now(),
		"why": words.T{De: "Gehört zu #" + itoa(into.ID), En: "Belongs to #" + itoa(into.ID)}.Both()}); err != nil {
		return err
	}
	earlier := func(a, b string) string {
		if a == "" || b != "" && b < a {
			return b
		}
		return a
	}
	set := store.Set{"maybe": 0, "last_at": max(into.LastAt, r.LastAt), "waits_since": earlier(into.WaitsSince, r.WaitsSince), "answered_at": earlier(into.AnsweredAt, r.AnsweredAt), "kinds": kindsOf(into.Kinds, r.Kinds), "person": into.Person || r.Person, "asks": orElse(into.Asks, r.Asks)}
	if r.Urgent > into.Urgent {
		set["urgent"], set["urgent_why"] = r.Urgent, r.UrgentWhy
	}
	if r.DueAt != "" && earlier(into.DueAt, r.DueAt) == r.DueAt {
		set["due_at"], set["due_why"] = r.DueAt, r.DueWhy
	}
	if into.Owner == "" {
		set["owner"] = r.Owner
	}
	if into.Topic == 0 && r.Topic != 0 {
		set["topic"] = r.Topic
	}
	if into.Box == 0 && r.Box != 0 {
		set["box"] = r.Box
	}
	if r.Channel == ByMail {
		set["channel"] = ByMail
	}
	open := func(x State) bool { return x == Working || x == You }
	switch {
	case open(into.State) || open(r.State):
		set["state"], set["read_to"], set["why"], set["done_at"] = Working, 0, "", ""
	case into.State == Waiting || r.State == Waiting:
		set["state"], set["why"], set["done_at"] = Waiting, "", ""
	}
	if err := s.DB.Update(ctx, "request", into.ID, set); err != nil {
		return err
	}
	for _, x := range []Request{into, r} {
		if err := s.Desk.Drop(ctx, ref(x.ID), ""); err != nil {
			return err
		}
	}
	if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
		return err
	}
	if err := s.reindex(ctx, into.ID); err != nil || set["state"] != Working {
		return err
	}
	return s.look(ctx, into.ID)
}

// itself is a request under its own number, also where it was joined to another. Only what somebody holds
// a link to needs it: to them, the other one is not theirs.
func (s *Service) itself(ctx context.Context, id int64) (Request, error) {
	l, err := s.list(ctx, `WHERE r.id=?`, id)
	if err != nil || len(l) == 0 {
		return Request{}, fault.Missing("Diese Anfrage", "This request").With(err)
	}
	return l[0], nil
}

// parted is where what stands on a page ends, because the request was joined with another: from then on we
// answer by mail alone. Nobody has proved on the page that both are theirs. Empty: it goes on there.
func (s *Service) parted(ctx context.Context, r Request) (string, error) {
	if r.Joined != 0 {
		return r.DoneAt, nil
	}
	return store.One[string](ctx, s.DB, `SELECT coalesce(min(done_at),'') FROM request WHERE joined=?`, r.ID)
}
