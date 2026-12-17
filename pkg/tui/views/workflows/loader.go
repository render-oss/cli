package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/render-oss/cli/pkg/client"
	wfclient "github.com/render-oss/cli/pkg/client/workflows"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/flowrun"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/tasks"
	"github.com/render-oss/cli/pkg/version"
	"github.com/render-oss/cli/pkg/workflow"
	"github.com/render-oss/cli/pkg/workflowversion"
)

// taskRepo defines the task operations the loader needs (unexported; used for testability).
type taskRepo interface {
	RunTask(ctx context.Context, taskID string, input *workflows.TaskData) (*workflows.TaskRun, error)
	GetTask(ctx context.Context, id string) (*workflows.Task, error)
	ListTasks(ctx context.Context, params *client.ListTasksParams) (client.Cursor, []*workflows.Task, error)
	ListTaskRuns(ctx context.Context, params *client.ListTaskRunsParams) (client.Cursor, []*workflows.TaskRun, error)
	GetTaskRunDetails(ctx context.Context, taskRunID string) (*workflows.TaskRunDetails, error)
	CancelTaskRun(ctx context.Context, taskRunID string) error
}

// versionRepo defines the version operations the loader needs (unexported; used for testability).
type versionRepo interface {
	ListVersions(ctx context.Context, workflowID string, params *client.ListWorkflowVersionsParams) (client.Cursor, []*wfclient.WorkflowVersion, error)
	GetVersion(ctx context.Context, workflowVersionID string) (*wfclient.WorkflowVersion, error)
	TriggerRelease(ctx context.Context, workflowID string, input version.TriggerReleaseInput) (*wfclient.WorkflowVersion, error)
}

type flowRepo interface {
	ListFlowsForManifest(ctx context.Context, params *client.ListFlowsParams) (client.Cursor, []*workflows.Flow, error)
}

// workflowRepo defines the workflow operations the loader needs (unexported; used for testability).
type workflowRepoIface interface {
	GetWorkflow(ctx context.Context, id string) (*wfclient.Workflow, error)
	ListAllWorkflows(ctx context.Context, params *client.ListWorkflowsParams) ([]*wfclient.Workflow, error)
}

const defaultVersionPollInterval = 5 * time.Second

var fullGitSHA = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)

type WorkflowLoader struct {
	taskRepo            taskRepo
	workflowService     *workflow.Service
	workflowVersionRepo versionRepo
	flowRepo            flowRepo
	workflowRepo        workflowRepoIface

	versionPollInterval *time.Duration
	waitTimeout         *time.Duration
}

func NewWorkflowLoader(taskRepo *tasks.Repo, flowRepo *flowrun.Repo, workflowService *workflow.Service, workflowVersionRepo *version.Repo, workflowRepo *workflow.Repo) *WorkflowLoader {
	return &WorkflowLoader{
		taskRepo:            taskRepo,
		flowRepo:            flowRepo,
		workflowService:     workflowService,
		workflowVersionRepo: workflowVersionRepo,
		workflowRepo:        workflowRepo,
	}
}

func (t *WorkflowLoader) CreateTaskRun(ctx context.Context, input TaskRunInput) (*workflows.TaskRun, error) {
	inputData, err := unmarshalInputData(input.Input)
	if err != nil {
		return nil, err
	}
	run, err := t.taskRepo.RunTask(ctx, input.TaskSlug, inputData)
	var notFound *tasks.NotFoundError
	if errors.As(err, &notFound) {
		return nil, fmt.Errorf("%w. Identify your task with `workflow-slug/task-name`. Run `render workflows tasks list <workflowVersionID>` to see your tasks", err)
	}
	return run, err
}

func unmarshalInputData(input string) (*workflows.TaskData, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("Task input is required.")
	}

	inputRaw := []byte(input)

	// Validate that the input is valid JSON
	if !json.Valid(inputRaw) {
		return nil, fmt.Errorf("The task input has invalid JSON.")
	}

	var taskData workflows.TaskData

	// Try to parse as array (TaskData0 contains positional arguments)
	var arrayInput workflows.TaskData0
	if err := json.Unmarshal(inputRaw, &arrayInput); err == nil {
		if err := taskData.FromTaskData0(arrayInput); err != nil {
			return nil, fmt.Errorf("failed to convert input to TaskData: %w", err)
		}
		return &taskData, nil
	}

	// Try to parse as object (TaskData1 contains named parameters)
	var objectInput workflows.TaskData1
	if err := json.Unmarshal(inputRaw, &objectInput); err == nil {
		if err := taskData.FromTaskData1(objectInput); err != nil {
			return nil, fmt.Errorf("failed to convert input to TaskData: %w", err)
		}
		return &taskData, nil
	}

	return nil, fmt.Errorf("Task input must be a JSON array or object.")
}

