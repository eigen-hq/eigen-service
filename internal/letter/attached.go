package letter

import (
	"regexp"
	"strings"
)

var (
	// How a letter says that something comes with it, in the languages people write to us in.
	attached = regexp.MustCompile(`(?i)(^|[^\p{L}])(im anhang|in der anlage|als anhang|anbei|angehängt|angehängte[nrsm]?|beigefügt(e[nrsm]?)?|beiliegend(e[nrsm]?)?|(is|are|find|have|i've|please find) attached|attached (is|are|you|to this)|in the attachment|enclosed|ci-joint(e|s|es)?|en pièce jointe|adjunt[oa]s?|in allegato|allegat[oaie]|in de bijlage|bijgevoegd|w załączniku|em anexo|ekte)([^\p{L}]|$)`)
	// Asked of the customer, it is theirs to attach.
	theirs = regexp.MustCompile(`(?i)(^|[^\p{L}])(schick(en|t)? (sie |ihr )?(uns|mir)|sende(n|t)? (sie |ihr )?(uns|mir)|häng(en|t)? (sie|ihr|es|das|ein)|send (us|me|it)|attach (it|a|the)|envoyez|envíe|bitte (ein|das)|foto|photo|bild|picture|attached to (our|your))([^\p{L}]|$)`)
)

// Attached is where a text says that something is attached to it, "" when it does not.
func Attached(text string) string {
	for _, s := range sentence.FindAllString(text, -1) {
		if m := attached.FindStringSubmatch(s); m != nil && !theirs.MatchString(s) {
			return strings.TrimSpace(m[2])
		}
	}
	return ""
}
