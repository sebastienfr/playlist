package game

import "slices"

const (
	// MaxShots bounds the pictures of an evening, kept in its document.
	MaxShots = 200
	// shotsOnTV is enough for the screen to miss none, even when views are skipped.
	shotsOnTV = 20
)

// Shot is a picture a player took during the game.
type Shot struct {
	Name string `firestore:"name" json:"name"`
	By   string `firestore:"by" json:"by"`
}

// Playlist gathers on Spotify the songs played for a theme.
type Playlist struct {
	Theme  string   `firestore:"theme"`
	ID     string   `firestore:"id"`
	Tracks []string `firestore:"tracks"`
}

type PlaylistView struct {
	Theme string `json:"theme"`
	ID    string `json:"id"`
}

func (g *Game) AddShot(playerID, name string) error {
	switch {
	case g.Player(playerID) == nil:
		return ErrUnknownPlayer
	case !g.inRound() && g.Phase != PhaseEnd:
		return ErrNotPlaying
	case len(g.Shots) >= MaxShots:
		return ErrTooManyShots
	}
	g.Shots = append(g.Shots, Shot{Name: name, By: playerID})
	return nil
}

// finished gives the results of the finished games only, rematches included.
func (g *Game) finished() []Result {
	if g.Phase == PhaseEnd {
		return g.Results
	}
	return g.Results[:g.Finished]
}

// MissingSongs lists, by theme, the songs played that its playlist lacks. The ID is
// empty while there is no playlist. Songs written by hand are unknown to Spotify.
func (g *Game) MissingSongs() []Playlist {
	var missing []Playlist
	for _, r := range g.finished() {
		theme, track := r.Round.Theme, r.Round.Track
		made := Playlist{}
		if p := g.playlist(theme); p != nil {
			made = *p
		}
		if track.Typed() || slices.Contains(made.Tracks, track.ID) {
			continue
		}
		i := slices.IndexFunc(missing, func(p Playlist) bool { return p.Theme == theme })
		if i < 0 {
			i = len(missing)
			missing = append(missing, Playlist{Theme: theme, ID: made.ID})
		}
		if !slices.Contains(missing[i].Tracks, track.ID) {
			missing[i].Tracks = append(missing[i].Tracks, track.ID)
		}
	}
	return missing
}

// KeepPlaylist remembers a theme's playlist and the songs just added to it.
func (g *Game) KeepPlaylist(theme, id string, added []string) {
	p := g.playlist(theme)
	if p == nil {
		g.Playlists = append(g.Playlists, Playlist{Theme: theme, ID: id})
		p = &g.Playlists[len(g.Playlists)-1]
	}
	p.Tracks = append(p.Tracks, added...)
}

func (g *Game) playlist(theme string) *Playlist {
	i := slices.IndexFunc(g.Playlists, func(p Playlist) bool { return p.Theme == theme })
	if i < 0 {
		return nil
	}
	return &g.Playlists[i]
}

// playlistViews leaves out the playlists still empty.
func (g *Game) playlistViews() []PlaylistView {
	views := []PlaylistView{}
	for _, p := range g.Playlists {
		if len(p.Tracks) > 0 {
			views = append(views, PlaylistView{Theme: p.Theme, ID: p.ID})
		}
	}
	return views
}
