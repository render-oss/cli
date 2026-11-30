package sharedfilesystem

import (
	"context"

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
