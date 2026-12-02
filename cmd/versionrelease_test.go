package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
)

const versionReleaseCommit = "5c3c45a00b923b214a539bc66c92c7e5eabe4298"

func executeVersionReleaseCommand(t *testing.T, server *renderapi.Server, args ...string) (CommandResult, error) {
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
	workflows := &cobra.Command{Use: "workflows"}
	versions := &cobra.Command{Use: "versions"}
	versions.AddCommand(NewVersionReleaseCmd(deps))
	workflows.AddCommand(versions)
	root.AddCommand(workflows)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	execErr := root.Execute()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}, execErr
}

func workflowVersionBody(id, workflowID, status, commitID string) json.RawMessage {
	commit := ""
	if commitID != "" {
		commit = `,"commitId":"` + commitID + `"`
	}
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"workflowId":%q,"name":"abc1234","status":%q,"createdAt":"2026-11-30T20:00:00Z"%s}`, id, workflowID, status, commit))
}

func requestCount(server *renderapi.Server, method, path string) int {
	count := 0
	for _, request := range server.Requests {
		if request.Method == method && strings.HasPrefix(request.URI, path) {
			count++
		}
	}
	return count
}

func TestVersionReleaseOrdinaryOutputCompatibility(t *testing.T) {
	t.Run("wait returns version only", func(t *testing.T) {
		server := renderapi.NewServer(t)
		server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-new", "wf-1", "created", "")
		server.WorkflowVersions.GetBodies["wfv-new"] = []json.RawMessage{workflowVersionBody("wfv-new", "wf-1", "ready", "")}

		result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--wait", "--confirm", "--output", "json")

		require.NoError(t, err)
		var output map[string]any
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &output))
		assert.Equal(t, "wfv-new", output["id"])
		assert.NotContains(t, output, "version")
		assert.NotContains(t, output, "flows")
	})

	t.Run("without wait returns create response", func(t *testing.T) {
		server := renderapi.NewServer(t)
		server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-created", "wf-1", "created", "")

		result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--confirm", "--output", "json")

		require.NoError(t, err)
		assert.Contains(t, result.Stdout, `"id": "wfv-created"`)
		assert.Equal(t, 0, requestCount(server, http.MethodGet, "/workflowversions/"))
	})
}

func TestVersionReleaseRejectsUnusableCreateResponses(t *testing.T) {
	tests := map[string]struct {
		status int
		body   json.RawMessage
	}{
		"accepted empty": {status: http.StatusAccepted},
		"missing id":     {status: http.StatusCreated, body: workflowVersionBody("", "wf-1", "created", "")},
		"malformed 201":  {status: http.StatusCreated, body: json.RawMessage(`{`)},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.WorkflowVersions.CreateStatus = test.status
			server.WorkflowVersions.CreateBody = test.body

			result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--wait", "--confirm", "--output", "json")

			require.ErrorContains(t, err, "may already have started")
			assert.Empty(t, result.Stdout)
			assert.Equal(t, 1, requestCount(server, http.MethodPost, "/workflowversions"))
			assert.Equal(t, 0, requestCount(server, http.MethodGet, "/workflowversions"))
		})
	}
}

func TestVersionReleaseRejectsMismatchesAndTerminalFailures(t *testing.T) {
	tests := map[string]struct {
		createdWorkflow string
		readyID         string
		status          string
		commitID        string
		wantError       string
	}{
		"created workflow":    {createdWorkflow: "wf-other", readyID: "wfv-new", status: "ready", commitID: versionReleaseCommit, wantError: "workflow wf-other"},
		"ready version":       {createdWorkflow: "wf-1", readyID: "wfv-other", status: "ready", commitID: versionReleaseCommit, wantError: "received wfv-other"},
		"ready workflow":      {createdWorkflow: "wf-1", readyID: "wfv-new", status: "ready", commitID: versionReleaseCommit, wantError: "workflow wf-other"},
		"wrong commit":        {createdWorkflow: "wf-1", readyID: "wfv-new", status: "ready", commitID: strings.Repeat("a", 40), wantError: "not requested commit"},
		"build failed":        {createdWorkflow: "wf-1", readyID: "wfv-new", status: "build_failed", commitID: versionReleaseCommit, wantError: "failed with status build_failed"},
		"registration failed": {createdWorkflow: "wf-1", readyID: "wfv-new", status: "registration_failed", commitID: versionReleaseCommit, wantError: "failed with status registration_failed"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-new", test.createdWorkflow, "created", test.commitID)
			readyWorkflow := "wf-1"
			if name == "ready workflow" {
				readyWorkflow = "wf-other"
			}
			server.WorkflowVersions.GetBodies["wfv-new"] = []json.RawMessage{workflowVersionBody(test.readyID, readyWorkflow, test.status, test.commitID)}

			result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--commit", versionReleaseCommit, "--wait", "--confirm", "--output", "json")

			require.ErrorContains(t, err, test.wantError)
			assert.Empty(t, result.Stdout)
		})
	}
}
