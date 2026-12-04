package cmd

import (
	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/blueprint"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/config"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/text"
)

func newBlueprintListCmd(deps *dependencies.Dependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List Blueprints in the active workspace",
		Long:  "List Blueprints in the active workspace. A Blueprint appears in this list after its first sync is approved.",
		Example: `  # List Blueprints in the active workspace
  render ea blueprints list

  # Output as JSON
  render ea blueprints list --output json`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			command.DefaultFormatNonInteractive(cmd)
			workspaceID, err := config.WorkspaceID()
			if err != nil {
				return err
			}
			_, err = command.NonInteractive(cmd, func() (blueprint.ListOut, error) {
				items, err := deps.BlueprintService().List(cmd.Context(), workspaceID)
				return blueprint.ListOut{Data: items}, err
			}, func(out blueprint.ListOut) string {
				return text.BlueprintTable(out.Data)
			})
			return err
		},
	}
}
