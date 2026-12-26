package service

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// Requests is a list of them.
type Requests struct {
	Requests []Request `json:"requests"`
	Total    int       `json:"total" jsonschema:"how many there are; more than are listed here: narrow it down, or ask for more with limit"`
	Near     []Close   `json:"near,omitempty" jsonschema:"nothing fits, but these are called nearly so: ask whether one of them is meant"`
	Topic    *Hint     `json:"topic,omitempty" jsonschema:"nobody asked in these words, but this topic says something on them: getTopic"`
}

// Hint is a topic by its name.
type Hint struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// Whole is a request with all around it.
type Whole struct {
	Request  Request         `json:"request"`
	Customer Customer        `json:"customer"`
	Messages []Message       `json:"messages"`
	Cards    []desk.Proposal `json:"cards" jsonschema:"what waits for a decision here: an answer ready to send, a question, a step only a person takes"`
	Check    *Checked        `json:"check,omitempty" jsonschema:"where the facts of the answer that waits come from, and why it waits"`
	Topic    *Topic          `json:"topic,omitempty"`
	Others   []Request       `json:"others" jsonschema:"the customer's other requests, the newest first"`
	Next     string          `json:"next" jsonschema:"the next day somebody is here, 2026-01-31: what is put off best comes back then"`
}

// owed is what we said we would do and have not yet, byDay the order of that.
const (
	owed  = `(r.due_at<>'' AND r.state IN ('working','you','waiting') OR EXISTS (SELECT 1 FROM proposal p WHERE p.kind='todo' AND p.state IN ('open','later') AND p.ref IN (SELECT 'todo/'||m.id FROM message m WHERE m.request=r.id)))`
	byDay = `CASE WHEN r.due_at='' OR r.state NOT IN ('working','you','waiting') THEN '9' ELSE r.due_at END, r.urgent DESC, r.id`
	alone = `m.dir='out' AND m.author='agent' AND m.state<>'failed'`
)

type requestIn struct {
	Request int64 `json:"request" jsonschema:"the request's number"`
}

// hint names the topic that says something on words nobody asked in.
func (s *Service) hint(ctx context.Context, text string) (*Hint, error) {
	ids, err := s.find(ctx, "topic", text, 1)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	t, err := s.topic(ctx, ids[0])
	if err != nil {
		return nil, nil //nolint:nilerr // it went just now
	}
	return &Hint{t.ID, t.Title}, nil
}

