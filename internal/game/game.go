// Package game holds the rules of the party game: no network, no storage, injected randomness.
package game

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Phase string

const (
	PhaseSetup  Phase = "setup"
	PhaseLobby  Phase = "lobby"
	PhaseRound  Phase = "round"
	PhaseReveal Phase = "reveal"
	PhaseEnd    Phase = "end"
)

const (
	MinPlayers  = 3
	MaxPlayers  = 20
	ThemeCount  = 6
	ShortLength = 1
	FullLength  = 2
	LongLength  = ThemeCount

	maxThemes      = 40
	maxNameLength  = 16
	maxThemeLength = 70
	maxTitleLength = 60
)

var defaultThemes = []string{
	"Ta chanson inavouable", "Celle que tu chantes seul en voiture", "Celle de tes 15 ans",
	"Celle que tu veux à ton enterrement", "Celle qui te fait quitter la piste", "Celle que tout le monde aime sauf toi",
	"Celle qui te fait pleurer", "Celle qui te met de bonne humeur", "Celle que tu connais par cœur",
	"Celle de ton premier slow", "Celle qui te donne envie de tout casser", "La plus belle de tous les temps",
}

// Refusal is an action the rules forbid; its text is shown to the player.
type Refusal string

func (r Refusal) Error() string { return string(r) }

const (
	ErrUnknownPlayer Refusal = "Ce joueur n'est pas dans la partie."
	ErrNotInSetup    Refusal = "Reviens d'abord au réglage des thèmes."
	ErrThemeCount    Refusal = "Choisis exactement 6 thèmes."
	ErrTooManyThemes Refusal = "6 thèmes au maximum : retires-en un d'abord."
	ErrBankFull      Refusal = "Il y a déjà beaucoup de thèmes : choisis parmi eux."
	ErrStarted       Refusal = "La partie est lancée."
	ErrNotOpen       Refusal = "Le salon n'est pas encore ouvert."
	ErrJoinClosed    Refusal = "La partie a déjà commencé."
	ErrFull          Refusal = "La partie est complète."
	ErrNameMissing   Refusal = "Donne ton prénom."
	ErrNameTaken     Refusal = "Ce prénom est déjà pris."
	ErrSeatPending   Refusal = "Une demande est déjà en cours pour ce prénom : l'hôte doit y répondre."
	ErrNoSeat        Refusal = "Personne ne porte ce prénom dans la partie."
	ErrListsClosed   Refusal = "Les listes sont fermées."
	ErrListSent      Refusal = "Ta liste est envoyée. Rouvre-la pour la modifier."
	ErrListPartial   Refusal = "Il manque des morceaux dans ta liste."
	ErrSongPartial   Refusal = "Donne le titre et l'artiste."
	ErrUnknownTheme  Refusal = "Ce thème n'est plus dans la partie."
	ErrTooFewPlayers Refusal = "Il faut au moins 3 joueurs."
	ErrNotReady      Refusal = "Tout le monde n'est pas prêt."
	ErrAllPlayed     Refusal = "Tous les titres ont déjà été joués."
	ErrVoteClosed    Refusal = "Le vote est fermé."
	ErrAnswered      Refusal = "Tu as déjà répondu."
	ErrClockStopped  Refusal = "Le chrono est arrêté : attends qu'il reparte."
	ErrBadChoice     Refusal = "Choix invalide."
	ErrSetAside      Refusal = "Tu as été mis de côté. Demande à revenir dans la partie."
	ErrNoVote        Refusal = "Personne n'a voté."
	ErrNoRound       Refusal = "Pas de morceau en cours."
	ErrNotRevealed   Refusal = "Révèle d'abord la réponse."
	ErrNotPlaying    Refusal = "La partie n'est pas en cours."
	ErrTooManyShots  Refusal = "L'album de la soirée est plein."
)

func errSongTwice(theme string) Refusal {
	return Refusal("Ce titre est déjà dans ta liste, pour « " + theme + " ».")
}

