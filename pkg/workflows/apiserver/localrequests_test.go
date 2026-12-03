package apiserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalRequestsOnly(t *testing.T) {
	tests := []struct {
		name    string
		port    int
		host    string
		origins []string
		allowed bool
	}{
		{name: "CLI without origin", port: 8120, host: "localhost:8120", allowed: true},
		{name: "IPv4 SDK without origin", port: 8120, host: "127.0.0.1:8120", allowed: true},
		{name: "IPv6 SDK without origin", port: 8120, host: "[::1]:8120", allowed: true},
		{name: "same origin", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120"}, allowed: true},
		{name: "IPv4 origin", port: 8120, host: "127.0.0.1:8120", origins: []string{"http://127.0.0.1:8120"}, allowed: true},
		{name: "IPv6 origin", port: 8120, host: "[::1]:8120", origins: []string{"http://[::1]:8120"}, allowed: true},
		{name: "case insensitive", port: 8120, host: "LOCALHOST:8120", origins: []string{"http://localhost:8120"}, allowed: true},
		{name: "custom port", port: 9000, host: "localhost:9000", origins: []string{"http://localhost:9000"}, allowed: true},
		{name: "default HTTP port", port: 80, host: "localhost", origins: []string{"http://localhost"}, allowed: true},
		{name: "explicit default HTTP port", port: 80, host: "localhost:80", origins: []string{"http://localhost"}, allowed: true},
		{name: "foreign host without origin", port: 8120, host: "evil.example:8120"},
		{name: "rebound same origin", port: 8120, host: "evil.example:8120", origins: []string{"http://evil.example:8120"}},
		{name: "localhost suffix", port: 8120, host: "localhost.evil.example:8120"},
		{name: "localhost subdomain", port: 8120, host: "evil.localhost:8120"},
		{name: "trailing dot", port: 8120, host: "localhost.:8120"},
		{name: "other loopback address", port: 8120, host: "127.0.0.2:8120"},
		{name: "wildcard address", port: 8120, host: "0.0.0.0:8120"},
		{name: "missing host", port: 8120},
		{name: "missing port", port: 8120, host: "localhost"},
		{name: "wrong port", port: 8120, host: "localhost:9000"},
		{name: "malformed authority", port: 8120, host: "localhost:80:8120"},
		{name: "bracketed hostname", port: 8120, host: "[localhost]:8120"},
		{name: "foreign origin", port: 8120, host: "localhost:8120", origins: []string{"http://evil.example"}},
		{name: "other local port", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:4000"}},
		{name: "other local hostname", port: 8120, host: "localhost:8120", origins: []string{"http://127.0.0.1:8120"}},
		{name: "HTTPS origin", port: 8120, host: "localhost:8120", origins: []string{"https://localhost:8120"}},
		{name: "WebSocket scheme is not an origin", port: 8120, host: "localhost:8120", origins: []string{"ws://localhost:8120"}},
		{name: "null origin", port: 8120, host: "localhost:8120", origins: []string{"null"}},
		{name: "empty origin", port: 8120, host: "localhost:8120", origins: []string{""}},
		{name: "origin path", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120/"}},
		{name: "origin credentials", port: 8120, host: "localhost:8120", origins: []string{"http://user@localhost:8120"}},
		{name: "origin query", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120?"}},
		{name: "origin fragment", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120#"}},
		{name: "multiple origin headers", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120", "http://evil.example"}},
		{name: "multiple origins in one header", port: 8120, host: "localhost:8120", origins: []string{"http://localhost:8120 http://evil.example"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			handler := localRequestsOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}), tt.port)

			req := httptest.NewRequest(http.MethodGet, "/v1/logs", nil)
			req.Host = tt.host
			for _, origin := range tt.origins {
				req.Header.Add("Origin", origin)
			}
			req.Header.Set("X-Forwarded-Host", "localhost:8120")
			req.Header.Set("Forwarded", "host=localhost:8120")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)

			require.Equal(t, tt.allowed, called)
			if tt.allowed {
				require.Equal(t, http.StatusNoContent, response.Code)
			} else {
				require.Equal(t, http.StatusForbidden, response.Code)
			}
		})
	}
}
