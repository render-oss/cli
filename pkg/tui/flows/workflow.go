package flows

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	workflows "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dashboard"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/resource"
	"github.com/render-oss/cli/pkg/taskrun"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
	workflowviews "github.com/render-oss/cli/pkg/tui/views/workflows"
)

type WorkflowDeps interface {
	Stack() *tui.StackModel
	WorkflowLoader() *workflowviews.WorkflowLoader
	ResourceService() *resource.Service
	ListRuns() *cobra.Command
	StartTask() *cobra.Command
	ListTask() *cobra.Command
	ListVersions() *cobra.Command
	ReleaseVersion() *cobra.Command
	ListWorkflow() *cobra.Command
	RunDetailsCmd() *cobra.Command
	LogFlowDeps
}

type Workflow struct {
	deps     WorkflowDeps
	logsFlow *LogFlow
	local    bool
}

func NewWorkflow(deps WorkflowDeps, logsFlow *LogFlow, local bool) *Workflow {
	return &Workflow{deps: deps, logsFlow: logsFlow, local: local}
}

func (f *Workflow) TaskRunFlow(ctx context.Context, input *workflowviews.TaskRunInput) tea.Cmd {
	if input.TaskSlug == "" {
		return f.unspecifiedTask(ctx, func(t *workflows.Task) tea.Cmd {
			input.TaskSlug = t.Id
			return f.taskRun(ctx, input)
		})
	}

	return f.taskRun(ctx, input)
}

func (f *Workflow) TaskListFlow(ctx context.Context, input *workflowviews.TaskListInput) tea.Cmd {
	if input.WorkflowVersionID == "" && input.WorkflowID == "" {
		return f.pickWorkflowTask(ctx, input.AllVersions, func(t *workflows.Task) tea.Cmd {
			return f.taskListPalette(ctx, t)
		})
	}

	return f.taskList(ctx, input, func(t *workflows.Task) tea.Cmd {
		return f.taskListPalette(ctx, t)
	})
}

func (f *Workflow) RunListFlow(ctx context.Context, input *workflowviews.TaskRunListInput) tea.Cmd {
	if input.TaskSlug == "" {
		return f.unspecifiedTask(ctx, func(t *workflows.Task) tea.Cmd {
			input.TaskSlug = t.Id
			return f.runList(ctx, input, func(tr *workflows.TaskRun) tea.Cmd {
				return f.runListPalette(ctx, tr)
			})
		})
	}

	return f.runList(ctx, input, func(tr *workflows.TaskRun) tea.Cmd {
		return f.runListPalette(ctx, tr)
	})
}

func (f *Workflow) taskRun(ctx context.Context, input *workflowviews.TaskRunInput) tea.Cmd {
	return command.AddToStack(
		f.deps.Stack(),
		f.deps.StartTask(),
		"Run",
		input,
		workflowviews.NewRunView(ctx, f.deps.WorkflowLoader().CreateTaskRun, input, f.deps.StartTask(), func(j *workflows.TaskRunDetails) tea.Cmd {
			workflowID, err := f.getWorkflowID(ctx, j.TaskId)
			if err != nil {
				return command.AddErrToStack(ctx, f.deps.StartTask(), err)
			}
			return f.logsFlow.LogsFlow(ctx, views.StartedRunLogInput(workflowID, j.Id))
		}),
	)
}

func (f *Workflow) getWorkflowID(ctx context.Context, taskId string) (string, error) {
	if f.local {
		return "wfl-local", nil
	}

	task, err := f.deps.WorkflowLoader().GetTask(ctx, taskId)
	if err != nil {
		return "", err
	}
	return *task.WorkflowId, nil
}

func (f *Workflow) taskList(ctx context.Context, input *workflowviews.TaskListInput, action func(t *workflows.Task) tea.Cmd) tea.Cmd {
	return command.AddToStack(
		f.deps.Stack(),
		f.deps.ListTask(),
		"Tasks",
		input,
		workflowviews.NewTaskListView(ctx, f.deps.WorkflowLoader(), *input, action),
	)
}

func (f *Workflow) workflowList(ctx context.Context, input *workflowviews.WorkflowInput, action func(ctx context.Context, r resource.Resource) tea.Cmd) tea.Cmd {
	return command.AddToStack(
		f.deps.Stack(),
		f.deps.ListWorkflow(),
		"Workflows",
		input,
		workflowviews.NewWorkflowList(ctx, f.deps.WorkflowLoader(), *input, action),
	)
}

