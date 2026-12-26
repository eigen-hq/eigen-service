package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/letter"
)

// A mail server takes some letters of real people for spam, and nobody looks into that folder of a mailbox the agent
// reads. So the agent looks through it and takes in what a person wrote (S-111). The rest stays where it is, and nothing
// of it is kept here. An answer to a mail from there always waits for a person.

// junked marks a mail the mail server had put with the spam. Its sender proves no more than a doubtful one's.
const junked = "junk"

const mostJunk = 40 // so many are read in one look, the newest

// Meant are the mails in the spam folder a person wrote to the company.
type Meant struct {
	Real []int `json:"real" jsonschema:"the numbers of the mails in which a person wants something from this company: a question, an order, a complaint, a cancellation, an answer to it. Never advertising, offers to sell something, newsletters, alleged invoices, parcels, prizes, inheritances, or anything that wants a password, a payment or a click. Empty when there is none"`
}

// readJunk looks through the spam folder of every mailbox.
func (s *Service) readJunk(ctx context.Context) error {
	if s.Demo {
		return nil
	}
	l, err := store.All[Box](ctx, s.DB, boxes)
	if err != nil {
		return err
	}
	for _, b := range l {
		if err := s.junk(ctx, b); err != nil { // a mailbox that does not answer says so where it is read
			s.Log.Info("looking through the spam folder", "address", b.Address, "error", err)
		}
	}
	return nil
}

// spam finds the folder; servers that do not mark it in a shared mailbox call it this, too.
func spam(fs []mail.Folder) string {
	if f := mail.Role(fs, "junk"); f != "" {
		return f
	}
	i := slices.IndexFunc(fs, func(f mail.Folder) bool {
		return f.Role == "" && strings.EqualFold(f.Name[strings.LastIndexAny(f.Name, "/.")+1:], "junk mail")
	})
	if i < 0 {
		return ""
	}
	return fs[i].Name
}

func (s *Service) junk(ctx context.Context, b Box) error {
	x, err := s.mailbox(b)
	if err != nil {
		return err
	}
	c, err := x.Open(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	fs, err := c.Folders()
	if err != nil {
		return err
	}
	folder := spam(fs)
	if folder == "" {
		return nil
	}
	p, err := store.One[place](ctx, s.DB, `SELECT valid, next, uid, tries FROM x_place WHERE box=? AND folder=?`, b.ID, folder)
	if err != nil && !errors.Is(err, store.ErrNone) {
		return err
	}
	heads, at, err := c.Since(folder, p.Place, now().AddDate(0, 0, -3))
	if err != nil {
		return err
	}
	ours := s.ours(ctx)
	var take, look []uint32
	for _, h := range heads {
		m, err := parse(h.Body)
		if err != nil || m.Returned != nil || letter.Sort(m, ours, false) != letter.Request || s.knows(ctx, m) {
			continue
		}
		if s.trusted(ctx, m, ours) {
			take = append(take, h.UID)
		} else {
			look = append(look, h.UID)
		}
	}
	bring := func(uids []uint32) error {
		for _, uid := range uids {
			raws, err := c.Read([]uint32{uid})
			if err != nil {
				return err
			}
			for _, r := range raws {
				m, err := parse(r.Body)
				if err != nil || s.knows(ctx, m) {
					continue
				}
				m.At = when(m.At, r.At)
				if err := s.takeMail(ctx, b, m, false, true); err != nil && !s.knows(ctx, m) {
					return err
				}
			}
		}
		return nil
	}
	if err := bring(take); err != nil { // first, so that they wait for no model
		return err
	}
	look = look[max(0, len(look)-mostJunk):]
	ready := s.AI.Ready()
	if ready && len(look) > 0 {
		real, err := s.meantForUs(ctx, c, look)
		if err != nil {
			return err // read once more next time
		}
		if err := bring(real); err != nil {
			return err
		}
	}
	if !ready && len(look) > 0 {
		return nil // whoever nobody here knows waits until there is somebody to read them
	}
	return s.place(ctx, b, folder, place{Place: at})
}

// trusted: they answer us, or were customers before.
func (s *Service) trusted(ctx context.Context, m mail.Mail, ours []string) bool {
	if id, answers, err := s.belongs(ctx, m, ours); err == nil && id != 0 && answers {
		return true
	}
	n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM request r JOIN customer c ON c.id=r.customer WHERE c.email=? AND r.state<>'aside'`, letter.Customer(m, ours).Address)
	return err == nil && n > 0
}

// meantForUs has a model read the beginnings of these mails, all at once, and answers those a person wrote to us.
func (s *Service) meantForUs(ctx context.Context, c *mail.Conn, uids []uint32) (out []uint32, err error) {
	var b strings.Builder
	for i, uid := range uids {
		raws, err := c.Read([]uint32{uid})
		if err != nil {
			return nil, err
		}
		for _, r := range raws {
			if m, err := parse(r.Body); err == nil {
				fmt.Fprintf(&b, "<%d>\nFrom: %s <%s>\nSubject: %s\n%s\n\n", i+1, first(m.From.Name, 80), first(m.From.Address, 120), first(m.Subject, 150), first(m.Text, 500))
			}
		}
	}
	h, err := s.house(ctx)
	if err != nil {
		return nil, err
	}
	x, err := ai.Ask[Meant](s.auto(ctx), s.AI, ai.Req{What: "junk", Max: 800, Msgs: []ai.Msg{
		{Role: "system", Text: "The mail server of " + s.Company(ctx) + " put these mails with the spam. Most of them are. You find those a person wrote who wants something from the company, so that nobody waits for an answer in vain. " + orElse(h.About, "") + "\n" + warning},
		{Role: "user", Text: b.String()}}})
	if err != nil {
		return nil, err
	}
	for i, uid := range uids {
		if slices.Contains(x.Real, i+1) {
			out = append(out, uid)
		}
	}
	return out, nil
}
