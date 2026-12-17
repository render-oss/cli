package blueprint

import (
	"context"
	"fmt"

	"github.com/render-oss/cli/pkg/client"
	bptypes "github.com/render-oss/cli/pkg/client/blueprints"
)

type Repo struct {
	client *client.ClientWithResponses
}

func NewRepo(c *client.ClientWithResponses) *Repo {
	return &Repo{client: c}
}

func (r *Repo) List(ctx context.Context, workspaceID string) ([]bptypes.Blueprint, error) {
	params := &client.ListBlueprintsParams{OwnerId: new([]string{workspaceID})}
	blueprints, err := client.ListAll(ctx, params, r.listPage)
	if err == nil && blueprints == nil {
		return []bptypes.Blueprint{}, nil
	}
	return blueprints, err
}

func (r *Repo) listPage(ctx context.Context, params *client.ListBlueprintsParams) ([]bptypes.Blueprint, *client.Cursor, error) {
	resp, err := r.client.ListBlueprintsWithResponse(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, nil, err
	}
	if resp.JSON200 == nil {
		return nil, nil, fmt.Errorf("list blueprints: response missing Blueprint list (status %d)", resp.StatusCode())
	}
	items := *resp.JSON200
	if len(items) == 0 {
		return nil, nil, nil
	}
	blueprints := make([]bptypes.Blueprint, 0, len(items))
	for _, item := range items {
		blueprints = append(blueprints, item.Blueprint)
	}
	return blueprints, &items[len(items)-1].Cursor, nil
}

// Create returns the API result, including a saved Blueprint when planning fails.
// The request must include the workspace's OwnerId.
func (r *Repo) Create(ctx context.Context, body bptypes.CreateBlueprintRequest) (*bptypes.CreateBlueprintResponse, error) {
	resp, err := r.client.CreateBlueprintWithResponse(ctx, nil, body)
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("create blueprint: response missing creation result (status %d)", resp.StatusCode())
	}
	return resp.JSON201, nil
}

// Update changes only the fields set in body. Changing the branch or path does
// not plan a sync.
func (r *Repo) Update(ctx context.Context, blueprintID string, body bptypes.BlueprintPATCH) (*bptypes.Blueprint, error) {
	resp, err := r.client.UpdateBlueprintWithResponse(ctx, blueprintID, body)
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("update blueprint: response missing Blueprint (status %d)", resp.StatusCode())
	}
	return resp.JSON200, nil
}

// Approve asks the API to approve the Blueprint's newest sync and returns the
// sync from its response.
func (r *Repo) Approve(ctx context.Context, blueprintID string, body bptypes.ApproveBlueprintRequest) (*bptypes.ApprovedSync, error) {
	resp, err := r.client.ApproveBlueprintWithResponse(ctx, blueprintID, body)
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("approve blueprint: response missing sync (status %d)", resp.StatusCode())
	}
	return resp.JSON200, nil
}

// Plan plans a new sync from the Blueprint's branch and path. The result
// includes failed planning attempts and plans that needed no changes.
func (r *Repo) Plan(ctx context.Context, blueprintID string) (*bptypes.CreateBlueprintSyncResponse, error) {
	resp, err := r.client.CreateBlueprintSyncWithResponse(ctx, blueprintID, nil)
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	// The API returns 201 when it saves a sync, including a failed one, and 200
	// otherwise.
	if resp.JSON201 != nil {
		return resp.JSON201, nil
	}
	if resp.JSON200 != nil {
		return resp.JSON200, nil
	}
	return nil, fmt.Errorf("plan blueprint: response missing planning result (status %d)", resp.StatusCode())
}
