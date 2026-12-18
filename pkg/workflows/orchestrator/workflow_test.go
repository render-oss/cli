//go:build !windows

package orchestrator_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/orchestrator"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
	"github.com/stretchr/testify/require"
)

// sdkAttempt is one fake SDK process: a client on its socket, plus controls
// to crash it and to see whether the orchestrator killed it.
type sdkAttempt struct {
	client *taskserver.ClientWithResponses
	done   chan error
	killed <-chan struct{}
}

// workflowHarness runs a coordinator against the real socket server, with
// fake SDK processes that tests drive over the socket.
type workflowHarness struct {
	coordinator *orchestrator.Coordinator
	store       *store.TaskStore
	signalStore *store.SignalStore

	mu       sync.Mutex
	attempts map[string]chan *sdkAttempt
}

// harnessConfig holds the store and coordinator options a harness is built
// with.
type harnessConfig struct {
	storeOpts []store.Option
	coordOpts []orchestrator.CoordinatorOption
}

type harnessOption func(*harnessConfig)

// withClock runs the store on a clock the test advances.
func withClock(clock *fakeClock) harnessOption {
	return func(c *harnessConfig) {
		c.storeOpts = append(c.storeOpts, store.WithNow(clock.Now))
	}
}

// withSleepTimers captures sleep wakes so the test fires them.
func withSleepTimers(timers *fakeSleepTimers) harnessOption {
	return func(c *harnessConfig) {
		c.coordOpts = append(c.coordOpts, orchestrator.WithSleepTimer(timers.afterFunc))
	}
}

func newWorkflowHarness(t *testing.T, tasks []taskserver.Task, opts ...harnessOption) *workflowHarness {
	t.Helper()
	return newWorkflowHarnessWithReporter(t, tasks, &noopStatusReporter{}, opts...)
}

func newWorkflowHarnessWithReporter(t *testing.T, tasks []taskserver.Task, reporter orchestrator.StatusReporter, opts ...harnessOption) *workflowHarness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var cfg harnessConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	h := &workflowHarness{
		store:       store.NewTaskStore(cfg.storeOpts...),
		signalStore: store.NewSignalStore(),
		attempts:    make(map[string]chan *sdkAttempt),
	}
	sockets, err := orchestrator.NewSocketTracker(ctx)
	require.NoError(t, err)
	factory := taskserver.NewTaskServerFactory()

	exec := &fakeSdkExec{
		startService: func(ctx context.Context, taskRunID string, socket string, mode orchestrator.Mode) (func() error, <-chan error, error) {
			if mode == orchestrator.ModeRegister {
				return func() error { return nil }, neverExits(), nil
			}
			attempt := &sdkAttempt{
				client: socketClient(t, socket),
				done:   make(chan error, 1),
				killed: ctx.Done(),
			}
			go func() {
				<-ctx.Done()
				select {
				case attempt.done <- fmt.Errorf("signal: killed"):
				default:
				}
			}()
			h.attemptChan(taskRunID) <- attempt
			return func() error { return nil }, attempt.done, nil
		},
	}

	h.coordinator = orchestrator.NewCoordinator(ctx, h.store, h.signalStore, exec, sockets, &fakeServerFactory{
		newHandler: func(socket net.Listener, input taskserver.GetInput200JSONResponse, getResult taskserver.GetSubtaskResultFunc, startSubtask taskserver.StartSubtaskFunc) *taskserver.ServerHandler {
			handler := factory.NewHandler(socket, input, getResult, startSubtask, nil)
			if input.TaskName == "" {
				handler.Channels.PostTasks = make(chan taskserver.PostRegisterTasksRequestObject, 1)
				handler.Channels.PostTasks <- taskserver.PostRegisterTasksRequestObject{
					Body: &taskserver.Tasks{Tasks: tasks},
				}
			}
			return handler
		},
	}, reporter, append([]orchestrator.CoordinatorOption{orchestrator.WithRecoveryDelay(0)}, cfg.coordOpts...)...)

	return h
}

func socketClient(t *testing.T, socket string) *taskserver.ClientWithResponses {
	httpClient := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	client, err := taskserver.NewClientWithResponses("http://sdk", taskserver.WithHTTPClient(httpClient))
	require.NoError(t, err)
	return client
}

func (h *workflowHarness) attemptChan(taskRunID string) chan *sdkAttempt {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch, ok := h.attempts[taskRunID]
	if !ok {
		ch = make(chan *sdkAttempt, 256)
		h.attempts[taskRunID] = ch
	}
	return ch
}

// next waits for the next process started for a run.
func (h *workflowHarness) next(t *testing.T, taskRunID string) *sdkAttempt {
	t.Helper()
	select {
	case attempt := <-h.attemptChan(taskRunID):
		return attempt
	case <-time.After(5 * time.Second):
		t.Fatalf("no attempt started for %s", taskRunID)
		return nil
	}
}

// requireNoAttempt checks that no further process starts for a run.
func (h *workflowHarness) requireNoAttempt(t *testing.T, taskRunID string) {
	t.Helper()
	select {
	case <-h.attemptChan(taskRunID):
		t.Fatalf("unexpected attempt started for %s", taskRunID)
	case <-time.After(100 * time.Millisecond):
	}
}