func (w *WorkflowLoader) LoadVersionList(ctx context.Context, input VersionListInput, cur client.Cursor) (client.Cursor, []*wfclient.WorkflowVersion, error) {
	pageSize := 20
	params := &client.ListWorkflowVersionsParams{
		Limit:      &pageSize,
		WorkflowID: pointers.From([]string{input.WorkflowID}),
	}
	if cur != "" {
		params.Cursor = &cur
	}

	return w.workflowVersionRepo.ListVersions(ctx, input.WorkflowID, params)
}

func (w *WorkflowLoader) ReleaseVersion(ctx context.Context, input VersionReleaseInput) (*wfclient.WorkflowVersion, error) {
	if input.CommitID != nil && *input.CommitID == "" {
		input.CommitID = nil
	}

	wfv, err := w.workflowVersionRepo.TriggerRelease(ctx, input.WorkflowID, version.TriggerReleaseInput{
		CommitId: input.CommitID,
	})
	if err != nil {
		return nil, err
	}
	if wfv.WorkflowId != input.WorkflowID {
		return nil, fmt.Errorf("created version %s belongs to workflow %s, not %s", wfv.Id, wfv.WorkflowId, input.WorkflowID)
	}
	if err := validateVersionSource(wfv, input.CommitID); err != nil {
		return nil, err
	}

	return wfv, nil
}

func (w *WorkflowLoader) WaitForVersion(ctx context.Context, workflowID, workflowVersionID string) (*wfclient.WorkflowVersion, error) {
	timeout := versionTimeout
	if w.waitTimeout != nil {
		timeout = *w.waitTimeout
	}
	timeoutTimer := time.NewTimer(timeout)
	defer timeoutTimer.Stop()
	pollInterval := defaultVersionPollInterval
	if w.versionPollInterval != nil {
		pollInterval = *w.versionPollInterval
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	// Check immediately before waiting for the first tick
	v, err := w.workflowVersionRepo.GetVersion(ctx, workflowVersionID)
	if err != nil {
		return nil, err
	}
	if err := validateVersionIdentity(v, workflowID, workflowVersionID); err != nil {
		return nil, err
	}
	if workflowversion.IsComplete(v.Status) {
		return v, nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeoutTimer.C:
			return nil, fmt.Errorf("timed out waiting for release to finish")
		case <-ticker.C:
			v, err := w.workflowVersionRepo.GetVersion(ctx, workflowVersionID)
			if err != nil {
				return nil, err
			}
			if err := validateVersionIdentity(v, workflowID, workflowVersionID); err != nil {
				return nil, err
			}

			if workflowversion.IsComplete(v.Status) {
				return v, nil
			}
		}
	}
}

