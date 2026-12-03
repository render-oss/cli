package apiserver

import (
	"net/http"
	"strconv"
	"strings"
)

// localRequestsOnly rejects DNS rebinding and cross-origin browser requests,
// including WebSocket upgrades, before they reach the API handlers.
func localRequestsOnly(next http.Handler, port int) http.Handler {
	portSuffix := ":" + strconv.Itoa(port)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if port == 80 {
			host = strings.TrimSuffix(host, ":80")
		} else {
			if !strings.HasSuffix(host, portSuffix) {
				http.Error(w, "invalid local API host", http.StatusForbidden)
				return
			}
			host = strings.TrimSuffix(host, portSuffix)
		}

		switch host {
		case "localhost", "127.0.0.1", "[::1]":
		default:
			http.Error(w, "invalid local API host", http.StatusForbidden)
			return
		}

		// CLI and SDK clients omit Origin. When present, require an exact
		// HTTP origin rather than trusting a hostname that resolves to loopback.
		origins := r.Header.Values("Origin")
		if len(origins) > 0 {
			expectedOrigin := "http://" + strings.ToLower(r.Host)
			origin := strings.ToLower(origins[0])
			if port == 80 {
				expectedOrigin = strings.TrimSuffix(expectedOrigin, ":80")
				origin = strings.TrimSuffix(origin, ":80")
			}

			if len(origins) != 1 || origin != expectedOrigin {
				http.Error(w, "invalid local API origin", http.StatusForbidden)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}
