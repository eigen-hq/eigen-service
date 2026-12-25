package service

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

type siteIn struct {
	URL string `json:"url" jsonschema:"the company's own website"`
}

func (s *Service) siteOps() {
	op.Add(s.R, op.Op{Name: "readWebsite", Kind: op.Reach, Rare: true, Does: words.T{De: "Website lesen", En: "Read the website"}, Title: words.T{De: "Angefangen, die Website zu lesen", En: "Started reading the website"},
		About: "Reads the company's own website and writes topics from it: shipping, prices, opening hours, returns. Takes a minute; the topics appear one after another, and a person confirms them."},
		func(ctx context.Context, in siteIn) (House, error) {
			u := strings.TrimSpace(in.URL)
			_, _, named := strings.Cut(u, "://")
			if !named {
				u = "https://" + u
			}
			p, err := url.Parse(u)
			if err != nil || p.Scheme != "https" && p.Scheme != "http" || !strings.Contains(p.Host, ".") {
				return House{}, notASite()
			}
			if s.Demo && strings.TrimPrefix(p.Host, "www.") != "radwerk.example" { // the only one there is
				return House{}, fault.New(409, "only-an-example",
					p.Host+" öffnet sich hier nicht. | Das ist das Beispiel, und darin gibt es nur die Website radwerk.example. | Probier es mit ihr.",
					p.Host+" does not open here. | This is the example, and the only website in it is radwerk.example. | Try it with that one.")
			}
			// Look at once whether it opens, so nobody waits for nothing.
			links := []string{p.String() + "/impressum", p.String() + "/datenschutz"}
			if !s.Demo {
				front, err := s.website(in.URL).Read(ctx, in.URL)
				if err != nil {
					return House{}, fault.New(502, "site-away",
						"Ich komme nicht auf "+p.Host+". | Die Seite antwortet nicht, oder die Adresse stimmt nicht. | Sieh nach, ob sie sich im Browser öffnet.",
						"I cannot open "+p.Host+". | The site does not answer, or the address is wrong. | See whether it opens in a browser.").With(err)
				}
				if !named && strings.HasPrefix(front.URL, "http://") {
					p.Scheme = "http" // some still have no https
				}
				links = front.Links
			}
			if err := s.linkLegal(ctx, links); err != nil { // the page for customers waits for these
				return House{}, err
			}
			if err := s.DB.Update(ctx, "house", 1, store.Set{"website": p.String()}); err != nil {
				return House{}, err
			}
			if err := s.Jobs.Add(ctx, "logoOf", p.String(), brandJob{p.String()}, time.Time{}); err != nil {
				return House{}, err
			}
			if _, err := s.reads(ctx, Source{Name: strings.TrimPrefix(p.Host, "www."), URL: p.String(), ByName: who.From(ctx).Name}, "learnSite"); err != nil {
				return House{}, err
			}
			return s.houseAsShown(ctx)
		},
		// Opening an address tells its owner what stands in it.
		op.Card(func(ctx context.Context, in siteIn) (string, string) {
			return words.T{De: "Die Website " + in.URL + " lesen", En: "Read the website " + in.URL}.In(who.From(ctx).Lang), ""
		}))
}

// learnSite reads the front page and those that sound like answers.
func (s *Service) learnSite(ctx context.Context, of sourceIn) error {
	in, err := s.source(ctx, of.Source)
	if err != nil {
		return nil // no longer wanted
	}
	if !s.AI.Ready() {
		return ai.None()
	}
	if s.Demo {
		return s.took(ctx, in, "website", []string{"The company's website " + in.URL}, nil)
	}
	web := s.website(in.URL)
	front, err := web.Read(ctx, in.URL)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The company's website.\n\n<%s>\n%s\n\n", in.URL, first2(front.Text, 12000))
	n := 0
	for _, l := range front.Links {
		if n == 14 || b.Len() > 90000 {
			break
		}
		if u, err := url.Parse(l); err != nil || !useful.MatchString(u.Path) {
			continue
		}
		p, err := web.Read(ctx, l)
		if err != nil || len(p.Text) < 80 {
			continue
		}
		n++
		fmt.Fprintf(&b, "<%s>\n%s\n\n", l, first2(p.Text, 12000))
	}
	return s.took(ctx, in, "website", []string{b.String()}, nil)
}

var (
	imprints = regexp.MustCompile(`(?i)(impressum|imprint|legal-?notice|anbieterkennzeichnung|mentions-?legales|aviso-?legal|note-?legali)`)
	privacys = regexp.MustCompile(`(?i)(datenschutz|privacy|confidentialite|privacidad|privacybeleid)`)
)

// linkLegal takes over where the website has its imprint and its privacy notice: the page for customers
// links both. What someone put in here stays.
func (s *Service) linkLegal(ctx context.Context, links []string) error {
	h, err := s.house(ctx)
	if err != nil {
		return err
	}
	set := store.Set{}
	for _, l := range links {
		u, err := url.Parse(l)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" {
			continue
		}
		for k, x := range map[string]struct {
			has string
			re  *regexp.Regexp
		}{"imprint": {h.Imprint, imprints}, "privacy": {h.Privacy, privacys}} {
			if set[k] == nil && x.has == "" && x.re.MatchString(u.Path+u.Fragment) {
				set[k] = l
			}
		}
	}
	if len(set) == 0 {
		return nil
	}
	return s.DB.Update(ctx, "house", 1, set)
}

// website reads the company's own website, which may run in the same cell. What it finds becomes
// topics, and those reach nobody before a person has confirmed them.
func (s *Service) website(address string) *site.Reader { return site.Ours(s.Config.URL, address) }

func first2(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// useful are the pages that sound like answers.
var useful = regexp.MustCompile(`(?i)(faq|hilfe|help|support|kontakt|contact|versand|liefer|shipping|delivery|preis|price|pricing|tarif|rueck|rück|return|refund|widerruf|zahlung|payment|oeffnung|öffnung|hours|agb|terms|service|leistung|angebot|about|ueber|über|garantie|warranty|termin|booking|buch)`)
