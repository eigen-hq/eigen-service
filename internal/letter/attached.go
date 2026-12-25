package letter

import (
	"regexp"
	"strings"
)

var (
	// How a letter says that something comes with it, in the languages people write to us in.
	attached = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(im anhang|in der anlage|als anhang|anbei|angehängt(?:e[nrsm]?)?|beigefügt(?:e[nrsm]?)?|beiliegend(?:e[nrsm]?)?|(?:ich|wir) häng(?:e|en) [^.!?]{0,60}? an|häng(?:e|en) (?:ich|wir) [^.!?]{0,60}? an|(?:is|are|(?:i|we)(?:['’]ve| have)?) attached|the attached|find [^.!?]{0,60}?attached|attached (?:is|are|you)|in the attachment|enclosed|ci-joint(?:e?s?)|en pièce jointe|adjunt[oa]s?|in allegato|allegat[oaie]|in de bijlage|bijgevoegd|w załączniku|em anexo|ekte)(?:[^\p{L}]|$)`)
	// Asked of the customer before that, it is theirs to attach.
	theirs = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(schick(?:en|t)? (?:sie |ihr |es |ihn )?(?:uns|mir)|send(?:e|en|et)? (?:sie |ihr |es )?(?:uns|mir)|häng(?:en|t)? (?:sie|ihr|es|das|ein|bitte)|(?:kannst|könntest|können|könnten|magst) (?:du|sie|ihr)|send (?:us|me|it)|(?:can|could) you|you can|attach (?:it|a|the)|(?:ein|dein|ihr|a|your) (?:foto|photo)|envoyez|envíe)(?:[^\p{L}]|$)`)
	able   = regexp.MustCompile(`(?i)^(kannst|könntest|können|könnten|magst|can|could|you can)`)
	// Sent with a parcel, or fixed to something.
	parcel  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(paket\p{L}*|päckchen|sendung|lieferung|karton|parcel|package|box|delivery|shipment)(?:[^\p{L}]|$)`)
	fixed   = regexp.MustCompile(`(?i)^\s*to (\p{L}+(?: \p{L}+)?)`)
	letters = regexp.MustCompile(`(?i)^(this|my|the (?:mail|email|message|letter))`)
	// Of theirs, once they sent something: "danke für das Foto im Anhang", "your form is attached to…".
	owned = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(danke|dank|thanks|thank you|dein\p{L}*|deine\p{L}*|ihr|ihre\p{L}*|euer|eure\p{L}*|your)(?:[^\p{L}]|$)`)
	reads = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(find\p{L}*|siehst|sehen|seht|steht|stehen|zeigt|see|shows)(?:[^\p{L}]|$)`)
)

// Attached is where a text says that something is attached to it, "" when it does not. Did they attach
// something themselves (got), it may speak of that.
func Attached(text string, got bool) string {
	for _, s := range sentence.FindAllString(text, -1) {
		at := attached.FindStringSubmatchIndex(s)
		if at == nil {
			continue
		}
		hit, before, after := s[at[2]:at[3]], s[:at[2]], s[at[3]:]
		low := strings.ToLower(hit)
		switch {
		case low == "als anhang" && theirs.MatchString(before), low != "als anhang" && asked(before):
			continue
		case (strings.HasPrefix(low, "bei") || low == "enclosed") && parcel.MatchString(s):
			continue
		case strings.HasSuffix(low, "attached"):
			if m := fixed.FindStringSubmatch(after); m != nil && !letters.MatchString(m[1]) {
				continue
			}
		}
		if got && owned.MatchString(s) && !reads.MatchString(s) {
			continue
		}
		return strings.TrimSpace(hit)
	}
	return ""
}

// asked: something is asked of the customer in these words, and not only that they look at it.
func asked(before string) bool {
	m := theirs.FindStringSubmatch(before)
	return m != nil && !able.MatchString(m[1])
}