func (h *workflowHarness) start(t *testing.T, taskName string) *store.TaskRun {
	t.Helper()
	run, err := h.coordinator.StartTask(context.Background(), taskName, []byte(`["o-1"]`), nil)
	require.NoError(t, err)
	return run
}

func (h *workflowHarness) requireStatus(t *testing.T, taskRunID string, status store.TaskRunStatus) {
	t.Helper()
	require.Eventually(t, func() bool {
		return h.store.GetTaskRun(taskRunID).Status == status
	}, 5*time.Second, 5*time.Millisecond, "run %s never reached %s", taskRunID, status)
}

func requireKilled(t *testing.T, attempt *sdkAttempt) {
	t.Helper()
	select {
	case <-attempt.killed:
	case <-time.After(5 * time.Second):
		t.Fatal("the attempt's process was not killed")
	}
}

func getInput(t *testing.T, attempt *sdkAttempt) *taskserver.InputResponse {
	t.Helper()
	// The SDK reports startup telemetry on /input; local dev ignores it.
	resp, err := attempt.client.GetInputWithResponse(context.Background(), &taskserver.GetInputParams{
		SdkStartedAt: pointers.From(fmt.Sprint(time.Now().UnixNano())),
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON200, "status %d", resp.StatusCode())
	return resp.JSON200
}

func key(seq int) taskserver.StepKey {
	return taskserver.StepKey{Seq: seq}
}

func startStep(t *testing.T, attempt *sdkAttempt, seq int, input []byte) *taskserver.PostStepInlineStartResponse {
	t.Helper()
	resp, err := attempt.client.PostStepInlineStartWithResponse(context.Background(), taskserver.StepStartRequest{
		StepKey: key(seq), TaskName: "charge", Input: &input,
	})
	require.NoError(t, err)
	return resp
}

func failAttempt(t *testing.T, attempt *sdkAttempt, seq, n int, message string) *taskserver.PostStepInlineAttemptResponse {
	t.Helper()
	resp, err := attempt.client.PostStepInlineAttemptWithResponse(context.Background(), taskserver.StepAttemptRequest{
		StepKey: key(seq), Attempt: n, Error: taskserver.StepError{Name: "Error", Message: message},
	})
	require.NoError(t, err)
	return resp
}

func postComplete(t *testing.T, attempt *sdkAttempt, req taskserver.StepCompleteRequest) *taskserver.PostStepInlineCompleteResponse {
	t.Helper()
	resp, err := attempt.client.PostStepInlineCompleteWithResponse(context.Background(), req)
	require.NoError(t, err)
	return resp
}

func jsonPayload(data []byte) *taskserver.Payload {
	return &taskserver.Payload{Serializer: 1, Data: &data}
}

// zstdFrame compresses raw as the SDK does.
func zstdFrame(t *testing.T, raw string) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest))
	require.NoError(t, err)
	return enc.EncodeAll([]byte(raw), nil)
}

func zstdPayload(t *testing.T, raw string) *taskserver.Payload {
	t.Helper()
	data := zstdFrame(t, raw)
	return &taskserver.Payload{Serializer: 2, Data: &data, Size: pointers.From(int64(len(raw)))}
}

func completeStep(t *testing.T, attempt *sdkAttempt, runID string, seq int, output []byte) *taskserver.PostStepInlineCompleteResponse {
	t.Helper()
	return postComplete(t, attempt, taskserver.StepCompleteRequest{
		SessionId: runID, Key: key(seq),
		Outcome: taskserver.StepOutcome{CompletedAt: time.Now(), Output: jsonPayload(output)},
	})
}

// failedCompletion completes seq with a final attempt that failed with message.
func failedCompletion(runID string, seq, n int, message string) taskserver.StepCompleteRequest {
	now := time.Now()
	stepErr := fmt.Sprintf(`{"name":"Error","message":%q}`, message)
	return taskserver.StepCompleteRequest{
		SessionId: runID, Key: key(seq),
		Outcome: taskserver.StepOutcome{
			CompletedAt: now,
			FinalAttempt: &taskserver.StepAttempt{
				SessionId: runID, Key: key(seq), Attempt: n,
				StartedAt: now.Add(-time.Second), EndedAt: now,
				Error: *jsonPayload([]byte(stepErr)),
			},
		},
	}
}

func callback(t *testing.T, attempt *sdkAttempt, body taskserver.CallbackRequest) {
	t.Helper()
	resp, err := attempt.client.PostCallbackWithResponse(context.Background(), body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode())
}

var workflowTasks = []taskserver.Task{
	{Name: "wf", Workflow: pointers.From(true)},
	{Name: "invoice"},
}

