package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/gate"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// Box is a mailbox customers write to.
type Box struct {
	ID       int64       `json:"id"`
	Address  string      `json:"address"`
	Name     string      `json:"name" jsonschema:"the sender's name customers see"`
	Place    string      `json:"place" jsonschema:"cell: a shared mailbox of the cell; own: a mailbox with any provider"`
	IMAP     mail.Server `json:"-" db:"imap,json"`
	SMTP     mail.Server `json:"-" db:"smtp,json"`
	Login    string      `json:"-" db:"login"`
	Password string      `json:"-" db:"password"`
	At       string      `json:"at"`
	ReadAt   string      `json:"readAt,omitempty" db:"read_at"`
	Fault    *fault.Said `json:"fault,omitempty" db:"fault,json" jsonschema:"why it cannot be read right now"`
	Learned  *Learned    `json:"learned,omitempty" db:"learned,json" jsonschema:"how far the agent is with reading old mail"`
}

const boxes = `SELECT b.*, coalesce(x.read_at,'') AS read_at, coalesce(x.fault,'') AS fault, coalesce(x.learned,'') AS learned FROM box b LEFT JOIN x_box x ON x.box=b.id `

type Boxes struct {
	Boxes []Box    `json:"boxes"`
	Free  []string `json:"free" jsonschema:"shared mailboxes of the cell the app is let into and does not read yet"`
	// What the person may still connect in the cell with one step.
	Cell   []CellBox `json:"cell" jsonschema:"shared mailboxes of the cell the app is not let into yet"`
	Make   bool      `json:"make" jsonschema:"this person can have a new shared mailbox made in the cell"`
	Domain string    `json:"domain,omitempty" jsonschema:"the cell's mail domain"`
}

// CellBox is a shared mailbox of the cell.
type CellBox struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

func (s *Service) boxOps() {
	op.Add(s.R, op.Op{Name: "listBoxes", Kind: op.Read, Title: words.T{De: "Postfächer ansehen", En: "See mailboxes"},
		About: "The mailboxes customers write to, whether they can be read right now, and which could be connected."},
		func(ctx context.Context, _ app.None) (Boxes, error) { return s.boxes(ctx) })
	// Reach: from then on everyone who may open this app reads that mailbox, and answers leave from it.
	op.Add(s.R, op.Op{Name: "connectCellBox", Kind: op.Reach, Admin: true, Rare: true, Does: words.T{De: "Postfach verbinden", En: "Connect a mailbox"}, Title: words.T{De: "Postfach verbunden", En: "Connected a mailbox"},
		About: "Connects a shared mailbox of the cell, such as contact@: the app reads what customers write there and answers from it. If there is none with this address, it is made. Needs an admin of the cell."},
		s.connectCellBox,
		op.Card(func(ctx context.Context, in cellBoxIn) (string, string) {
			as := ""
			if in.Name != "" {
				as = words.T{De: ", unter dem Namen „" + first(in.Name, 80) + "“", En: ", under the name “" + first(in.Name, 80) + "”"}.Both()
			}
			return words.T{De: "Postfach „" + first(in.Address, 80) + "“ verbinden: Alle hier lesen es dann, und Antworten gehen von dort raus" + as,
				En: "Connect the mailbox “" + first(in.Address, 80) + "”: everyone here reads it then, and answers leave from it" + as}.Both(), ""
		}))
	op.Add(s.R, op.Op{Name: "connectBox", Kind: op.Write, Admin: true, Closed: words.T{De: "Ein Passwort gibst nur du selbst ein.", En: "Only you type a password."}.En, Does: words.T{De: "Postfach verbinden", En: "Connect a mailbox"}, Title: words.T{De: "Postfach verbunden", En: "Connected a mailbox"},
		About: "Connects a mailbox with any other provider, with its address and password. The servers are found by themselves where the provider names them."},
		s.connectBox)
	op.Add(s.R, op.Op{Name: "changeBox", Kind: op.Reach, Admin: true, Rare: true, Does: words.T{De: "Postfach ändern", En: "Change a mailbox"}, Title: words.T{De: "Postfach geändert", En: "Changed a mailbox"},
		About: "Changes the sender's name customers see for a mailbox."},
		func(ctx context.Context, in struct {
			Box  int64  `json:"box"`
			Name string `json:"name"`
		}) (Box, error) {
			if err := s.DB.Update(ctx, "box", in.Box, store.Set{"name": strings.TrimSpace(in.Name)}); err != nil {
				return Box{}, err
			}
			return s.box(ctx, in.Box)
		},
		op.Card(func(ctx context.Context, in struct {
			Box  int64  `json:"box"`
			Name string `json:"name"`
		}) (string, string) {
			b, _ := s.box(ctx, in.Box)
			return words.T{De: "Mails von " + b.Address + " tragen den Namen „" + first(in.Name, 80) + "“", En: "Mail from " + b.Address + " carries the name “" + first(in.Name, 80) + "”"}.Both(), ""
		}))
	// Reach: from then on nobody here hears of what customers write there.
	op.Add(s.R, op.Op{Name: "disconnectBox", Kind: op.Reach, Admin: true, Rare: true, Does: words.T{De: "Postfach trennen", En: "Disconnect a mailbox"}, Title: words.T{De: "Postfach getrennt", En: "Disconnected a mailbox"},
		About: "Stops reading a mailbox. The mail in it and the requests here stay."},
		func(ctx context.Context, in struct {
			Box int64 `json:"box"`
		}) (Box, error) {
			b, err := s.box(ctx, in.Box)
			if err != nil {
				return b, err
			}
			store.Note(ctx, "", b.Address)
			if err := s.DB.Delete(ctx, "box", b.ID); err != nil {
				return b, err
			}
			// The cell need not let us in any longer. Where it does not answer, we read nothing all the same.
			if local, _, _ := strings.Cut(b.Address, "@"); b.Place == "cell" && s.Cell.API != "" {
				if err := s.Cell.Call(ctx, http.MethodDelete, "/v0/shared-mailboxes/"+local+"/apps/"+s.inCell(), nil, nil); err != nil {
					s.Log.Warn("the cell still lets us into a mailbox", "address", b.Address, "error", err)
				}
			}
			return b, nil
		},
		op.Card(func(ctx context.Context, in struct {
			Box int64 `json:"box"`
		}) (string, string) {
			b, _ := s.box(ctx, in.Box)
			return words.T{De: "Das Postfach " + b.Address + " nicht mehr lesen", En: "No longer read the mailbox " + b.Address}.Both(), ""
		}))
}

