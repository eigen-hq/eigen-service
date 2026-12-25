package service

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
)

func whose(customer int64) map[string]any { return map[string]any{"ref": customerRef(customer)} }

func (w *world) forget(customer int64) app.Forgetting {
	w.Helper()
	return do[app.Forgetting](w, "forgetPerson", whose(customer))
}

// copy is everything about a customer: the file, and what one reads in it.
func (w *world) copy(customer int64) (int64, string) {
	w.Helper()
	c := do[app.Copy](w, "exportPerson", whose(customer))
	_, raw, err := w.s.Files.Read(w.ctx, c.File.ID)
	w.ok(err)
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	w.ok(err)
	var all strings.Builder
	for _, f := range z.File {
		all.WriteString(f.Name + "\n")
		r, err := f.Open()
		w.ok(err)
		b, err := io.ReadAll(r)
		w.ok(err)
		all.Write(b)
	}
	return c.File.ID, all.String()
}

func TestWhatThereIsAboutSomebody(t *testing.T) {
	w := start(t)
	w.s.AI.URL = ""
	w.mail("lena@kunde.example", "Versand", "Ab wann ist der Versand umsonst?")
	x := w.only()
	file := w.file("Rad.txt", "mein Rad")
	w.ok(w.s.DB.Update(w.ctx, "message", x.Messages[0].ID, store.Set{"files": []int64{file}}))
	look := do[app.Forgetting](w, "lookAtForgetting", whose(x.Customer.ID))
	if s := strings.Join(look.First, "\n"); len(look.Goes) != 3 || len(look.Stays) != 0 || look.Letter == nil || !strings.Contains(s, "wartet noch auf eine Antwort") || !strings.Contains(s, "im Postfach") {
		t.Fatalf("%+v", look)
	}
	if _, s := w.copy(x.Customer.ID); !strings.Contains(s, "Dateien/Rad.txt") || !strings.Contains(s, "mein Rad") {
		t.Error(s)
	}
	if l := do[app.Periods](w, "listPeriods", app.None{}).Periods; len(l) < 5 || !strings.Contains(l[0].Until, "36 Monate") {
		t.Errorf("%+v", l)
	}
	w.forget(x.Customer.ID)
	if _, err := w.s.Files.Get(w.ctx, file); err == nil {
		t.Error("what they sent is still there")
	}
}
