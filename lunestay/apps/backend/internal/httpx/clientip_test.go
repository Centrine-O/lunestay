package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/httpx"
)

func prefixes(t *testing.T, cidrs ...string) []netip.Prefix {
	t.Helper()
	var out []netip.Prefix
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			t.Fatalf("bad test CIDR %q: %v", c, err)
		}
		out = append(out, p)
	}
	return out
}

func TestClientIP(t *testing.T) {
	trusted := prefixes(t, "127.0.0.1/32", "10.0.0.0/8")

	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		want       string
	}{
		{
			// Review Focus 4: a stranger cannot pick their own rate-limit
			// bucket by inventing a header.
			name:       "untrusted socket ignores X-Forwarded-For",
			remoteAddr: "9.9.9.9:5555",
			forwarded:  "1.2.3.4",
			want:       "9.9.9.9",
		},
		{
			name:       "trusted proxy is believed",
			remoteAddr: "127.0.0.1:5555",
			forwarded:  "1.2.3.4, 127.0.0.1",
			want:       "1.2.3.4",
		},
		{
			name:       "walks past every trusted hop",
			remoteAddr: "10.0.0.5:5555",
			forwarded:  "1.2.3.4, 10.0.0.9, 10.0.0.8",
			want:       "1.2.3.4",
		},
		{
			name:       "trusted proxy with no header falls back to the socket",
			remoteAddr: "127.0.0.1:5555",
			forwarded:  "",
			want:       "127.0.0.1",
		},
		{
			name:       "an all-trusted chain falls back to the nearest hop",
			remoteAddr: "127.0.0.1:5555",
			forwarded:  "10.0.0.1, 10.0.0.2",
			want:       "127.0.0.1",
		},
		{
			name:       "garbage in the header is skipped",
			remoteAddr: "127.0.0.1:5555",
			forwarded:  "not-an-ip",
			want:       "127.0.0.1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
			}

			got := httpx.ClientIP(req, trusted)
			if got.String() != tc.want {
				t.Errorf("ClientIP = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestClientIPWithNoTrustedProxies(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")

	if got := httpx.ClientIP(req, nil); got.String() != "127.0.0.1" {
		t.Errorf("ClientIP = %s, want 127.0.0.1 when nothing is trusted", got)
	}
}
