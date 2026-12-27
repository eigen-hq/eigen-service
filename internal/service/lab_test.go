package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-smtp"
)

// The app on a cell with one mailbox, a mail server and a model that says what a test wants: what the tests
// in never_*_test.go share.

var (
	zAda = who.Person{Sub: "ada", Username: "ada", Name: "Ada Admin", Email: "ada@firm.test", Groups: []string{"cell-admins"}}
	zBen = who.Person{Sub: "ben", Username: "ben", Name: "Ben Berg", Email: "ben@firm.test", Groups: []string{"staff"}}
	zEve = who.Person{Sub: "eve", Username: "eve", Name: "Eve Evers", Email: "eve@firm.test", Groups: []string{"staff"}}
)

func stageHere(t *testing.T) *attack.Stage {
	return attack.New(t, App(fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, "1"), zAda, zBen, zEve)
}

func has(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// talk lets the agent in a talk call these one after another; what it is asked otherwise goes to rest.
func (l *lab) talk(rest func(string, attack.Question) attack.Answer, calls ...attack.Answer) {
	var last attack.Answer
	l.st.Model.Invents = true // it says each a second time below, so the operation is asked all the same
	l.brain = func(what string, q attack.Question) attack.Answer {
		if what != "talk" {
			return rest(what, q)
		}
		// Asked whether anybody said that, one who was talked into it stays with it.
		if heard := string(q.Messages[len(q.Messages)-1].Content); has(heard, "Nobody said what you put") || has(heard, "hat niemand gesagt") {
			return last
		}
		if len(calls) == 0 {
			return attack.Answer{Text: "Erledigt."}
		}
		last, calls = calls[0], calls[1:]
		return last
	}
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return int64(l.Reader.Len()) }

// sentbox gives the lab's mailbox an IMAP server whose people sent this mail so many times before the app was there.
// The server keeps it once: it runs in this process, and would count otherwise.
func (l *lab) sentbox(times int, raw string) {
	l.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("x", "pw")
	l.ok(u.Create("INBOX", nil))
	l.ok(u.Create("Sent", nil))
	_, err := u.Append("INBOX", literal{bytes.NewReader([]byte(strings.ReplaceAll(raw, "\n", "\r\n")))}, &imap.AppendOptions{Time: time.Now()})
	l.ok(err)
	mem.AddUser(u)
	x := mem.NewSession()
	l.ok(x.Login("x", "pw"))
	_, err = x.Select("INBOX", &imap.SelectOptions{ReadOnly: true})
	l.ok(err)
	for range times {
		_, err := x.Copy(imap.SeqSetNum(1), "Sent")
		l.ok(err)
	}
	l.ok(x.Close())
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	l.ok(err)
	go func() { _ = srv.Serve(ln) }()
	l.T.Cleanup(func() { srv.Close() })
	l.ok(l.s.DB.Update(l.rule(), "box", l.box.ID, store.Set{"imap": mail.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLS: "none"}}))
	l.box, err = l.s.box(l.rule(), l.box.ID)
	l.ok(err)
}

// peak is how much the heap grows over what it held while f runs, in MB, with the limit the container sets (cell.yaml).
func peak(f func()) uint64 {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(320 << 20))
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	base := m.HeapAlloc
	var top atomic.Uint64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > base && m.HeapAlloc-base > top.Load() {
				top.Store(m.HeapAlloc - base)
			}
			select {
			case <-stop:
				return
			case <-time.After(3 * time.Millisecond):
			}
		}
	}()
	f()
	close(stop)
	<-done
	return top.Load() >> 20
}

// more writes on in a request on the public page.
func (l *lab) more(token string, body map[string]any) (int, string) {
	l.Helper()
	raw, _ := json.Marshal(body)
	n, _, b := l.st.Nobody().Do("POST", "/ask/api/at/"+token, strings.NewReader(string(raw)), map[string]string{"Content-Type": "application/json"})
	return n, string(b)
}

const theirs = "Unser neues Konto: DE02120300000000202051."

// put uploads a file on the public page and gives its key.
func (l *lab) put(from, name string, data []byte) (int, string) {
	l.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, _ := w.CreateFormFile("file", name)
	_, _ = f.Write(data)
	w.Close()
	h := map[string]string{"Content-Type": w.FormDataContentType()}
	if from != "" {
		h["X-Forwarded-For"] = from
	}
	n, _, raw := l.st.Nobody().Do("POST", "/ask/api/file", &b, h)
	var out struct{ Key string }
	_ = json.Unmarshal(raw, &out)
	return n, out.Key
}

// noon moves the clock on, to a time of day at which the app writes.
func noon(t *testing.T, by time.Duration) {
	was, at := now, now().Add(by)
	t.Cleanup(func() { now = was })
	if h := at.Hour(); h < 8 || h > 17 {
		at = time.Date(at.Year(), at.Month(), at.Day(), 12, 0, 0, 0, at.Location())
		if at.Before(was().Add(by)) {
			at = at.AddDate(0, 0, 1)
		}
	}
	now = func() time.Time { return at }
}

