package sharedfilesystem

import (
	"context"
	"errors"
	"fmt"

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

var ErrNotFound = errors.New("shared filesystem not found in the active workspace")

// Resolve finds a shared filesystem by either its name or `sfs-abc` ID
func (s *Service) Resolve(ctx context.Context, idOrName string) (*sharedfilesystemsclient.SharedFilesystem, error) {
	filesystems, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, fs := range filesystems {
		if fs.Id == idOrName {
			return fs, nil
		}
	}
	for _, fs := range filesystems {
		if fs.Name == idOrName {
			return fs, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, idOrName)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
