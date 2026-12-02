package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	wfclient "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/text"
	"github.com/render-oss/cli/pkg/tui/flows"
	workflowviews "github.com/render-oss/cli/pkg/tui/views/workflows"
	"github.com/render-oss/cli/pkg/workflowversion"
)

func NewVersionReleaseCmd(deps flows.WorkflowDeps) *cobra.Command {
	var versionReleaseCmd = &cobra.Command{
		Use:   "release [workflowID]",
		Short: "Release a new workflow version",
		Long: `Release a new version of a workflow service.

This command triggers a new release of your workflow service on Render. With a new release, Render:
  1. Pulls the latest code from your repository (or a specific commit)
  2. Builds your workflow service
  3. Registers all tasks it finds in the service
  4. Creates a new workflow version

You can optionally specify a commit ID to release a specific version of your code.

In interactive mode, you will be prompted to:
  • Select a workflow if not provided
  • Confirm the release`,
		Example: `  # Release a new version
  render workflows versions release wf-1234

  # Release from a specific commit
  render workflows versions release wf-1234 --commit abc123

  # Wait for release completion
  render workflows versions release wf-1234 --wait`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var input workflowviews.VersionReleaseInput
			err := command.ParseCommand(cmd, args, &input)
			if err != nil {
				return fmt.Errorf("failed to parse input: %w", err)
			}
			if input.Manifest {
				input.Wait = true
			}

			// if wait flag is used, default to non-interactive output
			if input.Wait {
				command.DefaultFormatNonInteractive(cmd)
			}

			nonInteractive, err := nonInteractiveVersionRelease(cmd, input, deps)
			if err != nil {
				return err
			}
			if nonInteractive {
				return nil
			}

			flows.NewWorkflow(deps, flows.NewLogFlow(deps), false).VersionRelease(cmd.Context(), &input)
			return nil
		},
	}

	versionReleaseCmd.Flags().String("commit", "", "Release the specified commit ID")
	versionReleaseCmd.Flags().Bool("wait", false, "Wait for release completion and exit non-zero if release fails")
	versionReleaseCmd.Flags().Bool("manifest", false, "Wait for release completion and return the version and flows")
	setFlagPlaceholder(versionReleaseCmd.Flags(), "commit", "COMMIT_ID")
	// optionally, image backed is not in scope for alpha, native env only
	// versionReleaseCmd.Flags().String("image", "", "The Docker image URL to release")

	return versionReleaseCmd
}

func nonInteractiveVersionRelease(cmd *cobra.Command, input workflowviews.VersionReleaseInput, deps flows.WorkflowDeps) (bool, error) {
	if input.Manifest {
		loadManifest := func() (*workflowviews.VersionManifest, error) {
			v, err := deps.WorkflowLoader().ReleaseVersion(cmd.Context(), input)
			if err != nil {
				return nil, err
			}
			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Waiting for release %s to complete...\n\n", v.Id); err != nil {
				return nil, err
			}
			return deps.WorkflowLoader().LoadVersionManifest(cmd.Context(), input.WorkflowID, v.Id, input.CommitID)
		}

		return command.NonInteractiveWithConfirm(cmd, loadManifest, versionManifestText, deps.WorkflowLoader().VersionReleaseConfirm(cmd.Context(), input))
	}

	releaseVersion := func() (*wfclient.WorkflowVersion, error) {
		v, err := deps.WorkflowLoader().ReleaseVersion(cmd.Context(), input)
		if err != nil {
			return nil, err
		}

		if input.Wait {
			_, err = fmt.Fprintf(cmd.ErrOrStderr(), "Waiting for release %s to complete...\n\n", v.Id)
			if err != nil {
				return nil, err
			}
			wfv, err := deps.WorkflowLoader().WaitForVersion(cmd.Context(), input.WorkflowID, v.Id)
			if err != nil {
				return nil, err
			}
			if !workflowversion.IsSuccessful(wfv.Status) {
				return wfv, fmt.Errorf("release %s failed with status %s", wfv.Id, wfv.Status)
			}
			return wfv, nil
		}

		return v, err
	}

	nonInteractive, err := command.NonInteractiveWithConfirm(cmd, releaseVersion, text.Version(input.WorkflowID), deps.WorkflowLoader().VersionReleaseConfirm(cmd.Context(), input))
	if err != nil {
		return false, err
	}

	return nonInteractive, nil
}

func versionManifestText(manifest *workflowviews.VersionManifest) string {
	commitID := ""
	if manifest.Version.CommitId != nil {
		commitID = *manifest.Version.CommitId
	}
	return fmt.Sprintf("Version: %s\nCommit: %s\nStatus: %s\nFlows:\n%s", manifest.Version.Id, commitID, manifest.Version.Status, text.FlowTable(manifest.Flows))
}
