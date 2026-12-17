package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
)

const (
	// maxRecoveries is how many crashed attempts a workflow run may replay.
	// Wakes after a sleep or a child don't count. It's a local-only guard so a
	// crash-looping SDK eventually fails the run instead of spinning; the
	// platform replays without limit.
	maxRecoveries = 100
	// defaultRecoveryDelay keeps a crash-looping SDK from spinning.
	defaultRecoveryDelay = 500 * time.Millisecond
	// minSleep and maxSleep bound the ctx.sleep durations the platform accepts.
	minSleep = 5 * time.Second
	maxSleep = 30 * 24 * time.Hour
)

// suspendSignal tells watchAttempt that the attempt answered "suspending":
// the attempt ends and the run pauses until one of the steps it waits on can
// resolve. The coordinator keeps it as the paused run's wait.
type suspendSignal struct {
	// childRunIDs are the children of the open invoked steps waited on.
	childRunIDs []string
	// wakeAt is the earliest wake time of the open sleep steps waited on.
	wakeAt *time.Time
	// signalChannels are the channels of the open signal steps waited on.
	signalChannels []string
}

// describe says what a paused run waits on, for the terminal.
func (w suspendSignal) describe() string {
	var waitingOn []string
	if len(w.childRunIDs) > 0 {
		waitingOn = append(waitingOn, strings.Join(w.childRunIDs, ", "))
	}
	if len(w.signalChannels) > 0 {
		waitingOn = append(waitingOn, "signal "+strings.Join(w.signalChannels, ", "))
	}
	var until string
	if w.wakeAt != nil {
		until = "until " + w.wakeAt.Local().Format("2006-01-02 15:04:05")
	}
	if len(waitingOn) == 0 {
		return "sleeping " + until
	}
	desc := "waiting on " + strings.Join(waitingOn, ", ")
	if until != "" {
		desc += " or " + until
	}
	return desc
}

// workflowAttempt serves the step routes for one attempt of a workflow run.
type workflowAttempt struct {
	coordinator *Coordinator
	runID       string
	attempt     int
	suspend     chan suspendSignal
}

func newWorkflowAttempt(c *Coordinator, taskRun *store.TaskRun) *workflowAttempt {
	return &workflowAttempt{
		coordinator: c,
		runID:       taskRun.ID,
		attempt:     taskRun.WorkflowAttempt,
		suspend:     make(chan suspendSignal, 1),
	}
}

func (a *workflowAttempt) cancelled() bool {
	taskRun := a.coordinator.store.GetTaskRun(a.runID)
	return taskRun == nil || taskRun.Status == store.TaskRunStatusCanceled
}

func (a *workflowAttempt) signalSuspend(sig suspendSignal) {
	select {
	case a.suspend <- sig:
	default:
	}
}

func runCancelled() taskserver.StepConflictError {
	return taskserver.StepConflictError{Code: taskserver.RunCancelled, Message: "workflow run was canceled"}
}

func (a *workflowAttempt) StepInlineStart(_ context.Context, req taskserver.StepStartRequest) (taskserver.PostStepInlineStartResponseObject, error) {
	if a.cancelled() {
		return taskserver.PostStepInlineStart409JSONResponse(runCancelled()), nil
	}

	step, applied := a.coordinator.store.StartStep(a.runID, taskserver.StepRecord{
		StepKey:   req.StepKey,
		Type:      store.StepTypeInline,
		TaskName:  pointers.From(req.TaskName),
		Input:     req.Input,
		StartedAt: pointers.ValueOrDefault(req.StartedAt, a.coordinator.store.Now()),
	})
	resp := taskserver.PostStepInlineStart200JSONResponse{Applied: applied}
	if !applied {
		resp.Step = &step
	} else {
		a.coordinator.statusReporter.StepStarted(a.coordinator.store.GetTaskRun(a.runID), step)
	}
	return resp, nil
}

