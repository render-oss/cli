package types

import (
	"fmt"
	"strings"

	sandboxclient "github.com/render-oss/cli/pkg/client/sandboxes"
)

// ParseSharedFilesystem parses a --shared-filesystem value of the form
// NAME:MOUNT_PATH, e.g. "data:/data". It checks only the shape; the API
// enforces naming and mount path rules.
func ParseSharedFilesystem(raw string) (sandboxclient.SandboxSharedFilesystem, error) {
	name, mountPath, found := strings.Cut(raw, ":")
	if !found || name == "" || mountPath == "" {
		return sandboxclient.SandboxSharedFilesystem{}, fmt.Errorf("invalid --shared-filesystem %q: use NAME:MOUNT_PATH, e.g. data:/data", raw)
	}
	if !strings.HasPrefix(mountPath, "/") {
		return sandboxclient.SandboxSharedFilesystem{}, fmt.Errorf("invalid --shared-filesystem %q: mount path must be absolute", raw)
	}
	return sandboxclient.SandboxSharedFilesystem{Name: name, MountPath: mountPath}, nil
}
