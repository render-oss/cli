package cmd

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testids"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

func executeSharedFilesystemsDelete(t *testing.T, server *renderapi.Server, args ...string) (CommandResult, error) {
	t.Helper()
	return executeSharedFilesystemsCommand(t, server, append([]string{"shared-filesystems", "delete"}, args...)...)
}

func seedDeletableSharedFilesystem(server *renderapi.Server) *sharedfilesystemsclient.SharedFilesystem {
	return server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		Id:      "sfs-data00000000000000000",
		OwnerId: sharedFilesystemsActiveWorkspaceID,
		Name:    "data",
	}))
}

func TestSharedFilesystemsDelete_PreviewShowsFilesystemAndKeepsIt(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	fs := seedDeletableSharedFilesystem(server)

	result, err := executeSharedFilesystemsDelete(t, server, "data")
	require.NoError(t, err)

	assert.Contains(t, result.Stdout, "This command would delete this shared filesystem and all of its data")
	assert.Contains(t, result.Stdout, "ID:      "+fs.Id)
	assert.Contains(t, result.Stdout, "Re-run with --confirm to proceed")
	assert.Len(t, server.SharedFilesystems.Instances, 1)
	_, sent := server.LastRequest(http.MethodDelete, "/shared-filesystems/"+fs.Id)
	assert.False(t, sent, "the preview should not send a delete")
}

func TestSharedFilesystemsDelete_DeletesByNameOrID(t *testing.T) {
	for _, arg := range []string{"data", "sfs-data00000000000000000"} {
		t.Run(arg, func(t *testing.T) {
			server := newSharedFilesystemsServer(t)
			fs := seedDeletableSharedFilesystem(server)

			result, err := executeSharedFilesystemsDelete(t, server, arg, "--confirm")
			require.NoError(t, err)

			_, sent := server.LastRequest(http.MethodDelete, "/shared-filesystems/"+fs.Id)
			assert.True(t, sent)
			assert.Empty(t, server.SharedFilesystems.Instances)
			assert.Contains(t, result.Stdout, "Deleted shared filesystem data ("+fs.Id+")")
		})
	}
}

func TestSharedFilesystemsDelete_JSONOutput(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	fs := seedDeletableSharedFilesystem(server)

	result, err := executeSharedFilesystemsDelete(t, server, "data", "--confirm", "--output", "json")
	require.NoError(t, err)

	var out struct {
		Data map[string]any `json:"data"`
		Meta struct {
			Deleted bool `json:"deleted"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &out), "expected a JSON object, got: %s", result.Stdout)
	assert.Equal(t, fs.Id, out.Data["id"])
	assert.True(t, out.Meta.Deleted)
}

func TestSharedFilesystemsDelete_InUse_Surfaces409(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	fs := seedDeletableSharedFilesystem(server)
	server.SharedFilesystems.InUse = map[string]bool{fs.Id: true}

	_, err := executeSharedFilesystemsDelete(t, server, "data", "--confirm")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "shared_filesystem_in_use")
	assert.Contains(t, err.Error(), "terminate those sandboxes")
	assert.Len(t, server.SharedFilesystems.Instances, 1)
}

func TestSharedFilesystemsDelete_NotInActiveWorkspace(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		Id:      "sfs-otherowner0000000000",
		OwnerId: testids.WorkspaceID("other"),
		Name:    "data",
	}))

	_, err := executeSharedFilesystemsDelete(t, server, "data", "--confirm")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "shared filesystem not found in the active workspace: data")
	assert.Len(t, server.SharedFilesystems.Instances, 1)
}

func TestSharedFilesystemsDelete_RequiresOneArg(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	_, err := executeSharedFilesystemsDelete(t, server, "--confirm")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "accepts 1 arg(s)")
}

func TestSharedFilesystemsDelete_APIError_Surfaces(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	seedDeletableSharedFilesystem(server)
	server.SharedFilesystems.RespondWith(http.StatusInternalServerError)

	_, err := executeSharedFilesystemsDelete(t, server, "data", "--confirm")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
	assert.Len(t, server.SharedFilesystems.Instances, 1)
}
