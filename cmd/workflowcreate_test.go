package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/config"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/tui"
	wfviews "github.com/render-oss/cli/pkg/tui/views/workflows"
)

func TestHasRequiredWorkflowCreateFlags(t *testing.T) {
	full := wfviews.WorkflowCreateInput{
		Name:         pointers.From("my-workflow"),
		Repo:         pointers.From("https://github.com/org/repo"),
		Runtime:      pointers.From("python"),
		BuildCommand: pointers.From("pip install -r requirements.txt"),
		RunCommand:   pointers.From("python main.py"),
	}
	assert.True(t, hasRequiredWorkflowCreateFlags(full))

	missingRepo := full
	missingRepo.Repo = nil
	assert.False(t, hasRequiredWorkflowCreateFlags(missingRepo))

	emptyName := full
	emptyName.Name = pointers.From("")
	assert.False(t, hasRequiredWorkflowCreateFlags(emptyName))
}

func resetWorkflowCreateFlags() {
	for _, flagName := range []string{
		"name", "repo", "branch", "runtime", "build-command",
		"run-command", "region", "root-directory", "auto-deploy-trigger",
	} {
		if f := WorkflowCreateCmd.Flags().Lookup(flagName); f != nil {
			f.Changed = false
		}
	}
}

func runWorkflowCreateInTest(t *testing.T, server *renderapi.Server, outputMode command.Output, flags map[string]string) (string, error) {
	t.Helper()

	workspaceID := testids.WorkspaceID("active")
	server.Owners.Add(renderapi.NewOwner(client.Owner{Id: workspaceID, Name: "Test Workspace"}))

	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))
	t.Setenv("RENDER_HOST", server.URL())
	t.Setenv("RENDER_API_KEY", "test-api-key")
	t.Setenv("RENDER_WORKSPACE", workspaceID)

	c, err := client.NewClientWithResponses(server.URL())
	require.NoError(t, err)
	deps := dependencies.New(c)
	deps.SetStack(tui.NewStack())

	resetWorkflowCreateFlags()
	t.Cleanup(resetWorkflowCreateFlags)

	for k, v := range flags {
		require.NoError(t, WorkflowCreateCmd.Flags().Set(k, v))
	}

	var stdout, stderr bytes.Buffer
	WorkflowCreateCmd.SetOut(&stdout)
	WorkflowCreateCmd.SetErr(&stderr)

	ctx := context.Background()
	ctx = command.SetFormatInContext(ctx, &outputMode)
	ctx = dependencies.SetInContext(ctx, deps)
	if outputMode.Interactive() {
		ctx = tui.SetStackInContext(ctx, deps.Stack())
	}
	WorkflowCreateCmd.SetContext(ctx)

	err = WorkflowCreateCmd.RunE(WorkflowCreateCmd, nil)
	return stdout.String(), err
}

func TestWorkflowCreate_DirectExecutionInInteractiveModeWithRequiredFlags(t *testing.T) {
	server := renderapi.NewServer(t)

	out, err := runWorkflowCreateInTest(t, server, command.Interactive, map[string]string{
		"name":          "workflows-demo",
		"repo":          "https://github.com/render-examples/render-workflows-examples-python",
		"runtime":       "python",
		"build-command": "pip install -r requirements.txt",
		"run-command":   "python main.py",
	})
	require.NoError(t, err)

	created := server.Workflows.Only(t)
	assert.Equal(t, "workflows-demo", created.Name)
	assert.Contains(t, out, "Created workflow workflows-demo ("+created.Id+")")
	assert.Contains(t, out, "Dashboard: https://dashboard.render.com/wf/"+created.Id)
}

func TestWorkflowCreate_UsesConfiguredDashboardURL(t *testing.T) {
	server := renderapi.NewServer(t)

	cfgPath := newTestConfigPath(t)
	t.Setenv("RENDER_CLI_CONFIG_PATH", cfgPath)
	require.NoError(t, config.SetDashboardURL("https://dashboard.staging.render.com/verify"))

	// Reuse the already-configured config path inside the test.
	workspaceID := testids.WorkspaceID("active")
	server.Owners.Add(renderapi.NewOwner(client.Owner{Id: workspaceID, Name: "Test Workspace"}))
	t.Setenv("RENDER_HOST", server.URL())
	t.Setenv("RENDER_API_KEY", "test-api-key")
	t.Setenv("RENDER_WORKSPACE", workspaceID)

	c, err := client.NewClientWithResponses(server.URL())
	require.NoError(t, err)
	deps := dependencies.New(c)

	resetWorkflowCreateFlags()
	t.Cleanup(resetWorkflowCreateFlags)
	require.NoError(t, WorkflowCreateCmd.Flags().Set("name", "staging-wf"))
	require.NoError(t, WorkflowCreateCmd.Flags().Set("repo", "https://github.com/org/repo"))
	require.NoError(t, WorkflowCreateCmd.Flags().Set("runtime", "node"))
	require.NoError(t, WorkflowCreateCmd.Flags().Set("build-command", "npm install"))
	require.NoError(t, WorkflowCreateCmd.Flags().Set("run-command", "npm start"))

	var stdout bytes.Buffer
	WorkflowCreateCmd.SetOut(&stdout)
	mode := command.TEXT
	ctx := command.SetFormatInContext(context.Background(), &mode)
	ctx = dependencies.SetInContext(ctx, deps)
	WorkflowCreateCmd.SetContext(ctx)

	require.NoError(t, WorkflowCreateCmd.RunE(WorkflowCreateCmd, nil))

	created := server.Workflows.Only(t)
	assert.Contains(t, stdout.String(), "Dashboard: https://dashboard.staging.render.com/wf/"+created.Id)
}

func TestWorkflowCreate_JSONOutputUnchanged(t *testing.T) {
	server := renderapi.NewServer(t)

	out, err := runWorkflowCreateInTest(t, server, command.JSON, map[string]string{
		"name":          "json-wf",
		"repo":          "https://github.com/org/repo",
		"runtime":       "node",
		"build-command": "npm install",
		"run-command":   "npm start",
	})
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &decoded))
	assert.Equal(t, "json-wf", decoded["name"])
}
