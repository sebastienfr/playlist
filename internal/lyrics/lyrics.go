// Package lyrics finds the timed lyrics of a song on LRCLIB.
package lyrics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	defaultURL    = "https://lrclib.net/api"
	userAgent     = "party-lyrics/1.0"
	searchTimeout = 8 * time.Second
	maxAnswer     = 1 << 20
	artistJoint   = ", "
	versionJoint  = " - "
)

var (
	timing  = regexp.MustCompile(`^\[(\d+):(\d+(?:\.\d+)?)\]`)
	mention = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*(feat|with|remaster|version|edit)[^)\]]*[)\]]`)
)

// Line is sung from At, in milliseconds, until the next one. It may be empty.
type Line struct {
	At   int    `json:"at"`
	Text string `json:"text"`
}

type Client struct {
	url  string
	http *http.Client
}

// New uses the real service when address is empty.
func New(address string) *Client {
	return &Client{url: cmp.Or(address, defaultURL), http: &http.Client{}}
}

// Find returns no line when the song is unknown or has no timings. The service
// only answers for the same duration, which keeps the lyrics in time.
func (c *Client) Find(ctx context.Context, title, artist string, duration time.Duration) ([]Line, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	short, _, _ := strings.Cut(mention.ReplaceAllString(title, ""), versionJoint)
	first, _, _ := strings.Cut(artist, artistJoint)
	tries := slices.Compact([][2]string{{title, artist}, {short, artist}, {short, first}})
	for _, try := range tries {
		lines, err := c.get(ctx, try[0], try[1], duration)
		if err != nil || len(lines) > 0 {
			return lines, err
		}
	}
	return nil, nil
}

func (c *Client) get(ctx context.Context, title, artist string, duration time.Duration) ([]Line, error) {
	params := url.Values{
		"track_name": {title}, "artist_name": {artist}, "duration": {strconv.Itoa(int(duration.Round(time.Second).Seconds()))},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/get?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lyrics: status %d", res.StatusCode)
	}
	var out struct {
		Synced string `json:"syncedLyrics"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, maxAnswer)).Decode(&out); err != nil {
		return nil, err
	}
	return parse(out.Synced), nil
}

// parse reads the LRC format, where a line may carry several timings.
func parse(text string) []Line {
	var lines []Line
	for row := range strings.Lines(text) {
		row = strings.TrimSpace(row)
		var starts []int
		for m := timing.FindStringSubmatch(row); m != nil; m = timing.FindStringSubmatch(row) {
			minutes, _ := strconv.Atoi(m[1])
			seconds, _ := strconv.ParseFloat(m[2], 64)
			starts = append(starts, minutes*60_000+int(seconds*1000+0.5))
			row = strings.TrimSpace(row[len(m[0]):])
		}
		for _, at := range starts {
			lines = append(lines, Line{At: at, Text: row})
		}
	}
	slices.SortStableFunc(lines, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	return lines
}