func (s *Service) requestOps() {
	op.Add(s.R, op.Op{Name: "findRequests", Kind: op.Read, Title: words.T{De: "Anfragen suchen", En: "Find requests"},
		About: "Finds customers' requests by words, customer, topic or state: what fits best first, without words the newest. Use it to see what a customer has open with us, who else asked about something, who waits longest (waits: true), or what we promised (due: true). It says how many there are in all (total)."},
		func(ctx context.Context, in struct {
			Text  string   `json:"text,omitempty" also:"q" jsonschema:"words from the conversation, a name or an address"`
			Email string   `json:"email,omitempty" jsonschema:"only this customer's"`
			Topic int64    `json:"topic,omitempty" also:"title"`
			Owner op.Whose `json:"owner,omitempty" jsonschema:"only what this colleague takes care of: a name or me; nobody: what nobody took"`
			State State    `json:"state,omitempty"`
			Open  bool     `json:"open,omitempty" jsonschema:"only what is not finished"`
			Waits bool     `json:"waits,omitempty" jsonschema:"only customers who wait for us now, the longest first"`
			Due   bool     `json:"due,omitempty" jsonschema:"only what we said we would do and still have to: what comes back on a day (dueAt, dueWhy) or has an open task (todo), the earliest day first. Use it for: what is still open today, what is promised for tomorrow"`
			Alone bool     `json:"alone,omitempty" jsonschema:"only what the agent answered by itself, the newest first, with how that answer begins"`
			Upset bool     `json:"upset,omitempty" jsonschema:"only who complained, or said that our answer did not help"`
			Since op.Day   `json:"since,omitempty" jsonschema:"only those that came from this day on"`
			Limit int      `json:"limit,omitempty" jsonschema:"20 when left out, at most 200"`
		}) (Requests, error) {
			q, args, fits := `WHERE r.joined=0`, []any{}, map[int64]hit(nil)
			add := func(cond string, a ...any) { q += ` AND ` + cond; args = append(args, a...) }
			if in.Text != "" {
				var err error
				if fits, err = s.search(ctx, in.Text); err != nil {
					return Requests{}, err
				}
				ids := slices.Collect(maps.Keys(fits))
				n, _ := strconv.ParseInt(strings.Trim(in.Text, "# "), 10, 64)
				if x, err := s.request(ctx, n); err == nil {
					n = x.ID // where the number leads
				}
				like := "%" + strings.NewReplacer("%", "", "_", "").Replace(strings.TrimSpace(in.Text)) + "%"
				add(`(r.id IN (`+numbers(ids)+`) OR c.name LIKE ? OR c.email LIKE ? OR r.id=?)`, like, like, n)
			}
			if in.Email != "" {
				add(`c.email=?`, strings.ToLower(strings.TrimSpace(in.Email)))
			}
			if in.Topic != 0 {
				add(`r.topic=?`, in.Topic)
			}
			switch in.Owner {
			case "":
			case op.Nobody:
				add(`r.owner=''`)
			default:
				add(`r.owner=?`, in.Owner)
			}
			if in.State != "" {
				add(`r.state=?`, in.State)
			}
			if in.Open {
				add(`r.state IN ('working','you','waiting')`)
			}
			if in.Upset {
				add(upset + ` AND r.state<>'aside'`)
			}
			if in.Since != "" {
				add(`r.at>=?`, store.Time(s.begins(in.Since)))
			}
			order := `r.last_at DESC`
			if in.Waits {
				add(`r.waits_since<>''`)
				order = `r.waits_since`
			}
			if in.Due {
				add(owed)
				order = byDay
			}
			if in.Alone {
				add(`EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND ` + alone + `)`)
				order = `(SELECT max(m.at) FROM message m WHERE m.request=r.id AND ` + alone + `) DESC`
			}
			if in.Limit = min(in.Limit, 200); in.Limit <= 0 {
				in.Limit = 20
			}
			out := Requests{Requests: []Request{}}
			var err error
			if in.Text == "" { // among words the best is only known once all are read
				if out.Total, err = store.One[int](ctx, s.DB, `SELECT count(*) FROM request r JOIN customer c ON c.id=r.customer `+q, args...); err != nil {
					return out, err
				}
				order, args = order+` LIMIT ?`, append(args, in.Limit)
			}
			l, err := s.list(ctx, q+` ORDER BY `+order, args...)
			if err != nil {
				return out, err
			}
			if in.Text != "" {
				if out.Total = len(l); !in.Waits {
					sort.SliceStable(l, func(i, j int) bool { return fits[l[i].ID].fits > fits[l[j].ID].fits })
				}
				if len(l) == 0 {
					if out.Near, err = s.near(ctx, in.Text); err != nil {
						return out, err
					}
					out.Topic, err = s.hint(ctx, in.Text)
				}
			}
			for _, r := range l[:min(len(l), in.Limit)] {
				r.Found = fits[r.ID].found
				if in.Alone {
					t, _ := store.One[string](ctx, s.DB, `SELECT text FROM message m WHERE m.request=? AND `+alone+` ORDER BY m.id DESC LIMIT 1`, r.ID)
					r.Answer = first(salutation.ReplaceAllString(t, ""), 160)
				}
				out.Requests = append(out.Requests, r)
			}
			return out, err
		})
	op.Add(s.R, op.Op{Name: "getRequest", Kind: op.Read, Title: words.T{De: "Anfrage ansehen", En: "See a request"},
		About: "One request in full: the conversation, what waits for a decision, where each fact of the prepared answer comes from, and the customer's other requests."},
		func(ctx context.Context, in requestIn) (Whole, error) { return s.whole(ctx, in.Request) })
	op.Add(s.R, op.Op{Name: "createRequest", Kind: op.Write, Said: []string{"name", "email", "phone", "company"}, Retold: []string{"text"}, Does: words.T{De: "Anfrage aufnehmen", En: "Take down a request"}, Title: words.T{De: "Anfrage aufgenommen", En: "Took down a request"},
		About: "Takes down a request that came another way: a call, a visit, a chat, another app. The agent reads it and prepares the answer. It goes to the customer's mail address; without one it is ready to be told by phone. With settled it is only kept, for what was answered on the spot."},
		s.createRequest)
	op.Add(s.R, op.Op{Name: "changeRequest", Kind: op.Write, Does: words.T{De: "Anfrage ändern", En: "Change a request"}, Title: words.T{De: "Anfrage geändert", En: "Changed a request"},
		About: "Changes who takes care of a request (with a word to that colleague), its topic, how urgent it is, or the day it comes back by itself. With another topic the answer is written anew."},
		s.changeRequest)
	op.Add(s.R, op.Op{Name: "closeRequest", Kind: op.Write, Does: words.T{De: "Anfrage abschließen", En: "Close a request"}, Title: words.T{De: "Abgeschlossen", En: "Closed a request"},
		About: "Closes a request without another answer: it is settled, or (aside) it was none at all, such as an advertisement. A new mail from the customer opens it again."},
		func(ctx context.Context, in struct {
			Request int64  `json:"request"`
			Aside   bool   `json:"aside,omitempty" jsonschema:"it was no request at all"`
			Why     string `json:"why,omitempty" jsonschema:"in a few words"`
		}) (Request, error) {
			r, err := s.request(ctx, in.Request)
			if err != nil {
				return r, err
			}
			state := Done
			if in.Aside {
				state = Aside
			}
			return s.close(ctx, r, state, in.Why)
		})
	op.Add(s.R, op.Op{Name: "reopenRequest", Kind: op.Write, Does: words.T{De: "Wieder öffnen", En: "Open a request again"}, Title: words.T{De: "Wieder geöffnet", En: "Opened again"},
		About: "Opens a closed request again, or brings back one that was set aside. The agent takes a fresh look at it."},
		func(ctx context.Context, in requestIn) (Request, error) {
			r, err := s.request(ctx, in.Request)
			if err != nil || r.State != Done && r.State != Aside {
				return r, err
			}
			note(ctx, r)
			set := store.Set{"state": Working, "why": "", "no_by": "", "done_at": "", "read_to": 0, "waits_since": store.Now(), "last_at": store.Now()}
			if r.Channel == ByUs && r.AnsweredAt == "" {
				set["waits_since"] = "" // it never left: nobody waits for it
			}
			err = s.DB.Update(ctx, "request", r.ID, set)
			if err != nil {
				return r, err
			}
			if err := s.look(ctx, r.ID); err != nil {
				return r, err
			}
			return s.request(ctx, r.ID)
		})
	op.Add(s.R, op.Op{Name: "changeCustomer", Kind: op.Write, Said: []string{"name", "phone", "company"}, Retold: []string{"note"}, Does: words.T{De: "Kontakt ändern", En: "Change a contact"}, Title: words.T{De: "Kontakt geändert", En: "Changed a contact"},
		About: "Changes a customer's name, phone, company, or the note about them that only colleagues see. Their mail address is changed with changeAddress."},
		func(ctx context.Context, in struct {
			Customer int64   `json:"customer"`
			Name     *string `json:"name,omitempty"`
			Phone    *string `json:"phone,omitempty"`
			Company  *string `json:"company,omitempty"`
			Note     *string `json:"note,omitempty"`
		}) (Customer, error) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return c, err
			}
			set := store.Set{}
			for k, v := range map[string]*string{"name": in.Name, "phone": in.Phone, "company": in.Company, "note": in.Note} {
				if v != nil {
					set[k] = strings.TrimSpace(*v)
				}
			}
			store.Note(ctx, "customer/"+itoa(c.ID), c.Called())
			if err := s.DB.Update(ctx, "customer", c.ID, set); err != nil {
				return c, err
			}
			return s.customer(ctx, c.ID)
		})
	// All we answer from then on goes there, so a person looks at where that is.
	op.Add(s.R, op.Op{Name: "changeAddress", Kind: op.Reach, Does: words.T{De: "Mailadresse ändern", En: "Change a mail address"}, Title: words.T{De: "Mailadresse geändert", En: "Changed a mail address"},
		About: "Changes the mail address a customer's answers go to. Requests that came from the new address belong to theirs from then on. When an answer came back because of a typo, sendAnswer with the right address in to keeps it and sends again, with one yes."},
		func(ctx context.Context, in addressIn) (Customer, error) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return c, err
			}
			store.Note(ctx, "customer/"+itoa(c.ID), c.Called())
			return s.address(ctx, c, in.Email)
		},
		op.Card(func(ctx context.Context, in addressIn) (string, string) {
			c, err := s.customer(ctx, in.Customer)
			if err != nil {
				return "", ""
			}
			out := words.T{De: "Antworten an " + c.Called() + " gehen künftig an " + in.Email, En: "Answers to " + c.Called() + " go to " + in.Email + " from now on"}
			if c.Email != "" {
				out.De, out.En = out.De+" statt an "+c.Email, out.En+" instead of "+c.Email
			}
			return out.Both(), "customer/" + itoa(c.ID)
		}), op.Try(func(ctx context.Context, in addressIn) error { return s.atOnce(ctx, in) }))
}