func (f *Workflow) VersionListFlow(ctx context.Context, input *workflowviews.VersionListInput) tea.Cmd {
	if input.WorkflowID == "" {
		return f.workflowList(ctx, &workflowviews.WorkflowInput{}, func(ctx context.Context, r resource.Resource) tea.Cmd {
			input.WorkflowID = r.ID()
			return f.versionList(ctx, input, func(v *workflows.WorkflowVersion) tea.Cmd {
				return f.versionListPalette(ctx, v)
			})
		})
	}

	return f.versionList(ctx, input, func(v *workflows.WorkflowVersion) tea.Cmd {
		return f.versionListPalette(ctx, v)
	})
}

func (f *Workflow) VersionRelease(ctx context.Context, input *workflowviews.VersionReleaseInput) tea.Cmd {
	if input.WorkflowID == "" {
		return f.workflowList(ctx, &workflowviews.WorkflowInput{}, func(ctx context.Context, r resource.Resource) tea.Cmd {
			input.WorkflowID = r.ID()
			return f.versionRelease(ctx, input)
		})
	}

	return f.versionRelease(ctx, input)
}

func (f *Workflow) versionRelease(ctx context.Context, input *workflowviews.VersionReleaseInput) tea.Cmd {
	return command.AddToStack(
		f.deps.Stack(),
		f.deps.ReleaseVersion(),
		"Release",
		input,
		workflowviews.NewVersionReleaseView(ctx, f.deps.WorkflowLoader(), input, func(v *workflows.WorkflowVersion) tea.Cmd {
			return f.logsFlow.LogsFlow(ctx, views.LogInput{
				ResourceIDs: []string{v.WorkflowId},
				Type:        []string{"build"},
				StartTime:   &command.TimeOrRelative{T: pointers.From(time.Now())},
				Tail:        true,
			})
		}),
	)
}

func (f *Workflow) unspecifiedTask(ctx context.Context, action func(t *workflows.Task) tea.Cmd) tea.Cmd {
	return f.pickWorkflowTask(ctx, false, action)
}

// pickWorkflowTask prompts for a workflow, then lists its tasks. allVersions
// lists tasks from every version instead of only the default version.
func (f *Workflow) pickWorkflowTask(ctx context.Context, allVersions bool, action func(t *workflows.Task) tea.Cmd) tea.Cmd {
	if f.local {
		return f.taskList(ctx, &workflowviews.TaskListInput{Local: true}, action)
	}

	return f.workflowList(ctx, &workflowviews.WorkflowInput{}, func(ctx context.Context, r resource.Resource) tea.Cmd {
		return f.taskList(ctx, &workflowviews.TaskListInput{WorkflowID: r.ID(), AllVersions: allVersions}, action)
	})
}

func (f *Workflow) versionList(ctx context.Context, input *workflowviews.VersionListInput, action func(v *workflows.WorkflowVersion) tea.Cmd) tea.Cmd {
	return command.AddToStack(
		f.deps.Stack(),
		f.deps.ListVersions(),
		"Versions",
		input,
		workflowviews.NewVersionListView(ctx, f.deps.WorkflowLoader(), *input, action),
	)
}

// FlowListAction opens the flows of the given workflow. The flow screens live
// in cmd, so the caller supplies them.
type FlowListAction func(ctx context.Context, workflowID string) tea.Cmd

func (f *Workflow) workflowListPalette(ctx context.Context, r resource.Resource, flowList FlowListAction) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.ListWorkflow(), resource.BreadcrumbForResource(r), &views.PaletteCommand{},
		views.NewPaletteView(ctx, []views.PaletteCommand{
			{
				Name:        "tasks",
				Description: "View tasks for this workflow",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.taskList(ctx, &workflowviews.TaskListInput{WorkflowID: r.ID()}, func(t *workflows.Task) tea.Cmd {
						return f.taskListPalette(ctx, t)
					})
				},
			},
			{
				Name:        "flows",
				Description: "View flows for this workflow",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return flowList(ctx, r.ID())
				},
			},
			{
				Name:        "versions",
				Description: "List versions for this workflow",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.VersionListFlow(ctx, &workflowviews.VersionListInput{WorkflowID: r.ID()})
				},
			},
			{
				Name:        "release",
				Description: "Release a new version",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.versionRelease(ctx, &workflowviews.VersionReleaseInput{WorkflowID: r.ID()})
				},
			},
			{
				Name:        "logs",
				Description: "Tail workflow logs",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.logsFlow.LogsFlow(ctx, views.LogInput{
						ResourceIDs: []string{r.ID()},
						Tail:        true,
					})
				},
			},
			{
				Name:        "dashboard",
				Description: "Open Render Dashboard to the workflow's page",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					err := dashboard.OpenResource(r.ID(), r.Type())
					return command.AddErrToStack(ctx, f.deps.ListWorkflow(), err)
				},
			},
		}),
	)
}