func TestWorkflowCrashRecoveryReplaysHistory(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")

	first := h.next(t, run.ID)
	input := getInput(t, first)
	require.True(t, *input.IsWorkflow)
	require.Equal(t, 0, *input.Attempt)
	require.Equal(t, taskserver.History{}, *input.History, "attempt 0 has no history")

	start := startStep(t, first, 0, []byte(`["a"]`))
	require.True(t, start.JSON200.Applied)
	require.Nil(t, start.JSON200.Step, "an applied start returns no step")
	complete := completeStep(t, first, run.ID, 0, []byte(`["ok"]`))
	require.True(t, complete.JSON200.Applied)
	require.Nil(t, complete.JSON200.Outcome, "an applied complete returns no outcome")
	startStep(t, first, 1, []byte(`[]`))
	require.True(t, failAttempt(t, first, 1, 0, "card declined").JSON200.Applied)
	require.False(t, failAttempt(t, first, 1, 0, "card declined").JSON200.Applied, "a repeated attempt isn't recorded twice")

	first.done <- fmt.Errorf("exit status 1")

	second := h.next(t, run.ID)
	input = getInput(t, second)
	require.Equal(t, 1, *input.Attempt)
	steps := *input.History.Steps
	require.Len(t, steps, 2)
	require.NotNil(t, steps[0].CompletedAt)
	require.Equal(t, []byte(`["ok"]`), *steps[0].Output)
	require.Equal(t, 0, steps[0].WorkflowAttempt)
	require.Nil(t, steps[1].CompletedAt)
	require.Len(t, *input.History.StepAttempts, 1)
	require.Equal(t, 1, h.store.GetTaskRun(run.ID).Recoveries)

	// A replayed start loses and gets the recorded row back.
	replayed := startStep(t, second, 0, []byte(`["a"]`))
	require.False(t, replayed.JSON200.Applied)
	require.NotNil(t, replayed.JSON200.Step.CompletedAt)

	// A replayed complete loses and gets the recorded outcome back.
	recompleted := completeStep(t, second, run.ID, 0, []byte(`["different"]`))
	require.False(t, recompleted.JSON200.Applied)
	require.Equal(t, []byte(`["ok"]`), *recompleted.JSON200.Outcome.Output)

	// workflow_attempt is the attempt that completed the step.
	require.True(t, completeStep(t, second, run.ID, 1, []byte(`["paid"]`)).JSON200.Applied)
	step, _ := h.store.GetStep(run.ID, 1)
	require.Equal(t, 1, step.WorkflowAttempt)

	callback(t, second, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["done"]`)}})
	h.requireStatus(t, run.ID, store.TaskRunStatusComplete)
}

// stepEventReporter records the step events a run reports.
type stepEventReporter struct {
	noopStatusReporter
	mu     sync.Mutex
	events []string
}

func (r *stepEventReporter) record(event string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *stepEventReporter) StepStarted(run *store.TaskRun, step taskserver.StepRecord) {
	r.record(fmt.Sprintf("%s started %d", run.ID, step.StepKey.Seq))
}

func (r *stepEventReporter) StepRetrying(run *store.TaskRun, step taskserver.StepRecord, attempt taskserver.StepAttemptRecord) {
	r.record(fmt.Sprintf("%s retrying %d attempt %d: %s", run.ID, step.StepKey.Seq, attempt.Attempt, attempt.Error.Message))
}

func (r *stepEventReporter) StepCompleted(run *store.TaskRun, step taskserver.StepRecord) {
	if step.Error != nil {
		r.record(fmt.Sprintf("%s failed %d: %s", run.ID, step.StepKey.Seq, step.Error.Message))
		return
	}
	r.record(fmt.Sprintf("%s completed %d: %s", run.ID, step.StepKey.Seq, *step.Output))
}

func (r *stepEventReporter) Events() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

// Only applied step writes are reported, so a replayed attempt doesn't log
// its steps again.
func TestWorkflowReportsSteps(t *testing.T) {
	reporter := &stepEventReporter{}
	h := newWorkflowHarnessWithReporter(t, workflowTasks, reporter)
	run := h.start(t, "wf")

	first := h.next(t, run.ID)
	getInput(t, first)
	startStep(t, first, 0, []byte(`["a"]`))
	completeStep(t, first, run.ID, 0, []byte(`["ok"]`))
	startStep(t, first, 1, []byte(`[]`))
	failAttempt(t, first, 1, 0, "timeout")
	failAttempt(t, first, 1, 0, "timeout")
	postComplete(t, first, failedCompletion(run.ID, 1, 1, "card declined"))

	first.done <- fmt.Errorf("exit status 1")
	second := h.next(t, run.ID)
	getInput(t, second)
	startStep(t, second, 0, []byte(`["a"]`))
	completeStep(t, second, run.ID, 0, []byte(`["ok"]`))

	require.Equal(t, []string{
		run.ID + " started 0",
		run.ID + ` completed 0: ["ok"]`,
		run.ID + " started 1",
		run.ID + " retrying 1 attempt 0: timeout",
		run.ID + " failed 1: card declined",
	}, reporter.Events())
}

func TestWorkflowStepInlineMissingStart(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	attempt := h.next(t, run.ID)

	complete := completeStep(t, attempt, run.ID, 0, []byte(`[1]`))
	require.NotNil(t, complete.JSON409)
	require.Equal(t, taskserver.MissingStart, complete.JSON409.Code)

	failed := failAttempt(t, attempt, 0, 0, "boom")
	require.NotNil(t, failed.JSON409)
	require.Equal(t, taskserver.MissingStart, failed.JSON409.Code)
}

func TestWorkflowStepInlineFinalAttempt(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	first := h.next(t, run.ID)

	startStep(t, first, 0, []byte(`[]`))
	require.True(t, failAttempt(t, first, 0, 0, "timeout").JSON200.Applied)
	complete := postComplete(t, first, failedCompletion(run.ID, 0, 1, "card declined"))
	require.True(t, complete.JSON200.Applied)

	step, _ := h.store.GetStep(run.ID, 0)
	require.NotNil(t, step.CompletedAt)
	require.Equal(t, "card declined", step.Error.Message)
	require.Nil(t, step.Output)
	require.False(t, failAttempt(t, first, 0, 1, "late").JSON200.Applied, "the final attempt is recorded with the outcome")

	first.done <- fmt.Errorf("exit status 1")
	second := h.next(t, run.ID)
	getInput(t, second)

	// A replayed complete gets the recorded error back.
	recompleted := completeStep(t, second, run.ID, 0, []byte(`["ok"]`))
	require.False(t, recompleted.JSON200.Applied)
	require.Equal(t, "card declined", recompleted.JSON200.Outcome.Error.Message)
}

func TestWorkflowStepInlineCompleteValidation(t *testing.T) {
	tests := []struct {
		name   string
		modify func(req *taskserver.StepCompleteRequest)
	}{
		{
			name:   "session_id of another run",
			modify: func(req *taskserver.StepCompleteRequest) { req.SessionId = "trn-other" },
		},
		{
			name:   "missing completed_at",
			modify: func(req *taskserver.StepCompleteRequest) { req.Outcome.CompletedAt = time.Time{} },
		},
		{
			name: "both output and final_attempt",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.Output = jsonPayload([]byte(`1`))
			},
		},
		{
			name: "final_attempt for another step",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt.Key = key(1)
			},
		},
		{
			name: "final_attempt ended_at differs from completed_at",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt.EndedAt = req.Outcome.CompletedAt.Add(-time.Millisecond)
			},
		},
		{
			name: "error without a name",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt.Error = *jsonPayload([]byte(`{"message":"boom"}`))
			},
		},
		{
			name: "payload with a url",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt = nil
				req.Outcome.Output = &taskserver.Payload{Serializer: 1, Url: pointers.From("s3://output")}
			},
		},
		{
			name: "unknown serializer",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt = nil
				req.Outcome.Output = &taskserver.Payload{Serializer: 3, Data: pointers.From([]byte(`1`))}
			},
		},
		{
			name: "zstd error",
			modify: func(req *taskserver.StepCompleteRequest) {
				req.Outcome.FinalAttempt.Error = *zstdPayload(t, `{"name":"Error","message":"boom"}`)
			},
		},
		{
			name: "completed before the step started",
			modify: func(req *taskserver.StepCompleteRequest) {
				past := time.Now().Add(-time.Hour)
				req.Outcome.CompletedAt = past
				req.Outcome.FinalAttempt.StartedAt = past.Add(-time.Second)
				req.Outcome.FinalAttempt.EndedAt = past
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newWorkflowHarness(t, workflowTasks)
			run := h.start(t, "wf")
			attempt := h.next(t, run.ID)
			startStep(t, attempt, 0, []byte(`[]`))

			req := failedCompletion(run.ID, 0, 0, "boom")
			tt.modify(&req)
			resp := postComplete(t, attempt, req)

			require.Equal(t, http.StatusBadRequest, resp.StatusCode())
			step, _ := h.store.GetStep(run.ID, 0)
			require.Nil(t, step.CompletedAt)
		})
	}
}

func TestWorkflowStepInlineStartRejectsUnknownSerializer(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	attempt := h.next(t, run.ID)

	resp, err := attempt.client.PostStepInlineStartWithResponse(context.Background(), taskserver.StepStartRequest{
		StepKey: key(0), TaskName: "charge", Input: pointers.From([]byte(`[]`)), InputSerializer: pointers.From(int32(3)),
	})
	require.NoError(t, err)

	require.Equal(t, http.StatusBadRequest, resp.StatusCode())
	_, ok := h.store.GetStep(run.ID, 0)
	require.False(t, ok, "a rejected start records no row")
}

// TestWorkflowZstdPayloads checks that compressed step input and output are
// stored as sent and echoed with their serializer on every replay path, so
// the SDK knows to decompress them.
func TestWorkflowZstdPayloads(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	first := h.next(t, run.ID)
	getInput(t, first)

	input := zstdFrame(t, `["card"]`)
	start, err := first.client.PostStepInlineStartWithResponse(context.Background(), taskserver.StepStartRequest{
		StepKey: key(0), TaskName: "charge", Input: &input, InputSerializer: pointers.From(int32(2)),
	})
	require.NoError(t, err)
	require.NotNil(t, start.JSON200, "status %d", start.StatusCode())
	require.True(t, start.JSON200.Applied)
	output := zstdPayload(t, `{"ok":true}`)
	complete := postComplete(t, first, taskserver.StepCompleteRequest{
		SessionId: run.ID, Key: key(0),
		Outcome: taskserver.StepOutcome{CompletedAt: time.Now(), Output: output},
	})
	require.True(t, complete.JSON200.Applied)
	// A JSON step alongside is tagged 1.
	startStep(t, first, 1, []byte(`[]`))
	completeStep(t, first, run.ID, 1, []byte(`1`))

	first.done <- fmt.Errorf("exit status 1")
	second := h.next(t, run.ID)

	steps := *getInput(t, second).History.Steps
	require.Len(t, steps, 2)
	require.Equal(t, input, *steps[0].Input)
	require.Equal(t, int32(2), *steps[0].InputSerializer)
	require.Equal(t, *output.Data, *steps[0].Output)
	require.Equal(t, int32(2), *steps[0].OutputSerializer)
	require.Equal(t, int32(1), *steps[1].InputSerializer)
	require.Equal(t, int32(1), *steps[1].OutputSerializer)

	replayed := startStep(t, second, 0, []byte(`["card"]`))
	require.False(t, replayed.JSON200.Applied)
	require.Equal(t, int32(2), *replayed.JSON200.Step.InputSerializer)
	require.Equal(t, int32(2), *replayed.JSON200.Step.OutputSerializer)

	recompleted := completeStep(t, second, run.ID, 0, []byte(`["different"]`))
	require.False(t, recompleted.JSON200.Applied)
	require.Equal(t, *output.Data, *recompleted.JSON200.Outcome.Output)
	require.Equal(t, int32(2), *recompleted.JSON200.Outcome.OutputSerializer)

	waited := wait(t, second, 0)
	requireResolved(t, waited, true)
	require.Equal(t, int32(2), *waited.JSON200.Results[0].Result.OutputSerializer)
}

// sleepStep records a sleep with /step-sleep.
func sleepStep(t *testing.T, attempt *sdkAttempt, seq int, d time.Duration) *taskserver.PostStepSleepResponse {
	t.Helper()
	resp, err := attempt.client.PostStepSleepWithResponse(context.Background(), taskserver.SleepRequest{
		StepKey: key(seq), DurationMs: d.Milliseconds(),
	})
	require.NoError(t, err)
	return resp
}

// invoke starts an invoice child for seq and returns its run ID.
func invoke(t *testing.T, attempt *sdkAttempt, seq int) string {
	t.Helper()
	resp, err := attempt.client.PostRunSubtaskWithResponse(context.Background(), taskserver.RunSubtaskRequest{
		TaskName: "invoice", Input: pointers.From([]byte(`["o-1"]`)), StepKey: pointers.From(key(seq)),
	})
	require.NoError(t, err)
	require.NotNil(t, resp.JSON200, "status %d", resp.StatusCode())
	return resp.JSON200.TaskRunId
}

// wait blocks on the given steps with /wait.
func wait(t *testing.T, attempt *sdkAttempt, seqs ...int) *taskserver.PostWaitResponse {
	t.Helper()
	targets := make([]taskserver.WaitTarget, 0, len(seqs))
	for _, seq := range seqs {
		targets = append(targets, taskserver.WaitTarget{StepKey: key(seq)})
	}
	resp, err := attempt.client.PostWaitWithResponse(context.Background(), taskserver.WaitTargetsRequest{Targets: targets})
	require.NoError(t, err)
	return resp
}

func requireResolved(t *testing.T, resp *taskserver.PostWaitResponse, resolved ...bool) {
	t.Helper()
	require.NotNil(t, resp.JSON200, "status %d", resp.StatusCode())
	require.Len(t, resp.JSON200.Results, len(resolved))
	for i, want := range resolved {
		require.Equal(t, want, resp.JSON200.Results[i].Resolved, "target %d", i)
	}
}

func TestWorkflowSleep(t *testing.T) {
	t.Run("a sleep suspends on /wait and wakes at its wake time", func(t *testing.T) {
		clock := newFakeClock(time.Now())
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withClock(clock), withSleepTimers(timers))
		run := h.start(t, "wf")
		first := h.next(t, run.ID)
		wantWakeAt := clock.Now().Add(2 * 24 * time.Hour)

		require.Equal(t, http.StatusOK, sleepStep(t, first, 0, 2*24*time.Hour).StatusCode())
		select {
		case <-first.killed:
			t.Fatal("/step-sleep only records the sleep")
		case <-time.After(50 * time.Millisecond):
		}

		resp := wait(t, first, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireResolved(t, resp, false)
		requireKilled(t, first)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)
		timer := timers.next(t)
		require.Equal(t, 2*24*time.Hour, timer.d, "the wake is scheduled for the full sleep, not fast-forwarded")
		h.requireNoAttempt(t, run.ID)

		clock.Advance(2 * 24 * time.Hour)
		timer.wake()
		second := h.next(t, run.ID)
		input := getInput(t, second)
		require.Equal(t, 1, *input.Attempt)
		sleep := (*input.History.Steps)[0]
		require.Equal(t, store.StepTypeSleep, sleep.Type)
		require.Nil(t, sleep.CompletedAt, "as on the platform, the woken attempt finishes the sleep")
		require.True(t, wantWakeAt.Equal(*sleep.WakeAt), "the recorded wake time is kept")
		require.Equal(t, []byte(`172800000`), *sleep.Input)
		require.Equal(t, 0, h.store.GetTaskRun(run.ID).Recoveries, "wakes aren't recoveries")

		// The replay records the sleep again, which keeps the wake time, and
		// its wait proceeds and finishes the step in the woken attempt.
		require.Equal(t, http.StatusOK, sleepStep(t, second, 0, 2*24*time.Hour).StatusCode())
		resp = wait(t, second, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true)
		step, ok := h.store.GetStep(run.ID, 0)
		require.True(t, ok)
		require.True(t, wantWakeAt.Equal(*step.WakeAt))
		require.NotNil(t, step.CompletedAt)
		require.False(t, step.CompletedAt.Before(*step.WakeAt), "a sleep finishes at or after its wake time")
		require.Equal(t, 1, step.WorkflowAttempt)
		h.requireNoAttempt(t, run.ID)

		// A stale timer doesn't wake the run again.
		timer.wake()
		h.requireNoAttempt(t, run.ID)
	})

	t.Run("a sleep suspends even when its wake time is close", func(t *testing.T) {
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withSleepTimers(timers))
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		sleepStep(t, attempt, 0, 5*time.Second)
		resp := wait(t, attempt, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireKilled(t, attempt)
		timers.next(t)
	})

	t.Run("a run woken before its wake time sleeps again for the rest", func(t *testing.T) {
		clock := newFakeClock(time.Now())
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withClock(clock), withSleepTimers(timers))
		run := h.start(t, "wf")
		first := h.next(t, run.ID)

		sleepStep(t, first, 0, time.Hour)
		wait(t, first, 0)
		requireKilled(t, first)
		timer := timers.next(t)

		clock.Advance(15 * time.Minute)
		timer.wake()
		second := h.next(t, run.ID)
		resp := wait(t, second, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireKilled(t, second)
		require.Equal(t, 45*time.Minute, timers.next(t).d, "the second wake is for the time left")
		step, ok := h.store.GetStep(run.ID, 0)
		require.True(t, ok)
		require.Nil(t, step.CompletedAt)
	})

	// Promise.all([ctx.sleep(…), ctx.invoke(…)]): the run wakes for whichever
	// finishes first, then suspends on the other until it finishes too.
	t.Run("a wait on a sleep and a child wakes for the child, then the sleep", func(t *testing.T) {
		clock := newFakeClock(time.Now())
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withClock(clock), withSleepTimers(timers))
		run := h.start(t, "wf")
		first := h.next(t, run.ID)

		sleepStep(t, first, 0, time.Hour)
		childID := invoke(t, first, 1)
		child := h.next(t, childID)
		resp := wait(t, first, 0, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireKilled(t, first)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)
		staleTimer := timers.next(t)

		callback(t, child, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["inv-1"]`)}})
		second := h.next(t, run.ID)
		resp = wait(t, second, 0, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, false, true)
		require.Equal(t, []byte(`["inv-1"]`), *resp.JSON200.Results[1].Result.Output)
		sleep, _ := h.store.GetStep(run.ID, 0)
		require.Nil(t, sleep.CompletedAt, "the sleep isn't done yet")

		// The SDK settles the child and waits on the sleep alone.
		clock.Advance(10 * time.Minute)
		resp = wait(t, second, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireKilled(t, second)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)
		timer := timers.next(t)
		require.Equal(t, 50*time.Minute, timer.d)

		clock.Advance(50 * time.Minute)
		timer.wake()
		third := h.next(t, run.ID)
		resp = wait(t, third, 0)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true)

		// The first wait's timer is stale.
		staleTimer.wake()
		h.requireNoAttempt(t, run.ID)
	})

	t.Run("a wait on a sleep and a child wakes for the sleep, then the child", func(t *testing.T) {
		clock := newFakeClock(time.Now())
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withClock(clock), withSleepTimers(timers))
		run := h.start(t, "wf")
		first := h.next(t, run.ID)

		sleepStep(t, first, 0, time.Hour)
		childID := invoke(t, first, 1)
		child := h.next(t, childID)
		wait(t, first, 0, 1)
		requireKilled(t, first)
		timer := timers.next(t)

		clock.Advance(time.Hour)
		timer.wake()
		second := h.next(t, run.ID)
		resp := wait(t, second, 0, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true, false)

		// The SDK settles the sleep and waits on the child alone.
		resp = wait(t, second, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
		requireKilled(t, second)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)

		callback(t, child, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["inv-1"]`)}})
		third := h.next(t, run.ID)
		resp = wait(t, third, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true)
		h.requireNoAttempt(t, run.ID)
	})

	t.Run("a child the run isn't waiting on doesn't wake it", func(t *testing.T) {
		timers := newFakeSleepTimers()
		h := newWorkflowHarness(t, workflowTasks, withSleepTimers(timers))
		run := h.start(t, "wf")
		first := h.next(t, run.ID)

		childID := invoke(t, first, 0)
		child := h.next(t, childID)
		sleepStep(t, first, 1, time.Hour)
		wait(t, first, 1)
		requireKilled(t, first)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)

		callback(t, child, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`[]`)}})
		h.requireStatus(t, childID, store.TaskRunStatusComplete)
		h.requireNoAttempt(t, run.ID)
	})

	t.Run("a sleep step recorded as another type is rejected", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		_, err := attempt.client.PostStepInlineStartWithResponse(context.Background(), taskserver.StepStartRequest{
			StepKey: key(0), TaskName: "step",
		})
		require.NoError(t, err)
		resp, err := attempt.client.PostStepSleepWithResponse(context.Background(), taskserver.SleepRequest{
			StepKey: key(0), DurationMs: (time.Minute).Milliseconds(),
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode())
	})

	for name, durationMs := range map[string]int64{
		"under 5 seconds": (5*time.Second - time.Millisecond).Milliseconds(),
		"over 30 days":    (30*24*time.Hour + time.Millisecond).Milliseconds(),
	} {
		t.Run("a sleep "+name+" is rejected", func(t *testing.T) {
			h := newWorkflowHarness(t, workflowTasks)
			run := h.start(t, "wf")
			attempt := h.next(t, run.ID)

			resp, err := attempt.client.PostStepSleepWithResponse(context.Background(), taskserver.SleepRequest{
				StepKey: key(0), DurationMs: durationMs,
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode())
			_, ok := h.store.GetStep(run.ID, 0)
			require.False(t, ok, "a rejected sleep isn't recorded")
		})
	}
}

func TestWorkflowWaitValidation(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks, withSleepTimers(newFakeSleepTimers()))
	run := h.start(t, "wf")
	attempt := h.next(t, run.ID)
	startStep(t, attempt, 0, []byte(`[]`))
	sleepStep(t, attempt, 1, time.Hour)

	for name, seqs := range map[string][]int{
		"no targets":          nil,
		"a repeated target":   {1, 1},
		"an unrecorded step":  {2},
		"an open inline step": {0},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, http.StatusBadRequest, wait(t, attempt, seqs...).StatusCode())
		})
	}

	t.Run("a completed inline step resolves", func(t *testing.T) {
		completeStep(t, attempt, run.ID, 0, []byte(`["ok"]`))
		resp := wait(t, attempt, 0, 1)
		require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
		requireResolved(t, resp, true, false)
		require.Equal(t, []byte(`["ok"]`), *resp.JSON200.Results[0].Result.Output)
	})
}

// fakeClock is a store clock that only moves when a test advances it.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(now time.Time) *fakeClock { return &fakeClock{now: now} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeSleepTimer is a sleep wake the coordinator scheduled, which the test
// fires by calling wake.
type fakeSleepTimer struct {
	d    time.Duration
	wake func()
}

// fakeSleepTimers captures the sleep wakes a coordinator schedules.
type fakeSleepTimers struct {
	ch chan fakeSleepTimer
}

func newFakeSleepTimers() *fakeSleepTimers {
	return &fakeSleepTimers{ch: make(chan fakeSleepTimer, 16)}
}

func (f *fakeSleepTimers) afterFunc(d time.Duration, wake func()) {
	f.ch <- fakeSleepTimer{d: d, wake: wake}
}

// next waits for the next scheduled sleep wake.
func (f *fakeSleepTimers) next(t *testing.T) fakeSleepTimer {
	t.Helper()
	select {
	case timer := <-f.ch:
		return timer
	case <-time.After(5 * time.Second):
		t.Fatal("no sleep wake was scheduled")
		return fakeSleepTimer{}
	}
}

func TestWorkflowInvokedTask(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	first := h.next(t, run.ID)

	childID := invoke(t, first, 0)
	require.Equal(t, childID, invoke(t, first, 0), "a retry for the same seq gets the same child")
	child := h.next(t, childID)

	resp := wait(t, first, 0)
	require.Equal(t, taskserver.WaitTargetsResponseActionSuspending, resp.JSON200.Action)
	requireResolved(t, resp, false)
	requireKilled(t, first)
	h.requireStatus(t, run.ID, store.TaskRunStatusPaused)
	h.requireNoAttempt(t, run.ID)

	callback(t, child, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["inv-1"]`)}})

	second := h.next(t, run.ID)
	input := getInput(t, second)
	require.Equal(t, 1, *input.Attempt)
	require.Equal(t, childID, *(*input.History.Steps)[0].ChildRunId)

	resp = wait(t, second, 0)
	require.Equal(t, taskserver.WaitTargetsResponseActionProceed, resp.JSON200.Action)
	requireResolved(t, resp, true)
	require.Equal(t, []byte(`["inv-1"]`), *resp.JSON200.Results[0].Result.Output)
	step, _ := h.store.GetStep(run.ID, 0)
	require.NotNil(t, step.CompletedAt)
	require.Equal(t, []byte(`["inv-1"]`), *step.Output)
}

