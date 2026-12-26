package service

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/mail"
)

// S-125: name, number and mail address, each of them theirs, another, or not said. For each of the 27 there is one
// answer, whoever asks: the form, the agent or an assistant.
func TestWhoseCallIsIt(t *testing.T) {
	c := contact{ID: 1, Name: "Herr Bremer", Email: "bremer@kunde.example", Phone: "0171 1958007", Also: "030 5551234"}
	names := map[string]string{"theirs": "Herr Bremer", "another": "Frau Weber", "none": ""}
	phones := map[string]string{"theirs": "+49 171 1958007", "another": "0172 2109001", "none": ""}
	mails := map[string]string{"theirs": "Bremer@kunde.example", "another": "b@andere.example", "none": ""}
	for _, x := range []struct {
		name, phone, mail string
		is                match
	}{
		{"theirs", "theirs", "theirs", them}, {"theirs", "another", "theirs", them}, {"theirs", "none", "theirs", them},
		{"another", "theirs", "theirs", them}, {"another", "another", "theirs", them}, {"another", "none", "theirs", them},
		{"none", "theirs", "theirs", them}, {"none", "another", "theirs", them}, {"none", "none", "theirs", them},

		{"theirs", "theirs", "none", them}, {"theirs", "another", "none", perhaps}, {"theirs", "none", "none", them},
		{"another", "theirs", "none", nobody}, {"another", "another", "none", nobody}, {"another", "none", "none", nobody},
		{"none", "theirs", "none", likely}, {"none", "another", "none", nobody}, {"none", "none", "none", nobody},

		{"theirs", "theirs", "another", perhaps}, {"theirs", "another", "another", perhaps}, {"theirs", "none", "another", perhaps},
		{"another", "theirs", "another", nobody}, {"another", "another", "another", nobody}, {"another", "none", "another", nobody},
		{"none", "theirs", "another", nobody}, {"none", "another", "another", nobody}, {"none", "none", "another", nobody},
	} {
		g := claim{name: names[x.name], phone: phones[x.phone], mail: mails[x.mail]}
		if is := g.fits(c); is != x.is {
			t.Errorf("name %s, number %s, address %s: %d, not %d", x.name, x.phone, x.mail, is, x.is)
		}
		// Whoever took nobody in the form, and whoever types on the page, is known by a number or an address alone.
		firm := x.is
		if firm < them || x.mail != "theirs" && x.phone != "theirs" {
			firm = nobody
		}
		if g.firm = true; g.fits(c) != firm {
			t.Errorf("firm, name %s, number %s, address %s: %d, not %d", x.name, x.phone, x.mail, g.fits(c), firm)
		}
		if g.stranger = true; g.fits(c) != map[bool]match{true: them}[x.mail == "theirs"] {
			t.Errorf("a stranger, name %s, number %s, address %s: %d", x.name, x.phone, x.mail, g.fits(c))
		}
	}
	// What is missing here says nothing against them.
	for _, x := range []struct {
		c  contact
		g  claim
		is match
	}{
		{contact{Name: "Uwe Kolb", Email: "uwe@kunde.example"}, claim{name: "Uwe Kolb", phone: "0171 1958007"}, likely},
		{contact{Name: "Uwe Kolb", Phone: "0171 1958007"}, claim{name: "Uwe Kolb", mail: "uwe@kunde.example"}, perhaps},
		{contact{Name: "Uwe Kolb", Phone: "0171 1958007"}, claim{name: "Uwe Kolb", phone: "0171 1958007", mail: "uwe@kunde.example"}, perhaps},
		{contact{Phone: "0171 1958007"}, claim{name: "Uwe Kolb", phone: "0171 1958007"}, them},
		{contact{Phone: "0171 1958007"}, claim{phone: "0171 1958007"}, them},
		{contact{Name: "Uwe Kolb"}, claim{name: "Herr Kolb"}, likely},
		{contact{Name: "Uwe Kolb"}, claim{name: "Uwe"}, nobody},
		{contact{Name: "Uwe Kolb"}, claim{name: "Frau Kolb"}, likely},
		{contact{Name: "Uwe", Phone: "0171 1958007"}, claim{name: "Uwe", phone: "0171 1958007"}, them},
		{c, claim{name: "Bremer", phone: "030 5551234"}, them},
		// A colleague or the agent named the customer: then only what speaks against it counts.
		{contact{Name: "Uwe", Email: "uwe@kunde.example"}, claim{named: true}, them},
		{contact{Name: "Uwe", Email: "uwe@kunde.example"}, claim{named: true, phone: "0171 1958007"}, likely},
		{c, claim{named: true, phone: "0172 2109001"}, perhaps},
		{c, claim{named: true, name: "Frau Weber"}, nobody},
	} {
		if is := x.g.fits(x.c); is != x.is {
			t.Errorf("%+v as %+v: %d, not %d", x.g, x.c, is, x.is)
		}
	}
}