// inCell is the name this app has in the cell: the one of its login there.
func (s *Service) inCell() string { return orElse(s.Cell.ClientID, s.App.Name) }

func (s *Service) box(ctx context.Context, id int64) (Box, error) {
	b, err := store.One[Box](ctx, s.DB, boxes+`WHERE b.id=?`, id)
	if err != nil {
		return b, fault.Missing("Dieses Postfach", "This mailbox").With(err)
	}
	return b, nil
}

func (s *Service) boxes(ctx context.Context) (Boxes, error) {
	var out Boxes
	var err error
	if out.Boxes, err = store.All[Box](ctx, s.DB, boxes+`ORDER BY b.id`); err != nil {
		return out, err
	}
	have := map[string]bool{}
	for _, b := range out.Boxes {
		have[b.Address] = true
	}
	let := map[string]bool{}
	if as, err := s.Cell.Shared(ctx); err == nil {
		for _, a := range as {
			if let[a] = true; !have[a] {
				out.Free = append(out.Free, a)
			}
		}
	}
	if me := who.From(ctx); me.Admin && s.Cell.API != "" {
		var c cellBoxes
		if err := s.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err == nil && c.Host != "" {
			out.Make, out.Domain = true, c.Domain
			for _, b := range c.Shared {
				if !let[b.Address] && !have[b.Address] {
					out.Cell = append(out.Cell, CellBox{b.Name, b.Address})
				}
			}
		}
	}
	return out, nil
}

// cellBoxes is what this app needs of the platform's listMailboxes.
type cellBoxes struct {
	Host   string `json:"host"`
	Domain string `json:"domain"`
	Shared []struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	} `json:"shared"`
	MailApps []struct {
		Name string `json:"name"`
	} `json:"mailApps"`
}

type cellBoxIn struct {
	Address string `json:"address" jsonschema:"such as contact@example.com, or only contact"`
	Name    string `json:"name,omitempty" jsonschema:"the sender's name customers see; the company's when left out"`
}

