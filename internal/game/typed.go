package game

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	maxSongLength = 100
	// Spotify identifiers have no colon, so the two kinds never meet.
	typedPrefix  = "typed:"
	typedDivider = "/"
)

// TypedTrack is a song a player wrote by hand. Its identifier ignores case, accents
// and punctuation, so that two players writing the same song share a round.
func TypedTrack(title, artist string) (Track, error) {
	title, artist = clean(title, maxSongLength), clean(artist, maxSongLength)
	if title == "" || artist == "" {
		return Track{}, ErrSongPartial
	}
	return Track{ID: typedPrefix + written(title, artist), Title: title, Artist: artist}, nil
}

// Typed tells that Spotify does not know the track: it has no music, lyrics or cover.
func (t Track) Typed() bool { return strings.HasPrefix(t.ID, typedPrefix) }

func written(title, artist string) string { return fold(title) + typedDivider + fold(artist) }

// sameSong also matches two Spotify entries of a song, or one written by hand.
func (t Track) sameSong(o Track) bool {
	return t.ID == o.ID || written(t.Title, t.Artist) == written(o.Title, o.Artist)
}

// fold keeps the letters and digits, or everything when there are none, as in "!!!".
func fold(s string) string {
	s = strings.ToLower(s)
	kept := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, norm.NFKD.String(s))
	if kept == "" {
		return s
	}
	return kept
}
