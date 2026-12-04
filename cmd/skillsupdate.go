package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/skills"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
)

var skillsUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update previously installed Render skills",
	Long: `Reinstall Render skills using the tool and skill selections saved by a previous "render skills install" run.

This fetches the latest version of each selected skill from the skills repository, compares with installed versions, and updates any that have changed.

Use --scope to update skills at a specific scope (user or project).`,
	Example: `  # Update installed skills
  render skills update

  # Force reinstall all skills
  render skills update --force

  # Update project-scoped skills
  render skills update --scope project`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		force, _ := cmd.Flags().GetBool("force")
		scopeFilter, _ := cmd.Flags().GetString("scope")

		var scope skills.Scope
		if scopeFilter != "" {
			var err error
			scope, err = skills.ParseScope(scopeFilter)
			if err != nil {
				return err
			}
		}

		ctx := cmd.Context()
		if !command.IsInteractive(ctx) {
			return fmt.Errorf("`%s` can only be used in interactive mode; run `render skills install` to reinstall the latest skills", cmd.CommandPath())
		}

		// We push directly (not via AddToStackFunc) because skills are
		// purely local — there's no CLI command string to copy.
		stack := tui.GetStackFromContext(ctx)
		stack.Push(tui.ModelWithCmd{
			Model:      views.NewSkillsUpdateView(force, scope),
			Breadcrumb: "Update Skills",
		})
		return nil
	},
}

func init() {
	skillsCmd.AddCommand(skillsUpdateCmd)
	skillsUpdateCmd.Flags().Bool("force", false, "Reinstall all skills even if already up to date")
	skillsUpdateCmd.Flags().String("scope", "", "Update skills at the specified scope (user or project)")
	setFlagPlaceholder(skillsUpdateCmd.Flags(), "scope", "SCOPE")
}
