package tasks

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/render-oss/cli/pkg/client"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
)

func NewRepo(c *client.ClientWithResponses) *Repo {
	return &Repo{client: c}
}

type Repo struct {
	client *client.ClientWithResponses
}

type NotFoundError struct {
	Task string
	Err  error
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("task %q not found (%v)", e.Task, e.Err)
}

func (e *NotFoundError) Unwrap() error { return e.Err }

func (r *Repo) RunTask(ctx context.Context, taskSlug string, input *workflows.TaskData) (*workflows.TaskRunDetails, error) {
	resp, err := r.client.CreateTaskWithResponse(ctx, client.CreateTaskJSONRequestBody{
		Task:  taskSlug,
		Input: *input,
	})

	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		if resp.StatusCode() == http.StatusNotFound && strings.Contains(taskSlug, "/") {
			return nil, &NotFoundError{Task: taskSlug, Err: err}
		}
		return nil, err
	}

	return resp.JSON202, nil
}

func (r *Repo) GetTask(ctx context.Context, taskID string) (*workflows.Task, error) {
	resp, err := r.client.GetTaskWithResponse(ctx, taskID)
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}

	return resp.JSON200, nil
}

func (r *Repo) ListTasks(ctx context.Context, params *client.ListTasksParams) (client.Cursor, []*workflows.Task, error) {
	resp, err := r.client.ListTasksWithResponse(ctx, params)
	if err != nil {
		return "", nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return "", nil, err
	}

	if resp.JSON200 == nil || len(*resp.JSON200) == 0 {
		return "", nil, nil
	}

	result := make([]*workflows.Task, 0, len(*resp.JSON200))
	for _, task := range *resp.JSON200 {
		result = append(result, &task.Task)
	}

	var cursor client.Cursor
	if len(*resp.JSON200) > 0 {
		cursor = (*resp.JSON200)[len(*resp.JSON200)-1].Cursor
	}

	return cursor, result, nil
}

func (r *Repo) ListTaskRuns(ctx context.Context, params *client.ListTaskRunsParams) (client.Cursor, []*workflows.TaskRun, error) {
	resp, err := r.client.ListTaskRunsWithResponse(ctx, params)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list task runs: %w", err)
	}

	if resp.JSON200 == nil {
		return "", nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}

	respOK := *resp.JSON200
	taskRuns := make([]*workflows.TaskRun, len(respOK))
	for i, tr := range respOK {
		taskRuns[i] = &tr.TaskRun
	}

	if len(taskRuns) < *params.Limit {
		return "", taskRuns, nil
	}

	return respOK[len(respOK)-1].Cursor, taskRuns, nil
}

func (r *Repo) CancelTaskRun(ctx context.Context, taskRunID string) error {
	resp, err := r.client.CancelTaskRunWithResponse(ctx, taskRunID)
	if err != nil {
		return err
	}

	return client.ErrorFromResponse(resp)
}

func (r *Repo) GetTaskRunDetails(ctx context.Context, taskRunID string) (*workflows.TaskRunDetails, error) {
	resp, err := r.client.GetTaskRunWithResponse(ctx, taskRunID)
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	return resp.JSON200, nil
}
