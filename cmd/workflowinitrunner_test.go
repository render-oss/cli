package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/pkg/workflows/scaffold"
)

type mockInitDeps struct {
	localRepoOverrideFn func(lang scaffold.Language) string
	cloneRepoFn         func(ctx context.Context, destDir string, lang scaffold.Language) error
	discoverTemplatesFn func(repoDir string) ([]scaffold.DiscoveredTemplate, error)
	scaffoldFn          func(opts scaffold.Options) (*scaffold.Result, error)
	installDepsFn       func(ctx context.Context, dir string, installCmd string) error
	initGitFn           func(dir string) error
	hasCommitsFn        func(dir string) bool
	hasGHFn             func() bool
	isLoggedInFn        func() bool
}

func (m *mockInitDeps) LocalRepoOverride(lang scaffold.Language) string {
	if m.localRepoOverrideFn != nil {
		return m.localRepoOverrideFn(lang)
	}
	return ""
}

func (m *mockInitDeps) CloneRepo(ctx context.Context, destDir string, lang scaffold.Language) error {
	if m.cloneRepoFn != nil {
		return m.cloneRepoFn(ctx, destDir, lang)
	}
	return nil
}

func (m *mockInitDeps) DiscoverTemplates(repoDir string) ([]scaffold.DiscoveredTemplate, error) {
	if m.discoverTemplatesFn != nil {
		return m.discoverTemplatesFn(repoDir)
	}
	return []scaffold.DiscoveredTemplate{{Name: "Hello World", DirName: "hello-world", Default: true}}, nil
}

func (m *mockInitDeps) Scaffold(opts scaffold.Options) (*scaffold.Result, error) {
	if m.scaffoldFn != nil {
		return m.scaffoldFn(opts)
	}
	return &scaffold.Result{
		Dir:          opts.Dir,
		Language:     opts.Language,
		BuildCommand: "pip install -r requirements.txt",
		StartCommand: "python main.py",
	}, nil
}

func (m *mockInitDeps) InstallDeps(ctx context.Context, dir string, installCmd string) error {
	if m.installDepsFn != nil {
		return m.installDepsFn(ctx, dir, installCmd)
	}
	return nil
}

func (m *mockInitDeps) InitGit(dir string) error {
	if m.initGitFn != nil {
		return m.initGitFn(dir)
	}
	return nil
}

func (m *mockInitDeps) HasCommits(dir string) bool {
	if m.hasCommitsFn != nil {
		return m.hasCommitsFn(dir)
	}
	return true
}

func (m *mockInitDeps) HasGH() bool {
	if m.hasGHFn != nil {
		return m.hasGHFn()
	}
	return false
}

func (m *mockInitDeps) IsLoggedIn() bool {
	if m.isLoggedInFn != nil {
		return m.isLoggedInFn()
	}
	return true
}

// newNonInteractiveRunner creates a runner in non-interactive mode with captured output.
func newNonInteractiveRunner(deps InitDeps) (*WorkflowInitRunner, *bytes.Buffer) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	return &WorkflowInitRunner{
		deps:        deps,
		interactive: false,
		cmd:         cmd,
	}, &buf
}

