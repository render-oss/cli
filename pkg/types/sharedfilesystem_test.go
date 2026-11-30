package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sandboxclient "github.com/render-oss/cli/pkg/client/sandboxes"
)

func TestParseSharedFilesystem(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    sandboxclient.SandboxSharedFilesystem
		wantErr string
	}{
		{name: "name and path", raw: "data:/data", want: sandboxclient.SandboxSharedFilesystem{Name: "data", MountPath: "/data"}},
		{name: "nested path", raw: "cache:/mnt/cache", want: sandboxclient.SandboxSharedFilesystem{Name: "cache", MountPath: "/mnt/cache"}},
		{name: "path containing a colon", raw: "data:/a:b", want: sandboxclient.SandboxSharedFilesystem{Name: "data", MountPath: "/a:b"}},

		{name: "no separator", raw: "data", wantErr: "use NAME:MOUNT_PATH"},
		{name: "empty name", raw: ":/data", wantErr: "use NAME:MOUNT_PATH"},
		{name: "empty path", raw: "data:", wantErr: "use NAME:MOUNT_PATH"},
		{name: "relative path", raw: "data:data", wantErr: "mount path must be absolute"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSharedFilesystem(tt.raw)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
