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
