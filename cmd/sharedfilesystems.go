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

Create a shared filesystem with render shared-filesystems create --name NAME,
or let the first sandbox that mounts a name create it with
render sandboxes create --shared-filesystem NAME:MOUNT_PATH. Any sandboxes in
the workspace that use the same name share it.

Shared filesystems are currently in alpha and the API is subject to change.

Examples:
  render shared-filesystems create --name data
  render shared-filesystems list
  render sfs list -o json
  render shared-filesystems delete data --confirm
`,
	}
	cmd.AddCommand(children...)
	return cmd
}
