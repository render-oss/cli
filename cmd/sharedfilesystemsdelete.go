package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/sharedfilesystem"
	"github.com/render-oss/cli/pkg/text"
)

type SharedFilesystemsDeleteInput struct {
	IDOrName string `cli:"arg:0"`
}

func newSharedFilesystemsDeleteCmd(deps *dependencies.Dependencies) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "delete <sharedFilesystemId|name>",
		Short:        "Delete a shared filesystem",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		Long: `Delete a shared filesystem in the active workspace and all of its data. This
action is irreversible.

The name can be used again right away: a sandbox that mounts it afterwards gets
a new, empty filesystem. The data is removed in the background a few minutes
later. Runtime snapshots of sandboxes that mounted the filesystem can no longer
be restored.

A filesystem that a sandbox still mounts can't be deleted, including by a
suspended sandbox. Terminate those sandboxes, then retry. Without --confirm,
this command shows the filesystem that would be deleted and makes no changes.

Shared filesystems are currently in alpha and the API is subject to change.`,
		Example: `  # Preview deletion (no changes made)
  render shared-filesystems delete data

  # Delete the filesystem
  render shared-filesystems delete data --confirm

  # Delete by ID and output as JSON
  render shared-filesystems delete sfs-abc123 --confirm -o json`,
	}

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		command.DefaultFormatNonInteractive(cmd)

		var input SharedFilesystemsDeleteInput
		if err := command.ParseCommand(cmd, args, &input); err != nil {
			return err
		}
		confirm := command.GetConfirmFromContext(cmd.Context())

		loadData := func() (*sharedfilesystem.DeleteOut, error) {
			return deleteSharedFilesystem(cmd.Context(), deps.SharedFilesystemService(), input.IDOrName, confirm)
		}
		_, err := command.NonInteractive(cmd, loadData, sharedFilesystemsDeleteTextOutput)
		return err
	}

	return cmd
}

func deleteSharedFilesystem(ctx context.Context, svc *sharedfilesystem.Service, idOrName string, confirm bool) (*sharedfilesystem.DeleteOut, error) {
	fs, err := svc.Resolve(ctx, idOrName)
	if err != nil {
		return nil, err
	}
	if !confirm {
		return &sharedfilesystem.DeleteOut{
			Data: fs,
			Meta: sharedfilesystem.DeleteOutMeta{Message: "re-run with --confirm to delete"},
		}, nil
	}
	if err := svc.Delete(ctx, fs.Id); err != nil {
		return nil, err
	}
	return &sharedfilesystem.DeleteOut{Data: fs, Meta: sharedfilesystem.DeleteOutMeta{Deleted: true}}, nil
}

func sharedFilesystemsDeleteTextOutput(out *sharedfilesystem.DeleteOut) string {
	if out.Meta.Deleted {
		return fmt.Sprintf("Deleted shared filesystem %s (%s)\n", out.Data.Name, out.Data.Id)
	}
	return "This command would delete this shared filesystem and all of its data:\n\n" +
		text.SharedFilesystemDetail(out.Data) +
		"\nRe-run with --confirm to proceed\n"
}