// connectCellBox has the cell let the app into a shared mailbox, as the admin who asks, and reads it.
func (s *Service) connectCellBox(ctx context.Context, in cellBoxIn) (Box, error) {
	local, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(in.Address)), "@")
	if local == "" {
		return Box{}, badAddress()
	}
	address := ""
	if as, err := s.Cell.Shared(ctx); err == nil {
		for _, a := range as {
			if l, _, _ := strings.Cut(a, "@"); l == local {
				address = a
			}
		}
	}
	if address == "" {
		var c cellBoxes
		if err := s.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err != nil {
			if errors.Is(err, cell.ErrOff) {
				return Box{}, noCell()
			}
			return Box{}, err
		}
		for _, b := range c.Shared {
			if b.Name == local {
				address = b.Address
			}
		}
		if address == "" {
			var made struct {
				Address string `json:"address"`
			}
			if err := s.Cell.Call(ctx, http.MethodPost, "/v0/shared-mailboxes", map[string]any{"name": local, "description": orElse(in.Name, Title)}, &made); err != nil {
				return Box{}, err
			}
			address = made.Address
		}
		if err := s.Cell.Call(ctx, http.MethodPut, "/v0/shared-mailboxes/"+local+"/apps/"+s.inCell(), map[string]any{"sends": true}, nil); err != nil {
			return Box{}, err
		}
	}
	return s.keepBox(ctx, store.Set{"address": address, "name": orElse(in.Name, s.Company(ctx)), "place": "cell", "at": store.Now()})
}

func noCell() *fault.Fault {
	return fault.New(409, "no-cell-mail",
		"Hier gibt es keinen Mailserver der Zelle. | Er ist ausgeschaltet, oder diese App läuft ohne Zelle. | Verbinde ein Postfach bei deinem Anbieter, mit Adresse und Passwort.",
		"There is no mail server of the cell here. | It is switched off, or this app runs without a cell. | Connect a mailbox with your provider, with its address and password.").Then("connectBox")
}

func (s *Service) connectBox(ctx context.Context, in struct {
	Address  string       `json:"address"`
	Password string       `json:"password"`
	Name     string       `json:"name,omitempty" jsonschema:"the sender's name customers see; the company's when left out"`
	Login    string       `json:"login,omitempty" jsonschema:"where the login is not the address"`
	Provider string       `json:"provider,omitempty" jsonschema:"where the servers are not found by themselves: one of listProviders"`
	Account  string       `json:"account,omitempty" jsonschema:"what that provider asks for besides"`
	IMAP     *mail.Server `json:"imap,omitempty" jsonschema:"where the provider does not name its servers"`
	SMTP     *mail.Server `json:"smtp,omitempty"`
	Sure     bool         `json:"sure,omitempty" jsonschema:"the address is right as it stands, although it looks like a slip of the finger"`
}) (Box, error) {
	a := letter.Address(in.Address).Address
	if a == "" {
		return Box{}, badAddress()
	}
	// Asked before anything is tried: whoever owns the wrong address must not get the password.
	if meant, _ := letter.Meant(a); meant != "" && !in.Sure && in.IMAP == nil {
		return Box{}, fault.New(409, "address-meant", "Meinst du "+meant+"? | "+a+" ist nur einen Buchstaben davon entfernt. | Nimm die richtige Adresse, oder sag, dass sie so stimmt.", "Do you mean "+meant+"? | "+a+" is only one letter away from it. | Take the right address, or say that it is right as it stands.").With(errors.New(meant))
	}
	b := mail.Box{User: orElse(in.Login, a), Password: in.Password, Address: a}
	switch {
	case in.IMAP != nil && in.SMTP != nil:
		b.IMAP, b.SMTP = *in.IMAP, *in.SMTP
	case in.Provider != "":
		var err error
		if b.IMAP, b.SMTP, err = serversOf(in.Provider, in.Account); err != nil {
			return Box{}, err
		}
	default:
		var err error
		if b.IMAP, b.SMTP, err = mail.Find(ctx, a); err != nil {
			return Box{}, err
		}
	}
	if err := b.Check(ctx); err != nil {
		return Box{}, err
	}
	sealed, err := auth.Seal(s.Auth.Box(), in.Password)
	if err != nil {
		return Box{}, err
	}
	return s.keepBox(ctx, store.Set{"address": a, "name": orElse(in.Name, s.Company(ctx)), "place": "own", "imap": b.IMAP, "smtp": b.SMTP, "login": b.User, "password": sealed, "at": store.Now()})
}