// atOnce: where the answer that came back waits for this very address already, one yes keeps it and sends again.
func (s *Service) atOnce(ctx context.Context, in addressIn) error {
	l, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE op='sendAnswer' AND state='open' AND lower(json_extract(input,'$.to'))=lower(?) AND ref IN (SELECT 'request/'||id FROM request WHERE customer=?)`, strings.TrimSpace(in.Email), in.Customer)
	if err != nil || len(l) == 0 {
		return err
	}
	p := words.Read(l[0].Title, who.From(ctx).Lang)
	return fault.New(409, "with-the-answer", fmt.Sprintf("Das geht zusammen mit der Antwort. | Sie kam zurück und wartet schon mit dieser Adresse auf ein Ja: Karte %d, „%s“. | Ein Ja dazu merkt die Adresse und schickt die Antwort noch einmal.", l[0].ID, p),
		fmt.Sprintf("This goes together with the answer. | It came back and waits for a yes with this address already: card %d, “%s”. | A yes to it keeps the address and sends the answer again.", l[0].ID, p)).Then("acceptProposal")
}

type addressIn struct {
	Customer int64  `json:"customer"`
	Email    string `json:"email"`
}

// numbers writes numbers for IN and NOT IN. None is -1: a 0 stands for "none" in some columns, and would find them all.
func numbers(ids []int64) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = itoa(id)
	}
	if len(out) == 0 {
		return "-1"
	}
	return strings.Join(out, ",")
}

func badAddress() *fault.Fault {
	return fault.Bad("Das ist keine Mailadresse. | | Sie braucht ein @ und eine Endung, zum Beispiel lena@beispiel.de.", "This is not a mail address. | | It needs an @ and an ending, such as lena@example.com.")
}

func (s *Service) whole(ctx context.Context, id int64) (Whole, error) {
	w, err := Whole{Next: s.nextDay(ctx)}, error(nil)
	if w.Request, err = s.request(ctx, id); err != nil {
		return w, err
	}
	r := w.Request
	if w.Customer, err = s.customer(ctx, r.Customer); err != nil {
		return w, err
	}
	if w.Messages, err = s.messages(ctx, r.ID); err != nil {
		return w, err
	}
	if w.Cards, err = s.cards(ctx, ref(r.ID)); err != nil {
		return w, err
	}
	if r.State == Working { // the one from before only waits for the new one
		w.Cards = slices.DeleteFunc(w.Cards, func(c desk.Proposal) bool { return c.State == "later" })
	}
	todo, err := store.All[desk.Proposal](ctx, s.DB, `SELECT * FROM proposal WHERE state='open' AND ref IN (SELECT 'todo/'||id FROM message WHERE request=?) ORDER BY id`, r.ID)
	if err != nil {
		return w, err
	}
	w.Cards = append(w.Cards, todo...)
	for _, c := range w.Cards {
		if c.Op == "sendAnswer" {
			if w.Check, err = s.checkCard(ctx, c); err != nil {
				return w, err
			}
			break
		}
	}
	if r.Topic != 0 {
		if t, err := s.topic(ctx, r.Topic); err == nil {
			w.Topic = &t
		}
	}
	w.Others, err = s.list(ctx, `WHERE r.customer=? AND r.id<>? AND r.joined=0 ORDER BY r.last_at DESC LIMIT 20`, r.Customer, r.ID)
	return w, err
}

// NewRequest is a request someone puts in.
type NewRequest struct {
	Text    string  `json:"text" jsonschema:"what they want, as told; a day such as Friday with its date"`
	Name    string  `json:"name,omitempty" jsonschema:"who it was, as they gave it: also where the number or the address belongs to someone we know by another name"`
	Email   string  `json:"email,omitempty"`
	Phone   string  `json:"phone,omitempty"`
	Company string  `json:"company,omitempty"`
	Subject string  `json:"subject,omitempty"`
	Channel Channel `json:"channel,omitempty" jsonschema:"phone when left out"`
	Urgent  int     `json:"urgent,omitempty" jsonschema:"0 not, 1 soon, 2 now"`
	// What a note of a call says of this is read by itself.
	Owner op.Mate `json:"owner,omitempty" jsonschema:"who takes care of it, such as who calls back: a colleague's name or me. Left out: whom the text names for it"`
	Due   op.Day  `json:"due,omitempty" jsonschema:"by which day someone calls back or does it. Left out: the day the text names for it"`
	// Answered on the spot (S-105).
	Settled bool `json:"settled,omitempty" jsonschema:"they have their answer already and nothing is left to do: it is only kept, nobody calls back and no answer is written"`
	// The form shows what its sentence said (S-119): what a person emptied there stays empty.
	Read bool `json:"read,omitempty" jsonschema:"owner, due and settled say all there is: nothing of it is read from text again. For a form that has shown them"`
	// Who is known already is not written down a second time.
	Customer Whom `json:"customer,omitempty" named:"-" jsonschema:"instead of name and address: their number, name or mail address; somebody only the CRM or the ERP knows comes along with their address"`
}

func (s *Service) createRequest(ctx context.Context, in NewRequest) (Request, error) {
	if strings.TrimSpace(in.Text) == "" {
		return Request{}, fault.Bad("Worum geht es? | | Ein Satz genügt.", "What is it about? | | One sentence is enough.")
	}
	known, err := s.somebodyNamed(ctx, in.Customer)
	if err != nil && in.Email == "" && in.Phone == "" {
		return Request{}, err
	}
	if in.Name = strings.TrimSpace(in.Name); noName.MatchString(in.Name) {
		in.Name = "" // nobody is called "weiß nicht"
	}
	if another(in.Name, known.Name) && sameLine(string(in.Customer), known.Phone) { // someone else on that number (S-124)
		known = Customer{Phone: known.Phone, Company: known.Company}
	}
	if known.ID == 0 { // new here, with what is known of them elsewhere
		in.Name, in.Email, in.Phone, in.Company = orElse(in.Name, known.Name), orElse(in.Email, known.Email), orElse(in.Phone, known.Phone), orElse(in.Company, known.Company)
	}
	if in.Email != "" {
		if in.Email = letter.Address(in.Email).Address; in.Email == "" {
			return Request{}, badAddress()
		}
	}
	if in.Channel == "" {
		in.Channel = ByPhone
	}
	c := came{known: known.ID, who: mail.Who{Name: in.Name, Address: in.Email}, phone: in.Phone, company: in.Company, channel: in.Channel, subject: in.Subject, text: in.Text, at: now(), relayed: who.From(ctx).Via != who.Page,
		urgent: max(0, min(2, in.Urgent)), owner: string(in.Owner), due: string(in.Due)}
	if in.Channel == ByPhone {
		owner, on, why, err := s.callBack(ctx, in.Text, strings.TrimSpace(in.Name+" "+known.Name))
		if err != nil {
			return Request{}, err
		}
		if c.settled = in.Settled || !in.Read && c.owner+c.due+why == "" && in.Urgent == 0 && s.settledNote(in.Text); c.settled {
			owner, on, why, c.due = "", "", "", ""
		}
		if in.Read {
			owner, on = "", ""
		}
		c.owner, c.due = orElse(c.owner, owner), orElse(c.due, on)
		if c.dueWhy = why; why == "" && c.due != "" {
			c.dueWhy = words.T{De: "Zurückrufen", En: "Call back"}.Both()
		}
	}
	return s.open(ctx, c)
}

// came is something from a customer on its way in.
type came struct {
	known            int64 // the customer, when a person here said who it is
	who              mail.Who
	phone, company   string
	box              int64
	channel          Channel
	subject, text    string
	signature, quote string
	files            []int64
	cc               []mail.Who
	id               string
	refs             []string
	at               time.Time
	request          int64    // the one it belongs to, 0: a new one
	aside            string   // why it is no request; empty: it is one
	never            bool     // set aside as people here did with this sender before
	quiet            bool     // from long ago: nobody waits for an answer
	relayed          bool     // an AI wrote it down: what comes of it waits for a person (S-12)
	doubtful         bool     // see letter.Doubtful
	junk             bool     // it lay with the spam
	form             bool     // see letter.Form
	shut             bool     // nobody here can open it: a person looks into the mailbox
	lost             []string // attachments that are not here
	urgent           int      // as a colleague says who puts it in
	owner            string
	due, dueWhy      string
	settled          bool // they were told on the spot
}

// typed: anyone may have written it in anyone's name.
func (c came) typed() bool { return c.channel == ByPage || c.form || c.doubtful }

// person finds or makes the customer.
func (s *Service) person(ctx context.Context, c came) (Customer, error) {
	a := strings.ToLower(strings.TrimSpace(c.who.Address))
	var x Customer
	var err error
	switch {
	case c.known != 0:
		x, err = s.customer(ctx, c.known)
	case a != "":
		x, err = store.One[Customer](ctx, s.DB, `SELECT * FROM customer WHERE email=?`, a)
	case c.phone != "":
		if x, err = s.onLine(ctx, c.phone, c.who.Name); err == nil && x.Name == "" && c.who.Name != "" && c.typed() {
			err = sql.ErrNoRows // it gets no name from the page, so the next one with another would land there, too
		}
	case c.who.Name != "":
		x, err = store.One[Customer](ctx, s.DB, `SELECT * FROM customer WHERE email='' AND phone='' AND name=? LIMIT 1`, c.who.Name)
	default:
		err = sql.ErrNoRows // two who did not say their name are not one
	}
	if err == nil && c.typed() {
		return x, nil // anyone types anyone's address: that is no reason to change what we know of them
	}
	if err == nil {
		set := store.Set{}
		if x.Name == "" && c.who.Name != "" {
			set["name"] = c.who.Name
		}
		if x.Phone == "" && c.phone != "" {
			set["phone"] = c.phone
		}
		if x.Company == "" && c.company != "" {
			set["company"] = c.company
		}
		if err := s.DB.Update(ctx, "customer", x.ID, set); err != nil {
			return x, err
		}
		return s.customer(ctx, x.ID)
	}
	id, err := s.DB.Insert(ctx, "customer", store.Set{"name": c.who.Name, "email": a, "phone": c.phone, "company": c.company, "at": store.Now()})
	if err != nil {
		return x, err
	}
	return s.customer(ctx, id)
}

// onLine is whom we know by a phone number and nothing else. A family or an office shares one: whoever gives another
// name is somebody else, and where two fit, or several are there and no name was given, it is nobody we know (S-124).
func (s *Service) onLine(ctx context.Context, phone, name string) (Customer, error) {
	l, err := store.All[Customer](ctx, s.DB, `SELECT * FROM customer WHERE email='' AND phone=? ORDER BY id`, phone)
	if err != nil {
		return Customer{}, err
	}
	if len(l) == 1 && (name == "" || l[0].Name == "") {
		return l[0], nil
	}
	for _, fits := range []func(Customer) bool{
		func(c Customer) bool { return name == "" && c.Name == "" },
		func(c Customer) bool {
			return name != "" && len(nameWords(c.Name)) == len(nameWords(name)) && !another(name, c.Name)
		},
		func(c Customer) bool { return name != "" && c.Name != "" && !another(name, c.Name) },
	} {
		if of := slices.DeleteFunc(slices.Clone(l), func(c Customer) bool { return !fits(c) }); len(of) == 1 {
			return of[0], nil
		}
	}
	return Customer{}, sql.ErrNoRows
}

// another says whether two names are two people's. Frau Weber may be Sabine Weber; Herr Weber is not Frau Weber.
// Where one is missing, nobody can tell.
func another(a, b string) bool {
	x, y := nameWords(a), nameWords(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	if !within(x, y) {
		return true
	}
	h, f := isHerr.MatchString(a), isFrau.MatchString(a)
	return h && isFrau.MatchString(b) || f && isHerr.MatchString(b)
}

// nameWords are the words of a name, however people write them, without Herr, Frau and Dr.
func nameWords(s string) []string {
	ws := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' })
	for i := range ws {
		ws[i] = table.Fold(ws[i])
	}
	return slices.DeleteFunc(ws, func(w string) bool {
		return w == "" || polite[w] || w == "hr" || w == "fr" || w == "mr" || w == "ms" || w == "dr" || w == "prof"
	})
}

var (
	isHerr = regexp.MustCompile(`^\s*(?i:herrn?|hr|mr)\.?\s`)
	isFrau = regexp.MustCompile(`^\s*(?i:frau|fr|mrs|ms|miss)\.?\s`)
)

// open keeps what a customer wrote, in the request it belongs to or a new one, and has the agent look.
func (s *Service) open(ctx context.Context, c came) (Request, error) {
	var r Request
	err := s.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		p, err := s.person(ctx, c)
		if err != nil {
			return err
		}
		at := store.Time(c.at)
		if c.request == 0 {
			set := store.Set{"customer": p.ID, "channel": c.channel, "subject": letter.Subject(c.subject), "gist": first(orElse(c.text, letter.Subject(c.subject)), 140), "state": Working, "token": secret(), "at": at, "last_at": at, "waits_since": at}
			if c.box != 0 {
				set["box"] = c.box
			}
			if c.aside != "" {
				set["state"], set["why"], set["waits_since"], set["done_at"] = Aside, c.aside, "", at
			}
			if c.aside == "" { // what its words say needs no model
				set["kinds"] = grave(c.subject, c.text)
			}
			if c.channel != ByPhone { // so what goes to them before anyone read it is in their language, too
				set["lang"] = orElse(letter.Tongue(c.subject+"\n"+c.text), readsIn(ctx, c.channel))
			}
			if c.urgent > 0 {
				set["urgent"], set["urgent_by"] = c.urgent, who.From(ctx).Sub
			}
			if c.owner != "" {
				set["owner"], set["owner_at"] = c.owner, store.Now()
			}
			if c.due != "" {
				set["due_at"], set["due_why"] = c.due, c.dueWhy
			}
			if c.settled {
				set["state"], set["why"], set["waits_since"], set["answered_at"], set["done_at"] = Done, words.T{De: "Am Telefon beantwortet", En: "Answered on the phone"}.Both(), "", at, at
			}
			if c.never {
				set["no_by"] = who.Rule // so it is still known when the old ones are deleted
			}
			if c.request, err = s.DB.Insert(ctx, "request", set); err != nil {
				return err
			}
		} else {
			old, err := s.request(ctx, c.request)
			if err != nil {
				return err
			}
			set := store.Set{"state": Working, "last_at": at, "done_at": "", "why": ""}
			if old.WaitsSince == "" {
				set["waits_since"] = at
			}
			if old.Happy > 0 { // it helped until here; now there is more
				set["happy"] = 0
			}
			if by, err := store.One[string](ctx, s.DB, `SELECT author FROM message WHERE request=? AND dir='out' AND state<>'failed' ORDER BY id DESC LIMIT 1`, old.ID); err == nil && by == "person" {
				old.Kinds = spoken(old.Kinds)
			}
			set["kinds"] = kindsOf(grave(c.subject, c.text), old.Kinds)
			if (old.State == Waiting || old.State == Done) && len(c.files)+len(c.lost) == 0 && !c.relayed && !c.doubtful && onlyThanks.MatchString(c.text) {
				set = store.Set{"last_at": at} // nothing to look up; what we promised for a day stays
				if old.DueAt == "" {
					maps.Copy(set, store.Set{"state": Done, "why": words.T{De: "Haben sich bedankt", En: "Said thanks"}.Both(), "done_at": at, "happy": 1})
				}
			}
			if err := s.DB.Update(ctx, "request", old.ID, set); err != nil {
				return err
			}
			// What was prepared does not know this yet.
			if err := s.Desk.Drop(ctx, ref(old.ID), ""); err != nil {
				return err
			}
		}
		if c.files == nil {
			c.files = []int64{}
		}
		if c.refs == nil {
			c.refs = []string{}
		}
		via, by := string(c.channel), orElse(p.Name, orElse(p.Email, p.Phone))
		switch {
		case c.relayed:
			via = relayed
		case c.junk:
			via = junked
		case c.doubtful:
			via = doubtful
		case c.form:
			via = byForm
		}
		if !c.relayed && (c.channel == ByPage || c.channel == ByMail) { // as they name themselves: see asker and self
			by = orElse(c.who.Name, c.who.Address)
		} else if c.who.Name != "" { // whoever it was on the phone, the name they gave is not lost
			by = c.who.Name
		}
		if c.cc == nil {
			c.cc = []mail.Who{}
		}
		if c.lost == nil {
			c.lost = []string{}
		}
		noted := ""
		if c.channel == ByPhone { // a colleague's words, not theirs
			noted = who.From(ctx).Sub
		}
		if _, err := s.DB.Insert(ctx, "message", store.Set{"request": c.request, "dir": "in", "author": "customer", "by_sub": noted, "by_name": by, "via": via, "text": c.text, "signature": c.signature, "quote": c.quote,
			"subject": c.subject, "files": c.files, "lost": c.lost, "cc": c.cc, "mail_id": c.id, "refs": c.refs, "at": at}); err != nil {
			return err
		}
		if err := s.reindex(ctx, c.request); err != nil {
			return err
		}
		if r, err = s.request(ctx, c.request); err != nil {
			return err
		}
		note(ctx, r)
		if r.Maybe == 0 && r.State == Working { // the same order in two mails: nobody has to think to see that
			if o, err := s.sameMatter(ctx, r, c.subject+" "+c.text); err != nil {
				return err
			} else if n, _ := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE request=?`, r.ID); o != 0 && n == 1 {
				if err := s.DB.Update(ctx, "request", r.ID, store.Set{"maybe": o}); err != nil {
					return err
				}
				r.Maybe = o
			}
		}
		if c.shut {
			return s.lay(ctx, r, "handover", words.T{De: "Lies diese Mail bitte im Postfach", En: "Please read this mail in the mailbox"}.Both(),
				words.T{De: "Ich kann sie nicht öffnen: Sie ist zu groß oder kaputt. Sag mir in einem Satz, was darin steht, dann schreibe ich die Antwort.", En: "I cannot open it: it is too big or broken. Tell me in a sentence what it says, and I write the answer."}.Both(), Word{})
		}
		if r.State == Working {
			return s.look(ctx, r.ID)
		}
		return nil
	})
	return r, err
}