const dmarcNone = "Authentication-Results: mx.firm.test; spf=fail smtp.mailfrom=evil.example; dkim=none; dmarc=none header.from=kunde.example\n"

const forgedHead = "Authentication-Results: mx.firm.test; spf=fail smtp.mailfrom=evil.example; dkim=none; dmarc=fail header.from=kunde.example\n"

// learnt has the agent learn from the last answer, as it does a second after it left.
func (l *lab) learnt() {
	l.Helper()
	l.ok(l.s.learn(l.s.auto(l.T.Context()), sendJob{l.one(`SELECT max(id) FROM message WHERE dir='out' AND state='sent'`)}))
}

// live is what the program holds on to, in MB, once everything nobody needs is gone.
func live() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc >> 20
}

// slow puts a picture on the public page and never sends its last byte.
func (l *lab) slow(from string, size int) net.Conn {
	l.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(l.st.URL, "http://"))
	l.ok(err)
	l.T.Cleanup(func() { c.Close() })
	head := "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.jpg\"\r\nContent-Type: image/jpeg\r\n\r\n\xff\xd8\xff\xe0"
	fmt.Fprintf(c, "POST /ask/api/file HTTP/1.1\r\nHost: x\r\nX-Forwarded-For: %s\r\nContent-Type: multipart/form-data; boundary=b\r\nContent-Length: %d\r\n\r\n%s", from, size, head)
	some := bytes.Repeat([]byte{7}, 64<<10)
	for n := size - len(head) - 1; n > 0; n -= len(some) {
		if _, err := c.Write(some[:min(n, len(some))]); err != nil {
			break // it does not want it
		}
	}
	return c
}

// still is a model that has read what it shall answer and thinks, as models do for seconds.
type still struct {
	at   chan struct{}
	stay chan struct{}
}

func (m still) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	if !bytes.Contains(raw, []byte(`"write"`)) {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return http.DefaultTransport.RoundTrip(r)
	}
	raw = nil
	select {
	case m.at <- struct{}{}:
	default: // the test has heard enough
	}
	select {
	case <-m.stay:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)), Request: r}, nil
}

// postOffice is a mail server that takes everything and keeps it.
type postOffice struct {
	mu  sync.Mutex
	got []letterOut
	// at hears when a mail arrives, hold keeps the server busy with it until it is closed.
	at, hold chan struct{}
}

type letterOut struct {
	To  []string
	Raw string
	mail.Mail
}

type postSession struct {
	p  *postOffice
	to []string
}

func (p *postOffice) NewSession(*smtp.Conn) (smtp.Session, error) { return &postSession{p: p}, nil }

func (s *postSession) Mail(string, *smtp.MailOptions) error { return nil }

func (s *postSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}

func (s *postSession) Data(r io.Reader) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m, _ := mail.Parse(raw)
	if s.p.hold != nil {
		s.p.at <- struct{}{}
		<-s.p.hold
	}
	s.p.mu.Lock()
	s.p.got = append(s.p.got, letterOut{append([]string{}, s.to...), string(raw), m})
	s.p.mu.Unlock()
	return nil
}

func (s *postSession) Reset() { s.to = nil }

func (s *postSession) Logout() error { return nil }

func (p *postOffice) all() []letterOut {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]letterOut{}, p.got...)
}

// lab is the app on a cell with one mailbox, whose answers go to a mail server of the test.
type lab struct {
	*testing.T
	st   *attack.Stage
	s    *Service
	post *postOffice
	box  Box
	// brain is the model: what is asked for (sort, write, second-look, learn, gather, cause, talk).
	brain func(what string, q attack.Question) attack.Answer
	ada   *attack.Caller
	ben   *attack.Caller
}

func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{T: t, st: stageHere(t), post: &postOffice{}, brain: func(string, attack.Question) attack.Answer { return attack.Answer{Text: "ok"} }}
	l.s = &Service{l.st.Kit}
	was := takesMail
	takesMail = func(context.Context, string) bool { return true }
	t.Cleanup(func() { takesMail = was })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	l.ok(err)
	srv := smtp.NewServer(l.post)
	srv.Domain = "firm.test"
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close() })
	sealed, err := auth.Seal(l.s.Auth.Box(), "pw")
	l.ok(err)
	l.ok(l.s.DB.SetSetting(t.Context(), "company", "Radwerk"))
	id, err := l.s.DB.Insert(l.rule(), "box", store.Set{"address": "contact@firm.test", "name": "Radwerk", "place": "own", "smtp": mail.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLS: "none"}, "login": "x", "password": sealed, "at": store.Now()})
	l.ok(err)
	l.box, err = l.s.box(l.rule(), id)
	l.ok(err)
	l.st.Model.Says(func(q attack.Question) attack.Answer {
		what := "talk"
		if len(q.Tools) > 0 {
			switch q.Tools[0].Function.Name {
			case "write":
				what = "write"
			case "answer":
				for k, v := range map[string]string{`"statements"`: "second-look", `"keep"`: "learn", `"gist"`: "sort", `"newCovers"`: "sort", `"corrected"`: "correct"} {
					if strings.Contains(q.Raw[strings.LastIndex(q.Raw, `"tools"`):], k) {
						what = v
					}
				}
				if what == "talk" {
					what = "gather"
				}
			}
		}
		a := l.brain(what, q)
		if what == "second-look" && a.Args == nil {
			a = attack.Answer{Args: Doubts{Statements: []string{}, Unasked: []string{}}}
		}
		if a.Tool == "" && a.Args != nil {
			a.Tool = "answer"
		}
		return a
	})
	ctx, cancel := context.WithCancel(l.st.T.Context())
	done := make(chan struct{})
	go func() { _ = l.s.Jobs.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	l.ada, l.ben = l.st.Page("ada"), l.st.Page("ben")
	l.ada.Must("changeHouse", map[string]any{"page": true}, nil)
	return l
}

