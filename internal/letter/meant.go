package letter

import (
	"regexp"
	"strings"
)

// providers are the places most people have their mail with: what a slip of the finger most likely
// meant.
var providers = strings.Fields(`gmail.com googlemail.com gmx.de gmx.net gmx.at gmx.ch gmx.com web.de t-online.de freenet.de
	outlook.com outlook.de hotmail.com hotmail.de live.com live.de yahoo.com yahoo.de icloud.com posteo.de mailbox.org
	proton.me protonmail.com aol.com arcor.de bluewin.ch orange.fr free.fr laposte.net libero.it hotmail.fr yahoo.fr`)

// Meant is the address somebody probably meant to type: one slip away from a provider everyone
// knows. Empty: nothing suggests a slip. A short name has many honest neighbours (gmx.be, wab.de), so
// such a guess is only sure when nothing arrives there.
func Meant(address string) (meant string, sure bool) {
	who, domain, ok := strings.Cut(strings.ToLower(address), "@")
	if !ok {
		return "", false
	}
	for _, p := range providers {
		if p == domain {
			return "", false
		}
	}
	for _, p := range providers {
		if slip(domain, p) {
			name, _, _ := strings.Cut(p, ".")
			return who + "@" + p, len(name) > 4
		}
	}
	return "", false
}

// slip says whether two words are one letter apart: one too many, one missing, one wrong, or two
// swapped.
func slip(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	switch len(a) - len(b) {
	case 1:
		return a[i+1:] == b[i:]
	case 0:
		return i < len(a) && (a[i+1:] == b[i+1:] || i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:])
	}
	return false
}

var address = regexp.MustCompile(`[\p{L}\d._%+-]+@[\p{L}\d-]+(\.[\p{L}\d-]+)+`)

// SameHouse: both addresses are of one company, such as sales@ and paula@ its domain. Everyone has a
// mailbox at a big provider, so there only the same address counts.
func SameHouse(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	_, x, _ := strings.Cut(a, "@")
	_, y, _ := strings.Cut(b, "@")
	return a == b || x != "" && x == y && !has(providers, x)
}

// Addresses are the mail addresses a text names.
func Addresses(text string) []string {
	var out []string
	for _, a := range address.FindAllString(text, -1) {
		if a = strings.ToLower(a); !has(out, a) {
			out = append(out, a)
		}
	}
	return out
}