func TestWorkflowCompletionBatch(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	first := h.next(t, run.ID)

	startStep(t, first, 0, []byte(`[]`))
	inline := taskserver.StepCompleteRequest{
		SessionId: run.ID, Key: key(0),
		Outcome: taskserver.StepOutcome{CompletedAt: time.Now(), Output: jsonPayload([]byte(`["ok"]`))},
	}
	inline.CompletionBatch = pointers.From(int32(0))
	require.Equal(t, http.StatusBadRequest, postComplete(t, first, inline).StatusCode(), "a batch under 1")
	inline.CompletionBatch = pointers.From(int32(1))
	require.True(t, postComplete(t, first, inline).JSON200.Applied)

	childID := invoke(t, first, 1)
	callback(t, h.next(t, childID), taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["inv-1"]`)}})
	h.requireStatus(t, childID, store.TaskRunStatusComplete)

	waitBatch := func(batch int32) *taskserver.PostWaitResponse {
		resp, err := first.client.PostWaitWithResponse(context.Background(), taskserver.WaitTargetsRequest{
			Targets: []taskserver.WaitTarget{{StepKey: key(1)}}, CompletionBatch: pointers.From(batch),
		})
		require.NoError(t, err)
		return resp
	}
	require.Equal(t, http.StatusBadRequest, waitBatch(0).StatusCode(), "a batch under 1")
	requireResolved(t, waitBatch(2), true)
	requireResolved(t, waitBatch(3), true)

	callback(t, first, taskserver.CallbackRequest{Error: &taskserver.TaskError{
		Details: "crash", Reason: pointers.From(taskserver.TaskErrorReasonSystemError),
	}})
	second := h.next(t, run.ID)
	steps := *getInput(t, second).History.Steps
	require.Len(t, steps, 2)
	require.Equal(t, int32(1), *steps[0].CompletionBatch)
	require.Equal(t, int32(2), *steps[1].CompletionBatch, "a step keeps the batch that first completed it")
}

func TestWorkflowDeterminismErrorEndsRun(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	attempt := h.next(t, run.ID)

	callback(t, attempt, taskserver.CallbackRequest{Error: &taskserver.TaskError{
		Details: "determinism",
		Reason:  pointers.From(taskserver.TaskErrorReasonDeterminismError),
		Determinism: &taskserver.DeterminismDetails{
			StepKey: key(0), Kind: taskserver.InputHash,
			Expected: pointers.From(`inline lookup("a")`), Actual: pointers.From(`inline lookup("b")`),
		},
	}})

	h.requireStatus(t, run.ID, store.TaskRunStatusFailed)
	require.Equal(t,
		`determinism error at step 0 (kind input_hash): expected inline lookup("a"), got inline lookup("b")`,
		*h.store.GetTaskRun(run.ID).Error)
	h.requireNoAttempt(t, run.ID)
}

func TestWorkflowLimitErrorEndsRun(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")
	attempt := h.next(t, run.ID)

	callback(t, attempt, taskserver.CallbackRequest{Error: &taskserver.TaskError{
		Details: "the step's output is too large",
		Reason:  pointers.From(taskserver.TaskErrorReasonWorkflowPayloadTooLarge),
		Limit:   pointers.From(int64(1024)),
		Value:   pointers.From(int64(2048)),
	}})

	h.requireStatus(t, run.ID, store.TaskRunStatusFailed)
	require.Equal(t,
		`workflow_payload_too_large (2048, limit 1024): the step's output is too large`,
		*h.store.GetTaskRun(run.ID).Error)
}