func (s *Service) keepBox(ctx context.Context, set store.Set) (Box, error) {
	store.Note(ctx, "", set["address"].(string))
	id, err := store.One[int64](ctx, s.DB, `SELECT id FROM box WHERE address=?`, set["address"])
	if err == nil {
		err = s.DB.Update(ctx, "box", id, set)
	} else {
		// A number of its own, also when another mailbox was disconnected: what was read there is not this one's.
		if set["id"], err = store.One[int64](ctx, s.DB, `SELECT 1+max((SELECT coalesce(max(id),0) FROM box),(SELECT coalesce(max(box),0) FROM x_box))`); err != nil {
			return Box{}, err
		}
		id, err = s.DB.Insert(ctx, "box", set)
	}
	if err != nil {
		return Box{}, err
	}
	// Whatever was wrong with it before is over; the first look says how it is now.
	if _, _, err := s.DB.Exec(ctx, `INSERT INTO x_box (box) VALUES (?) ON CONFLICT(box) DO UPDATE SET fault='', read_at=''`, id); err != nil {
		return Box{}, err
	}
	// Read it right away, and learn from what is in it.
	if err := s.Jobs.Add(ctx, "readBox", itoa(id), boxJob{id}, time.Time{}); err != nil {
		return Box{}, err
	}
	if err := s.Jobs.Add(ctx, "learnMail", itoa(id), boxJob{id}, now().Add(5*time.Second)); err != nil {
		return Box{}, err
	}
	return s.box(ctx, id)
}

type boxJob struct {
	Box int64 `json:"box"`
}

// young: the cell made it, or let us in, only a moment ago, and its mail server may not know of that yet.
func (s *Service) young(b Box) bool {
	return b.Place == "cell" && now().Sub(store.Parse(b.At)) < 3*time.Minute
}

// mailbox opens the way into a box.
func (s *Service) mailbox(b Box) (*mail.Box, error) {
	if b.Place == "cell" {
		x, err := s.Cell.SharedBox(b.Address, b.Name)
		if errors.Is(err, cell.ErrOff) {
			return nil, noCell()
		}
		return x, err
	}
	x := &mail.Box{IMAP: b.IMAP, SMTP: b.SMTP, User: b.Login, Address: b.Address, Name: b.Name}
	return x, auth.Unseal(s.Auth.Box(), b.Password, &x.Password)
}

// boxFor is where an answer leaves from: the address they wrote to, else the first one.
func (s *Service) boxFor(ctx context.Context, r Request) (Box, error) {
	b, err := store.One[Box](ctx, s.DB, boxes+`ORDER BY b.id<>?, b.id LIMIT 1`, r.Box)
	if err == nil {
		return b, nil
	}
	if s.Demo {
		return Box{Address: "hallo@beispiel.example", Name: s.Company(ctx)}, nil
	}
	return b, fault.New(409, "no-box",
		"Es ist noch kein Postfach verbunden. | Ohne eines weiß ich nicht, von welcher Adresse die Antwort kommen soll. | Verbinde das Postfach, an das eure Kunden schreiben.",
		"No mailbox is connected yet. | Without one I do not know which address the answer should come from. | Connect the mailbox your customers write to.").Then("connectCellBox")
}

func (s *Service) ours(ctx context.Context) []string {
	l, _ := store.All[string](ctx, s.DB, `SELECT address FROM box`)
	if s.Cell.Post != nil {
		l = append(l, s.Cell.Post.Address)
	}
	return l
}

// readBoxes reads every mailbox, and stays with it until the next round, so an answer to new mail
// does not wait for a clock.
func (s *Service) readBoxes(ctx context.Context) error {
	if s.Demo {
		return nil
	}
	l, err := store.All[Box](ctx, s.DB, boxes)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 58*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, b := range l {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.watch(ctx, b, true)
		}()
	}
	wg.Wait()
	return nil
}

func (s *Service) readBox(ctx context.Context, in boxJob) error {
	b, err := s.box(ctx, in.Box)
	if err != nil {
		return nil // disconnected
	}
	s.watch(ctx, b, false)
	return nil
}

