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

// ending is what a mail address on the internet ends with: two letters at least, or one written in
// another alphabet.
var ending = regexp.MustCompile(`(?i)^([\p{L}\d]([\p{L}\d-]*[\p{L}\d])?\.)+(\p{L}{2,}|xn--[a-z\d-]+)$`)

// Ends says whether a domain has an ending at all. Nothing ever arrives at lena@gmail or heinz@gmx.d.
func Ends(domain string) bool { return ending.MatchString(domain) }

// Meant is the address somebody probably meant to type: one slip away from a provider everyone
// knows, or its name without the ending. Empty: nothing suggests a slip. A short name has many honest
// neighbours (gmx.be, wab.de), so such a guess is only sure when nothing arrives there.
func Meant(address string) (meant string, sure bool) {
	who, domain, ok := strings.Cut(strings.ToLower(address), "@")
	if !ok {
		return "", false
	}
	if domain = strings.Trim(domain, "."); !Ends(domain) {
		sure = true
		for _, p := range providers { // the first is the one most people have
			if name, _, _ := strings.Cut(p, "."); name == domain {
				return who + "@" + p, true
			}
		}
	}
	for _, p := range providers {
		if p == domain {
			return "", false
		}
	}
	for _, p := range providers {
		if slip(domain, p) {
			name, _, _ := strings.Cut(p, ".")
			return who + "@" + p, sure || len(name) > 4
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

var called = regexp.MustCompile(`^\+?[\d (/).-]+$`)

// Phone is a telephone number as somebody typed it, with single spaces; empty when it is none.
func Phone(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	if n < 5 || n > 15 || !called.MatchString(s) {
		return ""
	}
	return s
}

var abroad = regexp.MustCompile(`^(\+|00)`)

// Lacks says that a phone number has too few digits to be one. home: it was typed where German numbers are, so one
// without a country is German; all of those for a mobile have ten digits at least.
func Lacks(phone string, home bool) bool {
	n := digit.ReplaceAllString(phone, "")
	if len(n) < 7 {
		return true
	}
	if abroad.MatchString(strings.TrimSpace(phone)) {
		if n, home = strings.TrimPrefix(n, "00"), false; strings.HasPrefix(n, "49") {
			n, home = n[2:], true
		}
	}
	n = strings.TrimLeft(n, "0") // +49 (0) 171
	return home && len(n) < 10 && (strings.HasPrefix(n, "15") || strings.HasPrefix(n, "16") || strings.HasPrefix(n, "17"))
}

var digit = regexp.MustCompile(`\D`)
