package cmd

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testrequire"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

func executeSharedFilesystemsCreate(t *testing.T, server *renderapi.Server, args ...string) (CommandResult, error) {
	t.Helper()
	return executeSharedFilesystemsCommand(t, server, append([]string{"shared-filesystems", "create"}, args...)...)
}

func TestSharedFilesystemsCreate_SendsNameAndWorkspace(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	result, err := executeSharedFilesystemsCreate(t, server, "--name", "data", "--output", "json")
	require.NoError(t, err)

	req, ok := server.LastRequest(http.MethodPost, "/shared-filesystems")
	require.True(t, ok)
	body := testrequire.ParseJSONMap(t, string(req.Body))
	assert.Equal(t, sharedFilesystemsActiveWorkspaceID, body["ownerId"])
	assert.Equal(t, "data", body["name"])

	created := server.SharedFilesystems.Only(t)
	var data map[string]any
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &data), "expected a JSON object, got: %s", result.Stdout)
	assert.Equal(t, created.Id, data["id"])
	assert.Equal(t, "data", data["name"])
	assert.Equal(t, "oregon", data["region"])
}

func TestSharedFilesystemsCreate_TextIsTheDefault(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	result, err := executeSharedFilesystemsCreate(t, server, "--name", "data")
	require.NoError(t, err)

	created := server.SharedFilesystems.Only(t)
	assert.Contains(t, result.Stdout, "ID:      "+created.Id)
	assert.Contains(t, result.Stdout, "Name:    data")
	assert.Contains(t, result.Stdout, "Region:  oregon")
}

func TestSharedFilesystemsCreate_YAMLOutput(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	result, err := executeSharedFilesystemsCreate(t, server, "--name", "data", "--output", "yaml")
	require.NoError(t, err)

	var data map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(result.Stdout), &data), "expected a YAML object, got: %s", result.Stdout)
	assert.Equal(t, server.SharedFilesystems.Only(t).Id, data["id"])
}

func TestSharedFilesystemsCreate_ReturnsTheExistingFilesystem(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	existing := server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		Id:      "sfs-existing000000000000",
		OwnerId: sharedFilesystemsActiveWorkspaceID,
		Name:    "data",
	}))

	result, err := executeSharedFilesystemsCreate(t, server, "--name", "data", "--output", "json")
	require.NoError(t, err)

	assert.Len(t, server.SharedFilesystems.Instances, 1)
	var data map[string]any
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &data), "expected a JSON object, got: %s", result.Stdout)
	assert.Equal(t, existing.Id, data["id"])
}

func TestSharedFilesystemsCreate_NameInAnotherRegion_Surfaces409(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
		OwnerId: sharedFilesystemsActiveWorkspaceID,
		Name:    "data",
		Region:  "frankfurt",
	}))

	_, err := executeSharedFilesystemsCreate(t, server, "--name", "data")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "shared filesystem exists in a different region")
}

func TestSharedFilesystemsCreate_RequiresName(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	_, err := executeSharedFilesystemsCreate(t, server)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--name is required")
	_, sent := server.LastRequest(http.MethodPost, "/shared-filesystems")
	assert.False(t, sent, "no request should be sent without a name")
}

func TestSharedFilesystemsCreate_RejectsPositionalArgs(t *testing.T) {
	server := newSharedFilesystemsServer(t)

	_, err := executeSharedFilesystemsCreate(t, server, "data")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown command")
}

func TestSharedFilesystemsCreate_APIError_Surfaces(t *testing.T) {
	server := newSharedFilesystemsServer(t)
	server.SharedFilesystems.RespondWith(http.StatusInternalServerError)

	_, err := executeSharedFilesystemsCreate(t, server, "--name", "data")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}
