package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
	"github.com/eigen-hq/eigen-service/internal/letter"
	"github.com/eigen-hq/eigen-service/internal/proof"
)

// One sentence fills a form (S-119): what somebody would tell a colleague stands in its fields while they type. Code
// reads it, so it is there at once and also while no model answers, and only what is said for sure counts: a field that
// stays empty is filled in by hand, one with somebody else's name in it may not be noticed.

func (s *Service) formOps() {
	name := form.Field{Name: "name", About: "the customer's name as it was said: first and last name, or Herr or Frau with the last name. Not a colleague who calls back, and nothing where nobody is named"}
	s.Fills(
		form.Form{Name: "call", About: "A customer rang or stood in the shop. A colleague notes who it was and what about.", Fields: []form.Field{name}, Rules: s.readCall, Rest: s.whoItIs},
		form.Form{Name: "message", About: "A colleague says which customer is to hear what.", Fields: []form.Field{name}, Rules: s.readWhom, Rest: s.whoItIs},
		form.Form{Name: "notice", About: "What customers should know for a while.", Rules: s.readNotice, Rest: s.sinceToday},
		form.Form{Name: "topic", About: "Something customers may be told whenever they ask about it.", Rules: s.readTopic, Fields: []form.Field{
			{Name: "title", About: "what they ask about, as the heading over it: one or two words, such as Vouchers, Opening hours, Repairs"}}},
	)
}