func TestRunnerNonInteractive_RequiresLanguage(t *testing.T) {
	runner, _ := newNonInteractiveRunner(&mockInitDeps{})

	err := runner.Run(context.Background(), WorkflowInitInput{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--language is required")
}

func TestRunnerNonInteractive_CloneRepoErrorPropagates(t *testing.T) {
	deps := &mockInitDeps{
		cloneRepoFn: func(ctx context.Context, destDir string, lang scaffold.Language) error {
			return errors.New("network timeout")
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{Language: "python", Dir: dir})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "network timeout")
}

func TestRunnerNonInteractive_DiscoverTemplatesErrorPropagates(t *testing.T) {
	deps := &mockInitDeps{
		discoverTemplatesFn: func(repoDir string) ([]scaffold.DiscoveredTemplate, error) {
			return nil, errors.New("no templates found")
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{Language: "python", Dir: dir})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no templates found")
}

func TestRunnerNonInteractive_ScaffoldCalledWithCorrectOptions(t *testing.T) {
	var capturedOpts scaffold.Options
	deps := &mockInitDeps{
		scaffoldFn: func(opts scaffold.Options) (*scaffold.Result, error) {
			capturedOpts = opts
			return &scaffold.Result{
				Dir:          opts.Dir,
				Language:     opts.Language,
				BuildCommand: "pip install",
				StartCommand: "python main.py",
			}, nil
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Template: "hello-world",
		Dir:      dir,
	})
	require.NoError(t, err)

	assert.Equal(t, scaffold.Python, capturedOpts.Language)
	assert.Equal(t, "hello-world", capturedOpts.TemplateName)
}

func TestRunnerNonInteractive_DefaultsToFirstTemplate(t *testing.T) {
	var capturedOpts scaffold.Options
	deps := &mockInitDeps{
		discoverTemplatesFn: func(repoDir string) ([]scaffold.DiscoveredTemplate, error) {
			return []scaffold.DiscoveredTemplate{
				{Name: "Advanced", DirName: "advanced", Default: true},
				{Name: "Basic", DirName: "basic"},
			}, nil
		},
		scaffoldFn: func(opts scaffold.Options) (*scaffold.Result, error) {
			capturedOpts = opts
			return &scaffold.Result{
				Dir:          opts.Dir,
				Language:     opts.Language,
				BuildCommand: "pip install",
				StartCommand: "python main.py",
			}, nil
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
	})
	require.NoError(t, err)
	assert.Equal(t, "advanced", capturedOpts.TemplateName)
}

func TestRunnerNonInteractive_InstallDepsRewritesPipForPython(t *testing.T) {
	var capturedInstallCmd string
	deps := &mockInitDeps{
		scaffoldFn: func(opts scaffold.Options) (*scaffold.Result, error) {
			return &scaffold.Result{
				Dir:          opts.Dir,
				Language:     opts.Language,
				BuildCommand: "pip install -r requirements.txt",
				StartCommand: "python main.py",
			}, nil
		},
		installDepsFn: func(ctx context.Context, dir string, installCmd string) error {
			capturedInstallCmd = installCmd
			return nil
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language:    "python",
		Dir:         dir,
		InstallDeps: true,
	})
	require.NoError(t, err)
	// Should create venv and use venv's pip
	assert.Contains(t, capturedInstallCmd, "-m venv .venv")
	assert.Contains(t, capturedInstallCmd, "pip install -r requirements.txt")
}

func TestRunnerNonInteractive_SkippedDepsSurfacesBuildCommand(t *testing.T) {
	deps := &mockInitDeps{
		scaffoldFn: func(opts scaffold.Options) (*scaffold.Result, error) {
			return &scaffold.Result{
				Dir:          opts.Dir,
				Language:     opts.Language,
				BuildCommand: "pip install -r requirements.txt",
				StartCommand: "python main.py",
			}, nil
		},
	}
	runner, output := newNonInteractiveRunner(deps)
	runner.cmd.Flags().Bool("install-deps", false, "")
	require.NoError(t, runner.cmd.Flags().Set("install-deps", "false"))

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
	})
	require.NoError(t, err)
	assert.Contains(t, output.String(), "pip install -r requirements.txt")
}

func TestRunnerNonInteractive_InstallDepsErrorIsFatal(t *testing.T) {
	deps := &mockInitDeps{
		installDepsFn: func(ctx context.Context, dir string, installCmd string) error {
			return errors.New("pip not found")
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language:    "python",
		Dir:         dir,
		InstallDeps: true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pip not found")
}

func TestRunnerNonInteractive_GitInitErrorIsFatal(t *testing.T) {
	deps := &mockInitDeps{
		initGitFn: func(dir string) error {
			return errors.New("git not installed")
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
		Git:      true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "git not installed")
}

func TestRunnerNonInteractive_GitSummaryUsesGitNaming(t *testing.T) {
	runner, output := newNonInteractiveRunner(&mockInitDeps{})

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
		Git:      true,
	})
	require.NoError(t, err)

	assert.Contains(t, output.String(), "Initialized Git repository")
	assert.NotContains(t, output.String(), "Initialized git repository")
}

func TestRunnerNonInteractive_LocalRepoOverrideSkipsClone(t *testing.T) {
	cloneCalled := false
	deps := &mockInitDeps{
		localRepoOverrideFn: func(lang scaffold.Language) string {
			return "/fake/local/repo"
		},
		cloneRepoFn: func(ctx context.Context, destDir string, lang scaffold.Language) error {
			cloneCalled = true
			return errors.New("should not be called")
		},
		discoverTemplatesFn: func(repoDir string) ([]scaffold.DiscoveredTemplate, error) {
			assert.Equal(t, "/fake/local/repo", repoDir)
			return []scaffold.DiscoveredTemplate{{Name: "Test", DirName: "test", Default: true}}, nil
		},
	}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir() + "/output"
	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
	})
	require.NoError(t, err)
	assert.False(t, cloneCalled, "CloneRepo should not be called when local override is set")
}

