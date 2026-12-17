package apiserver

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/logs"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
	"github.com/stretchr/testify/require"
)

func TestStartValidatesLocalRequests(t *testing.T) {
	handler := NewHandler(nil, store.NewTaskStore(), store.NewSignalStore(), logs.NewLogStore(), &websocket.Upgrader{})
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

func TestDeliverFlowRunSignal(t *testing.T) {
	taskStore := store.NewTaskStore()
	taskStore.SetTasks([]taskserver.Task{{Name: "flow", Workflow: pointers.From(true)}, {Name: "task"}})
	flowRun := taskStore.StartTaskRun("flow", nil, nil)
	taskRun := taskStore.StartTaskRun("task", nil, nil)
	done := taskStore.StartTaskRun("flow", nil, nil)
	_, err := taskStore.CompleteTaskRun(done.ID, []byte("null"))
	require.NoError(t, err)

	signalStore := store.NewSignalStore()
	server, err := Start(NewHandler(nil, taskStore, signalStore, logs.NewLogStore(), &websocket.Upgrader{}), 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	_, port, err := net.SplitHostPort(server.Addr)
	require.NoError(t, err)

	send := func(t *testing.T, runID, channel, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+server.Addr+"/v1/flow-runs/"+runID+"/signals/"+channel, strings.NewReader(body))
		require.NoError(t, err)
		req.Host = net.JoinHostPort("localhost", port)
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		require.NoError(t, err)
		defer func() { require.NoError(t, resp.Body.Close()) }()
		out, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(out)
	}

	t.Run("delivers payload", func(t *testing.T) {
		status, body := send(t, flowRun.ID, "approval", `{"payload":{"approved":true}}`)
		require.Equal(t, http.StatusCreated, status)

		var sig workflows.FlowRunSignal
		require.NoError(t, json.Unmarshal([]byte(body), &sig))
		require.Equal(t, flowRun.ID, sig.FlowRunId)
		require.Equal(t, "approval", sig.ChannelName)

		pending := signalStore.Pending(flowRun.ID, "approval")
		require.Len(t, pending, 1)
		require.Equal(t, sig.Id, pending[0].ID)
		require.JSONEq(t, `{"approved":true}`, string(pending[0].Payload))
	})

	t.Run("empty body and null payload carry no value", func(t *testing.T) {
		for _, body := range []string{"", `{}`, `{"payload":null}`} {
			status, _ := send(t, flowRun.ID, "wake", body)
			require.Equal(t, http.StatusCreated, status, body)
		}
		pending := signalStore.Pending(flowRun.ID, "wake")
		require.Len(t, pending, 3)
		for _, sig := range pending {
			require.Nil(t, sig.Payload)
		}
	})

	for _, tt := range []struct {
		name, runID, channel, body string
		status                     int
	}{
		{name: "unknown run", runID: "trn-missing", body: `{}`, status: http.StatusNotFound},
		{name: "plain task run", runID: taskRun.ID, body: `{}`, status: http.StatusNotFound},
		{name: "finished run", runID: done.ID, body: `{}`, status: http.StatusConflict},
		{name: "malformed body", runID: flowRun.ID, body: `{`, status: http.StatusBadRequest},
		{name: "invalid channel", runID: flowRun.ID, channel: "bad%2Fchannel", body: `{}`, status: http.StatusBadRequest},
		{name: "invalid channel beats unknown run", runID: "trn-missing", channel: "bad%2Fchannel", body: `{}`, status: http.StatusBadRequest},
		{name: "oversized payload beats finished run", runID: done.ID, body: `{"payload":"` + strings.Repeat("a", store.MaxSignalPayloadBytes) + `"}`, status: http.StatusBadRequest},
		{name: "oversized payload", runID: flowRun.ID, body: `{"payload":"` + strings.Repeat("a", store.MaxSignalPayloadBytes) + `"}`, status: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			channel := tt.channel
			if channel == "" {
				channel = "ch"
			}
			status, body := send(t, tt.runID, channel, tt.body)
			require.Equal(t, tt.status, status)
			require.Contains(t, body, `"message"`)
			require.Empty(t, signalStore.Pending(tt.runID, channel))
		})
	}
}