func (a *workflowAttempt) StepInlineAttempt(_ context.Context, req taskserver.StepAttemptRequest) (taskserver.PostStepInlineAttemptResponseObject, error) {
	if a.cancelled() {
		return taskserver.PostStepInlineAttempt409JSONResponse(runCancelled()), nil
	}
	step, ok := a.coordinator.store.GetStep(a.runID, req.StepKey.Seq)
	if !ok {
		return taskserver.PostStepInlineAttempt409JSONResponse(missingStart(req.StepKey.Seq)), nil
	}

	attempt, applied := a.coordinator.store.RecordStepAttempt(a.runID, taskserver.StepAttemptRecord{
		StepKey:         req.StepKey,
		Attempt:         req.Attempt,
		WorkflowAttempt: a.attempt,
		Error:           req.Error,
		StartedAt:       req.StartedAt,
		RetryAt:         req.RetryAt,
	})
	if applied {
		a.coordinator.statusReporter.StepRetrying(a.coordinator.store.GetTaskRun(a.runID), step, attempt)
	}
	return taskserver.PostStepInlineAttempt200JSONResponse{Applied: applied}, nil
}

func (a *workflowAttempt) StepInlineComplete(_ context.Context, req taskserver.StepCompleteRequest) (taskserver.PostStepInlineCompleteResponseObject, error) {
	if a.cancelled() {
		return taskserver.PostStepInlineComplete409JSONResponse(runCancelled()), nil
	}
	completion, err := a.stepCompletion(req)
	if err != nil {
		return taskserver.PostStepInlineComplete400Response{}, nil
	}

	step, applied, err := a.coordinator.store.CompleteStep(a.runID, req.Key.Seq, completion)
	switch {
	case errors.Is(err, store.ErrMissingStart):
		return taskserver.PostStepInlineComplete409JSONResponse(missingStart(req.Key.Seq)), nil
	case errors.Is(err, store.ErrCompletedBeforeStart):
		return taskserver.PostStepInlineComplete400Response{}, nil
	case err != nil:
		return nil, err
	}
	resp := taskserver.PostStepInlineComplete200JSONResponse{Applied: applied}
	if !applied {
		resp.Outcome = &taskserver.StepResult{Output: step.Output, Error: step.Error}
	} else {
		a.coordinator.statusReporter.StepCompleted(a.coordinator.store.GetTaskRun(a.runID), step)
	}
	return resp, nil
}

// stepCompletion validates a /step-inline/complete request the way renderd
// does, and converts it to the store's completion.
func (a *workflowAttempt) stepCompletion(req taskserver.StepCompleteRequest) (store.StepCompletion, error) {
	outcome := req.Outcome
	if req.SessionId != a.runID {
		return store.StepCompletion{}, errors.New("session_id must match the workflow run")
	}
	if outcome.CompletedAt.IsZero() {
		return store.StepCompletion{}, errors.New("completed_at is required")
	}
	if outcome.Output != nil && outcome.FinalAttempt != nil {
		return store.StepCompletion{}, errors.New("an outcome has an output or a final_attempt, not both")
	}

	if err := validateCompletionBatch(req.CompletionBatch); err != nil {
		return store.StepCompletion{}, err
	}

	output, err := payloadData(outcome.Output)
	if err != nil {
		return store.StepCompletion{}, err
	}
	completion := store.StepCompletion{
		WorkflowAttempt: a.attempt,
		CompletedAt:     outcome.CompletedAt,
		Output:          output,
		CompletionBatch: req.CompletionBatch,
	}

	final := outcome.FinalAttempt
	if final == nil {
		return completion, nil
	}
	if final.SessionId != req.SessionId || !sameStepKey(final.Key, req.Key) {
		return store.StepCompletion{}, errors.New("final_attempt session_id and key must match the completion")
	}
	if final.Attempt < 0 {
		return store.StepCompletion{}, fmt.Errorf("attempt %d is out of range", final.Attempt)
	}
	if final.StartedAt.IsZero() || final.StartedAt.After(final.EndedAt) {
		return store.StepCompletion{}, errors.New("invalid attempt start or end time")
	}
	if !final.EndedAt.Equal(outcome.CompletedAt) {
		return store.StepCompletion{}, errors.New("final_attempt ended_at must match completed_at")
	}
	stepErr, err := stepErrorFromPayload(final.Error)
	if err != nil {
		return store.StepCompletion{}, err
	}
	completion.Error = stepErr
	completion.FinalAttempt = &taskserver.StepAttemptRecord{
		StepKey:         final.Key,
		Attempt:         final.Attempt,
		WorkflowAttempt: a.attempt,
		Error:           *stepErr,
		StartedAt:       pointers.From(final.StartedAt),
		EndedAt:         final.EndedAt,
	}
	return completion, nil
}

