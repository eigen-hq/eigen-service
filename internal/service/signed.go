package service

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

// greeting are the closing words people type, in the languages we close in ourselves.
var greeting = regexp.MustCompile(`(?i)^([^.!?]{0,24}(gr(ü|ue)(ß|ss)|regards|sincerely|wishes|salutations|saludos?|saluti|groet|cumprimentos|saygılar)|(lg|vg|mfg|bg|cheers|ciao|tschüss|cordialement|pozdr|atenciosamente|sevgiler))`)

// yours is what stands before one's name instead of a greeting.
var yours = regexp.MustCompile(`(?i)^(deine?|eure?|euer|ihre?|yours?)$`)

// signed says what a person's words end with already: closing words, their name, the company's.
func signed(text, name, house string) (greets, named, housed bool) {
	var l []string
	for _, x := range strings.Split(text, "\n") {
		if x = strings.Trim(x, " \t\r,.!-–"); x != "" {
			l = append(l, x)
		}
	}
	last := func() string {
		if len(l) == 0 {
			return ""
		}
		return l[len(l)-1]
	}
	if housed = house != "" && strings.EqualFold(last(), house); housed {
		l = l[:len(l)-1]
	}
	for _, n := range []string{name, strings.Split(name, " ")[0]} {
		at := len(last()) - len(n)
		if n == "" || at < 0 || !strings.EqualFold(last()[at:], n) {
			continue
		}
		switch before := strings.TrimRight(last()[:at], " ,-–"); {
		case before == "":
			l, named = l[:len(l)-1], true
		case greeting.MatchString(before) && at > len(before), yours.MatchString(before):
			return true, true, housed
		}
		break
	}
	return len(last()) <= 60 && !strings.ContainsAny(last(), ".!?") && greeting.MatchString(last()), named, housed
}

// way is the line that leads back to the conversation, for whoever asked on the page: until an answer comes
// they may have closed it. Nobody gets one who wrote a mail last, since what we answer to that does not stand
// there (see asked).
func (s *Service) way(ctx context.Context, r Request) string {
	if r.Channel != ByPage || r.Token == "" {
		return ""
	}
	if until, err := s.parted(ctx, r); err != nil || until != "" {
		return ""
	}
	ms, err := s.messages(ctx, r.ID)
	if err != nil || !onPage(ms) || slices.ContainsFunc(ms, func(m Message) bool { return len(m.Cc) > 0 }) {
		return "" // whoever gets a copy was not asked in there
	}
	return endingOf(r.Lang, s.Lang())[2] + s.Config.URL + "/ask/" + r.Token
}

// onPage: whoever wrote last did so on the page. What we answer to a mail is for its sender, not for who has
// the link.
func onPage(ms []Message) bool {
	here := true
	for _, m := range ms {
		if m.Dir == "in" {
			here = m.Via == string(ByPage)
		}
	}
	return here
}

func endingOf(lang, house string) [3]string {
	if e, ok := endings[lang]; ok {
		return e
	}
	if lang == "" {
		return endings[house]
	}
	return endings["en"]
}
