package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Most people would rather find an answer than wait for one (S-14). What a person here confirmed and
// put on the page is found while one still types, by rules and without a model: it costs nothing and
// is there at once.

// Shown is a topic as customers read it.
type Shown struct {
	Topic   int64        `json:"topic"`
	Title   string       `json:"title"`
	Text    string       `json:"text"`
	Lang    string       `json:"lang,omitempty" db:"-"` // what it is written in
	Best    string       `json:"best,omitempty"`        // the sentence in it that fits what was asked
	FileIDs []int64      `json:"-" db:"files,json"`
	Files   []SpokenFile `json:"files,omitempty" db:"-"` // what goes with it, to take along
}

const showable = `t.gone=0 AND t.shown=1 AND t.released=1 AND t.tell<>''`

// often are the topics on the page, the most asked first.
func (s *Service) often(ctx context.Context, limit int) ([]Shown, error) {
	l, err := store.All[Shown](ctx, s.DB, `SELECT t.id AS topic, t.title, t.tell AS text, t.files FROM topic t WHERE `+showable+`
		ORDER BY (SELECT count(*) FROM request r WHERE r.topic=t.id AND r.at>=?) DESC, t.id LIMIT ?`, store.Time(now().AddDate(0, 0, -90)), limit)
	if l == nil {
		l = []Shown{}
	}
	for i := range l {
		l[i].Files = s.links(ctx, l[i])
	}
	return l, err
}

// fitting are the topics on the page that answer what someone types, the best first: those that have
// most of its telling words. What others asked is no part of it: whoever types a name would see what its
// bearer wrote about. A word every topic has says little, and one that none has speaks against all of
// them: better no answer than one beside the point.
func (s *Service) fitting(ctx context.Context, text string, limit int) ([]Shown, error) {
	return s.fittingIn(ctx, s.Lang(), text, limit)
}

// fittingIn finds them for someone who reads and types another language, where they are told in that (S-52).
func (s *Service) fittingIn(ctx context.Context, lang, text string, limit int) ([]Shown, error) {
	out := []Shown{}
	say, err := s.tongue(ctx, lang)
	if err != nil {
		return out, err
	}
	asked := terms(text)
	if len(asked) == 0 {
		return out, nil
	}
	type doc struct {
		Shown
		Covers string `json:"covers"`
	}
	l, err := store.All[doc](ctx, s.DB, `SELECT t.id AS topic, t.title, t.tell AS text, t.files, t.covers FROM topic t WHERE `+showable)
	if err != nil {
		return out, err
	}
	own := make([]string, len(l))
	for i, d := range l {
		own[i] = d.Title + " " + d.Covers + " " + d.Text
		if l[i].Title, l[i].Text, l[i].Lang = say(d.Title, d.Text); l[i].Text != d.Text {
			own[i] += " " + l[i].Title + " " + l[i].Text
		}
	}
	score := map[int64]float64{}
	for i, n := range weigh(own, asked) {
		score[l[i].Topic] = n
	}
	sort.SliceStable(l, func(i, j int) bool { return score[l[i].Topic] > score[l[j].Topic] })
	for _, d := range l {
		if n := score[d.Topic]; n >= enough && n >= 0.7*score[l[0].Topic] && len(out) < limit {
			d.Best, d.Files = best(d.Text, asked), s.links(ctx, d.Shown)
			out = append(out, d.Shown)
		}
	}
	return out, nil
}

// enough is how much of what was asked a topic has to have.
const enough = 0.45

// weigh says for each text how much of the words it has, from 0 to 1. A word every text has says little.
func weigh(texts, asked []string) []float64 {
	has := make([][]float64, len(texts))
	many := make([]float64, len(asked))
	for i, t := range texts {
		t = findable(t)
		has[i] = make([]float64, len(asked))
		for k, w := range asked {
			has[i][k] = holds(t, w)
			many[k] += min(1, 2*has[i][k])
		}
	}
	var all float64
	says := make([]float64, len(asked))
	for k := range asked {
		says[k] = math.Log(1 + float64(max(8, len(texts)))/max(0.7, many[k]))
		all += says[k]
	}
	out := make([]float64, len(texts))
	for i := range texts {
		for k := range asked {
			out[i] += has[i][k] * says[k] / all
		}
	}
	return out
}

