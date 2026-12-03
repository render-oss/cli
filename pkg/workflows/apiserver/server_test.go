package apiserver

import (
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/render-oss/cli/pkg/workflows/logs"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/stretchr/testify/require"
)

func TestStartValidatesLocalRequests(t *testing.T) {
	handler := NewHandler(nil, store.NewTaskStore(), logs.NewLogStore(), &websocket.Upgrader{})
	server, err := Start(handler, 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })

	_, port, err := net.SplitHostPort(server.Addr)
	require.NoError(t, err)
	host := net.JoinHostPort("localhost", port)
	client := &http.Client{Timeout: 5 * time.Second}

	for _, tt := range []struct {
		name, method, path, host, origin string
		status                           int
	}{
		{name: "local HTTP", method: http.MethodGet, path: "/v1/logs", host: host, status: http.StatusOK},
		{name: "foreign host", method: http.MethodGet, path: "/v1/logs", host: "evil.example:" + port, status: http.StatusForbidden},
		{name: "foreign origin on mutation", method: http.MethodPost, path: "/v1/task-runs", host: host, origin: "http://evil.example", status: http.StatusForbidden},
		{name: "local SSE", method: http.MethodGet, path: "/v1/task-runs/events", host: host, status: http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), tt.method, "http://"+server.Addr+tt.path, nil)
			require.NoError(t, err)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}

			response, err := client.Do(req)
			require.NoError(t, err)
			defer func() { require.NoError(t, response.Body.Close()) }()
			require.Equal(t, tt.status, response.StatusCode)
		})
	}

	for _, tt := range []struct {
		name, host, origin string
		allowed            bool
	}{
		{name: "SDK without origin", host: host, allowed: true},
		{name: "same origin", host: host, origin: "http://" + host, allowed: true},
		{name: "rebound origin", host: "evil.example:" + port, origin: "http://evil.example:" + port},
	} {
		t.Run("WebSocket "+tt.name, func(t *testing.T) {
			headers := http.Header{"Host": []string{tt.host}}
			if tt.origin != "" {
				headers.Set("Origin", tt.origin)
			}
			dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
			conn, response, err := dialer.DialContext(t.Context(), "ws://"+server.Addr+"/v1/logs/subscribe", headers)
			if tt.allowed {
				require.NoError(t, err)
				defer func() { require.NoError(t, conn.Close()) }()
				require.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)
			} else {
				require.Error(t, err)
				require.NotNil(t, response)
				defer func() { require.NoError(t, response.Body.Close()) }()
				require.Equal(t, http.StatusForbidden, response.StatusCode)
			}
		})
	}
}
