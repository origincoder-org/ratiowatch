package request

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       string
		wantValid  bool
	}{
		{
			name:       "ipv4_with_port",
			remoteAddr: "203.0.113.5:54321",
			want:       "203.0.113.5",
			wantValid:  true,
		},
		{
			name:       "bare_ipv4",
			remoteAddr: "203.0.113.5",
			want:       "203.0.113.5",
			wantValid:  true,
		},
		{
			name:       "ipv6_with_port",
			remoteAddr: "[2001:db8::1]:443",
			want:       "2001:db8::1",
			wantValid:  true,
		},
		{
			name:       "ipv6_strips_zone",
			remoteAddr: "[fe80::1%eth0]:8080",
			want:       "fe80::1",
			wantValid:  true,
		},
		{
			name:       "ipv4_mapped_ipv6_unmaps",
			remoteAddr: "[::ffff:198.51.100.7]:12345",
			want:       "198.51.100.7",
			wantValid:  true,
		},
		{
			name:       "ignores_spoofed_forwarding_headers",
			remoteAddr: "127.0.0.1:43210",
			headers: map[string]string{
				"X-Forwarded-For": "198.51.100.99, 203.0.113.88",
				"X-Real-IP":       "198.51.100.77",
			},
			want:      "127.0.0.1",
			wantValid: true,
		},
		{
			name:       "empty_remote_addr",
			remoteAddr: "",
			wantValid:  false,
		},
		{
			name:       "invalid_remote_addr",
			remoteAddr: "not-an-ip:80",
			wantValid:  false,
		},
	}

	if got := ClientIP(nil); got.IsValid() {
		t.Fatalf("ClientIP(nil) = %v, want invalid Addr", got)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			got := ClientIP(req)
			if got.IsValid() != tc.wantValid {
				t.Fatalf("ClientIP() valid = %v (%v), want valid = %v", got.IsValid(), got, tc.wantValid)
			}
			if tc.wantValid && got.String() != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got.String(), tc.want)
			}
		})
	}
}
