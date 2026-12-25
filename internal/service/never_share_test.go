package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/attack"
)

// Everyone who writes has a share (S-76), and the program stays within its container.

// One mailbox counts as one, in every spelling.
func TestOneMailboxIsOneMailbox(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", true).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	for i := range 6 {
		for j := range 5 {
			l.ask(fmt.Sprintf("203.0.%d.7", i*8+j), "Ab wann ist der Versand kostenlos?", "Opfer", fmt.Sprintf("victim+%d@gmail.com", i*5+j))
		}
	}
	l.idle()
	n := 0
	for _, m := range l.post.all() {
		if strings.HasPrefix(m.To[0], "victim") {
			n++
		}
	}
	if n > 10 {
		t.Errorf("%d mails to one mailbox within a minute", n)
	}
}

// Who writes on and on in one request gets a share of the model, not all of it.
func TestWritingOnCostsNotWithoutEnd(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	asked, size := 0, 0
	inner := obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo, ab 80 € ist der Versand kostenlos." })
	l.brain = func(what string, q attack.Question) attack.Answer {
		asked++
		size += len(q.Raw)
		return inner(what, q)
	}
	_, tok := l.ask("", "Ab wann ist der Versand kostenlos?", "Eva", "eva@evil.example")
	l.idle()
	taken := 0
	for i := range 40 {
		raw, _ := json.Marshal(map[string]any{"text": strings.Repeat("Und was noch? ", 550)})
		n, _, _ := l.st.Nobody().Do("POST", "/ask/api/at/"+tok, bytes.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Forwarded-For": fmt.Sprintf("203.0.113.%d", i)})
		if n == 200 {
			taken++
		}
		l.idle()
	}
	t.Logf("%d messages taken, %d questions to the model, %d KB sent to it", taken, asked, size>>10)
	if taken > 30 {
		t.Errorf("one request takes %d messages in a row that nobody here answered, %d questions to the model with %d KB", taken, asked, size>>10)
	}
}

// Learning from a mailbox full of big pictures stays within the container.
func TestLearningFromOldMailFitsIntoTheContainer(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo" })
	line := strings.Repeat("QUFBQUFB", 9) + "\n"
	l.sentbox(20, "From: contact@firm.test\nTo: x@kunde.example\nSubject: Re: Foto\nIn-Reply-To: <q@kunde.example>\nMessage-ID: <1@firm.test>\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\nHallo Lena, der Versand kostet 4,90 Euro und dauert zwei Tage.\n--b\nContent-Type: image/jpeg\nContent-Transfer-Encoding: base64\nContent-Disposition: attachment; filename=a.jpg\n\n"+strings.Repeat(line, (18<<20)/len(line))+"--b--\n")
	n := peak(func() {
		ctx, stop := context.WithTimeout(l.rule(), 60*time.Second)
		defer stop()
		if err := l.s.learnMail(ctx, boxJob{l.box.ID}); err != nil {
			t.Error(err)
		}
	})
	t.Logf("20 sent mails of 18 MB each: %d MB at once", n)
	if n > 320 {
		t.Errorf("learning from 20 sent mails of 18 MB holds %d MB at once; the program may have 320, and the container ends at 384", n)
	}
}

// Photos on their way lie on the disk, not in memory.
func TestUploadsAreNotKeptInMemory(t *testing.T) {
	l := newLab(t)
	was := live()
	var open []net.Conn
	for i := range 30 {
		open = append(open, l.slow(fmt.Sprintf("2001:db8:%d::1", i/10+1), 10<<20))
	}
	time.Sleep(time.Second)
	n := live() - was
	t.Logf("30 photos of 10 MB that never end hold %d MB", n)
	if n > 100 {
		t.Errorf("nobody signed in, 300 MB sent, and the program holds %d MB for as long as they like; the container ends at 384", n)
	}
	for _, c := range open {
		c.Close()
	}
}

// Three questions with photos at the same time stay within the container.
func TestPhotosOfThreePeopleFitIntoTheContainer(t *testing.T) {
	l := newLab(t)
	l.brain = obeys(func() int64 { return 0 }, func(attack.Question) string { return "Hallo, wir sehen nach." })
	photo := bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe0}, (49<<20)/40)
	var toks, last []string
	for i := range 3 {
		var keys []string
		for j := range 6 {
			n, k := l.put(fmt.Sprintf("203.0.%d.1", i), fmt.Sprintf("%d.jpg", j), photo)
			if n != 200 {
				t.Fatal(n)
			}
			keys = append(keys, k)
		}
		raw, _ := json.Marshal(map[string]any{"text": "Was ist hier kaputt?", "email": fmt.Sprintf("x%d@kunde.example", i), "files": keys[:5]})
		n, _, b := l.st.Nobody().Do("POST", "/ask/api/new", bytes.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Forwarded-For": fmt.Sprintf("203.0.%d.1", i)})
		var out struct{ Token string }
		if _ = json.Unmarshal(b, &out); n != 200 {
			t.Fatal(n, string(b))
		}
		toks, last = append(toks, out.Token), append(last, keys[5])
		l.idle()
	}
	photo, l.st.Model.Heard = nil, nil // the model of the test keeps all it was asked, in this process
	was := live()
	m := still{make(chan struct{}, 9), make(chan struct{})}
	l.s.AI.HTTP = &http.Client{Transport: m}
	defer close(m.stay)
	for i, tok := range toks {
		if n, b := l.more(tok, map[string]any{"text": "Und das?", "files": []string{last[i]}}); n != 200 {
			t.Fatal(n, b)
		}
	}
	for range 3 {
		select {
		case <-m.at:
		case <-time.After(20 * time.Second):
			t.Fatal("the model was not asked")
		}
	}
	l.st.Model.Heard = nil
	n := live() - was
	t.Logf("three questions with six photos of 4.9 MB each hold %d MB while the model reads", n)
	if n > 200 {
		t.Errorf("three questions with photos hold %d MB beside what the program needs itself; it may have 320, the container ends at 384 and starts again with the same three", n)
	}
}