// watch reads a mailbox and notes how it went; stay: it waits for more until ctx ends.
func (s *Service) watch(ctx context.Context, b Box, stay bool) {
	got, err := s.read(ctx, b, stay)
	if ctx.Err() != nil {
		switch {
		case got.all:
			err = nil // the round is over, and nothing was left
		case got.mails > 0 || !errors.Is(ctx.Err(), context.DeadlineExceeded):
			return // there is more, and the next round goes on where this one was
		default:
			err = fault.New(504, "box-slow",
				"Aus dem Postfach "+b.Address+" kommt gerade nichts an. | Der Mailserver antwortet sehr langsam, oder eine einzelne Mail hält mich auf. Es geht nichts verloren. | Ich versuche es jede Minute wieder und gehe über die Mail hinweg, wenn sie mich noch einmal aufhält.",
				"Nothing is coming in from the mailbox "+b.Address+" right now. | The mail server answers very slowly, or a single mail is holding me up. Nothing gets lost. | I try again every minute, and step over the mail if it holds me up once more.")
		}
	}
	keep := context.WithoutCancel(ctx)
	if err != nil && s.young(b) {
		s.Log.Info("a new mailbox is not there yet", "address", b.Address, "error", err)
		if err := s.Jobs.Add(keep, "readBox", itoa(b.ID), boxJob{b.ID}, now().Add(5*time.Second)); err != nil {
			s.Log.Error("mailbox", "error", err)
		}
		return
	}
	was, said := "", "" // of a mailbox that was connected anew meanwhile, this says nothing any more
	if b.Fault != nil {
		was = b.Fault.Code
	}
	code := ""
	if err != nil {
		s.Log.Warn("reading a mailbox", "address", b.Address, "error", err)
		f := fault.Of(err)
		code = f.Code
		raw, _ := json.Marshal(f.Say(s.Lang()))
		said = string(raw)
		_, _, err = s.DB.Exec(keep, `INSERT INTO x_box (box,fault) SELECT id, ? FROM box WHERE id=? AND at=? ON CONFLICT(box) DO UPDATE SET fault=excluded.fault`, said, b.ID, b.At)
	} else {
		_, _, err = s.DB.Exec(keep, `INSERT INTO x_box (box,read_at) SELECT id, ? FROM box WHERE id=? AND at=? ON CONFLICT(box) DO UPDATE SET read_at=excluded.read_at, fault=''`, store.Now(), b.ID, b.At)
	}
	if err != nil {
		s.Log.Error("mailbox", "error", err)
	}
	if code != was {
		s.DB.Tell("box")
	}
	if code == "" && (was != "" || b.ReadAt == "") {
		if err := s.freed(keep, b); err != nil {
			s.Log.Error("answers that waited for a mailbox", "address", b.Address, "error", err)
		}
	}
}

// round is how far reading a mailbox came.
type round struct {
	mails int  // taken in, or stepped over
	all   bool // everything there was
}

func (s *Service) read(ctx context.Context, b Box, stay bool) (got round, err error) {
	defer func() {
		var no *imap.Error
		if errors.As(err, &no) && (no.Code == imap.ResponseCodeNonExistent || no.Code == imap.ResponseCodeNoPerm || strings.Contains(no.Text, "does not exist")) {
			err = unseen(b).With(err)
		}
	}()
	x, err := s.mailbox(b)
	if err != nil {
		return got, err
	}
	c, err := x.Open(ctx)
	if err != nil {
		return got, err
	}
	defer c.Close()
	fs, err := c.Folders()
	if err != nil {
		return got, err
	}
	inbox, sent := mail.Role(fs, "inbox"), mail.Role(fs, "sent")
	if inbox == "" {
		return got, unseen(b)
	}
	for {
		got.all = false
		for _, f := range []string{sent, inbox} { // ours first: an answer a colleague wrote elsewhere settles the question
			if f == "" {
				continue
			}
			n, err := s.folder(ctx, b, c, f, f == sent)
			if got.mails += n; err != nil {
				return got, err
			}
		}
		if got.all = true; !stay {
			return got, nil
		}
		if err := c.Wait(ctx, inbox, 50*time.Second); err != nil {
			return got, err
		}
	}
}

func unseen(b Box) *fault.Fault {
	return fault.New(404, "no-inbox",
		"Ich sehe das Postfach "+b.Address+" nicht mehr. | Die App darf es in der Zelle nicht mehr lesen, oder es wurde entfernt. | Verbinde es neu.",
		"I no longer see the mailbox "+b.Address+". | The app may no longer read it in the cell, or it was removed. | Connect it again.").Then("connectCellBox")
}

// place is how far a folder is read, and the mail being read right now.
type place struct {
	mail.Place
	UID   uint32 `json:"uid"`
	Tries int    `json:"tries"` // how often reading it was begun
}

// mostBegun is how often one mail may end the reading, by its size or by what stands in it.
const mostBegun = 2