func validateCompletionBatch(batch *int32) error {
	if batch != nil && *batch < 1 {
		return fmt.Errorf("completion_batch %d must be at least 1", *batch)
	}
	return nil
}

// jsonSerializer is the Payload serializer for JSON, the only one the SDK sends.
const jsonSerializer = 1

// payloadData returns an inline JSON payload's bytes. Storage URLs are
// server-owned, so the SDK never sends one.
func payloadData(p *taskserver.Payload) (*[]byte, error) {
	if p == nil {
		return nil, nil
	}
	if p.Url != nil {
		return nil, errors.New("payload url must not be supplied")
	}
	if p.Serializer != jsonSerializer {
		return nil, fmt.Errorf("unsupported payload serializer %d", p.Serializer)
	}
	var data []byte
	if p.Data != nil {
		data = *p.Data
	}
	return &data, nil
}

// stepErrorFromPayload decodes a final attempt's error, which must be a
// StepError with a name.
func stepErrorFromPayload(p taskserver.Payload) (*taskserver.StepError, error) {
	data, err := payloadData(&p)
	if err != nil {
		return nil, err
	}
	if len(*data) == 0 {
		return nil, errors.New("error requires inline data")
	}
	var stepErr taskserver.StepError
	if err := json.Unmarshal(*data, &stepErr); err != nil {
		return nil, fmt.Errorf("invalid error: %w", err)
	}
	if stepErr.Name == "" {
		return nil, errors.New("error.name is required")
	}
	return &stepErr, nil
}

func sameStepKey(a, b taskserver.StepKey) bool {
	return a.Seq == b.Seq && pointers.StringValue(a.SubKey) == pointers.StringValue(b.SubKey)
}

func missingStart(seq int) taskserver.StepConflictError {
	return taskserver.StepConflictError{
		Code:    taskserver.MissingStart,
		Message: fmt.Sprintf("step %d has no start row", seq),
	}
}

// StepSleep records a sleep step. The first call sets its wake time; a
// replay keeps the recorded one. Like renderd, it never suspends: the SDK
// waits for the sleep through /wait.
func (a *workflowAttempt) StepSleep(_ context.Context, req taskserver.SleepRequest) (taskserver.PostStepSleepResponseObject, error) {
	if a.cancelled() {
		return taskserver.PostStepSleep409JSONResponse(runCancelled()), nil
	}
	if req.StepKey.Seq < 0 {
		return taskserver.PostStepSleep400Response{}, nil
	}
	if req.DurationMs < minSleep.Milliseconds() || req.DurationMs > maxSleep.Milliseconds() {
		return taskserver.PostStepSleep400Response{}, nil
	}
	duration := time.Duration(req.DurationMs) * time.Millisecond

	now := a.coordinator.store.Now()
	input, err := json.Marshal(req.DurationMs)
	if err != nil {
		return nil, err
	}
	step, _ := a.coordinator.store.StartStep(a.runID, taskserver.StepRecord{
		StepKey:   req.StepKey,
		Type:      store.StepTypeSleep,
		Input:     &input,
		WakeAt:    pointers.From(now.Add(duration)),
		StartedAt: now,
	})
	if step.Type != store.StepTypeSleep || step.WakeAt == nil {
		return taskserver.PostStepSleep400Response{}, nil
	}
	return taskserver.PostStepSleep200Response{}, nil
}

