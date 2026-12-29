package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sebastienfr/playlist/internal/store"
)

func TestGuessesCountDistinctCodesForAWhile(t *testing.T) {
	var g guesses
	now := time.Now()
	for range 2 * maxGuesses {
		g.add("a", "SAME22", now)
	}
	if g.blocked("a", now) {
		t.Error("blocked for one code tried again and again")
	}
	for i := range maxGuesses {
		g.add("a", fmt.Sprint(i), now)
	}
	if !g.blocked("a", now) || g.blocked("b", now) {
		t.Error("only the guessing address must be blocked")
	}
	if g.blocked("a", now.Add(guessWindow)) {
		t.Error("still blocked after the window")
	}
}

func TestAddressOfGroupsAHome(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "2001:db8:1:2:5::6": "2001:db8:1:2::/64",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Forwarded-For", ip)
		if got := addressOf(r); got != want {
			t.Errorf("%s: %s, want %s", ip, got, want)
		}
	}
}

func TestGuessingCodesIsLimited(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	guest := e.browser()
	for i := range maxGuesses {
		guest.refused(http.StatusNotFound, "GET", "/api/games/ZZZZZ"+string(store.CodeAlphabet[i]), nil)
	}
	guest.refused(http.StatusTooManyRequests, "GET", path, nil)
	guest.refused(http.StatusTooManyRequests, "GET", path+"/events", nil)
	guest.refused(http.StatusTooManyRequests, "POST", path+"/join", m{"name": "Léa"})
	guest.refused(http.StatusTooManyRequests, "POST", path+"/submit", nil)

	// Everybody here shares the same address.
	players[0].ok("POST", path+"/reopen", nil)
	host.ok("GET", path, nil)

	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Errorf("another address: %d", res.StatusCode)
	}
}

func TestMalformedCodesAreUnknown(t *testing.T) {
	e := newEnv(t)
	for _, code := range []string{"A%2FB", "__x__", "ABC"} {
		e.browser().refused(http.StatusNotFound, "GET", "/api/games/"+code, nil)
	}
}