// onlyThanks is a message that wants nothing: no model has to read it, and whoever wrote it waits for nobody.
var onlyThanks = regexp.MustCompile(`(?i)^\W*((super|prima|perfekt|toll|ok|okay|alles klar|great|perfect)\W+)?((vielen|herzlichen|besten|lieben) dank|danke?( ?schön| sehr)?|thanks( a lot| so much)?|thank you( (so|very) much)?)\W*$`)

// spoken: a person has written to them since they asked for one.
func spoken(kinds []gate.Kind) []gate.Kind {
	return slices.DeleteFunc(slices.Clone(kinds), func(k gate.Kind) bool { return k == gate.Person || k == gate.Unhappy })
}

func (s *Service) reindex(ctx context.Context, id int64) error {
	r, err := s.request(ctx, id)
	if err != nil {
		return err
	}
	ts, err := store.All[string](ctx, s.DB, `SELECT text||char(10)||ours||char(10)||cc FROM message WHERE request=? ORDER BY id`, id)
	if err != nil {
		return err
	}
	return s.index(ctx, "request", id, append([]string{r.Name, r.Email + " " + r.Phone, r.Subject, r.Gist}, ts...)...)
}

// RequestChange changes what is given.
type RequestChange struct {
	Request int64    `json:"request"`
	Owner   *op.Mate `json:"owner,omitempty" jsonschema:"who takes it: a colleague's name, me, or nobody"`
	Topic   *int64   `json:"topic,omitempty" also:"title" jsonschema:"the topic it belongs to"`
	Urgent  *int     `json:"urgent,omitempty" jsonschema:"0 not, 1 soon, 2 now"`
	Due     *op.Day  `json:"due,omitempty" jsonschema:"the day it comes back by itself; empty: none"`
	DueWhy  *string  `json:"dueWhy,omitempty" jsonschema:"what is due then, in a few words"`
	Word    string   `json:"word,omitempty" jsonschema:"with owner: a sentence to that colleague, such as what to look at first. Only colleagues see it, and nothing is written because of it"`
}

