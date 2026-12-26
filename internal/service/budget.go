package service

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What someone outside may use up of what is there for everyone. One sender is one network: a house has one IPv4
// address, and more IPv6 addresses than anyone can count. It is known in memory only and for a day at most.

type networkKey struct{}

// visitor is someone nobody knows, and the network they come from.
func visitor(r *http.Request) context.Context {
	ctx := who.With(r.Context(), who.Person{Via: who.Visitor, Lang: words.Pick(r.Header.Get("Accept-Language"))})
	if l := r.Header.Get("Accept-Language"); len(l) > 1 {
		ctx = context.WithValue(ctx, tongueKey{}, strings.ToLower(l[:2]))
	}
	return context.WithValue(ctx, networkKey{}, network(r))
}

var twoLetters = regexp.MustCompile(`^[a-z]{2}$`)

// readsIn is the language somebody reads our page in, "" where it did not come from there.
func readsIn(ctx context.Context, c Channel) string {
	if l, _ := ctx.Value(tongueKey{}).(string); c == ByPage && twoLetters.MatchString(l) {
		return l
	}
	return ""
}

func network(r *http.Request) string {
	from, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		from = r.RemoteAddr
	}
	// The cell's entry adds the caller as the last one; what stands before it anyone can write.
	if x := r.Header.Get("X-Forwarded-For"); x != "" {
		from = strings.TrimSpace(x[strings.LastIndex(x, ",")+1:])
	}
	if a, err := netip.ParseAddr(from); err == nil && a.Unmap().Is6() {
		if p, err := a.WithZone("").Prefix(48); err == nil {
			return p.String()
		}
	}
	return from
}

type usedUp struct {
	span int64
	by   map[string]int64
}

var (
	budgetMu sync.Mutex
	budgets  = map[*app.Kit]map[string]*usedUp{}
)

// spend takes n of the most the network someone comes from gets of something in a span of time; false: it is used up.
func (s *Service) spend(ctx context.Context, what string, n, most int64, in time.Duration) bool {
	from, _ := ctx.Value(networkKey{}).(string)
	return from == "" || s.use(what, from, n, most, in) // or nobody from outside
}

func (s *Service) use(what, from string, n, most int64, in time.Duration) bool {
	budgetMu.Lock()
	defer budgetMu.Unlock()
	mine := budgets[s.Kit]
	if mine == nil {
		mine = map[string]*usedUp{}
		budgets[s.Kit] = mine
	}
	span := now().UnixNano() / int64(in)
	if mine[what] == nil || mine[what].span != span {
		mine[what] = &usedUp{span, map[string]int64{}}
	}
	if mine[what].by[from]+n > most {
		return false
	}
	mine[what].by[from] += n
	return true
}