type Track struct {
	ID     string `firestore:"id" json:"id"`
	Title  string `firestore:"title" json:"title"`
	Artist string `firestore:"artist" json:"artist"`
	Cover  string `firestore:"cover" json:"cover"`
	// Duration in milliseconds is known only to the player, not stored nor shown.
	Duration int `firestore:"-" json:"-"`
}

type Pick struct {
	Theme  string `firestore:"theme"`
	Track  Track  `firestore:"track"`
	Played bool   `firestore:"played"`
}

type Player struct {
	ID        string `firestore:"id"`
	Name      string `firestore:"name"`
	TokenHash string `firestore:"token_hash"`
	Photo     string `firestore:"photo"`
	Picks     []Pick `firestore:"picks"`
	Submitted bool   `firestore:"submitted"`
	Away      bool   `firestore:"away"`
}

type Round struct {
	Theme    string   `firestore:"theme"`
	Track    Track    `firestore:"track"`
	Culprits []string `firestore:"culprits"`
	Choices  []string `firestore:"choices"`
}

type Vote struct {
	Voter  string `firestore:"voter" json:"voter"`
	Choice string `firestore:"choice" json:"choice"`
	Points int    `firestore:"points" json:"points"`
	// Time is in milliseconds, known only in timer mode.
	Time int `firestore:"time" json:"time"`
}

// Result is a revealed round; Votes leaves out the culprits' own votes.
type Result struct {
	Round Round  `firestore:"round"`
	Votes []Vote `firestore:"votes"`
	Found int    `firestore:"found"`
	Gain  int    `firestore:"gain"`
}

// SeatRequest asks to move a player's seat to another device.
type SeatRequest struct {
	PlayerID  string `firestore:"player_id"`
	TokenHash string `firestore:"token_hash"`
}

// Game is a whole session, stored as one document.
type Game struct {
	Code      string            `firestore:"code"`
	Host      string            `firestore:"host"`
	Title     string            `firestore:"title"`
	CreatedAt time.Time         `firestore:"created_at"`
	Phase     Phase             `firestore:"phase"`
	Bank      []string          `firestore:"bank"`
	Themes    []string          `firestore:"themes"`
	Length    int               `firestore:"length"`
	Mode      Mode              `firestore:"mode"`
	Players   []Player          `firestore:"players"`
	Deck      []Round           `firestore:"deck"`
	Current   int               `firestore:"current"`
	Votes     map[string]string `firestore:"votes"`
	Times     map[string]int    `firestore:"times"`
	Clock     Clock             `firestore:"clock"`
	Scores    map[string]int    `firestore:"scores"`
	Results   []Result          `firestore:"results"`
	Seats     []SeatRequest     `firestore:"seats"`
	// The previous game stays readable during a rematch: its results come first in Results.
	Finished    int            `firestore:"finished"`
	FinalScores map[string]int `firestore:"final_scores"`
	Shots       []Shot         `firestore:"shots"`
	Playlists   []Playlist     `firestore:"playlists"`
}

func New(code, host, title string, now time.Time) *Game {
	return &Game{
		Code: code, Host: host, Title: clean(title, maxTitleLength), CreatedAt: now, Phase: PhaseSetup,
		Bank: slices.Clone(defaultThemes), Themes: slices.Clone(defaultThemes[:ThemeCount]), Length: FullLength, Mode: ModeClassic,
	}
}

// Configure sets the themes, the length and the mode; unknown themes join the bank.
func (g *Game) Configure(themes []string, length int, mode Mode) error {
	if g.Phase != PhaseSetup {
		return ErrNotInSetup
	}
	chosen := []string{}
	for _, t := range themes {
		if t = clean(t, maxThemeLength); t != "" && !slices.Contains(chosen, t) {
			chosen = append(chosen, t)
		}
	}
	if len(chosen) > ThemeCount {
		return ErrTooManyThemes
	}
	bank := slices.Clone(g.Bank)
	for _, t := range chosen {
		if !slices.Contains(bank, t) {
			bank = append(bank, t)
		}
	}
	if len(bank) > maxThemes {
		return ErrBankFull
	}
	g.Bank, g.Themes, g.Length, g.Mode = bank, chosen, FullLength, ModeClassic
	if mode == ModeTimer {
		g.Mode = mode
	}
	if length >= ShortLength && length <= LongLength {
		g.Length = length
	}
	return nil
}

