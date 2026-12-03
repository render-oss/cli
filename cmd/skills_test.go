package cmd

import (
	"fmt"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Outside interactive mode, `render skills update` and bare `render skills`
// have no TUI stack to push onto. They used to panic; see
// https://github.com/render-oss/cli/issues/79.
func TestSkillsUpdate_NonInteractive(t *testing.T) {
	for _, args := range [][]string{nil, {"-o", "text"}, {"-o", "json"}, {"--force", "--scope", "user", "-o", "text"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			_, err := executeSkillsCommand(t, newSkillsUpdateCmd(), args...)

			assert.EqualError(t, err, "`render skills update` can only be used in interactive mode")
		})
	}
}

func TestSkills_NonInteractivePrintsHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"-o", "text"}, {"-o", "json"}} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			skills := &cobra.Command{Use: "skills", Short: skillsCmd.Short, RunE: skillsCmd.RunE}
			skills.AddCommand(&cobra.Command{Use: "list", Short: "List installed Render skills", Run: func(*cobra.Command, []string) {}})

			result, err := executeSkillsArgs(t, skills, args...)

			require.NoError(t, err)
			assert.Contains(t, result.Stdout, "render skills [subcommand]")
			assert.Regexp(t, `list\s+List installed Render skills`, result.Stdout)
		})
	}
}