func TestRunnerNonInteractive_NonEmptyDirReturnsError(t *testing.T) {
	deps := &mockInitDeps{}
	runner, _ := newNonInteractiveRunner(deps)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(dir+"/existing.txt", []byte("hello"), 0o644))

	err := runner.Run(context.Background(), WorkflowInitInput{
		Language: "python",
		Dir:      dir,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists and is not empty")
}

func TestRunnerNonInteractive_NextStepsTailoredToGHAndLoginState(t *testing.T) {
	t.Run("gh available and logged out", func(t *testing.T) {
		deps := &mockInitDeps{
			hasCommitsFn: func(dir string) bool { return true },
			hasGHFn:      func() bool { return true },
			isLoggedInFn: func() bool { return false },
		}
		runner, output := newNonInteractiveRunner(deps)

		dir := t.TempDir() + "/my-wf"
		err := runner.Run(context.Background(), WorkflowInitInput{
			Language: "python",
			Dir:      dir,
			Git:      true,
		})
		require.NoError(t, err)

		out := output.String()
		assert.Contains(t, out, "gh repo create my-wf --private --source=. --push")
		assert.Contains(t, out, "render login")
		assert.Contains(t, out, "render workflows create")
	})

	t.Run("plain git and logged in", func(t *testing.T) {
		deps := &mockInitDeps{
			hasCommitsFn: func(dir string) bool { return true },
			hasGHFn:      func() bool { return false },
			isLoggedInFn: func() bool { return true },
		}
		runner, output := newNonInteractiveRunner(deps)

		dir := t.TempDir() + "/my-wf"
		err := runner.Run(context.Background(), WorkflowInitInput{
			Language: "python",
			Dir:      dir,
			Git:      true,
		})
		require.NoError(t, err)

		out := output.String()
		assert.Contains(t, out, "git remote add origin <your-repo-url>")
		assert.Contains(t, out, "git push -u origin main")
		assert.NotContains(t, out, "render login")
	})
}

func TestRunnerNonInteractive_ExistingGitDirDoesNotSuggestGitInit(t *testing.T) {
	for _, tc := range []struct {
		name           string
		hasCommits     bool
		wantCommitStep bool
	}{
		{name: "existing .git with commits", hasCommits: true, wantCommitStep: false},
		{name: "existing .git without commits", hasCommits: false, wantCommitStep: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initGitCalled := false
			deps := &mockInitDeps{
				scaffoldFn: func(opts scaffold.Options) (*scaffold.Result, error) {
					require.NoError(t, os.MkdirAll(filepath.Join(opts.Dir, ".git"), 0o755))
					return &scaffold.Result{
						Dir:                opts.Dir,
						Language:           opts.Language,
						BuildCommand:       "pip install -r requirements.txt",
						StartCommand:       "python main.py",
						RenderBuildCommand: "pip install -r requirements.txt",
						RenderStartCommand: "python main.py",
					}, nil
				},
				initGitFn: func(dir string) error {
					initGitCalled = true
					return nil
				},
				hasCommitsFn: func(dir string) bool { return tc.hasCommits },
				hasGHFn:      func() bool { return false },
				isLoggedInFn: func() bool { return true },
			}
			runner, output := newNonInteractiveRunner(deps)

			dir := filepath.Join(t.TempDir(), "existing-repo")
			err := runner.Run(context.Background(), WorkflowInitInput{
				Language: "python",
				Dir:      dir,
				Git:      true,
			})
			require.NoError(t, err)
			assert.False(t, initGitCalled, "InitGit should be skipped when .git already exists")

			out := output.String()
			assert.NotContains(t, out, "git init -b main")
			assert.Contains(t, out, "--repo .")
			if tc.wantCommitStep {
				assert.Contains(t, out, `git add . && git commit -m "Initial commit"`)
			} else {
				assert.NotContains(t, out, `git add . && git commit -m "Initial commit"`)
			}
		})
	}
}