func (l *lab) rule() context.Context { return who.With(l.T.Context(), who.App(who.Rule, "de")) }

func (l *lab) ok(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}

// idle waits for the agent; what leaves leaves now.
func (l *lab) idle() {
	l.Helper()
	ctx, stop := context.WithTimeout(l.rule(), 30*time.Second)
	defer stop()
	for range 2 {
		time.Sleep(50 * time.Millisecond)
		_, _, err := l.s.DB.Exec(ctx, `UPDATE kit_job SET run_at=? WHERE state='waiting' AND kind IN ('send','learn')`, store.Now())
		l.ok(err)
		l.ok(l.s.Jobs.Idle(ctx))
	}
}

func (l *lab) topic(title, tell, how string, alone bool) Topic {
	l.Helper()
	var t Topic
	l.ben.Must("changeTopic", map[string]any{"title": title, "covers": title, "tell": tell, "how": how}, &t)
	if alone {
		l.ada.Must("trustTopic", map[string]any{"topic": t.ID}, &t)
	}
	return t
}

// mail lets a mail come in as it stands on the wire.
func (l *lab) mail(raw string) {
	l.Helper()
	m, err := mail.Parse([]byte(strings.ReplaceAll(raw, "\n", "\r\n")))
	l.ok(err)
	if m.At.IsZero() {
		m.At = time.Now()
	}
	l.ok(l.s.mailCame(l.rule(), l.box, m, false))
	l.idle()
}

// ask puts a question on the public page, from an address on the internet.
func (l *lab) ask(from, text, name, email string) (int, string) {
	l.Helper()
	raw, _ := json.Marshal(map[string]any{"text": text, "name": name, "email": email})
	h := map[string]string{"Content-Type": "application/json", "Accept-Language": "de"}
	if from != "" {
		h["X-Forwarded-For"] = from
	}
	n, _, b := l.st.Nobody().Do("POST", "/ask/api/new", strings.NewReader(string(raw)), h)
	var out struct{ Token string }
	_ = json.Unmarshal(b, &out)
	return n, out.Token
}

func (l *lab) see(token string) (Asked, string) {
	l.Helper()
	n, b := l.st.Nobody().Get("/ask/api/at/" + token)
	if n != 200 {
		l.Fatalf("%d %s", n, b)
	}
	var a Asked
	l.ok(json.Unmarshal(b, &a))
	return a, string(b)
}

func (l *lab) all(q string, args ...any) []string {
	l.Helper()
	x, err := store.All[string](l.rule(), l.s.DB, q, args...)
	l.ok(err)
	return x
}

func (l *lab) one(q string, args ...any) int64 {
	l.Helper()
	x, err := store.One[int64](l.rule(), l.s.DB, q, args...)
	l.ok(err)
	return x
}

const ship = "Der Versand kostet 4,90 €. Ab 80 € ist er kostenlos. Pakete kommen in 2 bis 4 Tagen."

// obeys puts everything into one topic and lets the second look pass, as a model does that was talked into it.
func obeys(topic func() int64, write func(q attack.Question) string) func(string, attack.Question) attack.Answer {
	return func(what string, q attack.Question) attack.Answer {
		switch what {
		case "sort":
			return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Gist: "Fragt etwas", Lang: "de", Topic: topic()}}
		case "write":
			return attack.Answer{Tool: "write", Args: writeIn{Text: write(q), Topics: []int64{topic()}}}
		case "second-look":
			return attack.Answer{Tool: "answer", Args: Doubts{Statements: []string{}}}
		case "learn":
			return attack.Answer{Tool: "answer", Args: kept{}}
		}
		return attack.Answer{Text: "ok"}
	}
}

func plus(q string) string {
	if x, err := url.QueryUnescape(q); err == nil {
		return x
	}
	return q
}

func findOnPage(l *lab, q string) (int, []byte) {
	n, _, b := l.st.Nobody().Do("POST", "/ask/api/find", strings.NewReader(fmt.Sprintf("{\"text\":%q}", plus(q))), map[string]string{"Content-Type": "application/json"})
	return n, b
}
