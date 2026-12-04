package flowrun

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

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
	Flow string
	Err  error
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("flow %q not found (%v)", e.Flow, e.Err)
}

func (e *NotFoundError) Unwrap() error { return e.Err }

func (r *Repo) ListFlows(ctx context.Context, params *client.ListFlowsParams) (client.Cursor, []*workflows.Flow, error) {
	resp, err := r.client.ListFlowsWithResponse(ctx, params)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list flows: %w", err)
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return "", nil, err
	}

	if resp.JSON200 == nil || len(*resp.JSON200) == 0 {
		return "", nil, nil
	}

	result := make([]*workflows.Flow, 0, len(*resp.JSON200))
	for _, f := range *resp.JSON200 {
		flow := f.Flow
		result = append(result, &flow)
	}
	return cursorFromPageLength(params.Limit, (*resp.JSON200)[len(*resp.JSON200)-1].Cursor, len(result)), result, nil
}

func (r *Repo) ListFlowsForManifest(ctx context.Context, params *client.ListFlowsParams) (client.Cursor, []*workflows.Flow, error) {
	var request client.ListFlowsParams
	if params != nil {
		request = *params
	}
	if request.Limit == nil {
		request.Limit = new(100)
	}
	resp, err := r.client.ListFlowsWithResponse(ctx, &request)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list flows: %w", err)
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return "", nil, err
	}
	if resp.JSON200 == nil || *resp.JSON200 == nil {
		return "", nil, fmt.Errorf("unexpected flow list response: %s", resp.Status())
	}

	page := *resp.JSON200
	result := make([]*workflows.Flow, 0, len(page))
	for _, item := range page {
		flow := item.Flow
		result = append(result, &flow)
	}
	if len(page) == 0 {
		return "", result, nil
	}

	cursor := page[len(page)-1].Cursor
	if len(page) >= *request.Limit && cursor == "" {
		return "", nil, fmt.Errorf("flow list response omitted the continuation cursor for a full page")
	}
	return cursorFromPageLength(request.Limit, cursor, len(result)), result, nil
}

func (r *Repo) GetFlow(ctx context.Context, flowID string) (*workflows.Flow, error) {
	resp, err := r.client.GetFlowWithResponse(ctx, flowID)
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}

	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON200, nil
}

func (r *Repo) ListFlowRuns(ctx context.Context, params *client.ListFlowRunsParams) (client.Cursor, []*workflows.FlowRun, error) {
	resp, err := r.client.ListFlowRunsWithResponse(ctx, params)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list flow runs: %w", err)
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return "", nil, err
	}

	if resp.JSON200 == nil || len(*resp.JSON200) == 0 {
		return "", nil, nil
	}

	result := make([]*workflows.FlowRun, 0, len(*resp.JSON200))
	for _, fr := range *resp.JSON200 {
		run := fr.FlowRun
		result = append(result, &run)
	}
	return cursorFromPageLength(params.Limit, (*resp.JSON200)[len(*resp.JSON200)-1].Cursor, len(result)), result, nil
}

func (r *Repo) StartFlowRun(ctx context.Context, body workflows.StartFlowRun) (*workflows.FlowRun, error) {
	resp, err := r.client.StartFlowRunWithResponse(ctx, body)
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		if resp.StatusCode() == http.StatusNotFound {
			return nil, &NotFoundError{Flow: body.Flow, Err: err}
		}
		return nil, err
	}

	if resp.JSON202 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON202, nil
}

func (r *Repo) GetFlowRun(ctx context.Context, flowRunID string) (*workflows.FlowRunDetails, error) {
	resp, err := r.client.GetFlowRunWithResponse(ctx, flowRunID)
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}

	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}

	return resp.JSON200, nil
}

func (r *Repo) CancelFlowRun(ctx context.Context, flowRunID string) error {
	resp, err := r.client.CancelFlowRunWithResponse(ctx, flowRunID)
	if err != nil {
		return err
	}
	return client.ErrorFromResponse(resp)
}

func (r *Repo) ListFlowRunSteps(ctx context.Context, flowRunID string, params *client.ListFlowRunStepsParams) (client.Cursor, []*workflows.FlowRunStep, error) {
	resp, err := r.client.ListFlowRunStepsWithResponse(ctx, flowRunID, params)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list flow run steps: %w", err)
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return "", nil, err
	}

	if resp.JSON200 == nil {
		return "", nil, nil
	}

	page := resp.JSON200
	result := make([]*workflows.FlowRunStep, 0, len(page.Steps))
	for i := range page.Steps {
		result = append(result, &page.Steps[i])
	}
	return cursorFromPage(page), result, nil
}

// cursorFromPageLength returns the server's cursor only when the page is full,
// matching the --limit the caller asked for. An empty cursor signals the final
// page so callers do not treat a short page as "more coming". It applies to
// endpoints that paginate with a per-item cursor and no explicit "more" flag.
func cursorFromPageLength(limit *int, cursor client.Cursor, pageLen int) client.Cursor {
	if limit != nil && pageLen < *limit {
		return ""
	}
	return cursor
}

// cursorFromPage returns the cursor for endpoints that return
// a cursor at the top level of the response.
func cursorFromPage(page *workflows.FlowRunStepsPage) client.Cursor {
	if page == nil || !page.HasMore || page.Cursor == nil {
		return ""
	}
	return client.Cursor(*page.Cursor)
}

func (r *Repo) GetFlowRunStep(ctx context.Context, flowRunID string, stepSeq int) (*workflows.FlowRunStepDetails, error) {
	resp, err := r.client.GetFlowRunStepWithResponse(ctx, flowRunID, stepSeq, &client.GetFlowRunStepParams{})
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}

	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON200, nil
}

func (r *Repo) GetFlowRunStepWithAttempts(ctx context.Context, flowRunID string, seq int, key string) (*workflows.FlowRunStepDetails, error) {
	include := true
	resp, err := r.client.GetFlowRunStepWithResponse(ctx, flowRunID, seq, &client.GetFlowRunStepParams{StepKey: &key, IncludeAttempts: &include})
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON200, nil
}

func (r *Repo) GetFlowRunStepAttempt(ctx context.Context, flowRunID string, seq int, key string, attempt int64) (*workflows.FlowRunStepAttemptDetails, error) {
	resp, err := r.client.GetFlowRunStepAttemptWithResponse(ctx, flowRunID, seq, attempt, &client.GetFlowRunStepAttemptParams{StepKey: &key})
	if err != nil {
		return nil, err
	}
	if err := client.ErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON200, nil
}

// DeliverFlowRunSignal sends a signal on a channel of an active flow run. A nil
// payload delivers a signal with no value.
func (r *Repo) DeliverFlowRunSignal(ctx context.Context, flowRunID, channel string, payload *json.RawMessage) (*workflows.FlowRunSignal, error) {
	resp, err := r.client.DeliverFlowRunSignalWithResponse(ctx, flowRunID, channel, workflows.DeliverFlowRunSignal{Payload: payload})
	if err != nil {
		return nil, err
	}

	if err := client.ErrorFromResponse(resp); err != nil {
		switch resp.StatusCode() {
		case http.StatusNotFound:
			return nil, fmt.Errorf("flow run %s not found: %w", flowRunID, err)
		case http.StatusConflict:
			return nil, fmt.Errorf("flow run %s already finished: %w", flowRunID, err)
		}
		return nil, err
	}

	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected response: %s", resp.Status())
	}
	return resp.JSON201, nil
}
