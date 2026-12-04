package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/internal/fakes/renderapi"
	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/skills"
)

// executeSkillsList runs `render skills list` without a TTY, against a HOME
// that has Claude Code installed and the given skills state file.
func executeSkillsList(t *testing.T, stateYAML string, args ...string) (CommandResult, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir reads this on Windows
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".render"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".render", "skills.yaml"), []byte(stateYAML), 0o600))

	server := renderapi.NewServer(t)
	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))
	t.Setenv("RENDER_API_KEY", "test-api-key")
	c, err := client.NewClientWithResponses(server.URL())
	require.NoError(t, err)
	deps := dependencies.New(c)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{}, nil
	}

	skillsParent := &cobra.Command{Use: "skills"}
	skillsParent.AddCommand(newSkillsListCmd())
	root := newRootCmd()
	root.AddCommand(skillsParent)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"skills", "list"}, args...))

	execErr := root.Execute()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}, execErr
}

const skillsListState = `tools: [Claude Code, Cursor]
skills:
  - name: render-deploy
    version: 1.2.0
  - name: render-debug
    version: 1.0.0
    scope: project
installed_at: "2026-12-01T10:00:00Z"
`

func TestSkillsList_NonInteractive(t *testing.T) {
	t.Run("json lists skills and tools", func(t *testing.T) {
		result, err := executeSkillsList(t, skillsListState, "--output", "json")
		require.NoError(t, err)

		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		assert.Equal(t, []skills.InstalledSkill{
			{Name: "render-deploy", Version: "1.2.0"},
			{Name: "render-debug", Version: "1.0.0", Scope: skills.ScopeProject},
		}, got.Skills)
		require.Len(t, got.Tools, 2)
		assert.Equal(t, "Claude Code", got.Tools[0].Name)
		assert.True(t, got.Tools[0].Detected)
		assert.Equal(t, "Cursor", got.Tools[1].Name)
		assert.False(t, got.Tools[1].Detected)
		assert.Equal(t, "2026-12-01T10:00:00Z", got.InstalledAt)
	})

	t.Run("scope filters skills", func(t *testing.T) {
		result, err := executeSkillsList(t, skillsListState, "--output", "json", "--scope", "project")
		require.NoError(t, err)

		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		require.Len(t, got.Skills, 1)
		assert.Equal(t, "render-debug", got.Skills[0].Name)
	})

	t.Run("defaults to text without a TTY", func(t *testing.T) {
		result, err := executeSkillsList(t, skillsListState)
		require.NoError(t, err)

		assert.Contains(t, result.Stdout, "render-deploy")
		assert.Contains(t, result.Stdout, "render-debug")
		assert.Contains(t, result.Stdout, "Cursor")
	})
}
