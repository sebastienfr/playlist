package spotify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	openHost     = "open.spotify.com"
	maxRedirects = 5
)

var (
	ErrNotTrackLink = errors.New("not a link to a Spotify track")

	shortHosts = []string{"spotify.link", "spotify.app.link"}
	idPattern  = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)
	trackPath  = regexp.MustCompile(`^/(?:intl-[a-z-]+/)?track/([0-9A-Za-z]{22})/?$`)
	// The share menu of some phones adds words around the link.
	urlInText = regexp.MustCompile(`https?://\S+`)
)

// newLinkClient follows redirects between Spotify hosts only, and stops at the track.
func newLinkClient() *http.Client {
	return &http.Client{
		Timeout: clientTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if idFromURL(req.URL) != "" {
				return http.ErrUseLastResponse
			}
			if len(via) >= maxRedirects || !isShort(req.URL) {
				return ErrNotTrackLink
			}
			return nil
		},
	}
}

func isShort(u *url.URL) bool {
	return u.Scheme == "https" && slices.Contains(shortHosts, u.Host)
}

func idFromURL(u *url.URL) string {
	if u.Host != openHost {
		return ""
	}
	if m := trackPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// TrackID reads a track identifier, a spotify:track: address or a share link.
func (c *Client) TrackID(ctx context.Context, input string) (string, error) {
	input = strings.TrimSpace(input)
	if id := strings.TrimPrefix(input, trackURI); idPattern.MatchString(id) {
		return id, nil
	}
	u, err := url.Parse(urlInText.FindString(input))
	if err != nil {
		return "", ErrNotTrackLink
	}
	if id := idFromURL(u); id != "" {
		return id, nil
	}
	if !isShort(u) {
		return "", ErrNotTrackLink
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", ErrNotTrackLink
	}
	res, err := c.links.Do(req)
	if err != nil {
		if errors.Is(err, ErrNotTrackLink) {
			return "", ErrNotTrackLink
		}
		return "", fmt.Errorf("follow short link: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	target, err := res.Location()
	if err != nil {
		return "", ErrNotTrackLink
	}
	if id := idFromURL(target); id != "" {
		return id, nil
	}
	return "", ErrNotTrackLink
}