var (
	// A name begins where somebody is said to have called or is written to, or stands first and something about them follows.
	aName    = `(\p{Lu}[\p{L}'’\-]+(?:\s+(?:von|van|de|zu|der|den|di|da))*(?:\s+\p{Lu}[\p{L}'’\-]+){1,2})`
	titled   = regexp.MustCompile(`(?:^|[^\p{L}])((?:Herrn?|Frau|Familie|Mr|Mrs|Ms|Miss)\.?\s+(?:Dr\.\s+|Prof\.\s+)*\p{Lu}[\p{L}'’\-]+(?:\s+\p{Lu}[\p{L}'’\-]+)?)`)
	leads    = regexp.MustCompile(`^\s*` + aName + `(?:\s*[:(]|\s*,?\s+(?:\+?\d|\S+@|(?:sein|ihr|er|sie|möchte|fragt|will|braucht|hat|hätte|ruft|rief|bittet|kommt|war|wegen|wartet|sucht|meldet|his|her|he|she|they|wants|asks|needs|has|called|rang|is|was)(?:e|en|em|er)?(?:[^\p{L}]|$)))`)
	named1   = regexp.MustCompile(`(?:(?i:angerufen hat|(?:an)?ruf von|rückruf an|call from|call back|spoke to|schreib(?:e|en)?(?: bitte)?(?: an)?|sag(?:e|en)?(?: bitte)?|schick(?:e|en)?(?: bitte)?|write(?: to)?|tell|text))\s+` + aName)
	alone1   = regexp.MustCompile(`^\s*(\p{Lu}[\p{L}'’\-]+)\s*,\s*(?:\+?\d|\S+@)`)
	noPerson = regexp.MustCompile(`^(?i:(?:kund(?:e|in|en)|ein|eine|einer|der|die|das|jemand|anruf|rückruf|bitte|frage|bestellung|lieferung|customer|someone|somebody|a|the|call|order|please)\s+)`)
	byTitle  = regexp.MustCompile(`^(?i:herrn?|frau|familie|mr|mrs|ms|miss)\.?\s`)
	hurries  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])((?:es |das )?eilt(?: sehr)?|(?:sehr )?dringend|(?:ist )?eilig|so schnell wie möglich|(?:it is |it's )?urgent|asap|as soon as possible)(?:[^\p{L}]|$)`)
	negated  = regexp.MustCompile(`^(?i:\s+(?:nicht|not)(?:[^\p{L}]|$))`)
	noHurry  = regexp.MustCompile(`(?i)\b(?:nicht|kein(?:e|er|en)?|not|no)\s+(?:so |sehr |that |very )?$`)
)

// whole says whether a name stands in a text as such, and where. Umlauts and case count as people type them.
func whole(text, name string) string {
	src, n := []rune(text), []rune(strings.ToLower(strings.TrimSpace(name)))
	low := []rune(strings.ToLower(text))
	if len(n) == 0 || len(low) != len(src) {
		return ""
	}
	for i := 0; i+len(n) <= len(low); i++ {
		if slices.Equal(low[i:i+len(n)], n) && (i == 0 || !unicode.IsLetter(low[i-1])) && (i+len(n) == len(low) || !unicode.IsLetter(low[i+len(n)])) {
			return string(src[i : i+len(n)])
		}
	}
	return ""
}

// readWhom reads whom a sentence is about: the name, the address and the number it names. Two are no answer.
func (s *Service) readWhom(ctx context.Context, r *form.Reading) error {
	ours, err := store.All[Box](ctx, s.DB, boxes)
	if err != nil {
		return err
	}
	mails := slices.DeleteFunc(form.Mails(r.Words), func(a string) bool {
		return slices.ContainsFunc(ours, func(b Box) bool { return strings.EqualFold(b.Address, a) })
	})
	if len(mails) == 1 {
		r.Said("email", strings.ToLower(mails[0]), mails[0])
	}
	if l := form.Phones(r.Words, r.Today); len(l) == 1 && !letter.Lacks(l[0].Number, false) {
		r.Said("phone", l[0].Number, l[0].Number)
	}
	for _, re := range []*regexp.Regexp{titled, named1, leads, alone1} {
		m := re.FindStringSubmatch(r.Words)
		if m == nil || noPerson.MatchString(m[1]+" ") {
			continue
		}
		name := strings.Join(strings.Fields(m[1]), " ")
		if mate, err := s.named(ctx, name, ""); err != nil {
			return err
		} else if mate == "" || strings.Contains(name, " ") { // else a colleague
			r.Said("name", strings.Replace(name, "Herrn ", "Herr ", 1), m[1])
		}
		break
	}
	if !r.Knows("name") {
		return nil // a model may still read one, and then the number alone says nothing: see Rest
	}
	return s.whoItIs(ctx, r)
}

// whoItIs finds whom we know already by address, number or name. Two who fit are nobody, and a number under another
// name is somebody else's, too (S-124).
func (s *Service) whoItIs(ctx context.Context, r *form.Reading) error {
	if r.Knows("to") || r.Words == "" {
		return nil
	}
	all, err := store.All[Customer](ctx, s.DB, `SELECT * FROM customer WHERE name<>'' OR email<>'' OR phone<>'' ORDER BY id DESC LIMIT 5000`)
	if err != nil {
		return err
	}
	only := func(fits func(Customer) string) (one int64, quote string) {
		for _, c := range all {
			if q := fits(c); q != "" && one != 0 {
				return 0, ""
			} else if q != "" {
				one, quote = c.ID, q
			}
		}
		return one, quote
	}
	mail, _ := r.Get("email").(string)
	phone, _ := r.Get("phone").(string)
	name, _ := r.Get("name").(string)
	when := func(ok bool, q string) string {
		if ok {
			return q
		}
		return ""
	}
	id, quote := only(func(c Customer) string { return when(mail != "" && strings.EqualFold(c.Email, mail), mail) })
	if mail != "" && id == 0 {
		return nil // a new address is somebody new
	}
	if id == 0 && phone != "" {
		id, quote = only(func(c Customer) string {
			return when(sameLine(c.Phone, phone) && (name == "" || c.Name != "" && !another(name, c.Name)), phone)
		})
	}
	if id == 0 {
		id, quote = only(func(c Customer) string {
			if !strings.Contains(strings.TrimSpace(c.Name), " ") {
				return ""
			}
			return when(!another(name, c.Name), orElse(whole(r.Words, c.Name), when(strings.EqualFold(c.Name, name), name)))
		})
	}
	why := words.T{}
	if f := strings.Fields(name); id == 0 && len(f) > 1 && byTitle.MatchString(name) {
		last := f[len(f)-1]
		id, _ = only(func(c Customer) string {
			g := strings.Fields(c.Name)
			return when(len(g) > 1 && strings.EqualFold(g[len(g)-1], last), last)
		})
		why = words.T{De: "sonst heißt niemand so", En: "nobody else has that name"}
	}
	if id == 0 {
		return nil
	}
	who, err := store.One[Known](ctx, s.DB, knownAs+` WHERE c.id=?`, id)
	if err != nil {
		return err
	}
	if mail != "" && another(name, who.Name) { // an address is one person's here; they see whose, and the name they gave stays
		why = words.T{De: "die Mailadresse gehört zu " + who.Name, En: "the mail address belongs to " + who.Name}
	}
	if why.De != "" {
		r.Assume("to", who, why)
	} else {
		r.Said("to", who, quote)
	}
	return nil
}

// sameLine: two ways to write one number, with or without the country.
func sameLine(a, b string) bool {
	bare := func(s string) string {
		d := strings.TrimLeft(strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, s), "0")
		if s = strings.TrimSpace(s); strings.HasPrefix(s, "+") || strings.HasPrefix(s, "00") {
			d = strings.TrimLeft(strings.TrimPrefix(d, "49"), "0")
		}
		return d
	}
	x := bare(a)
	return len(x) > 5 && x == bare(b)
}

