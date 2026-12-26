package service

import (
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// Not every conversation begins with a customer: their bike is ready, a day has to move. A colleague says
// so in a sentence, the agent writes the mail, and it leaves only with a yes.

// BeginIn is what someone wants a customer to hear.
type BeginIn struct {
	Customer Whom    `json:"customer,omitempty" named:"-" jsonschema:"their number, name or mail address; also somebody only the CRM or the ERP knows"`
	Name     string  `json:"name,omitempty"`
	Email    string  `json:"email,omitempty" jsonschema:"needed for someone nobody here knows yet"`
	Same     bool    `json:"same,omitempty" jsonschema:"a colleague said that it is this customer, although the address or the name is another"`
	Say      string  `json:"say" jsonschema:"what they should hear, in plain words, with every fact that belongs in it"`
	Files    []int64 `json:"files,omitempty" jsonschema:"files to send along, by number"`
}

// Begun is the request a message we write first stands in.
type Begun struct {
	Request
	Says string `json:"says" jsonschema:"where it stands now"`
}

func (s *Service) beginOps() {
	op.Add(s.R, op.Op{Name: "writeFirst", Kind: op.Write, Said: []string{"name", "email"}, Retold: []string{"say"}, Does: words.T{De: "Eine Nachricht beginnen", En: "Begin a message"}, Title: words.T{De: "Nachricht begonnen", En: "Began a message"},
		About: "Writes to someone who did not ask: a repair is ready, an appointment has to move, a supplier is late. The agent writes the mail from what you say, in about a minute, and lays it ready; it leaves once a person has read it and said yes. When a request of theirs about it is open, use tellAgent with that. Not for advertising."},
		s.writeFirst, carries(s, func(in BeginIn) []int64 { return in.Files }))
	op.Add(s.R, op.Op{Name: "recognizeCustomer", Kind: op.Read, Title: words.T{De: "Kunden erkennen", En: "Recognize a customer"},
		About: "Says whether somebody is a customer we know, by the name, the number and the mail address they gave. This is the rule every request is put down by: them is certain, likely is taken and said so, perhaps is somebody of that name with another number or address, which only a person can tell."},
		s.recognize)
	op.Add(s.R, op.Op{Name: "findCustomers", Kind: op.Read, Title: words.T{De: "Kunden suchen", En: "Look for customers"},
		About: "Finds customers by name, mail address, phone number or company, with what is still open with them. When nobody is called that, it names who is called nearly that (near): ask which one is meant."},
		s.findCustomers)
}

// Known is a customer as one looks for them.
type Known struct {
	Customer
	Open     int64  `json:"open,omitempty" jsonschema:"their newest request that is not closed; what belongs to it is said there, with tellAgent"`
	OpenGist string `json:"openGist,omitempty" db:"open_gist"`
}

const knownAs = `SELECT c.*, coalesce(r.id,0) AS open, coalesce(r.gist,'') AS open_gist FROM customer c
		LEFT JOIN request r ON r.id=(SELECT max(id) FROM request WHERE customer=c.id AND state IN ('working','you','waiting'))`

// Customers are those found.
type Customers struct {
	Customers []Known `json:"customers"`
	Near      []Close `json:"near,omitempty" jsonschema:"nobody fits, but these are called nearly so: ask whether one of them is meant"`
}

func (s *Service) findCustomers(ctx context.Context, in struct {
	Text  string `json:"text" also:"q" jsonschema:"part of a name, a mail address, a phone number or a company"`
	Limit int    `json:"limit,omitempty"`
}) (out Customers, err error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.TrimSpace(in.Text)) + "%"
	if in.Limit <= 0 {
		in.Limit = 20
	}
	out.Customers, err = store.All[Known](ctx, s.DB, knownAs+`
		WHERE c.name LIKE ?1 ESCAPE '\' OR c.email LIKE ?1 ESCAPE '\' OR c.company LIKE ?1 ESCAPE '\' OR c.phone LIKE ?1 ESCAPE '\'
		ORDER BY (SELECT max(last_at) FROM request WHERE customer=c.id) DESC LIMIT ?2`, like, min(in.Limit, 200))
	if err == nil && len(out.Customers) == 0 {
		out.Near, err = s.near(ctx, in.Text)
	}
	return out, err
}

