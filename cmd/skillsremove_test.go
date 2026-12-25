package cmd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/testhelper"
)

func setupInteractiveSkillsRemove(t *testing.T, tool string) (string, *tui.StackModel) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))

	for _, dir := range []string{".claude", ".cursor"} {
		p := filepath.Join(home, dir, "skills", "render-deploy")
		require.NoError(t, os.MkdirAll(p, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(p, "SKILL.md"), []byte("---\nname: render-deploy\n---\n"), 0o600))
	}

	stack := tui.NewStack()
	mode := command.Interactive
	ctx := tui.SetStackInContext(command.SetFormatInContext(context.Background(), &mode), stack)
	skillsRemoveCmd.SetContext(ctx)
	t.Cleanup(func() {
		skillsRemoveCmd.SetContext(context.Background())
		for _, name := range []string{"skill", "tool", "all", "scope"} {
			if f := skillsRemoveCmd.Flags().Lookup(name); f != nil {
				if sv, ok := f.Value.(pflag.SliceValue); ok {
					_ = sv.Replace(nil)
				} else {
					_ = f.Value.Set(f.DefValue)
				}
				f.Changed = false
			}
		}
	})
	require.NoError(t, skillsRemoveCmd.Flags().Set("tool", tool))
	require.NoError(t, skillsRemoveCmd.RunE(skillsRemoveCmd, nil))
	return home, stack
}

func TestSkillsRemove_InteractiveToolFilter(t *testing.T) {
	t.Run("filters removal to matching tool", func(t *testing.T) {
		home, stack := setupInteractiveSkillsRemove(t, "claude")
		tm := teatest.NewTestModel(t, stack, teatest.WithInitialTermSize(100, 30))
		t.Cleanup(func() { _ = tm.Quit() })

		testhelper.WaitForContains(t, tm.Output(), "Select skills to remove")
		tm.Send(tea.KeyMsg{Type: tea.KeySpace})
		tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
		testhelper.WaitForContains(t, tm.Output(), "Skills removed successfully!")
		tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
		tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))

		assert.NoDirExists(t, filepath.Join(home, ".claude", "skills", "render-deploy"))
		assert.DirExists(t, filepath.Join(home, ".cursor", "skills", "render-deploy"))
	})

	t.Run("errors when no installed tool matches", func(t *testing.T) {
		_, stack := setupInteractiveSkillsRemove(t, "unknown")
		tm := teatest.NewTestModel(t, stack, teatest.WithInitialTermSize(100, 30))
		t.Cleanup(func() { _ = tm.Quit() })

		testhelper.WaitForContains(t, tm.Output(), `no installed tool matching "unknown" found`)
		tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
		tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))
	})
}