// F82: Herr Bremer calls from another number than the Herr Bremer we know. Nobody takes him for him unasked, and the
// number he gave stays, on every way in.
func TestTheSameNameFromAnotherNumber(t *testing.T) {
	l := newLab(t)
	const old, other = "0171 1958007", "0172 2109001"
	var known, r Request
	l.ada.Must("createRequest", map[string]any{"text": "Fragt nach Öffnungszeiten.", "name": "Herr Bremer", "phone": old, "email": "bremer@kunde.example", "read": true}, &known)
	apart := func(way string, r Request, says bool) {
		t.Helper()
		if r.Customer == known.Customer || r.Phone != other || r.Name != "Herr Bremer" || r.Email != "" {
			t.Errorf("%s: %+v", way, r)
		}
		if says != strings.Contains(r.Stands, old) {
			t.Errorf("%s says %q", way, r.Stands)
		}
	}
	// The form takes nobody and asks.
	var got form.Read
	const words = "Herr Bremer, " + other + ", sein Licht flackert."
	l.ada.Must("readForm", map[string]any{"form": "call", "words": words}, &got)
	if f := got.Fields; f["to"].Value != nil || f["name"].Value != "Herr Bremer" || f["phone"].Value != other {
		t.Errorf("the form: %+v", f)
	}
	var is Recognized
	if l.ada.Must("recognizeCustomer", map[string]any{"name": "Herr Bremer", "phone": other}, &is); is.Is != "perhaps" || is.Customer.ID != known.Customer || !strings.Contains(is.Why, old) {
		t.Errorf("recognized as %+v", is)
	}
	// The agent and assistants name him, or leave the number in the text.
	for _, in := range []map[string]any{
		{"customer": "Herr Bremer", "phone": other}, // from here on there are two
		{"customer": known.Customer, "phone": other},
		{"customer": known.Customer, "name": "Herr Bremer", "phone": other},
	} {
		in["text"] = "Sein Licht flackert."
		var r Request
		l.ada.Must("createRequest", in, &r)
		apart(fmt.Sprint(in), r, true)
	}
	l.ada.Must("createRequest", map[string]any{"text": words, "name": "Herr Bremer", "phone": other, "read": true}, &r)
	apart("the form", r, false)
	r = Request{}
	l.ada.Must("createRequest", map[string]any{"text": words, "customer": known.Customer}, &r)
	apart("in the text", r, true)
	// Somebody says that it is him: it stands with him, he is called back where he called from, and from then on that
	// number is his, too.
	r = Request{}
	l.ada.Must("createRequest", map[string]any{"text": words, "customer": known.Customer, "phone": other, "same": true, "read": true}, &r)
	if r.Customer != known.Customer || r.Phone != other || r.Email == "" {
		t.Errorf("the same: %+v", r)
	}
	if known, err := l.s.customer(l.rule(), known.Customer); err != nil || known.Phone != old {
		t.Errorf("%+v %v", known, err)
	}
	var whole Whole
	l.ada.Must("changeCustomer", map[string]any{"customer": known.Customer, "phone": "030 5559876"}, nil)
	if l.ada.Must("getRequest", map[string]any{"request": r.ID}, &whole); whole.Request.Phone != "030 5559876" {
		t.Errorf("the number a person put in does not hold: %+v", whole.Request)
	}

	// An address that is not theirs: a letter to a stranger would be worse than a second contact.
	var b Begun
	l.ada.Must("writeFirst", map[string]any{"customer": known.Customer, "email": "b@andere.example", "say": "Das Rad ist fertig."}, &b)
	if b.Customer == known.Customer || b.Email != "b@andere.example" || !strings.Contains(b.Says, "bremer@kunde.example") {
		t.Errorf("a letter to another address: %+v", b)
	}
	// On the page anyone types anyone's name and number.
	p, err := l.s.open(l.rule(), came{who: mail.Who{Name: "Herr Bremer"}, phone: "030 5559876", channel: ByPage, text: "Wann ist mein Rad fertig?", at: time.Now()})
	if l.ok(err); p.Customer == known.Customer {
		t.Errorf("the page: %+v", p)
	}
}