func (s *Service) writeFirst(ctx context.Context, in BeginIn) (Begun, error) {
	if in.Say = strings.TrimSpace(in.Say); in.Say == "" {
		return Begun{}, fault.Bad("Was soll ich schreiben? | | Ein Satz genügt, zum Beispiel: Das Rad ist fertig, abholen geht bis 18 Uhr.", "What shall I write? | | One sentence is enough, such as: The bike is ready, to be picked up until 6 pm.")
	}
	p, err := s.somebodyNamed(ctx, in.Customer)
	if err != nil && in.Email == "" {
		return Begun{}, err
	}
	meant, line := p, p.Phone
	called := in.Customer.gives(p, &line, &in.Email)
	p, says, err := s.whose(ctx, claim{name: orElse(strings.TrimSpace(in.Name), called), mail: letter.Address(in.Email).Address}, p, in.Same)
	if err != nil {
		return Begun{}, err
	}
	if meant != (Customer{}) && p != meant {
		in.Name = orElse(in.Name, orElse(called, meant.Name))
	}
	var r Request
	err = s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		var err error
		if p.ID == 0 {
			in.Name, in.Email = orElse(strings.TrimSpace(in.Name), p.Name), orElse(in.Email, p.Email)
			a := letter.Address(in.Email).Address
			if a == "" && strings.TrimSpace(in.Email) != "" {
				return badAddress()
			}
			if a == "" {
				return noAddress()
			}
			p, err = s.person(ctx, came{who: mail.Who{Name: in.Name, Address: a}, phone: p.Phone, company: p.Company})
		}
		if err != nil {
			return err
		}
		if p.Email == "" {
			return noAddress()
		}
		if _, err := s.boxFor(ctx, Request{}); err != nil {
			return err // before someone waits for a mail that cannot leave
		}
		at := store.Now()
		id, err := s.DB.Insert(ctx, "request", store.Set{"customer": p.ID, "channel": ByUs, "gist": first(in.Say, 140), "state": Working, "token": secret(), "lang": orElse(p.Lang, s.Lang()), "at": at, "last_at": at})
		if err != nil {
			return err
		}
		me, via := who.From(ctx), ""
		if me.Via != who.Page {
			via = relayed
		}
		if _, err := s.DB.Insert(ctx, "message", store.Set{"request": id, "dir": "note", "author": "person", "by_sub": me.Sub, "by_name": me.Name, "via": via, "text": in.Say, "files": orNone(in.Files), "at": at}); err != nil {
			return err
		}
		if err := s.reindex(ctx, id); err != nil {
			return err
		}
		if r, err = s.request(ctx, id); err != nil {
			return err
		}
		note(ctx, r)
		return s.look(ctx, id)
	})
	lang := who.From(ctx).Lang
	return Begun{r, strings.TrimSpace(says.In(lang) + " " + words.T{De: "Ich schreibe gerade die Mail. Noch ist nichts verschickt: Sie liegt gleich in der Anfrage bereit und geht erst mit einem Ja raus.",
		En: "I am writing the mail. Nothing has been sent yet: in a moment it lies ready in the request, and it leaves only with a yes."}.In(lang))}, err
}

func noAddress() *fault.Fault {
	return fault.Bad("Wohin soll ich schreiben? | Eine Mailadresse fehlt noch. | Trag sie ein, zum Beispiel lena@beispiel.de.", "Where shall I write to? | There is no mail address yet. | Put it in, such as lena@example.com.")
}

// begins: we write first, and they have not answered yet.
func begins(r Request, ms []Message) bool {
	for _, m := range ms {
		if m.Dir == "in" {
			return false
		}
	}
	return r.Channel == ByUs
}

// opens: this is the mail it begins with. One that did not arrive began nothing.
func opens(r Request, ms []Message) bool {
	return begins(r, ms) && !slices.ContainsFunc(ms, func(m Message) bool { return m.Dir == "out" && m.State != "failed" })
}

// beginner goes before a conversation nobody asked for.
const beginner = `This is no answer: nobody has asked us anything. A colleague wants to tell %s something, and you write the mail.
- It says what the colleague's note says, as our own word, so that it is clear to someone who reads only this: first what it is about, then what they can or should do now. From a topic you may add what they need for just that (bring an ID, where the entrance is), nothing else. What the note leaves open you do not fill in. Is something missing without which the mail makes no sense (which order, which price), or does the note seem to mean someone else? Then ask the colleague. A new day for something they agreed with us, and none is named: your mail asks the customer which ones suit them.
- It has a subject.
- It sells nothing that the note does not name.

`

type beginIn struct {
	Subject string `json:"subject" jsonschema:"the mail's subject in the language of the customer: what it is about, in three to eight words, such as Your bike is ready"`
	writeIn
}
