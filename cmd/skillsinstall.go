package cmd

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/skills"
	"github.com/render-oss/cli/pkg/text"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
)

// SkillsInstallInput holds the CLI input for skills install.
type SkillsInstallInput struct {
	Tool   string   `cli:"tool"`
	Skills []string `cli:"skill"`
	DryRun bool     `cli:"dry-run"`
	Scope  string   `cli:"scope"`
}

var skillsInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install Render skills to AI coding tools",
	Long: `Install Render agent skills from https://github.com/render-oss/skills to detected AI coding tools.

Supported tools: Claude Code, Codex, OpenCode, Cursor (now Grok Build).

Skills can be installed at two scopes:
  - user:    Install to ~/.{tool}/skills/ (default, current user only)
  - project: Install to ./.{tool}/skills/ (committed to Git, all collaborators)

By default an interactive prompt lets you pick scope, tools, and skills. Use --scope, --tool, and --skill flags to skip the prompts (useful for CI).`,
	Example: `  # Install skills interactively
  render skills install

  # Install for a specific tool and scope
  render skills install --tool cursor --scope project

  # Preview install changes
  render skills install --dry-run`,
	SilenceUsage: true,
}

func init() {
	skillsCmd.AddCommand(skillsInstallCmd)
	skillsInstallCmd.Flags().String("tool", "", "Install skills to a specific tool only (claude, codex, opencode, cursor, or grok)")
	skillsInstallCmd.Flags().StringSlice("skill", nil, "Install specific skills only (use --skill multiple times)")
	skillsInstallCmd.Flags().Bool("dry-run", false, "Show what would be installed without making changes")
	skillsInstallCmd.Flags().String("scope", "", "Set installation scope to user or project (defaults to user)")
	setFlagPlaceholder(skillsInstallCmd.Flags(), "tool", "TOOL")
	setFlagPlaceholder(skillsInstallCmd.Flags(), "skill", "SKILL")
	setFlagPlaceholder(skillsInstallCmd.Flags(), "scope", "SCOPE")

	skillsInstallCmd.RunE = func(cmd *cobra.Command, args []string) error {
		var input SkillsInstallInput
		if err := command.ParseCommand(cmd, args, &input); err != nil {
			return err
		}

		// Parse scope if provided
		var scope skills.Scope
		if input.Scope != "" {
			var err error
			scope, err = skills.ParseScope(input.Scope)
			if err != nil {
				return err
			}
		}

		// Non-interactive path: use command.NonInteractive
		if nonInteractive, err := command.NonInteractive(cmd, func() (*skills.InstallResult, error) {
			return skills.Install(skills.InstallInput{
				ToolFilter:  input.Tool,
				SkillFilter: input.Skills,
				DryRun:      input.DryRun,
				Scope:       scope,
			})
		}, func(r *skills.InstallResult) string {
			return formatInstallResult(r, scope)
		}); err != nil {
			return err
		} else if nonInteractive {
			return nil
		}

		// Interactive path: launch TUI with pre-populated input
		interactiveSkillsInstall(cmd, input, scope)
		return nil
	}
}

// interactiveSkillsInstall launches the TUI, skipping steps based on provided flags.
func interactiveSkillsInstall(cmd *cobra.Command, input SkillsInstallInput, scope skills.Scope) {
	ctx := cmd.Context()
	stack := tui.GetStackFromContext(ctx)

	// Pass input to the view so it can skip steps if flags are provided
	stack.Push(tui.ModelWithCmd{
		Model: views.NewSkillsInstallView(views.SkillsInstallViewInput{
			ToolFilter:  input.Tool,
			SkillFilter: input.Skills,
			Scope:       scope,
		}),
		Breadcrumb: "Install Skills",
	})
}

// formatInstallResult describes an install for text output. With one tool it
// names the skills directory: relative to the current directory for project
// scope, and with ~ for the home directory otherwise.
func formatInstallResult(r *skills.InstallResult, scope skills.Scope) string {
	action := "Installed"
	if r.DryRun {
		action = "Would install"
	}
	if len(r.Tools) != 1 {
		return text.FormatStringF("%s %d skill(s) to %d tool(s)", action, len(r.Skills), len(r.Tools))
	}

	dir := r.Tools[0].SkillsDir
	if scope == skills.ScopeProject {
		if wd, err := os.Getwd(); err == nil {
			// The repository root comes from git with symlinks resolved.
			if resolved, err := filepath.EvalSymlinks(wd); err == nil {
				wd = resolved
			}
			if rel, err := filepath.Rel(wd, dir); err == nil {
				dir = rel
			}
		}
	} else {
		dir = skills.ShortenPath(dir)
	}
	return text.FormatStringF("%s %d skill(s) to %s", action, len(r.Skills), dir)
}
