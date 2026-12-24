package lyrics

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	got := parse("[ar: Someone]\n[00:12.50]Hello\n[01:02.00][00:30.25] Chorus \n[00:20.00]\nno timing\n")
	want := []Line{{12_500, "Hello"}, {20_000, ""}, {30_250, "Chorus"}, {62_000, "Chorus"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindTriesTheOriginalTitle(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("track_name")+"|"+q.Get("artist_name")+"|"+q.Get("duration"))
		if q.Get("track_name") != "Song" || q.Get("artist_name") != "Ana" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"syncedLyrics":"[00:01.00]La"}`))
	}))
	defer srv.Close()
	lines, err := New(srv.URL).Find(t.Context(), "Song (feat. Bob) - Remastered 2011", "Ana, Bob", 199_600*time.Millisecond)
	if err != nil || len(lines) != 1 || lines[0].Text != "La" {
		t.Errorf("lines %v, %v", lines, err)
	}
	want := []string{"Song (feat. Bob) - Remastered 2011|Ana, Bob|200", "Song|Ana, Bob|200", "Song|Ana|200"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}

func TestFindWithoutLyrics(t *testing.T) {
	for status, fails := range map[int]bool{http.StatusNotFound: false, http.StatusTooManyRequests: true} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(status) }))
		lines, err := New(srv.URL).Find(t.Context(), "Song", "Ana", time.Minute)
		srv.Close()
		if len(lines) != 0 || (err != nil) != fails || calls != 1 {
			t.Errorf("status %d: %v, %v after %d calls", status, lines, err, calls)
		}
	}
}

// TestLive asks the real service; run it with make test/lyrics.
func TestLive(t *testing.T) {
	if os.Getenv("LYRICS_LIVE") == "" {
		t.Skip("LYRICS_LIVE not set")
	}
	for title, song := range map[string]struct {
		artist  string
		seconds int
	}{"Un autre monde - Remastered": {"Téléphone", 272}, "September": {"Earth, Wind & Fire", 215}} {
		lines, err := New("").Find(t.Context(), title, song.artist, time.Duration(song.seconds)*time.Second)
		if err != nil || len(lines) < 10 {
			t.Errorf("%s: %d lines, %v", title, len(lines), err)
		}
	}
}
