package sharedfilesystem

import (
	"context"

	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/config"
)

// Service resolves the active workspace before delegating to the Repo.
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// List returns the shared filesystems in the active workspace.
func (s *Service) List(ctx context.Context) ([]*sharedfilesystemsclient.SharedFilesystem, error) {
	workspace, err := config.WorkspaceID()
	if err != nil {
		return nil, err
	}
	return s.repo.List(ctx, workspace)
}

// Idempotent create of a shared filesystem with the given name in the active workspace
func (s *Service) Create(ctx context.Context, name string) (*sharedfilesystemsclient.SharedFilesystem, error) {
	workspace, err := config.WorkspaceID()
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, sharedfilesystemsclient.SharedFilesystemPOST{OwnerId: workspace, Name: name})
}
