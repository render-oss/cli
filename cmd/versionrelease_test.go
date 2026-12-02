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
	"gopkg.in/yaml.v3"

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

func TestVersionReleaseManifestDoesNotPrintPartialResult(t *testing.T) {
	server := renderapi.NewServer(t)
	server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-new", "wf-1", "created", versionReleaseCommit)
	server.WorkflowVersions.GetBodies["wfv-new"] = []json.RawMessage{workflowVersionBody("wfv-new", "wf-1", "ready", versionReleaseCommit)}
	server.Flows.ListStatuses = []int{0, http.StatusInternalServerError}
	for i := range 101 {
		server.Flows.Add(&renderapi.Flow{Id: fmt.Sprintf("flw-%03d", i), Body: flowBody(i, "wf-1", "wfv-new")})
	}

	result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--manifest", "--confirm", "--output", "json")

	require.Error(t, err)
	assert.Empty(t, result.Stdout)
	require.Len(t, server.Flows.ListCalls, 2)
}

func TestVersionReleaseManifestRejectsFailedVersions(t *testing.T) {
	for _, status := range []string{"build_failed", "registration_failed"} {
		t.Run(status, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-new", "wf-1", "created", versionReleaseCommit)
			server.WorkflowVersions.GetBodies["wfv-new"] = []json.RawMessage{workflowVersionBody("wfv-new", "wf-1", status, versionReleaseCommit)}

			result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--manifest", "--confirm", "--output", "json")

			require.ErrorContains(t, err, "failed with status "+status)
			assert.Empty(t, result.Stdout)
			assert.Empty(t, server.Flows.ListCalls)
		})
	}
}

func flowBody(index int, workflowID, workflowVersionID string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"id":"flw-%03d","name":"flow-%03d","workflowId":%q,"workflowVersionId":%q,"createdAt":"2026-11-30T20:00:00Z"}`, index, index, workflowID, workflowVersionID))
}

func TestVersionReleaseManifestJSONPagesExactVersion(t *testing.T) {
	server := renderapi.NewServer(t)
	server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-new", "wf-1", "created", versionReleaseCommit)
	server.WorkflowVersions.GetBodies["wfv-new"] = []json.RawMessage{
		workflowVersionBody("wfv-new", "wf-1", "ready", strings.ToUpper(versionReleaseCommit)),
	}
	for i := range 101 {
		server.Flows.Add(&renderapi.Flow{Id: fmt.Sprintf("flw-%03d", i), Body: flowBody(i, "wf-1", "wfv-new")})
	}

	result, err := executeVersionReleaseCommand(t, server, "workflows", "versions", "release", "wf-1", "--commit", versionReleaseCommit[:7], "--manifest", "--confirm", "--output", "json")

	require.NoError(t, err)
	var output struct {
		Version struct {
			ID       string `json:"id"`
			CommitID string `json:"commitId"`
			Status   string `json:"status"`
		} `json:"version"`
		Flows []struct {
			ID                string  `json:"id"`
			WorkflowVersionID *string `json:"workflowVersionId"`
		} `json:"flows"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &output))
	assert.Equal(t, "wfv-new", output.Version.ID)
	assert.Equal(t, strings.ToUpper(versionReleaseCommit), output.Version.CommitID)
	assert.Equal(t, "ready", output.Version.Status)
	require.Len(t, output.Flows, 101)
	for _, flow := range output.Flows {
		require.NotNil(t, flow.WorkflowVersionID)
		assert.Equal(t, "wfv-new", *flow.WorkflowVersionID)
	}
	require.Len(t, server.Flows.ListCalls, 2)
	assert.Equal(t, []string{"wfv-new"}, server.Flows.ListCalls[0].WorkflowVersionId)
	assert.Equal(t, "", server.Flows.ListCalls[0].Cursor)
	assert.Equal(t, "c99", server.Flows.ListCalls[1].Cursor)
	assert.Equal(t, 1, requestCount(server, http.MethodPost, "/workflowversions"))
	assert.Equal(t, 1, requestCount(server, http.MethodGet, "/workflowversions/wfv-new"))
	assert.Equal(t, 0, requestCount(server, http.MethodGet, "/workflowversions?"))
}

func TestVersionReleaseManifestEmptyOutputs(t *testing.T) {
	for _, format := range []string{"json", "yaml", "text", ""} {
		t.Run("output="+format, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.WorkflowVersions.CreateBody = workflowVersionBody("wfv-empty", "wf-1", "created", versionReleaseCommit)
			server.WorkflowVersions.GetBodies["wfv-empty"] = []json.RawMessage{workflowVersionBody("wfv-empty", "wf-1", "ready", versionReleaseCommit)}

			args := []string{"workflows", "versions", "release", "wf-1", "--manifest", "--confirm"}
			if format != "" {
				args = append(args, "--output", format)
			}
			result, err := executeVersionReleaseCommand(t, server, args...)

			require.NoError(t, err)
			switch format {
			case "json":
				var output map[string]any
				require.NoError(t, json.Unmarshal([]byte(result.Stdout), &output))
				assert.Equal(t, []any{}, output["flows"])
			case "yaml":
				var output map[string]any
				require.NoError(t, yaml.Unmarshal([]byte(result.Stdout), &output))
				assert.Equal(t, []any{}, output["flows"])
			case "text", "":
				assert.Contains(t, result.Stdout, "Version: wfv-empty")
				assert.Contains(t, result.Stdout, "Commit: "+versionReleaseCommit)
				assert.Contains(t, result.Stdout, "Status: ready")
				assert.Contains(t, result.Stdout, "Flows:\nNAME")
			}
		})
	}
}