// terms are the words of a text that say what it is about.
func terms(text string) []string {
	var out []string
	for _, w := range word.FindAllString(samePrices(strings.ToLower(text)), -1) {
		if w = strings.Trim(w, ".-+"); utf8.RuneCountInString(w) >= 3 && !stop[w] && !slices.Contains(out, w) && len(out) < 24 {
			out = append(out, w)
		}
	}
	return out
}

// holds says how well a text has a word: 1 in any of its forms (kostet, kosten), a half when only
// its beginning is there (zurückschicken, zurückgeben).
func holds(text, w string) float64 {
	if _, ok := isPrice(w); ok { // 78 € is not 178 €
		if onItsOwn(text, w) {
			return 1
		}
		return 0
	}
	r := []rune(w)
	n := len(r)
	switch {
	case n > 6:
		n = (n*7 + 9) / 10
	case n > 4:
		n = 4
	}
	if strings.Contains(text, string(r[:n])) {
		return 1
	}
	if len(r) >= 9 && strings.Contains(text, string(r[:6])) {
		return 0.5
	}
	return 0
}

// best is the sentence of a text that has most of the words: where the eye goes first. Empty when
// none stands out.
func best(text string, asked []string) string {
	var out string
	top, second := 0.0, 0.0
	for _, one := range sentences(text) {
		n, low := 0.0, findable(one)
		for _, w := range asked {
			n += holds(low, w)
		}
		if n > top {
			out, top, second = one, n, top
		} else if n > second {
			second = n
		}
	}
	if top == second || top < float64(len(asked))/2 {
		return ""
	}
	return out
}

// sentences cuts a text at the ends of its sentences; "z. B." is none.
func sentences(text string) []string {
	var out []string
	r := []rune(text)
	from := 0
	cut := func(to int) {
		if one := strings.TrimSpace(string(r[from:to])); one != "" {
			out = append(out, one)
		}
		from = to
	}
	for i, c := range r {
		switch {
		case c == '\n':
			cut(i)
		case strings.ContainsRune(".!?", c) && i+2 < len(r) && r[i+1] == ' ' && unicode.IsUpper(r[i+2]) && (i < 2 || r[i-2] != ' ' || !unicode.IsLetter(r[i-1])) && !dayOfMonth(r[:i], r[i+2:]):
			cut(i + 1)
		}
	}
	cut(len(r))
	return out
}

// dayOfMonth: the dot in "1. Januar" ends no sentence.
func dayOfMonth(before, after []rune) bool {
	return len(before) > 0 && unicode.IsDigit(before[len(before)-1]) && slices.ContainsFunc(months, func(m string) bool { return strings.HasPrefix(string(after[:min(len(after), 10)]), m) })
}

// served counts that an answer on the page was enough. It keeps the topic and the day, nothing else.
func (s *Service) served(ctx context.Context, r *http.Request) (any, error) {
	var in struct{ Topic int64 }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, fault.Bad("Das kam nicht richtig an. | | ", "That did not arrive in full. | | ").With(err)
	}
	_, _, err := s.DB.Exec(ctx, `INSERT INTO x_served (topic,day,n) SELECT t.id, ?, 1 FROM topic t WHERE t.id=? AND `+showable+` ON CONFLICT(topic,day) DO UPDATE SET n=n+1`, s.today0(), in.Topic)
	return map[string]bool{"ok": err == nil}, err
}

// answersAsText is what the page shows, for machines that read: a search engine, a person's assistant.
func (s *Service) answersAsText(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	h, err := s.house(ctx)
	if err != nil || !h.Page {
		http.NotFound(w, r)
		return
	}
	l, err := s.often(ctx, 200)
	ns, err2 := s.shownNotices(ctx)
	if err != nil || err2 != nil {
		http.Error(w, "not now", http.StatusServiceUnavailable)
		return
	}
	t := func(de, en string) string { return words.T{De: de, En: en}.In(s.Lang()) }
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", s.Company(ctx))
	if h.About != "" {
		b.WriteString(h.About + "\n\n")
	}
	for _, n := range ns {
		fmt.Fprintf(&b, "> %s%s\n\n", n.Text, n.span())
	}
	for _, x := range l {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", x.Title, x.Text)
		for _, f := range x.Files {
			fmt.Fprintf(&b, "- [%s](%s)\n", f.Name, f.URL)
		}
		if len(x.Files) > 0 {
			b.WriteString("\n")
		}
	}
	fmt.Fprintf(&b, "## %s\n\n%s\n", t("Etwas anderes fragen", "Ask something else"), t("Auf ", "On ")+s.Config.URL+"/ask"+t(", oder ein Assistent über MCP: ", ", or an assistant over MCP: ")+s.Config.URL+"/ask/mcp")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = io.WriteString(w, b.String())
}