// StepSignal records a signal step on a channel.
func (a *workflowAttempt) StepSignal(_ context.Context, req taskserver.SignalRequest) (taskserver.PostStepSignalResponseObject, error) {
	if a.cancelled() {
		return taskserver.PostStepSignal409JSONResponse(runCancelled()), nil
	}
	if req.StepKey.Seq < 0 || store.ValidateSignalChannel(req.SignalChannel) != nil {
		return taskserver.PostStepSignal400Response{}, nil
	}

	// The first writer wins, so a replay keeps the recorded step. Like renderd,
	// this never suspends: the SDK waits for the signal through /wait.
	step, _ := a.coordinator.store.StartStep(a.runID, taskserver.StepRecord{
		StepKey:       req.StepKey,
		Type:          store.StepTypeSignal,
		SignalChannel: pointers.From(req.SignalChannel),
		StartedAt:     a.coordinator.store.Now(),
	})
	// The step key may already hold another type of step, or a signal step on
	// another channel.
	if step.Type != store.StepTypeSignal || pointers.StringValue(step.SignalChannel) != req.SignalChannel {
		return taskserver.PostStepSignal400Response{}, nil
	}
	return taskserver.PostStepSignal200Response{}, nil
}

// Wait serves /wait for the invoked, sleep and signal steps a workflow is
// blocked on. The workflow proceeds if any step resolves, and otherwise the
// attempt suspends until one can.
func (a *workflowAttempt) Wait(_ context.Context, req taskserver.WaitTargetsRequest) (taskserver.PostWaitResponseObject, error) {
	steps, ok := a.waitSteps(req.Targets)
	if !ok || validateCompletionBatch(req.CompletionBatch) != nil {
		return taskserver.PostWait400Response{}, nil
	}

	resp := taskserver.PostWait200JSONResponse{Action: taskserver.WaitTargetsResponseActionSuspending}
	if a.cancelled() {
		// The attempt is being stopped; leave the steps as they are.
		for _, step := range steps {
			resp.Results = append(resp.Results, taskserver.WaitTargetResult{StepKey: step.StepKey})
		}
		return resp, nil
	}

	now := a.coordinator.store.Now()
	var wait suspendSignal
	for _, step := range steps {
		step, err := a.resolve(step, now, req.CompletionBatch)
		if err != nil {
			return nil, err
		}
		result := taskserver.WaitTargetResult{StepKey: step.StepKey}
		switch {
		case step.CompletedAt != nil:
			result.Resolved = true
			result.Result = &taskserver.StepResult{Output: step.Output, Error: step.Error}
			resp.Action = taskserver.WaitTargetsResponseActionProceed
		case step.Type == store.StepTypeSleep:
			if wait.wakeAt == nil || step.WakeAt.Before(*wait.wakeAt) {
				wait.wakeAt = step.WakeAt
			}
		case step.Type == store.StepTypeSignal:
			wait.signalChannels = append(wait.signalChannels, *step.SignalChannel)
		default:
			wait.childRunIDs = append(wait.childRunIDs, *step.ChildRunId)
		}
		resp.Results = append(resp.Results, result)
	}
	if resp.Action == taskserver.WaitTargetsResponseActionSuspending {
		a.signalSuspend(wait)
	}
	return resp, nil
}

// waitSteps looks up the steps /wait targets. It reports false for no
// targets, a step targeted twice, or a step that isn't recorded or is open
// but can't be waited on, such as an open inline step.
func (a *workflowAttempt) waitSteps(targets []taskserver.WaitTarget) ([]taskserver.StepRecord, bool) {
	if len(targets) == 0 {
		return nil, false
	}
	steps := make([]taskserver.StepRecord, 0, len(targets))
	for _, target := range targets {
		if slices.ContainsFunc(steps, func(s taskserver.StepRecord) bool { return sameStepKey(s.StepKey, target.StepKey) }) {
			return nil, false
		}
		step, ok := a.coordinator.store.GetStep(a.runID, target.StepKey.Seq)
		if !ok || !sameStepKey(step.StepKey, target.StepKey) {
			return nil, false
		}
		if step.CompletedAt == nil && !a.waitable(step) {
			return nil, false
		}
		steps = append(steps, step)
	}
	return steps, true
}

// waitable reports whether an open step is one /wait can resolve: a sleep, a
// signal, or an invoked step with a known child.
func (a *workflowAttempt) waitable(step taskserver.StepRecord) bool {
	switch step.Type {
	case store.StepTypeSleep:
		return step.WakeAt != nil
	case store.StepTypeInvoke:
		return step.ChildRunId != nil && a.coordinator.store.GetTaskRun(*step.ChildRunId) != nil
	case store.StepTypeSignal:
		return step.SignalChannel != nil
	}
	return false
}

