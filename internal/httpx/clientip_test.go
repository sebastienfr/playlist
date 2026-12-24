package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		xff        []string
		remoteAddr string
		want       string
	}{
		{name: "remote addr only", remoteAddr: "192.0.2.1:1234", want: "192.0.2.1"},
		{name: "single forwarded entry", xff: []string{"203.0.113.7"}, remoteAddr: "10.0.0.1:80", want: "203.0.113.7"},
		{name: "last entry wins over spoofed prefix", xff: []string{"1.1.1.1, 203.0.113.7"}, remoteAddr: "10.0.0.1:80", want: "203.0.113.7"},
		{name: "last header line wins", xff: []string{"1.1.1.1", "203.0.113.8"}, remoteAddr: "10.0.0.1:80", want: "203.0.113.8"},
		{name: "blank header falls back", xff: []string{" "}, remoteAddr: "[2001:db8::1]:443", want: "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remoteAddr
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := ClientIP(r); got != tt.want {
				t.Errorf("ClientIP = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestForwardedForEntries(t *testing.T) {
	tests := []struct {
		name string
		xff  []string
		want int
	}{
		{name: "none", want: 0},
		{name: "one", xff: []string{"203.0.113.7"}, want: 1},
		{name: "list", xff: []string{"1.1.1.1, 203.0.113.7"}, want: 2},
		{name: "several lines", xff: []string{"1.1.1.1", "2.2.2.2, 203.0.113.8"}, want: 3},
		{name: "blank", xff: []string{" "}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := ForwardedForEntries(r); got != tt.want {
				t.Errorf("ForwardedForEntries = %d, want %d", got, tt.want)
			}
		})
	}
}