// What people put on the page: pictures, papers, a short film. Nothing that runs.
var takes = []string{"image/", "video/", "audio/", "application/pdf", "text/plain", "text/csv", "application/vnd.openxmlformats-officedocument.", "application/vnd.oasis.opendocument.", "application/msword", "application/vnd.ms-excel"}

const (
	fileMost  = 10 << 20  // one file
	filesMost = 5         // with one message
	dayMost   = 512 << 20 // all of a day: nobody fills the disk from outside
	oneMost   = 100 << 20 // from one network in a day: nobody takes the room of all
)

// takeFile keeps a file until its question comes. Only who put it there knows its key.
func (s *Service) takeFile(w http.ResponseWriter, r *http.Request) {
	ctx := visitor(r)
	r = r.WithContext(ctx)
	out, err := func() (any, error) {
		h, err := s.house(ctx)
		if err != nil || !h.Page {
			return nil, fault.New(404, "closed", "Hier kann man gerade nicht fragen. | | Per Mail sind wir erreichbar.", "Nobody can ask here right now. | | Please write us a mail.").With(err)
		}
		size := r.ContentLength
		if size < 0 || size > fileMost {
			size = fileMost
		}
		if n, err := store.One[int64](ctx, s.DB, `SELECT coalesce(sum(f.size),0) FROM x_upload u JOIN kit_file f ON f.id=u.file`); err != nil || n > dayMost || !s.spend(ctx, "file", size, oneMost, 24*time.Hour) {
			return nil, fault.New(507, "full-today", "Dateien nehmen wir hier gerade nicht an. | Heute kamen schon sehr viele. | Bitte per Mail schicken.", "We cannot take files here right now. | Very many came today. | Please send them by mail.").With(err)
		}
		tooBig := func(err error) error {
			return fault.New(413, "file-too-big", "Diese Datei ist zu groß. | Mehr als 10 MB gehen hier nicht. | Ein kleineres Bild genügt, oder per Mail schicken.", "This file is too big. | More than 10 MB does not work here. | A smaller picture is enough, or send it by mail.").With(err)
		}
		// It goes to the disk as it comes, never into memory, and it has to come at some time.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Minute))
		r.Body = http.MaxBytesReader(w, r.Body, fileMost+4096)
		parts, err := r.MultipartReader()
		if err != nil {
			return nil, tooBig(err)
		}
		f, err := parts.NextPart()
		for err == nil && f.FormName() != "file" {
			f, err = parts.NextPart()
		}
		if err != nil {
			return nil, tooBig(err)
		}
		start := make([]byte, 512)
		n, _ := io.ReadFull(f, start)
		kind := http.DetectContentType(start[:n])
		if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(f.FileName()))); t != "" && (kind == "application/octet-stream" || kind == "application/zip" || strings.HasPrefix(kind, "text/plain")) {
			kind = t
		}
		if strings.Contains(kind, "svg") || !slices.ContainsFunc(takes, func(p string) bool { return strings.HasPrefix(kind, p) }) {
			return nil, fault.New(415, "not-this-kind", "Diese Art Datei geht hier nicht. | Bilder, PDFs, Texte und kurze Videos gehen. | Vielleicht ein Foto davon?", "This kind of file does not work here. | Pictures, PDFs, texts and short films do. | Perhaps a photo of it?")
		}
		x, err := s.Files.Put(ctx, f.FileName(), io.MultiReader(bytes.NewReader(start[:n]), f))
		if big := new(http.MaxBytesError); errors.As(err, &big) {
			return nil, tooBig(err)
		}
		if err != nil {
			return nil, err
		}
		key := secret()
		_, _, err = s.DB.Exec(ctx, `INSERT INTO x_upload (key,file,at) VALUES (?,?,?)`, key, x.ID, store.Now())
		return map[string]any{"key": key, "name": x.Name, "size": x.Size}, err
	}()
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		s.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// claim takes the files someone put there before into their message. It belongs into one step with keeping that
// message: a file is used when it stands in one, and otherwise gone the next day.
func (s *Service) claim(ctx context.Context, keys []string) ([]int64, error) {
	if len(keys) > filesMost {
		return nil, fault.Bad(fmt.Sprintf("Das sind zu viele Dateien. | | %d auf einmal gehen, weitere danach.", filesMost), fmt.Sprintf("These are too many files. | | %d at a time work, more afterwards.", filesMost))
	}
	var out []int64
	for _, k := range keys {
		// Taken first, looked at then: of two who come with it at once, one gets it.
		_, n, err := s.DB.Exec(ctx, `UPDATE x_upload SET used=1 WHERE key=? AND used=0`, k)
		if err != nil || n == 0 {
			return nil, fault.New(410, "file-gone", "Eine Datei ist nicht mehr da. | Sie lag zu lange hier. | Bitte noch einmal auswählen.", "A file is no longer here. | It lay here for too long. | Please choose it again.").With(err)
		}
		id, err := store.One[int64](ctx, s.DB, `SELECT file FROM x_upload WHERE key=?`, k)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// left are those of the files that went into no message yet.
func (s *Service) left(ctx context.Context, keys []string) (out []string) {
	for _, k := range keys {
		if n, err := store.One[int](ctx, s.DB, `SELECT count(*) FROM x_upload WHERE key=? AND used=0`, k); err == nil && n > 0 {
			out = append(out, k)
		}
	}
	return out
}

// sweep deletes files whose question never came, or that were made for an answer and went into none.
func (s *Service) sweep(ctx context.Context) error {
	if _, _, err := s.DB.Exec(ctx, `DELETE FROM x_asked WHERE at<?`, store.Time(now().Add(-24*time.Hour))); err != nil {
		return err
	}
	type up struct {
		Key  string `json:"key"`
		File int64  `json:"file"`
		Used bool   `json:"used"`
	}
	l, err := store.All[up](ctx, s.DB, `SELECT key, file, used OR EXISTS (SELECT 1 FROM message m, json_each(m.files) WHERE value=file) AS used FROM x_upload WHERE at<?`, store.Time(now().Add(-24*time.Hour)))
	if err != nil {
		return err
	}
	for _, u := range l {
		if !u.Used {
			if err := s.Files.Forget(ctx, u.File); err != nil && fault.Of(err).Status != 404 {
				return err
			}
		}
		if _, _, err := s.DB.Exec(ctx, `DELETE FROM x_upload WHERE key=?`, u.Key); err != nil {
			return err
		}
	}
	return nil
}

func spokenFiles(m Message) []SpokenFile {
	var out []SpokenFile
	for _, f := range m.Files {
		out = append(out, SpokenFile{ID: f.ID, Name: f.Name, Mime: f.Mime})
	}
	return out
}

// giveFile gives a customer a file that stands in the conversation on their page.
func (s *Service) giveFile(w http.ResponseWriter, r *http.Request) {
	ctx := visitor(r)
	r = r.WithContext(ctx)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	err := func() error {
		// It stands in their conversation and nowhere else: a link from a mail or another site would make our address
		// the place of a stranger's file. Every browser of today says where someone comes from.
		if from := r.Header.Get("Sec-Fetch-Site"); from != "" && from != "same-origin" {
			return fault.Missing("Diese Datei", "This file")
		}
		x, err := s.byToken(ctx, r.PathValue("token"))
		if err != nil {
			return err
		}
		a, err := s.asked(ctx, x)
		if err != nil {
			return err
		}
		for _, t := range a.Turns {
			for _, f := range t.Files {
				if f.ID == id {
					return s.Files.Serve(w, r, id)
				}
			}
		}
		return fault.Missing("Diese Datei", "This file")
	}()
	if err != nil {
		s.Fail(w, r, err)
	}
}