// resolve completes an open invoked step whose child has finished, an open
// sleep step whose wake time has passed, or an open signal step with a signal
// queued on its channel. Otherwise it returns the step unchanged.
func (a *workflowAttempt) resolve(step taskserver.StepRecord, now time.Time, batch *int32) (taskserver.StepRecord, error) {
	if step.CompletedAt != nil {
		return step, nil
	}
	seq := step.StepKey.Seq
	switch step.Type {
	case store.StepTypeSleep:
		if step.WakeAt.After(now) {
			return step, nil
		}
		step, _, err := a.coordinator.store.CompleteStep(a.runID, seq, store.StepCompletion{WorkflowAttempt: a.attempt, CompletionBatch: batch})
		return step, err
	case store.StepTypeInvoke:
		complete, taskErr, done := a.coordinator.subtaskOutcome(a.coordinator.store.GetTaskRun(*step.ChildRunId))
		if !done {
			return step, nil
		}
		return a.completeInvokeStep(seq, complete, taskErr, batch)
	case store.StepTypeSignal:
		return a.completeSignalStep(step, batch)
	}
	return step, nil
}

// completeSignalStep completes an open signal step with the first signal
// received on its channel, or returns it unchanged when there is none.
func (a *workflowAttempt) completeSignalStep(step taskserver.StepRecord, batch *int32) (taskserver.StepRecord, error) {
	// Signals are never consumed, so every step on a channel completes with the
	// same first signal.
	received := a.coordinator.signalStore.Pending(a.runID, *step.SignalChannel)
	if len(received) == 0 {
		return step, nil
	}
	payload := received[0].Payload
	if payload == nil {
		payload = json.RawMessage("null")
	}
	// Like an invoked task's result, the output is a JSON array holding the
	// payload, which is null for a signal sent without one.
	output, err := json.Marshal([]json.RawMessage{payload})
	if err != nil {
		return step, err
	}
	step, _, err = a.coordinator.store.CompleteStep(a.runID, step.StepKey.Seq, store.StepCompletion{
		WorkflowAttempt: a.attempt,
		CompletionBatch: batch,
		Output:          &output,
	})
	return step, err
}

func (a *workflowAttempt) completeInvokeStep(seq int, complete *taskserver.TaskComplete, taskErr *taskserver.TaskError, batch *int32) (taskserver.StepRecord, error) {
	completion := store.StepCompletion{WorkflowAttempt: a.attempt, CompletionBatch: batch}
	if taskErr != nil {
		completion.Error = &taskserver.StepError{Name: "TaskError", Message: taskErr.Details, Stack: taskErr.StackTrace}
	} else if complete != nil {
		completion.Output = pointers.From(complete.Output)
	}
	step, _, err := a.coordinator.store.CompleteStep(a.runID, seq, completion)
	return step, err
}

// RunSubtask dispatches an invoked task and records its start row. It backs
// ctx.invoke in the SDK. A retry
// for the same seq gets the child that was already started.
func (a *workflowAttempt) RunSubtask(req taskserver.RunSubtaskRequest) (taskserver.PostRunSubtaskResponseObject, error) {
	parent := a.coordinator.store.GetTaskRun(a.runID)
	if parent == nil || parent.Status == store.TaskRunStatusCanceled {
		return taskserver.PostRunSubtask409JSONResponse{Message: "workflow run was canceled"}, nil
	}
	if req.StepKey == nil {
		return taskserver.PostRunSubtask400JSONResponse{Message: "step_key is required for a workflow's invoked task"}, nil
	}
	seq := req.StepKey.Seq

	if step, ok := a.coordinator.store.GetStep(a.runID, seq); ok {
		if step.Type != store.StepTypeInvoke || step.ChildRunId == nil {
			return taskserver.PostRunSubtask400JSONResponse{Message: fmt.Sprintf("step %d is not an invoked task", seq)}, nil
		}
		return taskserver.PostRunSubtask200JSONResponse{TaskRunId: *step.ChildRunId}, nil
	}

	task := a.coordinator.store.GetTaskByName(req.TaskName)
	if task == nil {
		return taskserver.PostRunSubtask404JSONResponse{Message: fmt.Sprintf("task %q not found", req.TaskName)}, nil
	}
	var input []byte
	if req.Input != nil {
		input = *req.Input
	}
	child, err := a.coordinator.StartTask(a.coordinator.topLevelContext, task.ID, input, parent)
	if err != nil {
		return taskserver.PostRunSubtask500Response{}, fmt.Errorf("error running subtask: %w", err)
	}

	step, _ := a.coordinator.store.StartStep(a.runID, taskserver.StepRecord{
		StepKey:    *req.StepKey,
		Type:       store.StepTypeInvoke,
		TaskName:   pointers.From(req.TaskName),
		Input:      req.Input,
		ChildRunId: pointers.From(child.ID),
		StartedAt:  a.coordinator.store.Now(),
	})
	return taskserver.PostRunSubtask200JSONResponse{TaskRunId: *step.ChildRunId}, nil
}