func (f *Workflow) WorkflowListPaletteFlow(ctx context.Context, input *workflowviews.WorkflowInput, flowList FlowListAction) tea.Cmd {
	return f.workflowList(ctx, input, func(ctx context.Context, r resource.Resource) tea.Cmd {
		return f.workflowListPalette(ctx, r, flowList)
	})
}

func (f *Workflow) versionListPalette(ctx context.Context, v *workflows.WorkflowVersion) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.ListVersions(), v.Name, &views.PaletteCommand{},
		views.NewPaletteView(ctx, []views.PaletteCommand{
			{
				Name:        "tasks",
				Description: "View all tasks for this version",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.taskList(ctx, &workflowviews.TaskListInput{WorkflowVersionID: v.Id}, func(t *workflows.Task) tea.Cmd {
						return f.taskListPalette(ctx, t)
					})
				},
			},
			{
				Name:        "dashboard",
				Description: "Open Render Dashboard to the service's page",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					err := dashboard.OpenVersion(v.WorkflowId, v.Id)
					return command.AddErrToStack(ctx, f.deps.ListVersions(), err)
				},
			},
			{
				Name:        "logs",
				Description: "View version logs",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.logsFlow.LogsFlow(ctx, views.LogInput{
						ResourceIDs: []string{v.WorkflowId},
						Tail:        true,
					})
				},
			},
		}),
	)
}

func (f *Workflow) taskListPalette(ctx context.Context, t *workflows.Task) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.ListTask(), t.Name, &views.PaletteCommand{},
		views.NewPaletteView(ctx, []views.PaletteCommand{
			{
				Name:        "runs",
				Description: "View all runs for this task",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.RunListFlow(ctx, &workflowviews.TaskRunListInput{TaskSlug: t.Id})
				},
			},
			{
				Name:        "run",
				Description: "Start a new task run with inputs",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.TaskRunFlow(ctx, &workflowviews.TaskRunInput{TaskSlug: t.Id})
				},
			},
		}),
	)
}

func (f *Workflow) runList(ctx context.Context, input *workflowviews.TaskRunListInput, action func(tr *workflows.TaskRun) tea.Cmd) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.ListRuns(), "Runs", input, workflowviews.NewTaskRunListView(
		ctx,
		f.deps.WorkflowLoader(),
		*input,
		action,
	))
}

func (f *Workflow) runListPalette(ctx context.Context, taskRun *workflows.TaskRun) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.ListRuns(), taskRun.Id, &views.PaletteCommand{},
		views.NewPaletteView(ctx, []views.PaletteCommand{
			{
				Name:        "logs",
				Description: "View task run logs",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					workflowID, err := f.getWorkflowID(ctx, taskRun.TaskId)
					if err != nil {
						return command.AddErrToStack(ctx, f.deps.ListRuns(), err)
					}
					return f.logsFlow.LogsFlow(ctx, views.RunLogInput(
						workflowID, taskRun.Id, taskRun.StartedAt, taskRun.CompletedAt, taskrun.IsFinished(taskRun.Status),
					))
				},
			},
			{
				Name:        "results",
				Description: "View task run results",
				Action: func(ctx context.Context, args []string) tea.Cmd {
					return f.runDetails(ctx, &workflowviews.TaskRunTargetInput{TaskRunID: taskRun.Id})
				},
			},
		}),
	)
}

func (f *Workflow) runDetails(ctx context.Context, input *workflowviews.TaskRunTargetInput) tea.Cmd {
	return command.AddToStack(f.deps.Stack(), f.deps.RunDetailsCmd(), "Details", input, tui.NewDetailsModel[*workflows.TaskRunDetails](
		"Task Run Details",
		command.LoadCmd(ctx, f.deps.WorkflowLoader().LoadTaskRunDetails, input),
		taskrun.TaskRunDetailsFormat,
	))
}

func (f *Workflow) RunDetailsFlow(ctx context.Context, input *workflowviews.TaskRunTargetInput) tea.Cmd {
	if input.TaskRunID == "" {
		return f.unspecifiedTask(ctx, func(t *workflows.Task) tea.Cmd {
			return f.runList(ctx, &workflowviews.TaskRunListInput{TaskSlug: t.Id}, func(tr *workflows.TaskRun) tea.Cmd {
				input.TaskRunID = tr.Id
				return f.runDetails(ctx, input)
			})
		})
	}

	return f.runDetails(ctx, input)
}
