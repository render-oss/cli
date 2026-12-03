package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/skills"
)

// executeSkillsList runs `render skills list <args>` through the root command
// without a TTY, reading loaded in place of the local skills state.
func executeSkillsList(t *testing.T, loaded *skills.LoadedState, args ...string) (CommandResult, error) {
	t.Helper()
	return executeSkillsListWithLoader(t, func() (*skills.LoadedState, error) {
		return loaded, nil
	}, args...)
}

func executeSkillsListWithLoader(t *testing.T, loadState func() (*skills.LoadedState, error), args ...string) (CommandResult, error) {
	t.Helper()
	return executeSkillsCommand(t, newSkillsListCmd(loadState), args...)
}

// executeSkillsCommand runs `render skills <sub> <args>` through the root
// command without a TTY. sub is a fresh command, so flag values don't carry
// over between tests.
func executeSkillsCommand(t *testing.T, sub *cobra.Command, args ...string) (CommandResult, error) {
	t.Helper()

	deps := dependencies.New(nil)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{}, nil
	}

	root := newRootCmd()
	skillsParent := &cobra.Command{Use: "skills"}
	skillsParent.AddCommand(sub)
	root.AddCommand(skillsParent)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"skills", sub.Name()}, args...))

	err := root.Execute()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}, err
}

// Regression test for https://github.com/render-oss/cli/issues/79: outside
// interactive mode there is no TUI stack, and pushing a view onto it panicked.
func TestSkillsList_NonInteractiveDoesNotPanic(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "no TTY", args: nil},
		{name: "text", args: []string{"-o", "text"}},
		{name: "json", args: []string{"-o", "json"}},
		{name: "yaml", args: []string{"-o", "yaml"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loaded := &skills.LoadedState{State: &skills.SkillsState{}}

			result, err := executeSkillsList(t, loaded, tc.args...)

			require.NoError(t, err)
			assert.NotEmpty(t, result.Stdout)
		})
	}
}

func skillsListTestState() *skills.LoadedState {
	return &skills.LoadedState{
		State: &skills.SkillsState{
			Tools: []string{"Claude Code", "Cursor"},
			Skills: []skills.InstalledSkill{
				{Name: "render-deploy", Version: "1.2.0", Scope: skills.ScopeUser},
				{Name: "render-debug", Version: "unknown"},
				{Name: "render-monitor", Version: "0.3.0", Scope: skills.ScopeProject},
			},
			InstalledAt: "2026-11-30T12:00:00Z",
		},
		DetectedTools: []skills.Tool{
			{Name: "Claude Code", SkillsDir: "/home/me/.claude/skills"},
		},
	}
}

func TestSkillsList_JSON(t *testing.T) {
	result, err := executeSkillsList(t, skillsListTestState(), "-o", "json")
	require.NoError(t, err)

	var got skills.ListResult
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
	assert.Equal(t, skills.ListResult{
		Skills: []skills.ListedSkill{
			{Name: "render-deploy", Version: "1.2.0", Scope: skills.ScopeUser},
			{Name: "render-debug", Scope: skills.ScopeUser},
			{Name: "render-monitor", Version: "0.3.0", Scope: skills.ScopeProject},
		},
		Tools: []skills.ListedTool{
			{Name: "Claude Code", Detected: true, SkillsDir: "/home/me/.claude/skills"},
			{Name: "Cursor", Detected: false},
		},
		InstalledAt: "2026-11-30T12:00:00Z",
	}, got)
}

func TestSkillsList_ScopeFilter(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		result, err := executeSkillsList(t, skillsListTestState(), "--scope", "project", "-o", "json")
		require.NoError(t, err)

		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		require.Len(t, got.Skills, 1)
		assert.Equal(t, "render-monitor", got.Skills[0].Name)
	})

	t.Run("yaml", func(t *testing.T) {
		result, err := executeSkillsList(t, skillsListTestState(), "--scope", "project", "-o", "yaml")
		require.NoError(t, err)

		var got map[string]any
		require.NoError(t, yaml.Unmarshal([]byte(result.Stdout), &got))
		assert.Equal(t, []any{
			map[string]any{"name": "render-monitor", "version": "0.3.0", "scope": "project"},
		}, got["skills"])
	})
}

func TestSkillsList_Text(t *testing.T) {
	result, err := executeSkillsList(t, skillsListTestState(), "-o", "text")
	require.NoError(t, err)

	assert.Regexp(t, `render-deploy\s+1\.2\.0\s+user`, result.Stdout)
	assert.Regexp(t, `render-debug\s+-\s+user`, result.Stdout)
	assert.Regexp(t, `render-monitor\s+0\.3\.0\s+project`, result.Stdout)
	assert.Regexp(t, `Claude Code\s+true\s+/home/me/\.claude/skills`, result.Stdout)
	assert.Regexp(t, `Cursor\s+false\s+-`, result.Stdout)
}

func TestSkillsList_NoSkillsPrintsEmptyLists(t *testing.T) {
	loaded := &skills.LoadedState{State: &skills.SkillsState{}}

	result, err := executeSkillsList(t, loaded, "-o", "json")
	require.NoError(t, err)

	assert.JSONEq(t, `{"skills": [], "tools": []}`, result.Stdout)
}

func TestSkillsList_Warnings(t *testing.T) {
	loaded := skillsListTestState()
	loaded.Warnings = []string{"could not hash render-debug: permission denied"}

	result, err := executeSkillsList(t, loaded, "-o", "json")
	require.NoError(t, err)

	assert.Contains(t, result.Stderr, "Warning:")
	assert.Contains(t, result.Stderr, "could not hash render-debug: permission denied")

	var got skills.ListResult
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
	assert.Equal(t, []string{"could not hash render-debug: permission denied"}, got.Warnings)
}

func TestSkillsList_LoadError(t *testing.T) {
	_, err := executeSkillsListWithLoader(t, func() (*skills.LoadedState, error) {
		return nil, errors.New("failed to load skills state: boom")
	}, "-o", "json")

	require.ErrorContains(t, err, "failed to load skills state: boom")
}
