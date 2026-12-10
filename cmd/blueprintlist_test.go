package cmd

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	bptypes "github.com/render-oss/cli/pkg/client/blueprints"
)

func TestBlueprintList(t *testing.T) {
	workspace := testids.WorkspaceID("active")
	t.Setenv("RENDER_WORKSPACE", workspace)
	newServer := func(t *testing.T) *renderapi.Server {
		t.Helper()
		server := renderapi.NewServer(t)
		server.Owners.Add(renderapi.NewOwner(client.Owner{Id: workspace}))
		return server
	}

	t.Run("empty workspace prints an empty JSON list", func(t *testing.T) {
		server := newServer(t)

		result, output := executeBlueprintCommand(t, server, []string{"blueprints", "list", "-o", "json"})
		require.Zero(t, result.ExitCode, output.Stderr)
		require.JSONEq(t, `{"data": []}`, output.Stdout)
	})

	t.Run("ea blueprints list prints the Blueprint ID", func(t *testing.T) {
		server := newServer(t)
		bp := server.Blueprints.Add(renderapi.NewBlueprint(bptypes.Blueprint{OwnerId: workspace, Status: bptypes.StatusInSync}))

		result, output := executeBlueprintCommand(t, server, []string{"ea", "blueprints", "list", "-o", "text"})
		require.Zero(t, result.ExitCode, output.Stderr)
		require.Contains(t, output.Stdout, bp.Id)
		require.Empty(t, output.Stderr)
	})

	t.Run("requires an active workspace before listing", func(t *testing.T) {
		t.Setenv("RENDER_WORKSPACE", "")
		server := renderapi.NewServer(t)

		result, output := executeBlueprintCommand(t, server, []string{"blueprints", "list", "-o", "json"})
		require.Equal(t, 1, result.ExitCode)
		require.Contains(t, output.Stderr, "render workspace set")
		require.Empty(t, output.Stdout)
		require.Empty(t, server.Requests)
	})

	t.Run("JSON includes every page from the active workspace", func(t *testing.T) {
		server := newServer(t)
		server.Blueprints.Add(renderapi.NewBlueprint(bptypes.Blueprint{OwnerId: testids.WorkspaceID("other"), Status: bptypes.StatusInSync}))
		server.Blueprints.Add(renderapi.NewBlueprint(bptypes.Blueprint{OwnerId: workspace, Status: bptypes.StatusCreated}))
		var want []bptypes.Blueprint
		for range 101 {
			bp := server.Blueprints.Add(renderapi.NewBlueprint(bptypes.Blueprint{OwnerId: workspace, Status: bptypes.StatusInSync}))
			want = append(want, *bp)
		}

		result, output := executeBlueprintCommand(t, server, []string{"blueprints", "list", "-o", "json"})
		require.Zero(t, result.ExitCode, output.Stderr)
		var out struct {
			Data []bptypes.Blueprint `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(output.Stdout), &out))
		require.Equal(t, want, out.Data)
		require.Greater(t, len(server.Requests), 1)
		require.Contains(t, server.Requests[1].URI, "cursor=")
	})

	t.Run("text shows Blueprint source and sync settings", func(t *testing.T) {
		server := newServer(t)
		bp := server.Blueprints.Add(renderapi.NewBlueprint(bptypes.Blueprint{
			OwnerId: workspace, Name: "infra", Repo: "https://github.com/acme/platform",
			Branch: "release", Status: bptypes.StatusInSync, AutoSync: true,
		}))

		result, output := executeBlueprintCommand(t, server, []string{"blueprints", "list", "-o", "text"})
		require.Zero(t, result.ExitCode, output.Stderr)
		require.Contains(t, output.Stdout, bp.Id)
		require.Contains(t, output.Stdout, bp.Name)
		require.Contains(t, output.Stdout, "in_sync")
		require.Contains(t, output.Stdout, "true")
		require.Contains(t, output.Stdout, bp.Repo)
		require.Contains(t, output.Stdout, "release")
	})
}