// CleanTheme gives a theme as it is stored.
func CleanTheme(theme string) string { return clean(theme, maxThemeLength) }

// AddOwn completes the bank with the themes the host wrote on earlier evenings.
func (g *Game) AddOwn(themes []string) {
	for _, t := range themes {
		if len(g.Bank) < maxThemes && !slices.Contains(g.Bank, t) {
			g.Bank = append(g.Bank, t)
		}
	}
}

// own lists the themes of the bank that the host wrote.
func (g *Game) own() []string {
	own := []string{}
	for _, t := range g.Bank {
		if !slices.Contains(defaultThemes, t) {
			own = append(own, t)
		}
	}
	return own
}

// ForgetTheme removes a theme the host wrote, chosen or not.
func (g *Game) ForgetTheme(theme string) error {
	if g.Phase != PhaseSetup {
		return ErrNotInSetup
	}
	if !slices.Contains(g.own(), theme) {
		return ErrUnknownTheme
	}
	is := func(t string) bool { return t == theme }
	g.Bank, g.Themes = slices.DeleteFunc(g.Bank, is), slices.DeleteFunc(g.Themes, is)
	return nil
}

// AddTheme adds a theme to the bank, and chooses it while there is room.
func (g *Game) AddTheme(theme string) error {
	if g.Phase != PhaseSetup {
		return ErrNotInSetup
	}
	theme = CleanTheme(theme)
	if theme == "" {
		return ErrUnknownTheme
	}
	if !slices.Contains(g.Bank, theme) {
		if len(g.Bank) >= maxThemes {
			return ErrBankFull
		}
		g.Bank = append(g.Bank, theme)
	}
	if len(g.Themes) < ThemeCount && !slices.Contains(g.Themes, theme) {
		g.Themes = append(g.Themes, theme)
	}
	return nil
}

// Open lets players in; a list left incomplete by a theme change is reopened.
func (g *Game) Open() error {
	if g.Phase != PhaseSetup {
		return ErrNotInSetup
	}
	if len(g.Themes) != ThemeCount {
		return ErrThemeCount
	}
	for i := range g.Players {
		if p := &g.Players[i]; g.pickCount(p) < len(g.Themes) {
			p.Submitted = false
		}
	}
	g.Phase = PhaseLobby
	return nil
}

func (g *Game) BackToSetup() error {
	if g.Phase != PhaseLobby {
		return ErrStarted
	}
	g.Phase = PhaseSetup
	return nil
}

func (g *Game) Join(id, name, tokenHash, photo string) error {
	switch {
	case g.Phase == PhaseSetup:
		return ErrNotOpen
	case g.Phase != PhaseLobby:
		return ErrJoinClosed
	case len(g.Players) >= MaxPlayers:
		return ErrFull
	}
	name = clean(name, maxNameLength)
	if name == "" {
		return ErrNameMissing
	}
	if g.byName(name) != nil {
		return ErrNameTaken
	}
	g.Players = append(g.Players, Player{ID: id, Name: name, TokenHash: tokenHash, Photo: photo})
	return nil
}

// Remove takes a player out of the lobby, with their list.
func (g *Game) Remove(id string) error {
	if g.Phase != PhaseLobby {
		return ErrStarted
	}
	if g.Player(id) == nil {
		return ErrUnknownPlayer
	}
	g.Players = slices.DeleteFunc(g.Players, func(p Player) bool { return p.ID == id })
	g.dropSeatRequests(id)
	return nil
}

func (g *Game) SetPhoto(id, photo string) error {
	p := g.Player(id)
	if p == nil {
		return ErrUnknownPlayer
	}
	p.Photo = photo
	return nil
}