func TestWorkflowSystemErrorReplays(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")

	first := h.next(t, run.ID)
	startStep(t, first, 0, []byte(`["a"]`))
	completeStep(t, first, run.ID, 0, []byte(`["ok"]`))
	callback(t, first, taskserver.CallbackRequest{Error: &taskserver.TaskError{
		Details: "couldn't reach the object store",
		Reason:  pointers.From(taskserver.TaskErrorReasonSystemError),
	}})

	second := h.next(t, run.ID)
	input := getInput(t, second)
	require.Equal(t, 1, *input.Attempt)
	require.Len(t, *input.History.Steps, 1, "the replay gets the recorded step")
	require.Equal(t, 1, h.store.GetTaskRun(run.ID).Recoveries)

	callback(t, second, taskserver.CallbackRequest{Complete: &taskserver.TaskComplete{Output: []byte(`["done"]`)}})
	h.requireStatus(t, run.ID, store.TaskRunStatusComplete)
}

func TestWorkflowSystemErrorRecoveryBudget(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")

	for range 101 {
		callback(t, h.next(t, run.ID), taskserver.CallbackRequest{Error: &taskserver.TaskError{
			Details: "couldn't reach the object store",
			Reason:  pointers.From(taskserver.TaskErrorReasonSystemError),
		}})
	}

	h.requireStatus(t, run.ID, store.TaskRunStatusFailed)
	require.Equal(t,
		"workflow attempt exited before completing; recovery budget of 100 exhausted: system error: couldn't reach the object store",
		*h.store.GetTaskRun(run.ID).Error)
	h.requireNoAttempt(t, run.ID)
}

