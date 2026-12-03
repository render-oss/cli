package cmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	deps := dependencies.New(nil)
	deps.DetectRuntimeSignals = func() (command.RuntimeSignals, error) {
		return command.RuntimeSignals{}, nil
	}

	root := newRootCmd()
	skillsParent := &cobra.Command{Use: "skills"}
	skillsParent.AddCommand(newSkillsListCmd(loadState))
	root.AddCommand(skillsParent)
	setupRootCmdPersistentRun(root, deps)

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"skills", "list"}, args...))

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
