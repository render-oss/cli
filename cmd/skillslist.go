package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/skills"
	"github.com/render-oss/cli/pkg/style"
	"github.com/render-oss/cli/pkg/text"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
)

// newSkillsListCmd builds `render skills list`. loadState reads the local
// skills state, so tests can supply it without touching the home directory.
func newSkillsListCmd(loadState func() (*skills.LoadedState, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List installed Render skills and detected tools",
		Long: `List installed Render skills and the AI tools they've been installed in. This reads from local state only, so the command doesn't require network access.

Use --scope to filter by installation scope (user or project).`,
		Example: `  # List all installed skills
  render skills list

  # List project-scoped skills only
  render skills list --scope project

  # Output as JSON
  render skills list -o json`,
		SilenceUsage: true,
	}

	cmd.Flags().String("scope", "", "Filter skills by installation scope (user or project)")
	setFlagPlaceholder(cmd.Flags(), "scope", "SCOPE")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		scopeFilter, _ := cmd.Flags().GetString("scope")

		var scope skills.Scope
		if scopeFilter != "" {
			var err error
			scope, err = skills.ParseScope(scopeFilter)
			if err != nil {
				return err
			}
		}

		if nonInteractive, err := command.NonInteractive(cmd, func() (*skills.ListResult, error) {
			loaded, err := loadState()
			if err != nil {
				return nil, err
			}
			// JSON and YAML also carry the warnings, but print them to stderr
			// too so text output shows them without mixing them into the tables.
			warning := style.Status.Foreground(style.ColorWarning).Render("Warning:")
			for _, w := range loaded.Warnings {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s\n", warning, w)
			}
			return skills.NewListResult(loaded, scope), nil
		}, text.SkillTables); err != nil {
			return err
		} else if nonInteractive {
			return nil
		}

		// Push TUI view onto the stack.
		// We push directly (not via AddToStackFunc) because skills are
		// purely local — there's no CLI command string to copy.
		ctx := cmd.Context()
		stack := tui.GetStackFromContext(ctx)
		stack.Push(tui.ModelWithCmd{
			Model:      views.NewSkillsListView(scope),
			Breadcrumb: "List Skills",
		})
		return nil
	}

	return cmd
}

func init() {
	skillsCmd.AddCommand(newSkillsListCmd(skills.LoadOrRebuildState))
}