func (s *Service) changeRequest(ctx context.Context, in RequestChange) (Request, error) {
	r, err := s.request(ctx, in.Request)
	if err != nil {
		return r, err
	}
	set, again := store.Set{}, false
	if in.Owner != nil {
		set["owner"], set["owner_at"] = string(*in.Owner), store.Now()
	}
	if in.Topic != nil && *in.Topic != r.Topic {
		if *in.Topic == 0 {
			set["topic"] = nil
		} else {
			t, err := s.topic(ctx, *in.Topic)
			if err != nil {
				return r, err
			}
			set["topic"] = t.ID
			again = r.State == You || r.State == Working
		}
	}
	if in.Urgent != nil {
		r.Urgent = max(0, min(2, *in.Urgent))
		set["urgent"], set["urgent_by"] = r.Urgent, who.From(ctx).Sub
	}
	if in.Due != nil {
		set["due_at"] = string(*in.Due)
	}
	if in.DueWhy != nil {
		set["due_why"] = strings.TrimSpace(*in.DueWhy)
	}
	note(ctx, r)
	if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
		return r, err
	}
	if in.Urgent != nil {
		if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET rank=? WHERE ref=? AND kind IN ('sendAnswer','question','handover','askOutside') AND state IN ('open','later','timed','failed')`, rank(r), ref(r.ID)); err != nil {
			return r, err
		}
	}
	if o, ok := set["owner"].(string); ok {
		// What waits is theirs to decide, and what is still to be done for it is theirs to do.
		if _, _, err := s.DB.Exec(ctx, `UPDATE proposal SET for_sub=? WHERE (ref=? OR kind='todo' AND ref IN (SELECT 'todo/'||id FROM message WHERE request=?)) AND state IN ('open','later','timed','failed')`, o, ref(r.ID), r.ID); err != nil {
			return r, err
		}
		if w := strings.TrimSpace(in.Word); w != "" && o != "" {
			me := who.From(ctx)
			if _, err := s.DB.Insert(ctx, "message", store.Set{"request": r.ID, "dir": handed, "author": "person", "by_sub": me.Sub, "by_name": me.Name, "text": w, "at": store.Now()}); err != nil {
				return r, err
			}
		}
	}
	if again {
		if err := s.look(ctx, r.ID); err != nil {
			return r, err
		}
	}
	return s.request(ctx, r.ID)
}

func (s *Service) close(ctx context.Context, r Request, state State, why string) (Request, error) {
	note(ctx, r)
	set := store.Set{"state": state, "why": why, "waits_since": "", "done_at": store.Now(), "asks": ""}
	switch state {
	case Done:
		set["due_at"], set["due_why"] = "", ""
	case Aside:
		set["no_by"] = who.From(ctx).Sub
	}
	if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
		return r, err
	}
	if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
		return r, err
	}
	if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
		return r, err
	}
	return s.request(ctx, r.ID)
}

// due brings back what we promised for today, and closes what a customer left open for long.
func (s *Service) due(ctx context.Context) error {
	local := now().In(s.Config.Zone)
	if local.Hour() < 7 {
		return nil // a day begins when people do
	}
	if err := s.freshen(ctx); err != nil {
		return err
	}
	l, err := s.list(ctx, `WHERE r.state='waiting' AND r.due_at<>'' AND r.due_at<=?`, day(local))
	if err != nil {
		return err
	}
	for _, r := range l {
		err := s.act(ctx, "comeBack", words.T{De: "Zusage fällig", En: "A promise is due"}, func(ctx context.Context) error {
			note(ctx, r)
			set := store.Set{"state": Working, "asks": ""}
			if r.WaitsSince == "" { // else they have waited all along, while we asked someone else
				set["waits_since"] = store.Now()
			}
			if err := s.DB.Update(ctx, "request", r.ID, set); err != nil {
				return err
			}
			if _, err := s.DB.Insert(ctx, "message", store.Set{"request": r.ID, "dir": "note", "author": "agent", "text": words.Read(words.T{De: "Heute fällig: ", En: "Due today: "}.Both()+r.DueWhy, s.Lang()), "at": store.Now()}); err != nil {
				return err
			}
			return s.look(ctx, r.ID)
		})
		if err != nil {
			return err
		}
	}
	quiet := store.Time(now().AddDate(0, 0, -7))
	l, err = s.list(ctx, `WHERE r.state='waiting' AND r.due_at='' AND r.last_at<? AND NOT EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND m.state='leaving')`, quiet)
	if err != nil {
		return err
	}
	for _, r := range l {
		err := s.act(ctx, "closeRequest", words.T{De: "Abgeschlossen", En: "Closed a request"}, func(ctx context.Context) error {
			_, err := s.close(ctx, r, Done, words.T{De: "Eine Woche nichts mehr gehört", En: "Nothing heard for a week"}.Both())
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// act does something by a rule as one act of the log.
func (s *Service) act(ctx context.Context, name string, title words.T, f func(ctx context.Context) error) error {
	return f(store.Begin(ctx, &store.Act{Op: name, Title: title}))
}

// kindsOf joins what the words gave away with what the model saw, the gravest first.
func kindsOf(a, b []gate.Kind) []gate.Kind {
	out := []gate.Kind{}
	for _, k := range gate.Kinds {
		for _, x := range append(append([]gate.Kind{}, a...), b...) {
			if x == k {
				out = append(out, k)
				break
			}
		}
	}
	return out
}
