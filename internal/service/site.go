package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

type siteIn struct {
	URL string `json:"url" jsonschema:"the company's own website"`
}

func (s *Service) siteOps() {
	op.Add(s.R, op.Op{Name: "readWebsite", Kind: op.Write, Title: words.T{De: "Website gelesen", En: "Read the website"},
		About: "Reads the company's own website and writes topics from it: shipping, prices, opening hours, returns. Takes a minute; the topics appear one after another, and a person confirms them."},
		func(ctx context.Context, in siteIn) (House, error) {
			u := strings.TrimSpace(in.URL)
			if !strings.Contains(u, "://") {
				u = "https://" + u
			}
			p, err := url.Parse(u)
			if err != nil || p.Host == "" || !strings.Contains(p.Host, ".") {
				return House{}, fault.Bad("Das ist keine Adresse einer Website. | | Zum Beispiel: beispiel.de", "This is not a website's address. | | For example: example.com")
			}
			// Look at once whether it opens, so nobody waits for nothing.
			if !s.Demo {
				if _, _, err := fetch(ctx, p.String()); err != nil {
					return House{}, fault.New(502, "site-away",
						"Ich komme nicht auf "+p.Host+". | Die Seite antwortet nicht, oder die Adresse stimmt nicht. | Sieh nach, ob sie sich im Browser öffnet.",
						"I cannot open "+p.Host+". | The site does not answer, or the address is wrong. | See whether it opens in a browser.").With(err)
				}
			}
			if err := s.DB.Update(ctx, "house", 1, store.Set{"website": p.String()}); err != nil {
				return House{}, err
			}
			if err := s.Jobs.Add(ctx, "learnSite", "", siteIn{p.String()}, time.Time{}); err != nil {
				return House{}, err
			}
			return s.house(ctx)
		})
}

// learnSite reads the front page and those that sound like answers.
func (s *Service) learnSite(ctx context.Context, in siteIn) error {
	if !s.AI.Ready() {
		return ai.None()
	}
	if s.Demo {
		_, err := s.gather(ctx, "website", "The company's website "+in.URL)
		return err
	}
	front, links, err := fetch(ctx, in.URL)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The company's website.\n\n<%s>\n%s\n\n", in.URL, first2(front, 12000))
	n := 0
	for _, l := range links {
		if n == 14 || b.Len() > 90000 {
			break
		}
		t, _, err := fetch(ctx, l)
		if err != nil || len(t) < 80 {
			continue
		}
		n++
		fmt.Fprintf(&b, "<%s>\n%s\n\n", l, first2(t, 12000))
	}
	_, err = s.gather(ctx, "website", b.String())
	return err
}

func first2(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// The site's address comes from a person, its links from the site: neither may lead into the cell.
var outside = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := a.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return errors.New("not a public address")
	}
	return nil
}}).DialContext}}

var (
	href   = regexp.MustCompile(`(?i)<a\s[^>]*href\s*=\s*["']([^"'#]+)`)
	junk   = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav)\b.*?</(script|style|noscript|svg|nav)>`)
	useful = regexp.MustCompile(`(?i)(faq|hilfe|help|support|kontakt|contact|versand|liefer|shipping|delivery|preis|price|pricing|tarif|rueck|rück|return|refund|widerruf|zahlung|payment|oeffnung|öffnung|hours|agb|terms|service|leistung|angebot|about|ueber|über|garantie|warranty|termin|booking|buch)`)
)

// fetch reads one page as text, with the links on the same site that sound like answers.
func fetch(ctx context.Context, at string) (text string, links []string, err error) {
	base, err := url.Parse(at)
	if err != nil {
		return "", nil, err
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return "", nil, errors.New("not a web page")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible)")
	req.Header.Set("Accept", "text/html")
	res, err := outside.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "html") {
		return "", nil, fmt.Errorf("%s answered %d", at, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return "", nil, err
	}
	html := string(raw)
	seen := map[string]bool{at: true}
	for _, m := range href.FindAllStringSubmatch(html, -1) {
		u, err := base.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
		if err != nil || strings.TrimPrefix(u.Host, "www.") != strings.TrimPrefix(base.Host, "www.") || !useful.MatchString(u.Path) {
			continue
		}
		u.Fragment = ""
		if l := u.String(); !seen[l] {
			seen[l] = true
			links = append(links, l)
		}
	}
	return mail.Plain(junk.ReplaceAllString(html, " ")), links, nil
}
