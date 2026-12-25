package service

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-service/internal/tint"
)

// The page where customers ask looks like the company, not like us (S-39). Its logo and its color come from
// the website by themselves; whoever wants it otherwise says so.

// Brand is how that page looks right now.
type Brand struct {
	Color string `json:"color,omitempty" jsonschema:"the color of its buttons, as #rrggbb; empty: black and white"`
	Logo  string `json:"logo,omitempty" jsonschema:"where the logo is; empty: the first letter of the name"`
	Pale  bool   `json:"pale,omitempty" jsonschema:"the logo is drawn in light ink and needs a dark ground"`
	From  string `json:"from,omitempty" jsonschema:"where the logo is from. site: the company's website; own: put in here"`
	Seen  bool   `json:"seen,omitempty" jsonschema:"the company's website was looked through for a logo"`
}

// plain is the color of a house that wants none.
const plain = "none"

// picture is a logo as the page shows it, without what is in it.
type picture struct {
	Src   string `json:"src"`
	Mime  string `json:"mime"`
	There bool   `json:"there"`
	Color string `json:"color"`
	Pale  bool   `json:"pale"`
	At    string `json:"at"`
}

func (h House) brandedBy() string {
	switch {
	case h.Logo > 0:
		return "file/" + itoa(h.Logo)
	case h.Website != "":
		return "site/" + h.Website
	}
	return ""
}

// logo is the picture that stands on the page.
func (s *Service) logo(ctx context.Context, h House) (picture, error) {
	src := h.brandedBy()
	if src == "" {
		return picture{}, nil
	}
	x, err := store.One[picture](ctx, s.DB, `SELECT src, mime, length(data)>0 AS there, color, pale, at FROM x_brand WHERE src=?`, src)
	switch {
	case err == nil || !errors.Is(err, store.ErrNone):
		return x, err
	case h.Logo == 0:
		return x, nil // looked for in the background
	}
	f, data, err := s.Files.Read(ctx, h.Logo)
	if err != nil {
		return x, nil // forgotten since: the letter stands there
	}
	return s.keepLogo(ctx, src, f.Mime, data)
}

func (s *Service) keepLogo(ctx context.Context, src, mime string, data []byte) (picture, error) {
	x := picture{Src: src, Mime: mime, There: len(data) > 0, At: store.Now()}
	if x.There {
		of := tint.Of(data)
		x.Color, x.Pale = of.Color, of.Pale
	} else {
		data = []byte{}
	}
	_, _, err := s.DB.Exec(ctx, `INSERT INTO x_brand (src,mime,data,color,pale,at) VALUES (?,?,?,?,?,?) ON CONFLICT(src) DO UPDATE SET mime=excluded.mime, data=excluded.data, color=excluded.color, pale=excluded.pale, at=excluded.at`,
		x.Src, x.Mime, data, x.Color, x.Pale, x.At)
	return x, err
}

func (s *Service) brand(ctx context.Context, h House) (Brand, error) {
	x, err := s.logo(ctx, h)
	if err != nil {
		return Brand{}, err
	}
	b := Brand{Color: h.Color, Seen: h.Logo == 0 && x.At != ""}
	switch h.Color {
	case "":
		b.Color = x.Color
	case plain:
		b.Color = ""
	}
	if x.There {
		b.Logo, b.Pale, b.From = "/ask/logo?v="+itoa(store.Parse(x.At).Unix()), x.Pale, "site"
		if h.Logo > 0 {
			b.Logo, b.From = "/ask/logo?v="+itoa(h.Logo), "own"
		}
	}
	return b, nil
}

type brandJob struct {
	Site string `json:"site"`
}

// findLogo takes the company's logo from its website: what a phone would put on its home screen.
func (s *Service) findLogo(ctx context.Context, in brandJob) error {
	if s.Demo {
		return nil
	}
	data, mime, err := s.website(in.Site).Icon(ctx, in.Site)
	if err != nil && !errors.Is(err, site.ErrNone) {
		return err
	}
	if _, err := s.keepLogo(ctx, "site/"+in.Site, mime, data); err != nil {
		return err
	}
	s.DB.Tell("house")
	return nil
}

// seekLogo looks for it once a month, and at once when the website is new.
func (s *Service) seekLogo(ctx context.Context) error {
	h, err := s.house(ctx)
	if err != nil || h.Website == "" {
		return err
	}
	at, _ := store.One[string](ctx, s.DB, `SELECT at FROM x_brand WHERE src=?`, "site/"+h.Website)
	if store.Parse(at).After(now().AddDate(0, -1, 0)) {
		return nil
	}
	return s.Jobs.Add(ctx, "logoOf", h.Website, brandJob{h.Website}, time.Time{})
}

// logoFits says whether a file may stand on the page as a logo.
func (s *Service) logoFits(ctx context.Context, id int64) error {
	f, err := s.Files.Get(ctx, id)
	if err != nil {
		return err
	}
	switch f.Mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml":
		if f.Size <= 1<<20 {
			return nil
		}
		return fault.Bad("Das Bild ist zu groß für ein Logo. | Kunden sollen nicht darauf warten, mehr als 1 MB geht deshalb nicht. | Nimm eine kleinere Fassung, 512 Pixel breit genügen.",
			"The picture is too large for a logo. | Customers should not wait for it, so more than 1 MB does not work. | Take a smaller version, 512 pixels wide are enough.")
	}
	return fault.Bad("Das ist kein Bild, das eine Seite zeigen kann. | | Nimm euer Logo als PNG, JPG, WebP oder SVG.", "This is no picture a page can show. | | Take your logo as PNG, JPG, WebP or SVG.")
}

func (s *Service) giveLogo(w http.ResponseWriter, r *http.Request) {
	h, err := s.house(r.Context())
	if err == nil {
		var x picture
		var data []byte
		if x, err = s.logo(r.Context(), h); err == nil && x.There {
			data, err = store.One[[]byte](r.Context(), s.DB, `SELECT data FROM x_brand WHERE src=?`, x.Src)
		}
		if err == nil && len(data) > 0 {
			w.Header().Set("Content-Type", x.Mime)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			// A drawing can hold a program: opened on its own, it runs none.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
			_, _ = w.Write(data)
			return
		}
	}
	http.NotFound(w, r)
}

// giveButton is the line for the company's website, with its color in it.
func (s *Service) giveButton(w http.ResponseWriter, r *http.Request) {
	raw, err := fs.ReadFile(s.App.UI, "ask.js")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(strings.Replace(string(raw), `"#16161a"`, `"`+orElse(s.colorOf(r.Context()), "#16161a")+`"`, 1)))
}

// colorOf is the page's color, "" for black and white. It is one of ours in form, whatever stands in the database.
func (s *Service) colorOf(ctx context.Context) string {
	h, err := s.house(ctx)
	if err != nil {
		return ""
	}
	b, err := s.brand(ctx, h)
	if err != nil {
		return ""
	}
	return tint.Hex(b.Color)
}
