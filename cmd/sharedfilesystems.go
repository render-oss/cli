package cmd

import (
	"github.com/spf13/cobra"
)

func newSharedFilesystemsCmd(children ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "shared-filesystems",
		Aliases: []string{"sfs"},
		Short:   "Manage shared filesystems",
		GroupID: GroupCore.ID,
		Long: `Manage shared filesystems for your Render workspace.

A shared filesystem is created the first time a sandbox mounts its name with
render sandboxes create --shared-filesystem NAME:MOUNT_PATH. Later sandboxes
in the workspace that use the same name share it.

Shared filesystems are currently in alpha and the API is subject to change.

Examples:
  render shared-filesystems list
  render sfs list -o json
`,
	}
	cmd.AddCommand(children...)
	return cmd
}