// readCall reads a note of a call: who called, who calls back and by when, and whether it hurries or is settled.
func (s *Service) readCall(ctx context.Context, r *form.Reading) error {
	if err := s.readWhom(ctx, r); err != nil {
		return err
	}
	who, _ := r.Get("name").(string)
	if k, ok := r.Get("to").(Known); ok {
		who += " " + k.Name
	}
	owner, on, why, err := s.callBack(ctx, r.Words, who)
	if err != nil {
		return err
	}
	if why == "" && s.settledNote(r.Words) {
		r.Said("settled", true, r.Words)
	}
	back := "" // the sentence that says who calls back
	for _, line := range sentence.FindAllString(r.Words, -1) {
		if back == "" && wantsBack.MatchString(line) {
			back = strings.TrimSpace(line)
		}
	}
	r.Said("calls", why != "", back)
	if owner != "" {
		r.Said("owner", owner, back)
	}
	if on != "" {
		r.Said("due", on, back)
	}
	if at := hurries.FindStringSubmatchIndex(r.Words); at != nil && !noHurry.MatchString(r.Words[:at[2]]) && !negated.MatchString(r.Words[at[3]:]) {
		r.Said("urgent", true, r.Words[at[2]:at[3]])
	}
	return nil
}

// readNotice reads the days a notice names.
func (s *Service) readNotice(_ context.Context, r *form.Reading) error {
	from, to := s.daysIn(r.Words)
	quote := r.Words
	if l := proof.Spans(r.Words, now().In(s.Config.Zone)); len(l) > 0 {
		quote = l[0].Text
	}
	if from != "" {
		r.Said("starts", from, quote)
	}
	if to != "" {
		r.Said("ends", to, quote)
	}
	return nil
}

func (s *Service) sinceToday(_ context.Context, r *form.Reading) error {
	r.Assume("starts", s.today0(), words.T{De: "kein Tag genannt", En: "no day was named"})
	return nil
}

var (
	small    = regexp.MustCompile(`^(?i:ein(?:e|en|em|er|es)?|der|die|das|den|dem|des|wir|ihr|ich|du|sie|er|es|man|euer|eure|unser(?:e|en|em|er|es)?|mein(?:e|en)?|kein(?:e|en)?|alle|jede[nrs]?|bei|für|zum|zur|mit|ohne|auf|an|am|im|in|ab|bis|von|vom|nach|vor|wer|was|wenn|wie|wo|ja|nein|bitte|gibt|pro|the|a|an|we|you|our|your|their|all|every|for|with|without|on|in|at|from|to|if|when|who|what|there|yes|no|please|it|they)$`)
	noTopic  = regexp.MustCompile(`^(?i:uhr|euro|eur|cent|prozent|tage?n?|wochen?|monate?n?|jahre?n?|stunden?|minuten?|kunden?|montags?|dienstags?|mittwochs?|donnerstags?|freitags?|samstags?|sonntags?|januar|februar|märz|april|mai|juni|juli|august|september|oktober|november|dezember)$`)
	wordOnly = regexp.MustCompile(`\p{L}[\p{L}\-]*`)
)

// readTopic takes the first thing a sentence is about for the name of its topic, as "Eine Gravur kostet 33 €" is about
// engraving, until a model knows better. Only in German does a thing show itself by its capital letter. A topic that is
// named in it is there already.
func (s *Service) readTopic(ctx context.Context, r *form.Reading) error {
	all, err := store.All[Topic](ctx, s.DB, `SELECT * FROM topic ORDER BY id`)
	if err != nil {
		return err
	}
	// What a sentence names first is what it is about: "a bell with engraving" belongs to the bells.
	title, quote, at := "", "", len(r.Words)
	for _, t := range all {
		if q := whole(r.Words, t.Title); q != "" {
			if i := strings.Index(r.Words, q); i < at || i == at && len(q) > len(quote) {
				title, quote, at = t.Title, q, i
			}
		}
	}
	if title != "" {
		r.Said("title", title, quote)
		return nil
	}
	if s.Lang() != "de" {
		return nil
	}
	for _, w := range wordOnly.FindAllString(r.Words, -1) {
		if unicode.IsUpper([]rune(w)[0]) && len([]rune(w)) > 2 && !small.MatchString(w) && !noTopic.MatchString(w) {
			r.Guess("title", w, w)
			break
		}
	}
	return nil
}