func (g *Game) SetPick(id, theme string, track Track) error {
	p, err := g.listOwner(id)
	if err != nil {
		return err
	}
	if p.Submitted {
		return ErrListSent
	}
	if !slices.Contains(g.Themes, theme) {
		return ErrUnknownTheme
	}
	for _, k := range p.Picks {
		if k.Theme != theme && slices.Contains(g.Themes, k.Theme) && k.Track.sameSong(track) {
			return errSongTwice(k.Theme)
		}
	}
	pick := Pick{Theme: theme, Track: track}
	if i := slices.IndexFunc(p.Picks, func(k Pick) bool { return k.Theme == theme }); i >= 0 {
		p.Picks[i] = pick
	} else {
		p.Picks = append(p.Picks, pick)
	}
	return nil
}

func (g *Game) Submit(id string) error {
	p, err := g.listOwner(id)
	if err != nil {
		return err
	}
	if g.pickCount(p) < len(g.Themes) {
		return ErrListPartial
	}
	p.Submitted = true
	return nil
}

func (g *Game) Reopen(id string) error {
	p, err := g.listOwner(id)
	if err != nil {
		return err
	}
	p.Submitted = false
	return nil
}

func (g *Game) listOwner(id string) (*Player, error) {
	p := g.Player(id)
	if p == nil {
		return nil, ErrUnknownPlayer
	}
	if g.Phase != PhaseLobby {
		return nil, ErrListsClosed
	}
	return p, nil
}

// RequestSeat records that another device claims the seat of the named player.
func (g *Game) RequestSeat(name, tokenHash string) error {
	p := g.byName(clean(name, maxNameLength))
	if p == nil {
		return ErrNoSeat
	}
	// Replacing a request would let the host accept another device unknowingly.
	if slices.ContainsFunc(g.Seats, func(s SeatRequest) bool { return s.PlayerID == p.ID }) {
		return ErrSeatPending
	}
	g.Seats = append(g.Seats, SeatRequest{PlayerID: p.ID, TokenHash: tokenHash})
	return nil
}

// AnswerSeat gives the seat to the requesting device, or drops the request.
func (g *Game) AnswerSeat(playerID string, accept bool) error {
	i := slices.IndexFunc(g.Seats, func(s SeatRequest) bool { return s.PlayerID == playerID })
	p := g.Player(playerID)
	if i < 0 || p == nil {
		return ErrNoSeat
	}
	if accept {
		p.TokenHash, p.Away = g.Seats[i].TokenHash, false
	}
	g.dropSeatRequests(playerID)
	return nil
}

func (g *Game) dropSeatRequests(playerID string) {
	g.Seats = slices.DeleteFunc(g.Seats, func(s SeatRequest) bool { return s.PlayerID == playerID })
}

// Player returns the player to read or modify in place, or nil.
func (g *Game) Player(id string) *Player {
	return g.find(func(p *Player) bool { return p.ID == id })
}

func (g *Game) ByToken(tokenHash string) *Player {
	return g.find(func(p *Player) bool { return tokenHash != "" && p.TokenHash == tokenHash })
}

// Waiting tells whether a device already asked for a seat.
func (g *Game) Waiting(tokenHash string) bool {
	return tokenHash != "" && slices.ContainsFunc(g.Seats, func(s SeatRequest) bool { return s.TokenHash == tokenHash })
}

func (g *Game) byName(name string) *Player {
	return g.find(func(p *Player) bool { return strings.EqualFold(p.Name, name) })
}

func (g *Game) find(match func(*Player) bool) *Player {
	for i := range g.Players {
		if match(&g.Players[i]) {
			return &g.Players[i]
		}
	}
	return nil
}

func (g *Game) active() []*Player {
	var out []*Player
	for i := range g.Players {
		if !g.Players[i].Away {
			out = append(out, &g.Players[i])
		}
	}
	return out
}

func (g *Game) pickCount(p *Player) int {
	n := 0
	for _, k := range p.Picks {
		if slices.Contains(g.Themes, k.Theme) {
			n++
		}
	}
	return n
}

func (g *Game) ready(p *Player) bool {
	return p.Submitted && g.pickCount(p) == len(g.Themes)
}

func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:limit]))
}
