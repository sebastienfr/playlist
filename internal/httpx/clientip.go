package httpx

import (
	"net"
	"net/http"
	"strings"
)

const forwardedForHeader = "X-Forwarded-For"

// ClientIP returns the last X-Forwarded-For entry, which Cloud Run appends,
// else the RemoteAddr host. V1: confirm the appended entry after the first deploy.
func ClientIP(r *http.Request) string {
	if values := r.Header.Values(forwardedForHeader); len(values) > 0 {
		last := values[len(values)-1]
		if i := strings.LastIndexByte(last, ','); i >= 0 {
			last = last[i+1:]
		}
		if ip := strings.TrimSpace(last); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ForwardedForEntries counts the non-blank X-Forwarded-For entries across all header lines.
func ForwardedForEntries(r *http.Request) int {
	n := 0
	for _, v := range r.Header.Values(forwardedForHeader) {
		for entry := range strings.SplitSeq(v, ",") {
			if strings.TrimSpace(entry) != "" {
				n++
			}
		}
	}
	return n
}
