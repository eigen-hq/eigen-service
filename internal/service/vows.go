package service

import (
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-service/internal/proof"
)

// vowed are the phrases of a text that promise something one of us has to keep (S-94): whoever wrote it names
// them, and here each has to stand in the text. What we tell every customer in the same words is no news to anyone.
func vowed(text string, vows []string, src []proof.Source) []string {
	var out []string
	for _, v := range vows {
		at := phrase(v)
		if at == nil {
			continue
		}
		if v = at.FindString(text); v == "" {
			continue
		}
		known := false
		for _, x := range src {
			known = known || !x.Said && at.MatchString(x.Text)
		}
		if !known {
			out = append(out, v)
		}
	}
	return out
}

// phrase finds the same words, however the lines break between them; nil where there is hardly a word.
func phrase(s string) *regexp.Regexp {
	w := strings.Fields(strings.Trim(strings.TrimSpace(s), ".,;:!?„“”\"' "))
	if len(w) < 2 {
		return nil
	}
	for i := range w {
		w[i] = regexp.QuoteMeta(w[i])
	}
	return regexp.MustCompile(`(?i)` + strings.Join(w, `\s+`))
}