// pauseWorkflow pauses a run whose attempt suspended, until one of the steps
// it waits on can resolve: a child finishing, or the earliest sleep's wake
// time. Local dev sleeps in real time, so a sleep raced against a child
// resolves in the same order it would on the platform. The attempt's
// process is already stopped.
func (c *Coordinator) pauseWorkflow(taskRun *store.TaskRun, wait suspendSignal) {
	// Record the wait before pausing, so a child that finishes once the run
	// is paused finds it.
	c.setWait(taskRun.ID, wait)
	updated, err := c.store.PauseTaskRun(taskRun.ID)
	if err != nil {
		// Canceled while the attempt was suspending.
		return
	}
	c.statusReporter.TaskPaused(updated, wait.describe())

	if wait.wakeAt != nil {
		wakeAt := *wait.wakeAt
		c.sleepTimer(wakeAt.Sub(c.store.Now()), func() { c.wakeFromSleep(taskRun.ID, wakeAt) })
	}
	// A signal may have arrived before the run was paused, in which case
	// SignalDelivered saw a running run and did nothing.
	for _, channel := range wait.signalChannels {
		if len(c.signalStore.Pending(taskRun.ID, channel)) > 0 {
			c.wake(taskRun.ID)
			return
		}
	}
	// A child may have finished before the run was paused, in which case
	// wakeWaitingParent saw a running parent and did nothing.
	for _, childRunID := range wait.childRunIDs {
		if child := c.store.GetTaskRun(childRunID); child != nil {
			if _, _, done := c.subtaskOutcome(child); done {
				c.wake(taskRun.ID)
				return
			}
		}
	}
}

// wakeFromSleep wakes a run whose earliest sleep is due. It skips a stale
// timer: one for a run that a child already woke and that now waits on
// something else.
func (c *Coordinator) wakeFromSleep(taskRunID string, wakeAt time.Time) {
	if c.topLevelContext.Err() != nil {
		return
	}
	if wait, ok := c.getWait(taskRunID); !ok || wait.wakeAt == nil || !wait.wakeAt.Equal(wakeAt) {
		return
	}
	c.wake(taskRunID)
}

func (c *Coordinator) setWait(taskRunID string, wait suspendSignal) {
	c.waitsMu.Lock()
	defer c.waitsMu.Unlock()
	c.waits[taskRunID] = wait
}

func (c *Coordinator) getWait(taskRunID string) (suspendSignal, bool) {
	c.waitsMu.Lock()
	defer c.waitsMu.Unlock()
	wait, ok := c.waits[taskRunID]
	return wait, ok
}

func (c *Coordinator) clearWait(taskRunID string) {
	c.waitsMu.Lock()
	defer c.waitsMu.Unlock()
	delete(c.waits, taskRunID)
}

// wake starts the next attempt of a paused workflow run. It's a no-op if
// the run was canceled or another wake got there first.
func (c *Coordinator) wake(taskRunID string) {
	taskRun, err := c.store.WakeTaskRun(taskRunID)
	if err != nil {
		return
	}
	c.clearWait(taskRunID)
	if _, err := c.launchTask(taskRun); err != nil {
		fmt.Printf("failed to wake workflow run %s: %s\n", taskRunID, err)
	}
}

