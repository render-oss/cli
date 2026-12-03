package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/text"
)

type SharedFilesystemsCreateInput struct {
	Name string `cli:"name"`
}

func (i *SharedFilesystemsCreateInput) Validate(_ bool) error {
	if i.Name == "" {
		return fmt.Errorf("--name is required")
	}
	return nil
}

func newSharedFilesystemsCreateCmd(deps *dependencies.Dependencies) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "create",
		Short:        "Create a shared filesystem in the active workspace",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		Long: `Create a shared filesystem in your workspace.

If the workspace already has a filesystem with this name, the command prints it
and changes nothing, so it's safe to run more than once. If that filesystem is
in a different region, the command fails.

Shared filesystems are currently in alpha and the API is subject to change.`,
		Example: `  # Create a shared filesystem
  render shared-filesystems create --name data

  # Output as JSON
  render shared-filesystems create --name data -o json`,
	}

	cmd.Flags().String("name", "",
		"Name for the filesystem, unique within the workspace. Use 1-63 lowercase letters, digits, or hyphens, starting and ending with a letter or digit")
	setAllFlagPlaceholders(cmd, map[string]string{"name": "NAME"})

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		command.DefaultFormatNonInteractive(cmd)

		var input SharedFilesystemsCreateInput
		if err := command.ParseCommand(cmd, args, &input); err != nil {
			return err
		}

		_, err := command.NonInteractive(cmd, func() (*sharedfilesystemsclient.SharedFilesystem, error) {
			return deps.SharedFilesystemService().Create(cmd.Context(), input.Name)
		}, text.SharedFilesystemDetail)
		return err
	}

	return cmd
}
