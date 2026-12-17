package cmd

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/apiserver"
	"github.com/render-oss/cli/pkg/workflows/logs"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
)

const signalFlowRunID = "frn-signal1234"

func executeSignalCommand(t *testing.T, server *renderapi.Server, args ...string) (CommandResult, error) {
	t.Helper()
	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))
	t.Setenv("RENDER_API_KEY", "test-api-key")

	c, err := client.NewClientWithResponses(server.URL())
	require.NoError(t, err)
	deps := dependencies.New(c)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{}, nil
	}

	root := newRootCmd()
	setupSignalCommands(root, deps)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"signals", "send"}, args...))

	execErr := root.Execute()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}, execErr
}

func newSignalServer(t *testing.T) *renderapi.Server {
	t.Helper()
	server := renderapi.NewServer(t)
	server.FlowRuns.Add(&renderapi.FlowRun{
		Id:   signalFlowRunID,
		Body: json.RawMessage(`{"id":"` + signalFlowRunID + `","status":"running"}`),
	})
	return server
}

func TestSignalSend_Payload(t *testing.T) {
	payloadFile := filepath.Join(t.TempDir(), "payload.json")
	require.NoError(t, os.WriteFile(payloadFile, []byte(`{"from":"file"}`), 0o600))

	tests := []struct {
		name     string
		args     []string
		wantBody string
	}{
		{
			name:     "inline object",
			args:     []string{"--payload", `{"approved": true}`},
			wantBody: `{"payload":{"approved":true}}`,
		},
		{
			name:     "inline scalar",
			args:     []string{"--payload", `42`},
			wantBody: `{"payload":42}`,
		},
		{
			name:     "payload key is not unwrapped",
			args:     []string{"--payload", `{"payload": 1}`},
			wantBody: `{"payload":{"payload":1}}`,
		},
		{
			name:     "explicit null",
			args:     []string{"--payload", `null`},
			wantBody: `{"payload":null}`,
		},
		{
			name:     "file",
			args:     []string{"--payload-file", payloadFile},
			wantBody: `{"payload":{"from":"file"}}`,
		},
		{
			name:     "no payload",
			wantBody: `{}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := newSignalServer(t)

			result, err := executeSignalCommand(t, server, append([]string{signalFlowRunID, "approval"}, tc.args...)...)
			require.NoError(t, err)

			require.Len(t, server.FlowRuns.SignalCalls, 1)
			call := server.FlowRuns.SignalCalls[0]
			assert.Equal(t, signalFlowRunID, call.FlowRunID)
			assert.Equal(t, "approval", call.Channel)
			assert.JSONEq(t, tc.wantBody, string(call.Body))
			assert.Contains(t, result.Stdout, "Sent signal sig-1 on channel approval to flow run "+signalFlowRunID)
		})
	}
}

// Channel names go in the URL path, so reserved characters must arrive
// percent-encoded and decode back to the original name.
func TestSignalSend_ChannelIsPathEscaped(t *testing.T) {
	tests := []struct {
		channel string
		wantRaw string
	}{
		{channel: "approval", wantRaw: "approval"},
		{channel: "hello world", wantRaw: "hello%20world"},
		{channel: "a/b", wantRaw: "a%2Fb"},
		{channel: "q?x#y", wantRaw: "q%3Fx%23y"},
		{channel: "50%", wantRaw: "50%25"},
		{channel: "ünï", wantRaw: "%C3%BCn%C3%AF"},
	}

	for _, tc := range tests {
		t.Run(tc.channel, func(t *testing.T) {
			server := newSignalServer(t)

			_, err := executeSignalCommand(t, server, signalFlowRunID, tc.channel)
			require.NoError(t, err)

			require.Len(t, server.FlowRuns.SignalCalls, 1)
			call := server.FlowRuns.SignalCalls[0]
			assert.Equal(t, "/flow-runs/"+signalFlowRunID+"/signals/"+tc.wantRaw, call.EscapedPath)
			assert.Equal(t, tc.channel, call.Channel)
		})
	}
}

func TestSignalSend_JSONOutput(t *testing.T) {
	server := newSignalServer(t)

	result, err := executeSignalCommand(t, server, signalFlowRunID, "approval", "--output", "json")
	require.NoError(t, err)

	assert.JSONEq(t, `{"id":"sig-1","flowRunId":"`+signalFlowRunID+`","channelName":"approval"}`, result.Stdout)
}

func TestSignalSend_RejectsBadInput(t *testing.T) {
	payloadFile := filepath.Join(t.TempDir(), "payload.json")
	require.NoError(t, os.WriteFile(payloadFile, []byte(`{}`), 0o600))

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "invalid inline JSON",
			args:    []string{signalFlowRunID, "approval", "--payload", `{not json`},
			wantErr: "--payload must be valid JSON",
		},
		{
			name:    "empty inline payload",
			args:    []string{signalFlowRunID, "approval", "--payload", ""},
			wantErr: "--payload must be valid JSON",
		},
		{
			name:    "missing payload file",
			args:    []string{signalFlowRunID, "approval", "--payload-file", filepath.Join(t.TempDir(), "missing.json")},
			wantErr: "failed to read payload file",
		},
		{
			name:    "both payload flags",
			args:    []string{signalFlowRunID, "approval", "--payload", `{}`, "--payload-file", payloadFile},
			wantErr: "none of the others can be",
		},
		{
			name:    "missing channel",
			args:    []string{signalFlowRunID},
			wantErr: "accepts 2 arg(s)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := newSignalServer(t)

			_, err := executeSignalCommand(t, server, tc.args...)
			require.ErrorContains(t, err, tc.wantErr)
			assert.Empty(t, server.FlowRuns.SignalCalls)
		})
	}
}

func TestSignalSend_APIErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr string
	}{
		{name: "not found", status: http.StatusNotFound, wantErr: "flow run " + signalFlowRunID + " not found"},
		{name: "finished", status: http.StatusConflict, wantErr: "received response code 409"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := newSignalServer(t)
			server.FlowRuns.RespondWithErrorForSignal(tc.status)

			_, err := executeSignalCommand(t, server, signalFlowRunID, "approval")
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// startLocalSignalServer runs the local dev API with one workflow run and
// returns its port and run ID.
func startLocalSignalServer(t *testing.T) (port string, taskStore *store.TaskStore, signalStore *store.SignalStore, runID string) {
	t.Helper()
	taskStore = store.NewTaskStore()
	taskStore.SetTasks([]taskserver.Task{{Name: "flow", Workflow: pointers.From(true)}})
	runID = taskStore.StartTaskRun("flow", nil, nil).ID
	signalStore = store.NewSignalStore()

	server, err := apiserver.Start(apiserver.NewHandler(nil, taskStore, signalStore, logs.NewLogStore(), &websocket.Upgrader{}), 0)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.Close()) })
	_, port, err = net.SplitHostPort(server.Addr)
	require.NoError(t, err)
	return port, taskStore, signalStore, runID
}

func TestSignalSend_Local(t *testing.T) {
	port, _, signalStore, runID := startLocalSignalServer(t)

	// --local must not call the workspace API, so the fake records no calls.
	unreachable := renderapi.NewServer(t)
	result, err := executeSignalCommand(t, unreachable, "--local", "--port", port, runID, "approval", "--payload", `{"approved": true}`)
	require.NoError(t, err)
	assert.Contains(t, result.Stdout, "Sent signal ")
	assert.Contains(t, result.Stdout, "on channel approval to flow run "+runID)

	pending := signalStore.Pending(runID, "approval")
	require.Len(t, pending, 1)
	assert.JSONEq(t, `{"approved":true}`, string(pending[0].Payload))
	assert.Empty(t, unreachable.FlowRuns.SignalCalls)
}

func TestSignalSend_LocalErrors(t *testing.T) {
	port, taskStore, signalStore, _ := startLocalSignalServer(t)
	finished := taskStore.StartTaskRun("flow", nil, nil)
	_, err := taskStore.CompleteTaskRun(finished.ID, []byte("null"))
	require.NoError(t, err)

	tests := []struct {
		name    string
		runID   string
		wantErr string
	}{
		{name: "unknown run", runID: "trn-missing", wantErr: "flow run trn-missing not found"},
		{name: "finished run", runID: finished.ID, wantErr: "flow run " + finished.ID + " is completed; signals can only be delivered to active flow runs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := executeSignalCommand(t, renderapi.NewServer(t), "--local", "--port", port, tc.runID, "approval")
			require.ErrorContains(t, err, tc.wantErr)
			assert.Empty(t, signalStore.Pending(tc.runID, "approval"))
		})
	}
}