// SignalDelivered wakes the workflow run paused waiting on channel, if any.
// Call it after the signal is queued.
func (c *Coordinator) SignalDelivered(taskRunID, channel string) {
	taskRun := c.store.GetTaskRun(taskRunID)
	if taskRun == nil || taskRun.Status != store.TaskRunStatusPaused {
		return
	}
	if wait, ok := c.getWait(taskRunID); ok && slices.Contains(wait.signalChannels, channel) {
		c.wake(taskRunID)
	}
}

// wakeWaitingParent wakes the workflow run paused waiting on child, if any.
// Call it after the child reaches its final state.
func (c *Coordinator) wakeWaitingParent(child *store.TaskRun) {
	if child.ParentTaskRunID == nil {
		return
	}
	parentID, _, ok := c.store.FindInvokeStep(child.ID)
	if !ok {
		return
	}
	parent := c.store.GetTaskRun(parentID)
	if parent == nil || parent.Status != store.TaskRunStatusPaused {
		return
	}
	if wait, ok := c.getWait(parentID); ok && slices.Contains(wait.childRunIDs, child.ID) {
		c.wake(parentID)
	}
}

// recoverWorkflow replays a workflow run whose attempt crashed without a
// callback or reported a system error, until the recovery budget runs out.
func (c *Coordinator) recoverWorkflow(taskRun *store.TaskRun, exitErr error) {
	if taskRun.Recoveries >= maxRecoveries {
		errMsg := fmt.Sprintf("workflow attempt exited before completing; recovery budget of %d exhausted", maxRecoveries)
		if exitErr != nil {
			errMsg = fmt.Sprintf("%s: %s", errMsg, exitErr)
		}
		updated, err := c.store.FailTaskRun(taskRun.ID, errMsg)
		if err != nil {
			fmt.Println("error failing task", err)
			return
		}
		c.statusReporter.TaskFailed(updated)
		c.wakeWaitingParent(updated)
		return
	}

	updated, err := c.store.RecoverTaskRun(taskRun.ID)
	if err != nil {
		return
	}
	c.statusReporter.TaskReplaying(updated)

	select {
	case <-time.After(c.recoveryDelay):
	case <-c.topLevelContext.Done():
		return
	}
	if _, err := c.launchTask(updated); err != nil {
		fmt.Printf("failed to recover workflow run %s: %s\n", taskRun.ID, err)
	}
}

func isSystemError(taskErr *taskserver.TaskError) bool {
	return taskErr.Reason != nil && *taskErr.Reason == taskserver.TaskErrorReasonSystemError
}

// failureDetails formats a failure callback, spelling out determinism and
// limit errors.
func failureDetails(taskErr *taskserver.TaskError) string {
	if taskErr.Reason == nil {
		return taskErr.Details
	}
	switch reason := *taskErr.Reason; reason {
	case taskserver.TaskErrorReasonDeterminismError:
		if d := taskErr.Determinism; d != nil {
			return fmt.Sprintf("determinism error at step %s (kind %s): expected %s, got %s",
				formatStepKey(d.StepKey), d.Kind, pointers.StringValue(d.Expected), pointers.StringValue(d.Actual))
		}
	case taskserver.TaskErrorReasonWorkflowStepLimitExceeded,
		taskserver.TaskErrorReasonWorkflowPayloadTooLarge,
		taskserver.TaskErrorReasonWorkflowHistoryTooLarge:
		if taskErr.Limit != nil && taskErr.Value != nil {
			return fmt.Sprintf("%s (%d, limit %d): %s", reason, *taskErr.Value, *taskErr.Limit, taskErr.Details)
		}
	}
	return taskErr.Details
}

// formatStepKey names a step by its seq, plus its sub_key when the SDK sets one.
func formatStepKey(key taskserver.StepKey) string {
	if subKey := pointers.StringValue(key.SubKey); subKey != "" {
		return fmt.Sprintf("%d/%s", key.Seq, subKey)
	}
	return fmt.Sprintf("%d", key.Seq)
}