// folder takes in what came to a folder, and says how many that were. One after another: a mail can have
// many megabytes, and what was taken in stays so.
func (s *Service) folder(ctx context.Context, b Box, c *mail.Conn, folder string, sent bool) (n int, err error) {
	p, err := store.One[place](ctx, s.DB, `SELECT valid, next, uid, tries FROM x_place WHERE box=? AND folder=?`, b.ID, folder)
	if err != nil && !errors.Is(err, store.ErrNone) {
		return 0, err
	}
	// What came in the last days before we were here may still be open; older mail is only learned from.
	heads, at, err := c.Since(folder, p.Place, now().AddDate(0, 0, -3))
	if err != nil {
		return 0, err
	}
	for _, h := range heads {
		tries := 0
		if h.UID == p.UID && at.Valid == p.Valid {
			tries = p.Tries
		}
		// Noted before it is opened: whatever happens next, even the end of this program, is on record.
		here := place{Place: mail.Place{Valid: at.Valid, Next: h.UID}, UID: h.UID, Tries: tries + 1}
		if err := s.place(ctx, b, folder, here); err != nil {
			return n, err
		}
		if tries >= mostBegun {
			s.Log.Warn("a mail that stops the reading", "address", b.Address, "uid", h.UID)
			err = s.unread(ctx, b, h, sent || tries > mostBegun) // the third time not even its head is looked at
		} else {
			err = s.readOne(ctx, b, c, h, sent)
			if errors.Is(err, errHungUp) && ctx.Err() == nil {
				here.Tries-- // the line broke, that says nothing about the mail
				return n, errors.Join(err, s.place(ctx, b, folder, here))
			}
		}
		if err != nil {
			return n, err
		}
		if err := s.place(ctx, b, folder, place{Place: mail.Place{Valid: at.Valid, Next: h.UID + 1}}); err != nil {
			return n, err
		}
		n++
	}
	return n, s.place(ctx, b, folder, place{Place: at})
}

var errHungUp = errors.New("the mail server hung up")

var parse = mail.Parse // a test has one that never ends

func (s *Service) readOne(ctx context.Context, b Box, c *mail.Conn, h mail.Raw, sent bool) error {
	raws, err := c.Read([]uint32{h.UID})
	if err != nil {
		return errors.Join(errHungUp, fault.New(502, "box-broke",
			"Die Verbindung zum Postfach "+b.Address+" ist abgebrochen. | | Ich versuche es jede Minute wieder, du musst nichts tun.",
			"The connection to the mailbox "+b.Address+" broke off. | | I try again every minute, there is nothing for you to do.").With(err))
	}
	for _, r := range raws {
		m, err := parse(r.Body)
		if err != nil {
			s.Log.Warn("a mail nobody can read", "address", b.Address, "uid", r.UID, "error", err)
			return s.unread(ctx, b, h, sent)
		}
		if r.Cut { // its text is here, its files are not
			m.Files = append(m.Files, mail.Attachment{Name: words.T{De: "die Dateien (die Mail hat über 40 MB)", En: "the files (the mail has more than 40 MB)"}.In(s.Lang())})
		}
		m.At = when(m.At, r.At)
		if err := s.mailCame(ctx, b, m, sent); err != nil {
			return err
		}
	}
	return nil
}

// when is the time a mail counts from. Its sender writes the date into it: within a week of the day our mail
// server got it that is right, else someone's clock is wrong, or they want to stand first in line.
func when(says, got time.Time) time.Time {
	if says.IsZero() || says.After(now()) || !got.IsZero() && says.Before(got.AddDate(0, 0, -7)) {
		return got
	}
	return says
}

// unread steps over a mail nobody here can open, and tells a person that it lies in the mailbox. blind:
// without a word, since there is nothing in it for anyone, or its head alone does harm.
func (s *Service) unread(ctx context.Context, b Box, h mail.Raw, blind bool) error {
	if blind {
		return nil
	}
	m, err := mail.Parse(h.Body)
	ours := s.ours(ctx)
	if err != nil || m.Returned != nil || letter.Sort(m, ours, false) != letter.Request || s.knows(ctx, m) {
		return nil
	}
	m.At = when(m.At, h.At)
	c := came{who: letter.Customer(m, ours), phone: letter.Left(m, ours), box: b.ID, channel: ByMail, subject: m.Subject, id: m.ID, at: m.At, doubtful: letter.Doubtful(m, ours), form: letter.Form(m, ours), shut: true,
		lost: []string{words.T{De: "der ganze Inhalt", En: "all of it"}.In(s.Lang())}}
	if c.who.Address == "" && c.phone == "" {
		return nil
	}
	return s.act(ctx, "receive", words.T{De: "Mail bekommen", En: "Got a mail"}, func(ctx context.Context) error {
		_, err := s.open(ctx, c)
		return err
	})
}

func (s *Service) place(ctx context.Context, b Box, folder string, p place) error {
	_, _, err := s.DB.Exec(ctx, `INSERT INTO x_place (box,folder,valid,next,uid,tries) VALUES (?,?,?,?,?,?) ON CONFLICT(box,folder) DO UPDATE SET valid=excluded.valid, next=excluded.next, uid=excluded.uid, tries=excluded.tries`, b.ID, folder, p.Valid, p.Next, p.UID, p.Tries)
	return err
}

