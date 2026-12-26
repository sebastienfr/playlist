package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/live"
	"github.com/sebastienfr/playlist/internal/store"
)

const (
	pageTV          = "tv"
	eventStream     = "text/event-stream"
	heartbeatPeriod = 20 * time.Second
	heartbeat       = ": ping\n\n"
	goneEvent       = "event: gone\ndata: {}\n\n"
	retryHint       = "retry: 1000\n\n"
)

type event struct {
	game.View
	JoinURL string `json:"joinUrl,omitempty"`
}

// handleEvents sends the page a full view at each change, until it leaves.
func (a *API) handleEvents(w http.ResponseWriter, r *http.Request) {
	g, err := a.Store.Get(r.Context(), codeOf(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	seat, view := seatOf(r), a.phoneView
	if r.URL.Query().Get("as") == pageTV {
		user, ok, err := a.Auth.Current(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, msgNoSession)
			return
		}
		if g.Host != user.ID {
			a.fail(w, r, store.ErrNotFound)
			return
		}
		seat, view = "", a.tvView
	}
	page := a.Hub.Open(g.Code, seat)
	defer page.Close()

	w.Header().Set(httpx.HeaderContentType, eventStream)
	stream := http.NewResponseController(w)
	send := func(text string) bool {
		if _, err := w.Write([]byte(text)); err != nil {
			return false
		}
		return stream.Flush() == nil
	}
	if !send(retryHint) {
		return
	}
	beat := time.NewTicker(heartbeatPeriod)
	defer beat.Stop()
	var last []byte
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.Stopping:
			return
		case <-beat.C:
			if !send(heartbeat) {
				return
			}
		case <-page.Changed:
			g, ok := page.Latest()
			if !ok {
				continue
			}
			if g == nil {
				send(goneEvent)
				return
			}
			data, err := json.Marshal(view(g, page, seat))
			if err != nil {
				a.log(r, err)
				return
			}
			if bytes.Equal(data, last) {
				continue
			}
			last = data
			if !send(fmt.Sprintf("data: %s\n\n", data)) {
				return
			}
		}
	}
}

func (a *API) phoneView(g *game.Game, _ *live.Page, seat string) event {
	return event{View: g.PhoneView(seat, time.Now())}
}

func (a *API) tvView(g *game.Game, page *live.Page, _ string) event {
	connected := func(id string) bool {
		p := g.Player(id)
		return p != nil && page.SeatOpen(p.TokenHash)
	}
	return event{View: g.HostView(connected, time.Now()), JoinURL: a.JoinOrigin + joinPath + g.Code}
}
