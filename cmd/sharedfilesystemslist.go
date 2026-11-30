package cmd

import (
	"github.com/spf13/cobra"

	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/text"
)

func newSharedFilesystemsListCmd(deps *dependencies.Dependencies) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "list",
		Short:        "List shared filesystems in the active workspace",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		Example: `  # List shared filesystems in the active workspace
  render shared-filesystems list

  # Output as JSON
  render shared-filesystems list -o json`,
	}

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		command.DefaultFormatNonInteractive(cmd)

		_, err := command.NonInteractive(cmd, func() ([]*sharedfilesystemsclient.SharedFilesystem, error) {
			return deps.SharedFilesystemService().List(cmd.Context())
		}, text.SharedFilesystemTable)
		return err
	}

	return cmd
}