func TestWorkflowRecoveryBudget(t *testing.T) {
	h := newWorkflowHarness(t, workflowTasks)
	run := h.start(t, "wf")

	for range 101 {
		h.next(t, run.ID).done <- fmt.Errorf("exit status 1")
	}

	h.requireStatus(t, run.ID, store.TaskRunStatusFailed)
	require.Contains(t, *h.store.GetTaskRun(run.ID).Error, "recovery budget of 100 exhausted")
	h.requireNoAttempt(t, run.ID)
}

func TestWorkflowCancel(t *testing.T) {
	t.Run("step routes answer run_cancelled", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		require.NoError(t, h.coordinator.CancelTaskRun(run.ID))
		requireKilled(t, attempt)

		resp := startStep(t, attempt, 0, []byte(`[]`))
		require.NotNil(t, resp.JSON409)
		require.Equal(t, taskserver.RunCancelled, resp.JSON409.Code)
	})

	t.Run("a paused run and its child are canceled", func(t *testing.T) {
		h := newWorkflowHarness(t, workflowTasks)
		run := h.start(t, "wf")
		attempt := h.next(t, run.ID)

		childID := invoke(t, attempt, 0)
		child := h.next(t, childID)
		wait(t, attempt, 0)
		h.requireStatus(t, run.ID, store.TaskRunStatusPaused)

		require.NoError(t, h.coordinator.CancelTaskRun(run.ID))

		h.requireStatus(t, run.ID, store.TaskRunStatusCanceled)
		h.requireStatus(t, childID, store.TaskRunStatusCanceled)
		requireKilled(t, child)
		h.requireNoAttempt(t, run.ID)
	})
}
