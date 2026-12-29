package api

import (
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/store"
)

const (
	maxGuesses   = 30
	guessWindow  = 10 * time.Minute
	maxGuessers  = 10_000
	homeIPv6Bits = 64
)

// guesses counts the unknown codes each address tried. A code tried twice counts
// once: a phone left on a deleted session keeps asking for it.
type guesses struct {
	mu   sync.Mutex
	from map[string]guesser
}

type guesser struct {
	codes map[string]struct{}
	until time.Time
}

func (g *guesses) add(address, code string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	who, ok := g.from[address]
	if !ok || !now.Before(who.until) {
		if g.from == nil || len(g.from) >= maxGuessers {
			g.from = map[string]guesser{}
		}
		who = guesser{codes: map[string]struct{}{}, until: now.Add(guessWindow)}
		g.from[address] = who
	}
	if len(who.codes) < maxGuesses {
		who.codes[code] = struct{}{}
	}
}

func (g *guesses) blocked(address string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	who := g.from[address]
	return len(who.codes) >= maxGuesses && now.Before(who.until)
}

// addressOf groups the IPv6 addresses of one home, which are countless.
func addressOf(r *http.Request) string {
	raw := httpx.ClientIP(r)
	ip, err := netip.ParseAddr(raw)
	if err != nil || !ip.Is6() || ip.Is4In6() {
		return raw
	}
	home, _ := ip.Prefix(homeIPv6Bits)
	return home.String()
}

// guarded refuses an address that tried too many codes, except for the players
// and the host already in: they may share it with whoever is guessing.
func (a *API) guarded(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !store.ValidCode(codeOf(r)) {
			writeError(w, http.StatusNotFound, msgNoSession)
			return
		}
		if a.guesses.blocked(addressOf(r), time.Now()) {
			known, err := a.known(r)
			if err != nil {
				a.fail(w, r, err)
				return
			}
			if !known {
				writeError(w, http.StatusTooManyRequests, msgGuessing)
				return
			}
		}
		next(w, r)
	}
}

func (a *API) known(r *http.Request) (bool, error) {
	if _, ok, err := a.Auth.Current(r); ok || err != nil {
		return ok, err
	}
	seat := seatOf(r)
	if seat == "" {
		return false, nil
	}
	g, err := a.Store.Get(r.Context(), codeOf(r))
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil && g.ByToken(seat) != nil, err
}
