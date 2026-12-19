package sharedfilesystem_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/sharedfilesystem"
)

func TestRepoList(t *testing.T) {
	ownerID := testids.WorkspaceID("active")
	otherOwnerID := testids.WorkspaceID("other")

	tests := []struct {
		name      string
		ownerID   string
		wantNames []string
		wantErr   bool
	}{
		{name: "returns only the owner's filesystems", ownerID: ownerID, wantNames: []string{"data"}},
		{name: "owner with none gets an empty slice", ownerID: otherOwnerID, wantNames: []string{}},
		{name: "unknown owner is an error", ownerID: testids.WorkspaceID("missing"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.Owners.Add(renderapi.NewOwner(client.Owner{Id: ownerID}))
			server.Owners.Add(renderapi.NewOwner(client.Owner{Id: otherOwnerID}))
			server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{OwnerId: ownerID, Name: "data"}))
			c, err := client.NewClientWithResponses(server.URL())
			require.NoError(t, err)

			got, err := sharedfilesystem.NewRepo(c).List(context.Background(), tt.ownerID)

			req, ok := server.LastRequest(http.MethodGet, "/shared-filesystems")
			require.True(t, ok, "expected a list request")
			assert.Contains(t, req.URI, "ownerId="+tt.ownerID)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			names := make([]string, 0, len(got))
			for _, fs := range got {
				names = append(names, fs.Name)
			}
			assert.Equal(t, tt.wantNames, names)
		})
	}
}

func TestRepoCreate(t *testing.T) {
	ownerID := testids.WorkspaceID("active")

	tests := []struct {
		name        string
		seedRegion  string
		failWith    int
		wantID      string
		wantCreated bool
		wantErr     string
	}{
		{name: "creates a new filesystem", wantCreated: true},
		{name: "returns the existing filesystem", seedRegion: "oregon", wantID: "sfs-existing000000000000"},
		{name: "name in another region is an error", seedRegion: "frankfurt", wantErr: "different region"},
		{name: "server error is an error", failWith: http.StatusInternalServerError, wantErr: "500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.Owners.Add(renderapi.NewOwner(client.Owner{Id: ownerID}))
			if tt.seedRegion != "" {
				server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
					Id: "sfs-existing000000000000", OwnerId: ownerID, Name: "data", Region: tt.seedRegion,
				}))
			}
			if tt.failWith != 0 {
				server.SharedFilesystems.RespondWith(tt.failWith)
			}
			c, err := client.NewClientWithResponses(server.URL())
			require.NoError(t, err)

			got, err := sharedfilesystem.NewRepo(c).Create(context.Background(), sharedfilesystemsclient.SharedFilesystemPOST{OwnerId: ownerID, Name: "data"})

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "data", got.Name)
			if tt.wantCreated {
				assert.Len(t, server.SharedFilesystems.Instances, 1)
				assert.Equal(t, server.SharedFilesystems.Only(t).Id, got.Id)
				return
			}
			assert.Equal(t, tt.wantID, got.Id)
		})
	}
}

func TestRepoDelete(t *testing.T) {
	const id = "sfs-existing000000000000"

	tests := []struct {
		name     string
		deleteID string
		inUse    bool
		failWith int
		wantErr  string
	}{
		{name: "deletes the filesystem", deleteID: id},
		{name: "missing filesystem is an error", deleteID: "sfs-missing0000000000000", wantErr: "404"},
		{name: "mounted filesystem is an error", deleteID: id, inUse: true, wantErr: "shared_filesystem_in_use"},
		{name: "server error is an error", deleteID: id, failWith: http.StatusInternalServerError, wantErr: "500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := renderapi.NewServer(t)
			server.SharedFilesystems.Add(renderapi.NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
				Id: id, OwnerId: testids.WorkspaceID("active"), Name: "data",
			}))
			server.SharedFilesystems.InUse = map[string]bool{id: tt.inUse}
			if tt.failWith != 0 {
				server.SharedFilesystems.RespondWith(tt.failWith)
			}
			c, err := client.NewClientWithResponses(server.URL())
			require.NoError(t, err)

			err = sharedfilesystem.NewRepo(c).Delete(context.Background(), tt.deleteID)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Len(t, server.SharedFilesystems.Instances, 1)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, server.SharedFilesystems.Instances)
		})
	}
}
