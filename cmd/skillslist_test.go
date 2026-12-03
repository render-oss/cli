package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/skills"
	"github.com/render-oss/cli/pkg/tui"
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
// over between tests. HOME is a temporary directory, so tool detection never
// reads the real one. The skills state path is fixed when the package loads,
// so a test that gets past a command's argument checks must supply the state,
// as the list tests do.
func executeSkillsCommand(t *testing.T, sub *cobra.Command, args ...string) (CommandResult, error) {
	t.Helper()
	skillsParent := &cobra.Command{Use: "skills"}
	skillsParent.AddCommand(sub)
	return executeSkillsArgs(t, skillsParent, append([]string{sub.Name()}, args...)...)
}

// executeSkillsArgs runs `render skills <args>`, with skillsParent as the
// skills command, in the same way as executeSkillsCommand. A panic is returned
// as an error, so it fails only the test that caused it.
func executeSkillsArgs(t *testing.T, skillsParent *cobra.Command, args ...string) (result CommandResult, err error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	deps := dependencies.New(nil)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{}, nil
	}

	root := newRootCmd()
	root.AddCommand(skillsParent)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"skills"}, args...))

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
		result = CommandResult{Stdout: stdout.String(), Stderr: stderr.String()}
	}()
	return result, root.Execute()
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

	t.Run("json reports the project skills folder", func(t *testing.T) {
		repoRoot := newGitRepo(t)

		result, err := executeSkillsList(t, skillsListTestState(), "--scope", "project", "-o", "json")
		require.NoError(t, err)

		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		assert.Equal(t, []skills.ListedTool{
			{Name: "Claude Code", Detected: true, SkillsDir: filepath.Join(repoRoot, ".claude", "skills")},
			{Name: "Cursor", Detected: false},
		}, got.Tools)
	})

	t.Run("json outside a git repository omits the project skills folder", func(t *testing.T) {
		t.Chdir(t.TempDir())

		result, err := executeSkillsList(t, skillsListTestState(), "--scope", "project", "-o", "json")
		require.NoError(t, err)

		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		assert.Equal(t, []skills.ListedTool{
			{Name: "Claude Code", Detected: true},
			{Name: "Cursor", Detected: false},
		}, got.Tools)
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

	t.Run("text prints them to stderr", func(t *testing.T) {
		result, err := executeSkillsList(t, loaded, "-o", "text")
		require.NoError(t, err)

		assert.Contains(t, result.Stderr, "Warning:")
		assert.Contains(t, result.Stderr, "could not hash render-debug: permission denied")
		assert.NotContains(t, result.Stdout, "could not hash")
	})

	t.Run("json carries them only in the output", func(t *testing.T) {
		result, err := executeSkillsList(t, loaded, "-o", "json")
		require.NoError(t, err)

		assert.Empty(t, result.Stderr)
		var got skills.ListResult
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		assert.Equal(t, []string{"could not hash render-debug: permission denied"}, got.Warnings)
	})
}

// In interactive mode the command still opens the list view.
func TestSkillsList_InteractivePushesView(t *testing.T) {
	interactive := command.Interactive
	stack := tui.NewStack()
	ctx := command.SetFormatInContext(context.Background(), &interactive)
	ctx = tui.SetStackInContext(ctx, stack)

	cmd := newSkillsListCmd(func() (*skills.LoadedState, error) {
		t.Fatal("interactive mode should not load state in the command")
		return nil, nil
	})
	cmd.SetArgs(nil)
	require.NoError(t, cmd.ExecuteContext(ctx))

	assert.False(t, stack.IsEmpty())
}

// newGitRepo makes the current directory a new git repository and returns its
// root as git reports it.
func newGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	require.NoError(t, exec.Command("git", "init", "-q").Run())
	root, err := skills.GetRepoRoot()
	require.NoError(t, err)
	return root
}

func TestSkillsList_LoadError(t *testing.T) {
	_, err := executeSkillsListWithLoader(t, func() (*skills.LoadedState, error) {
		return nil, errors.New("failed to load skills state: boom")
	}, "-o", "json")

	require.ErrorContains(t, err, "failed to load skills state: boom")
}