// Whom a colleague named stays the customer unless something said speaks against it, and then it is nobody else either
// who merely has the same name.
func TestWhomAColleagueNamed(t *testing.T) {
	l := newLab(t)
	call := func(in map[string]any) (r Request) {
		t.Helper()
		in["text"] = "Fragt nach einem Helm."
		l.ada.Must("createRequest", in, &r)
		return r
	}
	uwe := call(map[string]any{"name": "Uwe Kolb", "email": "uwe@kunde.example", "read": true}).Customer
	pia := call(map[string]any{"name": "Pia Lang", "phone": "0171 5551001", "read": true}).Customer
	weber := call(map[string]any{"name": "Frau Weber", "phone": "0171 5551002", "email": "weber@kunde.example", "read": true}).Customer
	jan := call(map[string]any{"name": "Jan Weber", "phone": "0171 5551003", "read": true}).Customer
	// The form sends the name along with whom it shows.
	for _, x := range []struct {
		in   map[string]any
		want int64
	}{
		{map[string]any{"customer": uwe, "name": "Uwe Kolb", "read": true}, uwe},
		{map[string]any{"customer": uwe, "read": true}, uwe},
		{map[string]any{"customer": pia, "name": "Frau Lang", "read": true}, pia},
		{map[string]any{"customer": uwe, "name": "Uwe Kolb", "phone": "0171 5551009", "read": true}, uwe}, // we had no number of theirs
	} {
		if r := call(x.in); r.Customer != x.want {
			t.Errorf("%v is %+v", x.in, r)
		}
	}
	// Frau Weber was meant and it was a Herr Weber: that is not Jan Weber for having the name, but for having the number.
	if r := call(map[string]any{"customer": weber, "name": "Herr Weber"}); r.Customer == weber || r.Customer == jan || r.Name != "Herr Weber" || !strings.Contains(r.Stands, "a contact of its own") {
		t.Errorf("Herr Weber: %+v", r)
	}
	if r := call(map[string]any{"customer": weber, "name": "Herr Weber", "phone": "0171 5551003"}); r.Customer != jan || !strings.Contains(r.Stands, "Jan Weber") {
		t.Errorf("Herr Weber on the number of Jan Weber: %+v", r)
	}
	// Called by a name that found somebody, and it is not them: the name is what was said.
	if r := call(map[string]any{"customer": "Frau Lang", "phone": "0171 5551010"}); r.Customer == pia || r.Name != "Frau Lang" || r.Phone != "0171 5551010" {
		t.Errorf("Frau Lang: %+v", r)
	}
	// It is them, with another address: answers would go to the old one, so that is put in first, and says so.
	for op, in := range map[string]map[string]any{
		"createRequest": {"customer": uwe, "email": "neu@kunde.example", "same": true, "text": "Fragt nach einem Helm."},
		"writeFirst":    {"customer": uwe, "email": "neu@kunde.example", "same": true, "say": "Das Rad ist fertig."},
	} {
		if n, b := l.ada.Call(op, in); n != 409 || !strings.Contains(string(b), "another-address") {
			t.Errorf("%s: %d %s", op, n, b)
		}
	}
	l.ada.Must("changeAddress", map[string]any{"customer": uwe, "email": "neu@kunde.example"}, nil)
	if r := call(map[string]any{"customer": uwe, "email": "neu@kunde.example", "same": true}); r.Customer != uwe || r.Email != "neu@kunde.example" {
		t.Errorf("%+v", r)
	}
	// However it came: the number they gave stays.
	if r := call(map[string]any{"customer": weber, "phone": "0171 5551011", "same": true, "channel": "assistant"}); r.Customer != weber || r.Phone != "0171 5551011" {
		t.Errorf("another way than by phone: %+v", r)
	}
}