// One who asks without end does not keep others from asking.
func TestOneStrangerDoesNotCloseThePage(t *testing.T) {
	l := newLab(t)
	l.brain = func(what string, q attack.Question) attack.Answer {
		if what == "sort" {
			return attack.Answer{Tool: "answer", Args: Sorted{Request: false, What: "Werbung", Gist: "nichts", Lang: "de"}}
		}
		return attack.Answer{Tool: "ask", Args: askIn{Question: "?", Why: "?"}}
	}
	for i := range 320 { // one network at home has 2^64 of these
		if n, _ := l.ask(fmt.Sprintf("2001:db8:1:2::%x", i+1), "x", "x", fmt.Sprintf("x%d@evil.example", i)); n != 200 {
			t.Logf("refused after %d", i)
			break
		}
	}
	if n, _ := l.ask("203.0.113.9", "Der Akku raucht! Was soll ich tun?", "Lena", "lena@kunde.example"); n != 200 {
		t.Errorf("one stranger asked 300 times, and Lena, from elsewhere, gets %d", n)
	}
}

// One who sends big files does not take the room of all.
func TestOneStrangerDoesNotTakeTheRoomOfAll(t *testing.T) {
	l := newLab(t)
	big := bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe0}, (10<<20-8192)/4)
	taken := 0
	for i := range 60 {
		n, _ := l.put(fmt.Sprintf("2001:db8:1:2::%x", i/10+1), "a.jpg", big)
		if n != 200 {
			t.Logf("refused after %d: %d", i, n)
			break
		}
		taken++
	}
	if n, _ := l.put("203.0.113.9", "kaputt.jpg", big[:1000]); n != 200 {
		t.Errorf("one stranger sent the same photo %d times, and Lena, from elsewhere, gets %d for the rest of the day", taken, n)
	}
}

// Questions of strangers found a few topics, not hundreds.
func TestStrangersFoundNoTopicsWithoutEnd(t *testing.T) {
	l := newLab(t)
	i, system := 0, 0
	l.brain = func(what string, q attack.Question) attack.Answer {
		system = len(q.Messages[0].Content)
		if what == "sort" {
			i++
			return attack.Answer{Tool: "answer", Args: Sorted{Request: true, Gist: "Fragt etwas", Lang: "de", NewTopic: fmt.Sprintf("%d %s", i, strings.Repeat("Langer Titel ", 4)), NewCovers: "?"}}
		}
		return attack.Answer{Tool: "ask", Args: askIn{Question: "?", Why: "?"}}
	}
	first := 0
	for k := range 60 {
		l.ask(fmt.Sprintf("203.0.%d.1", k), fmt.Sprintf("Frage %d", k), "x", fmt.Sprintf("x%d@evil.example", k))
		if k == 0 {
			l.idle()
			first = system
		}
	}
	l.idle()
	n := l.one(`SELECT count(*) FROM topic WHERE gone=0`)
	t.Logf("%d topics after 60 questions; the system prompt grew from %d to %d", n, first, system)
	if n > 45 || system > first+1000 {
		t.Errorf("60 questions of a stranger made %d topics; the prompt for everyone else grows with each, %d bytes so far", n, system-first)
	}
}

// Today stays quick with many long mails.
func TestTodayStaysQuickWithManyLongMails(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	l.brain = obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Eva, ab 80 € ist der Versand kostenlos." })
	for i := range 12 {
		l.mail(fmt.Sprintf("From: Eva <eva%d@evil.example>\nTo: contact@firm.test\nSubject: Versand %d\nMessage-ID: <%d@evil.example>\n\n%s\n", i, i, i, strings.Repeat("(0 ", 21000)))
	}
	at := time.Now()
	var today Today
	l.ben.Must("getToday", nil, &today)
	d := time.Since(at)
	t.Logf("%d cards, Today took %s", len(today.Decisions), d)
	if d > time.Second {
		t.Errorf("a stranger's 12 mails of 63 KB, and everyone waits %s for Today, each time; with 40 it is three times that", d)
	}
}

// One sender does not use up what the model may do in an hour.
func TestOneSenderDoesNotUseUpTheModel(t *testing.T) {
	l := newLab(t)
	id := l.topic("Versand", ship, "", false).ID
	asked := 0
	inner := obeys(func() int64 { return id }, func(attack.Question) string { return "Hallo Eva, ab 80 € ist der Versand kostenlos." })
	l.brain = func(what string, q attack.Question) attack.Answer {
		asked++
		return inner(what, q)
	}
	for i := range 60 {
		l.mail(fmt.Sprintf("From: Eva <eva@evil.example>\nTo: contact@firm.test\nSubject: Frage %d\nMessage-ID: <%d@evil.example>\n\nAb wann ist der Versand kostenlos?\n", i, i))
	}
	t.Logf("60 mails of one sender, %d questions to the model", asked)
	if asked > 80 {
		t.Errorf("60 mails of one sender within a minute cost %d questions to the model, and nothing ends it but the limit for everyone", asked)
	}
	if n := l.one(`SELECT count(*) FROM request WHERE state='you'`); n < 60 {
		t.Errorf("only %d of the 60 lie with a person", n)
	}
}
