package text_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sandboxesclient "github.com/render-oss/cli/pkg/client/sandboxes"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/text"
)

func TestSandboxTable_NetworkPolicyColumns(t *testing.T) {
	https := sandboxesclient.Https

	tests := []struct {
		name        string
		policy      sandboxesclient.SandboxNetworkPolicy
		wantNetwork string
		wantAllowed string
	}{
		{
			name:        "allow-all has no allowed domains",
			policy:      sandboxesclient.SandboxNetworkPolicy{Type: sandboxesclient.AllowAll},
			wantNetwork: "allow-all",
			wantAllowed: "-",
		},
		{
			name:        "deny-all has no allowed domains",
			policy:      sandboxesclient.SandboxNetworkPolicy{Type: sandboxesclient.DenyAll},
			wantNetwork: "deny-all",
			wantAllowed: "-",
		},
		{
			name: "a single domain is shown without its protocol",
			policy: sandboxesclient.SandboxNetworkPolicy{
				Type: sandboxesclient.AllowList,
				Rules: pointers.From([]sandboxesclient.SandboxEgressRule{
					{Domain: "api.github.com", Protocol: &https},
				}),
			},
			wantNetwork: "allow-list",
			wantAllowed: "api.github.com",
		},
		{
			name: "multiple domains are shown as a count",
			policy: sandboxesclient.SandboxNetworkPolicy{
				Type: sandboxesclient.AllowList,
				Rules: pointers.From([]sandboxesclient.SandboxEgressRule{
					{Domain: "api.github.com", Protocol: &https},
					{Domain: "*.pypi.org"},
					{Domain: "registry.npmjs.org"},
				}),
			},
			wantNetwork: "allow-list",
			wantAllowed: "3 domains",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := text.SandboxTable([]*sandboxesclient.Sandbox{{
				Id:            "sbx-abc",
				Status:        sandboxesclient.SandboxStatusRunning,
				Plan:          sandboxesclient.Starter,
				Region:        "oregon",
				CreatedAt:     time.Now(),
				NetworkPolicy: tt.policy,
			}})

			assert.Equal(t, tt.wantNetwork, tableCell(t, out, "NETWORK"))
			assert.Equal(t, tt.wantAllowed, tableCell(t, out, "ALLOWED"))
		})
	}
}

func TestSandboxTable_NameColumn(t *testing.T) {
	tests := []struct {
		name     string
		sbxName  *string
		wantCell string
	}{
		{name: "named", sbxName: pointers.From("my-agent"), wantCell: "my-agent"},
		{name: "unnamed", sbxName: nil, wantCell: "-"},
		{name: "empty", sbxName: pointers.From(""), wantCell: "-"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := text.SandboxTable([]*sandboxesclient.Sandbox{{
				Id:        "sbx-abc",
				Name:      tt.sbxName,
				Status:    sandboxesclient.SandboxStatusRunning,
				CreatedAt: time.Now(),
			}})

			assert.Equal(t, tt.wantCell, tableCell(t, out, "NAME"))
			assert.Less(t, strings.Index(out, "ID"), strings.Index(out, "NAME"), "ID stays the first column")
		})
	}
}

func TestSandboxDetail_Name(t *testing.T) {
	named := text.SandboxDetail(&sandboxesclient.Sandbox{Id: "sbx-abc", Name: pointers.From("my-agent")})
	assert.Contains(t, named, "Name:    my-agent")

	unnamed := text.SandboxDetail(&sandboxesclient.Sandbox{Id: "sbx-abc"})
	assert.NotContains(t, unnamed, "Name:")
}

func TestSandboxDetail_Timeouts(t *testing.T) {
	tests := []struct {
		name               string
		timeoutSeconds     int
		idleTimeoutSeconds int
		wantTimeout        string
		wantIdleTimeout    string
	}{
		{
			name:               "positive timeouts are shown in seconds",
			timeoutSeconds:     3600,
			idleTimeoutSeconds: 900,
			wantTimeout:        "Timeout: 3600s",
			wantIdleTimeout:    "Idle timeout: 900s",
		},
		{
			name:               "zero timeout is shown as disabled",
			timeoutSeconds:     0,
			idleTimeoutSeconds: 900,
			wantTimeout:        "Timeout: disabled",
			wantIdleTimeout:    "Idle timeout: 900s",
		},
		{
			name:               "zero idle timeout is shown as disabled",
			timeoutSeconds:     3600,
			idleTimeoutSeconds: 0,
			wantTimeout:        "Timeout: 3600s",
			wantIdleTimeout:    "Idle timeout: disabled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := text.SandboxDetail(&sandboxesclient.Sandbox{
				Id:                 "sbx-abc",
				TimeoutSeconds:     tt.timeoutSeconds,
				IdleTimeoutSeconds: tt.idleTimeoutSeconds,
			})

			lines := strings.Split(out, "\n")
			assert.Contains(t, lines, tt.wantTimeout)
			assert.Contains(t, lines, tt.wantIdleTimeout)
		})
	}
}

// tableCell returns the value under column in a single-row table, using the
// header's position so values containing spaces stay intact.
func tableCell(t *testing.T, out, column string) string {
	t.Helper()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	require.Len(t, lines, 2, "expected a header and one row, got:\n%s", out)
	header, row := lines[0], lines[1]

	start := strings.Index(header, column)
	require.GreaterOrEqual(t, start, 0, "no %s column in:\n%s", column, header)

	end := len(row)
	afterName := start + len(column)
	if next := strings.IndexFunc(header[afterName:], func(r rune) bool { return r != ' ' }); next >= 0 {
		end = min(end, afterName+next)
	}
	return strings.TrimSpace(row[start:end])
}

func TestSandboxDetail_SharedFilesystems(t *testing.T) {
	tests := []struct {
		name     string
		mounts   *[]sandboxesclient.SandboxSharedFilesystem
		wantLine string
	}{
		{name: "no shared filesystems omits the line"},
		{
			name:     "a mount shows its name and path",
			mounts:   pointers.From([]sandboxesclient.SandboxSharedFilesystem{{Name: "data", MountPath: "/data"}}),
			wantLine: "Shared FS: data at /data",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := text.SandboxDetail(&sandboxesclient.Sandbox{
				Id:                "sbx-1",
				NetworkPolicy:     sandboxesclient.SandboxNetworkPolicy{Type: sandboxesclient.AllowAll},
				SharedFilesystems: tt.mounts,
			})
			if tt.wantLine == "" {
				assert.NotContains(t, out, "Shared FS:")
				return
			}
			assert.Contains(t, out, tt.wantLine)
		})
	}
}

func TestSharedFilesystemTable(t *testing.T) {
	out := text.SharedFilesystemTable([]*sharedfilesystemsclient.SharedFilesystem{{
		Id:        "sfs-cph1rs3idesc73a2b2mg",
		Name:      "data",
		Region:    "oregon",
		CreatedAt: time.Now(),
	}})

	for _, want := range []string{"ID", "NAME", "REGION", "sfs-cph1rs3idesc73a2b2mg", "data", "oregon"} {
		assert.Contains(t, out, want)
	}
}