// mailCame takes in one mail: from a customer, or an answer someone here wrote in their mail program.
func (s *Service) mailCame(ctx context.Context, b Box, m mail.Mail, sent bool) error {
	if s.knows(ctx, m) {
		return nil
	}
	err := s.takeMail(ctx, b, m, sent, false)
	if err != nil && s.knows(ctx, m) {
		return nil // another reader was faster: a mailbox just connected, or a mail to two of our addresses
	}
	return err
}

func (s *Service) knows(ctx context.Context, m mail.Mail) bool {
	if m.ID == "" {
		return false
	}
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM message WHERE mail_id=?`, m.ID)
	return err == nil && n > 0
}

func (s *Service) takeMail(ctx context.Context, b Box, m mail.Mail, sent, junk bool) error {
	if m.Returned != nil {
		return s.returned(ctx, m)
	}
	ours := s.ours(ctx)
	if took, err := s.fromOutside(ctx, m, ours, sent); err != nil || took {
		return err
	}
	belongs, answers, err := s.belongs(ctx, m, ours)
	if err != nil {
		return err
	}
	if sent {
		if belongs == 0 {
			return nil // to someone we do not know from here
		}
		return s.act(ctx, "answeredElsewhere", words.T{De: "Im Mailprogramm beantwortet", En: "Answered in a mail program"}, func(ctx context.Context) error {
			return s.answeredElsewhere(ctx, belongs, m)
		})
	}
	kind := letter.Sort(m, ours, answers)
	switch kind {
	case letter.Own:
		return nil
	case letter.AutoReply:
		return nil // nobody is asking
	case letter.Bounce:
		if !answers { // only our own mail servers and whoever got the answer know what it answers
			return nil
		}
		return s.bounced(ctx, belongs, m)
	}
	// Someone else answers a mail that was sent on to them: the answer is for them, in a request of their own.
	if belongs != 0 {
		if r, err := s.request(ctx, belongs); err == nil && r.Email != "" && !strings.EqualFold(r.Email, letter.Customer(m, ours).Address) {
			belongs = 0
		}
	}
	c := came{who: letter.Customer(m, ours), phone: letter.Left(m, ours), box: b.ID, channel: ByMail, subject: m.Subject, text: m.Text, signature: m.Signature, quote: m.Quote, id: m.ID, refs: append(append([]string{}, m.References...), m.InReplyTo...), at: m.At, request: belongs, doubtful: letter.Doubtful(m, ours) || junk, junk: junk, form: letter.Form(m, ours)}
	if c.who.Address == "" && c.phone == "" {
		return nil
	}
	for _, w := range append(append([]mail.Who{}, m.To...), m.Cc...) {
		if a := letter.Address(w.Address).Address; a != "" && !strings.EqualFold(a, c.who.Address) && !slices.ContainsFunc(ours, func(o string) bool { return strings.EqualFold(o, a) }) && len(c.cc) < mostCopies {
			c.cc = append(c.cc, mail.Who{Name: first(w.Name, 80), Address: strings.ToLower(a)})
		}
	}
	switch {
	case kind == letter.Newsletter:
		c.aside = words.T{De: "Ein Rundschreiben", En: "Sent to many"}.Both()
	case belongs == 0 && len(gate.Signs(m.Subject+"\n"+m.Text)) == 0 && s.never(ctx, c.who.Address, letter.OfSite(m, ours)):
		c.aside, c.never = words.T{De: "Von hier kam noch nie eine Anfrage", En: "Never a request from here"}.Both(), true
	}
	c.files, c.lost = s.keepFiles(ctx, m)
	return s.act(ctx, "receive", words.T{De: "Mail bekommen", En: "Got a mail"}, func(ctx context.Context) error {
		_, err := s.open(ctx, c)
		return err
	})
}

// keepFiles keeps what is attached to a mail, and names what could not be kept.
func (s *Service) keepFiles(ctx context.Context, m mail.Mail) (kept []int64, lost []string) {
	for _, i := range m.Invites { // what stands in it reaches neither a model nor the rule that looks for what goes to a person
		lost = append(lost, first(words.T{De: "Termin: ", En: "Invitation: "}.In(s.Lang())+i.Title, 120))
	}
	for _, f := range m.Files {
		if len(f.Data) == 0 || len(kept) == 20 {
			lost = append(lost, first(f.Name, 120))
			continue
		}
		x, err := s.Files.Put(ctx, f.Name, strings.NewReader(string(f.Data)))
		if err != nil {
			s.Log.Warn("an attachment was not kept", "name", f.Name, "error", err)
			lost = append(lost, first(f.Name, 120))
			continue
		}
		kept = append(kept, x.ID)
	}
	return kept, lost
}

// never: a person here said more than once that what this address sends is no request, and nothing
// else ever came from it. One look by a person brings any of it back. What others sent in its name does not count.
func (s *Service) never(ctx context.Context, address string, site bool) bool {
	if address == "" {
		return false
	}
	type seen struct {
		Aside int `json:"aside"`
		Other int `json:"other"`
	}
	n, err := store.One[seen](ctx, s.DB, `SELECT count(*) FILTER (WHERE r.state='aside' AND r.no_by<>'' AND (?2 OR NOT EXISTS (SELECT 1 FROM message m WHERE m.request=r.id AND m.via IN ('doubt','junk','form')))) AS aside, count(*) FILTER (WHERE r.state<>'aside') AS other FROM request r JOIN customer c ON c.id=r.customer WHERE c.email=?1`, strings.ToLower(address), site)
	return err == nil && n.Aside >= 2 && n.Other == 0
}

// belongs finds the request a mail goes on with: what it answers, the number in its subject, or
// the same person writing about the same thing within two weeks. answers: it answers a mail of ours.
func (s *Service) belongs(ctx context.Context, m mail.Mail, ours []string) (id int64, answers bool, err error) {
	for _, a := range letter.Answers(m) {
		type hit struct {
			Request int64  `json:"request"`
			Dir     string `json:"dir"`
		}
		h, err := store.One[hit](ctx, s.DB, `SELECT request, dir FROM message WHERE mail_id=?`, a)
		if err == nil {
			return h.Request, h.Dir == "out", nil
		}
		if !errors.Is(err, store.ErrNone) {
			return 0, false, err
		}
	}
	if letter.Doubtful(m, ours) || letter.Form(m, ours) {
		return 0, false, nil // its sender proves nothing, and a number is easily guessed
	}
	from := letter.Customer(m, ours).Address
	for _, n := range letter.Numbers(m.Subject) {
		// A number alone proves little: it has to be theirs.
		if x, err := store.One[int64](ctx, s.DB, `SELECT CASE r.joined WHEN 0 THEN r.id ELSE r.joined END FROM request r JOIN customer c ON c.id=r.customer WHERE r.id=? AND c.email=?`, n, from); err == nil {
			return x, true, nil
		}
	}
	if sub := letter.Subject(m.Subject); sub != "" {
		if x, err := store.One[int64](ctx, s.DB, `SELECT r.id FROM request r JOIN customer c ON c.id=r.customer WHERE c.email=? AND r.subject=? AND r.channel='mail' AND r.state<>'aside' AND r.last_at>? ORDER BY r.id DESC LIMIT 1`, from, sub, store.Time(m.At.AddDate(0, 0, -14))); err == nil {
			return x, false, nil
		}
	}
	return 0, false, nil
}

// answeredElsewhere: a colleague answered from their own mail program.
func (s *Service) answeredElsewhere(ctx context.Context, id int64, m mail.Mail) error {
	r, err := s.request(ctx, id)
	if err != nil {
		return err
	}
	note(ctx, r)
	if _, err := s.DB.Insert(ctx, "message", store.Set{"request": r.ID, "dir": "out", "author": "person", "by_name": m.From.Name, "via": "mail", "text": m.Text, "signature": m.Signature, "subject": m.Subject, "mail_id": m.ID,
		"refs": append(append([]string{}, m.References...), m.InReplyTo...), "topic": r.Topic, "state": "sent", "at": store.Time(m.At)}); err != nil {
		return err
	}
	set := store.Set{"last_at": store.Time(m.At)}
	if r.WaitsSince != "" && r.WaitsSince <= store.Time(m.At) {
		set["waits_since"], set["state"] = "", Waiting
		if r.AnsweredAt == "" {
			set["answered_at"] = store.Time(m.At)
		}
		if err := s.Desk.Drop(ctx, ref(r.ID), ""); err != nil {
			return err
		}
		if _, err := s.Jobs.Drop(ctx, "work", itoa(r.ID)); err != nil {
			return err
		}
	}
	return s.DB.Update(ctx, "request", r.ID, set)
}

// bounced: a mail server says in its own words that an answer of ours did not arrive.
func (s *Service) bounced(ctx context.Context, id int64, m mail.Mail) error {
	x, err := store.One[Message](ctx, s.DB, `SELECT * FROM message WHERE request=? AND dir='out' AND state='sent' ORDER BY id DESC LIMIT 1`, id)
	if err != nil {
		return nil // nothing of ours
	}
	r, err := s.request(ctx, id)
	if err != nil {
		return err
	}
	return s.cameBack(ctx, x, Back{Why: "refused", To: r.Email, Raw: first(m.Text, 400)})
}
