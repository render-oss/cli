package sharedfilesystem

import (
	"context"
	"fmt"

	"github.com/render-oss/cli/pkg/client"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

// Repo wraps the generated OpenAPI client for shared-filesystems endpoints.
// Higher layers should call through Service.
type Repo struct {
	client *client.ClientWithResponses
}

func NewRepo(c *client.ClientWithResponses) *Repo {
	return &Repo{client: c}
}

// List returns the shared filesystems owned by ownerID. The returned slice is
// always non-nil so callers can range over it unconditionally.
func (r *Repo) List(ctx context.Context, ownerID string) ([]*sharedfilesystemsclient.SharedFilesystem, error) {
	resp, err := r.client.ListSharedFilesystemsWithResponse(ctx, &client.ListSharedFilesystemsParams{OwnerId: ownerID})
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}

	if resp.JSON200 == nil {
		return []*sharedfilesystemsclient.SharedFilesystem{}, nil
	}
	out := make([]*sharedfilesystemsclient.SharedFilesystem, 0, len(*resp.JSON200))
	for _, fs := range *resp.JSON200 {
		out = append(out, &fs)
	}
	return out, nil
}

// Create idempotently creates a shared filesystem with the given name in the given workspace
// The API returns 201 (Created) on the initial create and 200 (Success) on subsequent calls, so
// both are valid response codes.
func (r *Repo) Create(ctx context.Context, body sharedfilesystemsclient.SharedFilesystemPOST) (*sharedfilesystemsclient.SharedFilesystem, error) {
	resp, err := r.client.CreateSharedFilesystemWithResponse(ctx, body)
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON201 != nil {
		return resp.JSON201, nil
	}
	if resp.JSON200 != nil {
		return resp.JSON200, nil
	}
	return nil, fmt.Errorf("unexpected response status %d", resp.StatusCode())
}

// Delete marks a shared filesystem as deleted. Will only succeed if the SFS
// is not in use.
func (r *Repo) Delete(ctx context.Context, id string) error {
	resp, err := r.client.DeleteSharedFilesystemWithResponse(ctx, id)
	if err != nil {
		return err
	}
	return client.ErrorFromResponse(resp)
}
