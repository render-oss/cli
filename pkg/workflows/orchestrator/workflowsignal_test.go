//go:build !windows

package orchestrator_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
	"github.com/stretchr/testify/require"
)

// signalStep records a signal step with /step-signal.
func signalStep(t *testing.T, attempt *sdkAttempt, seq int, channel string) *taskserver.PostStepSignalResponse {
	t.Helper()
	resp, err := attempt.client.PostStepSignalWithResponse(context.Background(), taskserver.SignalRequest{
		StepKey: key(seq), SignalChannel: channel,
	})
	require.NoError(t, err)
	return resp
}

// deliver queues a signal the way the API server does.
func deliver(t *testing.T, h *workflowHarness, runID, channel, payload string) {
	t.Helper()
	_, err := h.signalStore.Deliver(runID, channel, json.RawMessage(payload))
	require.NoError(t, err)
	h.coordinator.SignalDelivered(runID, channel)
}

func TestWorkflowSignal(t *testing.T) {
	t.Run("a signal step suspends on /wait and wakes when its channel is signaled", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		first := h.next(t, run.ID)

		require.Equal(t, http.StatusOK, signalStep(t, first, 0, "review").StatusCode())
		select {
		case <-first.killed:
			t.Fatal("/step-signal only records the step")
		case <-time.After(50 * time.Millisecond):
		}

		resp := wait(t, first, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireResolved(t, resp, false)
		requireKilled(t, first)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)

		// A signal on another channel leaves the run paused.
		deliver(t, h, run.ID, "other", `1`)
		h.requireNoAttempt(t, run.ID)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)

		deliver(t, h, run.ID, "review", `{"approved": true}`)
		second := h.next(t, run.ID)
		input := getInput(t, second)
		require.Equal(t, 1, *input.Attempt)
		recorded := (*input.History.Steps)[0]
		require.Equal(t, store.StepTypeSignal, recorded.Type)
		require.Equal(t, "review", *recorded.SignalChannel)
		require.Nil(t, recorded.CompletedAt, "as on the platform, the woken attempt finishes the step")
		require.Equal(t, 0, h.store.GetTaskRun(run.ID).Recoveries, "wakes aren't recoveries")

		// The replay waits on the recorded step without registering it again,
		// and gets the payload encoded like a task result.
		resp = wait(t, second, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true)
		require.JSONEq(t, `[{"approved":true}]`, string(*resp.JSON200.Results[0].Result.Output))
		step, _ := h.store.GetStep(run.ID, 0)
		require.NotNil(t, step.CompletedAt)
		require.Equal(t, 1, step.WorkflowAttempt)
		require.Len(t, h.signalStore.Pending(run.ID, "review"), 1, "signals outlive the step they completed")
		require.Len(t, h.signalStore.Pending(run.ID, "other"), 1)
	})

	t.Run("a signal sent before the step is recorded completes it at once", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		deliver(t, h, run.ID, "review", `"early"`)
		require.Equal(t, http.StatusOK, signalStep(t, attempt, 0, "review").StatusCode())
		resp := wait(t, attempt, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true)
		require.JSONEq(t, `["early"]`, string(*resp.JSON200.Results[0].Result.Output))
		h.requireStatus(t, run.ID, store.TaskRunStatusRunning)
	})

	t.Run("a signal without a payload resolves to null", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		deliver(t, h, run.ID, "wake", ``)
		signalStep(t, attempt, 0, "wake")
		resp := wait(t, attempt, 0)
		requireResolved(t, resp, true)
		require.Equal(t, `[null]`, string(*resp.JSON200.Results[0].Result.Output))
	})

	t.Run("every step on a channel completes with its first signal", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		deliver(t, h, run.ID, "ch", `"first"`)
		deliver(t, h, run.ID, "ch", `"second"`)
		signalStep(t, attempt, 0, "ch")
		signalStep(t, attempt, 1, "ch")

		resp := wait(t, attempt, 0, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true, true)
		require.JSONEq(t, `["first"]`, string(*resp.JSON200.Results[0].Result.Output))
		require.JSONEq(t, `["first"]`, string(*resp.JSON200.Results[1].Result.Output))
		require.Len(t, h.signalStore.Pending(run.ID, "ch"), 2, "both signals are kept")
	})
}
