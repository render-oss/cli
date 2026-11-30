package cmd

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
)

var sharedFilesystemsActiveWorkspaceID = testids.WorkspaceID("active")

func executeSharedFilesystemsCommand(t *testing.T, server *renderapi.Server, args ...string) (CommandResult, error) {
	t.Helper()
	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))
	t.Setenv("RENDER_API_KEY", "test-api-key")
	t.Setenv("RENDER_WORKSPACE", sharedFilesystemsActiveWorkspaceID)

	c, err := client.NewClientWithResponses(server.URL())
	require.NoError(t, err)
	deps := dependencies.New(c)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{StdinTTY: false, StdoutTTY: false, StderrTTY: false}, nil
	}

	root := newRootCmd()
	setupSharedFilesystemsCommands(root, deps)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	execErr := root.Execute()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}, execErr
}

func newSharedFilesystemsServer(t *testing.T) *renderapi.Server {
	t.Helper()
	server := renderapi.NewServer(t)
	server.Owners.Add(renderapi.NewOwner(client.Owner{Id: sharedFilesystemsActiveWorkspaceID, Name: "Test Workspace"}))
	return server
}

func TestSharedFilesystemsList(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	seeded := server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		OwnerId: sharedFilesystemsActiveWorkspaceID,
		Name:    "data",
	}))
	server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		Id:      "sfs-otherowner0000000000",
		OwnerId: testids.WorkspaceID("other"),
		Name:    "elsewhere",
	}))

	t.Run("text", func(t *testing.T) {
		result, err := executeSharedFilesystemsCommand(t, server, "shared-filesystems", "list", "--output", "text")
		require.NoError(t, err)
		assert.Contains(t, result.Stdout, seeded.Id)
		assert.Contains(t, result.Stdout, "data")
		assert.Contains(t, result.Stdout, "oregon")
		assert.NotContains(t, result.Stdout, "elsewhere", "only the active workspace's filesystems are listed")
	})

	t.Run("json", func(t *testing.T) {
		result, err := executeSharedFilesystemsCommand(t, server, "shared-filesystems", "list", "--output", "json")
		require.NoError(t, err)
		var data []map[string]any
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &data), "expected a JSON array, got: %s", result.Stdout)
		require.Len(t, data, 1)
		assert.Equal(t, seeded.Id, data[0]["id"])
		assert.Equal(t, "data", data[0]["name"])
	})

	t.Run("sfs alias", func(t *testing.T) {
		result, err := executeSharedFilesystemsCommand(t, server, "sfs", "list", "--output", "json")
		require.NoError(t, err)
		var data []map[string]any
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &data), "expected a JSON array, got: %s", result.Stdout)
		require.Len(t, data, 1)
		assert.Equal(t, seeded.Id, data[0]["id"])
	})
}

func TestSharedFilesystemsList_None(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	result, err := executeSharedFilesystemsCommand(t, server, "shared-filesystems", "list", "--output", "json")
	require.NoError(t, err)
	assert.JSONEq(t, "[]", result.Stdout)
}