func (w *WorkflowLoader) LoadVersionManifest(ctx context.Context, workflowID, workflowVersionID string, requestedCommit *string) (*VersionManifest, error) {
	wfv, err := w.WaitForVersion(ctx, workflowID, workflowVersionID)
	if err != nil {
		return nil, err
	}
	if !workflowversion.IsSuccessful(wfv.Status) {
		return nil, fmt.Errorf("release %s failed with status %s", wfv.Id, wfv.Status)
	}
	if wfv.CommitId != nil && !fullGitSHA.MatchString(*wfv.CommitId) {
		return nil, fmt.Errorf("release %s did not return a full Git commit ID", wfv.Id)
	}
	if err := validateVersionSource(wfv, requestedCommit); err != nil {
		return nil, err
	}

	flows := make([]*workflows.Flow, 0)
	limit := 100
	var cursor client.Cursor
	seenCursors := make(map[client.Cursor]struct{})
	for {
		params := &client.ListFlowsParams{
			Limit:             &limit,
			WorkflowVersionId: pointers.From([]string{workflowVersionID}),
		}
		if cursor != "" {
			params.Cursor = &cursor
		}
		next, page, err := w.flowRepo.ListFlowsForManifest(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, flow := range page {
			if flow.WorkflowVersionId != nil && *flow.WorkflowVersionId != workflowVersionID {
				return nil, fmt.Errorf("flow %s belongs to workflow version %s, not %s", flow.Id, *flow.WorkflowVersionId, workflowVersionID)
			}
			if flow.WorkflowId != nil && *flow.WorkflowId != workflowID {
				return nil, fmt.Errorf("flow %s belongs to workflow %s, not %s", flow.Id, *flow.WorkflowId, workflowID)
			}
		}
		flows = append(flows, page...)
		if next == "" {
			break
		}
		if _, seen := seenCursors[next]; seen {
			return nil, fmt.Errorf("flow pagination repeated cursor %s", next)
		}
		seenCursors[next] = struct{}{}
		cursor = next
	}

	return &VersionManifest{Version: wfv, Flows: flows}, nil
}

func validateVersionSource(wfv *wfclient.WorkflowVersion, requestedCommit *string) error {
	if wfv.CommitId == nil || requestedCommit == nil || !fullGitSHA.MatchString(*wfv.CommitId) || !fullGitSHA.MatchString(*requestedCommit) {
		return nil
	}
	if !strings.EqualFold(*wfv.CommitId, *requestedCommit) {
		return fmt.Errorf("release %s resolved commit %s, not requested commit %s", wfv.Id, *wfv.CommitId, *requestedCommit)
	}
	return nil
}

func validateVersionIdentity(wfv *wfclient.WorkflowVersion, workflowID, workflowVersionID string) error {
	if wfv == nil {
		return fmt.Errorf("workflow version %s returned an empty response", workflowVersionID)
	}
	if wfv.Id != workflowVersionID {
		return fmt.Errorf("requested workflow version %s but received %s", workflowVersionID, wfv.Id)
	}
	if wfv.WorkflowId != workflowID {
		return fmt.Errorf("workflow version %s belongs to workflow %s, not %s", wfv.Id, wfv.WorkflowId, workflowID)
	}
	return nil
}

func (w *WorkflowLoader) VersionReleaseConfirm(ctx context.Context, input VersionReleaseInput) func() (string, error) {
	return func() (string, error) {
		workflowRepo := w.workflowRepo
		wf, err := workflowRepo.GetWorkflow(ctx, input.WorkflowID)
		if err != nil {
			return "", fmt.Errorf("failed to get workflow: %w", err)
		}

		return fmt.Sprintf("Are you sure you want to release %s?", wf.Name), nil
	}
}

func (w *WorkflowLoader) ListWorkflows(ctx context.Context, in WorkflowInput) ([]*workflow.Model, error) {
	workflowService := w.workflowService

	listInput := &client.ListWorkflowsParams{
		Limit: pointers.From(100),
	}

	if len(in.EnvironmentIDs) > 0 {
		listInput.EnvironmentId = &in.EnvironmentIDs
	}

	return workflowService.ListWorkflows(ctx, listInput)
}

func (w *WorkflowLoader) LoadTaskList(ctx context.Context, input TaskListInput, cur client.Cursor) (client.Cursor, []*wfclient.Task, error) {
	params, ok, err := w.taskListParams(ctx, input)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", []*wfclient.Task{}, nil
	}

	return w.taskRepo.ListTasks(ctx, params)
}

// LoadTasksForCLI collects all pages for non-interactive task output. The
// compact interactive task picker continues to use LoadAllTasks, and the local
// dev server already returns every task without applying a cursor.
func (w *WorkflowLoader) LoadTasksForCLI(ctx context.Context, input TaskListInput) ([]*wfclient.Task, error) {
	params, ok, err := w.taskListParams(ctx, input)
	if err != nil || !ok {
		return nil, err
	}

	var result []*wfclient.Task
	seen := make(map[client.Cursor]struct{})
	for {
		nextCursor, page, err := w.taskRepo.ListTasks(ctx, params)
		if err != nil {
			return nil, err
		}
		result = append(result, page...)
		if input.Local || nextCursor == "" || len(page) == 0 {
			return result, nil
		}
		if _, repeated := seen[nextCursor]; repeated {
			return nil, errors.New("task listing did not advance its pagination cursor")
		}
		seen[nextCursor] = struct{}{}
		params.Cursor = &nextCursor
	}
}