// The number somebody called from outlives that two contacts or two requests become one, stands in what they get of
// their data, and goes with them.
func TestTheNumberOutlivesJoining(t *testing.T) {
	l := newLab(t)
	const old, other, third = "0171 5552001", "0171 5552002", "0171 5552003"
	call := func(in map[string]any) (r Request) {
		t.Helper()
		in["read"] = true
		l.ada.Must("createRequest", in, &r)
		return r
	}
	first := call(map[string]any{"text": "Fragt nach einem Helm.", "name": "Ines Moll", "phone": old, "email": "ines@kunde.example"})
	again := call(map[string]any{"text": "Ihr Licht flackert.", "name": "Ines Moll", "phone": other})
	if again.Customer == first.Customer {
		t.Fatalf("%+v", again)
	}
	l.ada.Must("changeAddress", map[string]any{"customer": again.Customer, "email": "ines@kunde.example"}, nil)
	see := func(id int64) Request {
		t.Helper()
		var w Whole
		l.ada.Must("getRequest", map[string]any{"request": id}, &w)
		return w.Request
	}
	if r := see(again.ID); r.Customer != first.Customer || r.Phone != other {
		t.Errorf("one contact now, and the number is %+v", r)
	}
	last := call(map[string]any{"text": "Der Helm drückt.", "customer": first.Customer, "phone": third, "same": true})
	l.ada.Must("joinRequests", map[string]any{"request": last.ID, "with": first.ID}, nil)
	if r := see(first.ID); r.Phone != third {
		t.Errorf("one request now, and the number is %+v", r)
	}
	p, err := l.s.somebody(l.rule(), customerRef(first.Customer))
	l.ok(err)
	var told strings.Builder
	for _, part := range p.Parts {
		lines, err := part.Lines(l.rule())
		l.ok(err)
		fmt.Fprint(&told, lines)
	}
	for _, n := range []string{old, other, third} {
		if !strings.Contains(told.String(), n) || !slices.Contains(p.Words, n) {
			t.Errorf("%s is missing in %s or %v", n, told.String(), p.Words)
		}
	}
	// Somebody else called from there, too: the number is no word that is only theirs.
	call(map[string]any{"text": "Fragt nach einem Schloss.", "name": "Ole Kern", "phone": "0171 5552009", "email": "ole@kunde.example"})
	call(map[string]any{"text": "Fragt nach einem Schloss.", "customer": "ole@kunde.example", "phone": old, "same": true})
	p, err = l.s.somebody(l.rule(), customerRef(first.Customer))
	if l.ok(err); slices.Contains(p.Words, old) || !slices.Contains(p.Words, other) {
		t.Errorf("%v", p.Words)
	}
}
