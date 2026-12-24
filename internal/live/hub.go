// Package live shares one storage listener per session between its open pages.
package live

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/sebastienfr/playlist/internal/game"
)

const retryDelay = time.Second

// Watch follows a session until ctx ends; see store.Store.Watch.
type Watch func(ctx context.Context, code string, onChange func(*game.Game)) error

type Hub struct {
	watch  Watch
	logger *slog.Logger
	mu     sync.Mutex
	rooms  map[string]*room
}

type room struct {
	stop   context.CancelFunc
	pages  map[*Page]struct{}
	latest *game.Game
	loaded bool
}

// Page is one open page. Changed is signalled whenever Latest may differ.
type Page struct {
	Changed chan struct{}
	hub     *Hub
	code    string
	seat    string
}

func NewHub(watch Watch, logger *slog.Logger) *Hub {
	return &Hub{watch: watch, logger: logger, rooms: map[string]*room{}}
}

// Open subscribes a page; seat is the player's token hash, empty for others.
func (h *Hub) Open(code, seat string) *Page {
	p := &Page{Changed: make(chan struct{}, 1), hub: h, code: code, seat: seat}
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[code]
	if r == nil {
		ctx, cancel := context.WithCancel(context.Background())
		r = &room{stop: cancel, pages: map[*Page]struct{}{}}
		h.rooms[code] = r
		go h.follow(ctx, code, r)
	}
	r.pages[p] = struct{}{}
	r.signal()
	return p
}

// Close unsubscribes the page; the last one stops the listener.
func (p *Page) Close() {
	h := p.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[p.code]
	if r == nil {
		return
	}
	delete(r.pages, p)
	if len(r.pages) == 0 {
		r.stop()
		delete(h.rooms, p.code)
		return
	}
	r.signal()
}

// Latest returns the current session, shared and read-only, nil once deleted.
// ok is false until the first version arrives.
func (p *Page) Latest() (g *game.Game, ok bool) {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	r := p.hub.rooms[p.code]
	if r == nil {
		return nil, false
	}
	return r.latest, r.loaded
}

// SeatOpen tells whether a page is open for this token hash.
func (p *Page) SeatOpen(seat string) bool {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	r := p.hub.rooms[p.code]
	if r == nil {
		return false
	}
	for other := range r.pages {
		if other.seat == seat {
			return true
		}
	}
	return false
}

func (h *Hub) follow(ctx context.Context, code string, r *room) {
	for {
		err := h.watch(ctx, code, func(g *game.Game) {
			h.mu.Lock()
			defer h.mu.Unlock()
			r.latest, r.loaded = g, true
			r.signal()
		})
		if ctx.Err() != nil {
			return
		}
		h.logger.Error("session listener", slog.Any("error", err))
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryDelay):
		}
	}
}

func (r *room) signal() {
	for p := range r.pages {
		select {
		case p.Changed <- struct{}{}:
		default:
		}
	}
}