// taskListParams builds the task filter for input. Unless input names a
// version or asks for all versions, it filters to each workflow's default
// version. ok is false when no workflow has a default version, so there are no
// tasks to list.
func (w *WorkflowLoader) taskListParams(ctx context.Context, input TaskListInput) (params *client.ListTasksParams, ok bool, err error) {
	params = &client.ListTasksParams{}

	switch {
	case input.WorkflowVersionID != "":
		params.WorkflowVersionId = pointers.From([]string{input.WorkflowVersionID})
	case input.Local:
		// The local dev server only runs one version.
	case input.AllVersions:
		if input.WorkflowID != "" {
			params.WorkflowId = pointers.From([]string{input.WorkflowID})
		}
	default:
		var workflowIDs []string
		if input.WorkflowID != "" {
			workflowIDs = []string{input.WorkflowID}
		}
		versionIDs, err := w.DefaultVersionIDs(ctx, workflowIDs)
		if err != nil {
			return nil, false, err
		}
		if len(versionIDs) == 0 {
			return nil, false, nil
		}
		params.WorkflowVersionId = pointers.From(versionIDs)
	}

	return params, true, nil
}

// DefaultVersionIDs returns the default version ID of each workflow, skipping
// workflows that have none. With no workflow IDs, it covers every workflow in
// the active workspace.
func (w *WorkflowLoader) DefaultVersionIDs(ctx context.Context, workflowIDs []string) ([]string, error) {
	params := &client.ListWorkflowsParams{}
	if len(workflowIDs) > 0 {
		params.WorkflowID = pointers.From(workflowIDs)
	}
	wfs, err := w.workflowRepo.ListAllWorkflows(ctx, params)
	if err != nil {
		return nil, err
	}

	versionIDs := make([]string, 0, len(wfs))
	for _, wf := range wfs {
		if wf.DefaultVersionId != nil {
			versionIDs = append(versionIDs, *wf.DefaultVersionId)
		}
	}
	return versionIDs, nil
}

func (w *WorkflowLoader) GetTask(ctx context.Context, id string) (*wfclient.Task, error) {
	return w.taskRepo.GetTask(ctx, id)
}

func (w *WorkflowLoader) LoadTaskRunList(ctx context.Context, input TaskRunListInput, cur client.Cursor) (client.Cursor, []*wfclient.TaskRun, error) {
	pageSize := 20
	params := &client.ListTaskRunsParams{Limit: &pageSize}
	if input.TaskSlug != "" {
		params.TaskSlug = pointers.From([]string{input.TaskSlug})
	}
	if cur != "" {
		params.Cursor = &cur
	}

	return w.taskRepo.ListTaskRuns(ctx, params)
}

// LoadAllTasks fetches tasks in a single request without cursor-based pagination.
// The API default page size applies (typically 100 or less). The compact table
// widget does not support progressive loading, so results are capped to one page.
func (w *WorkflowLoader) LoadAllTasks(ctx context.Context, input TaskListInput) ([]*wfclient.Task, error) {
	params, ok, err := w.taskListParams(ctx, input)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []*wfclient.Task{}, nil
	}

	_, tasks, err := w.taskRepo.ListTasks(ctx, params)
	return tasks, err
}

// LoadAllTaskRuns fetches task runs in a single request without cursor-based pagination.
// Results are capped at 100 items. The compact table widget does not support
// progressive loading, so older runs beyond this limit will not be shown.
func (w *WorkflowLoader) LoadAllTaskRuns(ctx context.Context, input TaskRunListInput) ([]*wfclient.TaskRun, error) {
	pageSize := 100
	params := &client.ListTaskRunsParams{Limit: &pageSize}
	if input.TaskSlug != "" {
		params.TaskSlug = pointers.From([]string{input.TaskSlug})
	}

	_, taskRuns, err := w.taskRepo.ListTaskRuns(ctx, params)
	return taskRuns, err
}

func (w *WorkflowLoader) LoadTaskRunDetails(ctx context.Context, input *TaskRunTargetInput) (*workflows.TaskRunDetails, error) {
	return w.taskRepo.GetTaskRunDetails(ctx, input.TaskRunID)
}

func (w *WorkflowLoader) CancelTaskRun(ctx context.Context, taskRunID string) error {
	return w.taskRepo.CancelTaskRun(ctx, taskRunID)
}
